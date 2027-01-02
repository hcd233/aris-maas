// Managed by Aris Agent.
import { once } from 'node:events'
import { constants, lstatSync, mkdirSync, realpathSync, statSync } from 'node:fs'
import { chmod, open, unlink } from 'node:fs/promises'
import { createConnection, createServer } from 'node:net'
import { homedir } from 'node:os'
import { isAbsolute, join } from 'node:path'

export const name = 'aris-bridge'
export const inject = ['sessionController', 'workspaceController']

const limit = 16 * 1024 * 1024
const uuid = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i

class Refusal extends Error {}
function check(ok, reason = 'target_changed') {
  if (!ok) throw new Refusal(reason)
}

function privateDirectory() {
  let dir = homedir()
  for (const segment of ['.aris', 'agent', 'dsh']) {
    dir = join(dir, segment)
    try {
      mkdirSync(dir, { mode: 0o700 })
    } catch (err) {
      if (err.code !== 'EEXIST') throw err
    }
    const st = lstatSync(dir)
    check(st.isDirectory() && st.uid === process.getuid() && !(st.mode & 0o022))
    if (segment === 'dsh') check((st.mode & 0o777) === 0o700)
  }
  return dir
}

// 只清理确认已经失效且身份未变的旧端点。
async function recoverSocket(path) {
  const st = lstatSync(path, { throwIfNoEntry: false })
  if (!st) return
  check(st.isSocket() && st.uid === process.getuid() && (st.mode & 0o777) === 0o600)
  const probe = createConnection(path)
  try {
    await once(probe, 'connect', { signal: AbortSignal.timeout(1000) })
    throw new Refusal('busy')
  } catch (err) {
    if (err.code !== 'ECONNREFUSED') throw err
    const current = lstatSync(path)
    check(st.dev === current.dev && st.ino === current.ino)
    await unlink(path)
  } finally {
    probe.destroy()
  }
}

async function touch(dir) {
  const file = await open(join(dir, 'changes.jsonl'), constants.O_WRONLY | constants.O_CREAT |
    constants.O_NOFOLLOW | constants.O_NONBLOCK, 0o600)
  try {
    const st = await file.stat()
    check(st.isFile() && st.uid === process.getuid() && st.nlink === 1 && !(st.mode & 0o077))
    const now = new Date()
    await file.utimes(now, now)
  } finally {
    await file.close()
  }
}

export async function apply(ctx) {
  const dir = privateDirectory()
  const path = join(dir, 'bridge.sock')
  check(Buffer.byteLength(path) <= (process.platform === 'darwin' ? 103 : 107))
  await recoverSocket(path)
  const active = new Set()
  const clients = new Set()
  const server = createServer(socket => {
    clients.add(socket)
    const abort = new AbortController()
    socket.on('error', () => socket.destroy())
    socket.on('end', () => abort.abort())
    socket.on('close', () => {
      abort.abort()
      clients.delete(socket)
    })
    socket.setTimeout(30000, () => socket.destroy())
    const write = frame => {
      abort.signal.throwIfAborted()
      const line = JSON.stringify(frame) + '\n'
      check(Buffer.byteLength(line) <= limit, 'output_limit')
      socket.write(line)
    }
    serve(ctx, socket, write, abort.signal, active).catch(err => {
      if (!abort.signal.aborted) write({ type: 'error', reason: err instanceof Refusal ? err.message : 'native_error' })
    }).finally(() => {
      abort.abort()
      socket.end()
    })
  })
  let timer
  ctx.effect(() => () => {
    clearTimeout(timer)
    for (const socket of clients) socket.destroy()
    server.close()
  })
  server.listen(path)
  await once(server, 'listening')
  await chmod(path, 0o600)
  function changed() {
    timer ??= setTimeout(() => {
      timer = undefined
      touch(dir).catch(() => {})
    }, 100)
  }
  for (const event of ['domain/changed', 'session/event', 'api-session/added', 'api-session/removed', 'api-session/status']) {
    ctx.on(event, changed)
  }
  changed()
}

async function readLine(socket, signal) {
  const chunks = []
  let bytes = 0
  while (true) {
    const [chunk] = await once(socket, 'data', { signal })
    bytes += chunk.length
    check(bytes <= limit, 'output_limit')
    chunks.push(chunk)
    const end = chunk.indexOf(10)
    if (end < 0) continue
    check(end === chunk.length - 1, 'unsupported')
    socket.pause()
    return JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(Buffer.concat(chunks)))
  }
}

function directory(path) {
  try {
    return isAbsolute(path) && realpathSync(path) === path && statSync(path).isDirectory()
  } catch {
    return false
  }
}

async function catalog(ctx, signal) {
  for await (const frame of ctx.workspaceController.follow(signal)) {
    check(frame.type === 'baseline', 'native_error')
    const archived = new Set(frame.value.archivedSessionIds)
    const workspaces = new Map()
    for (const item of frame.value.items) {
      if (directory(item.path)) workspaces.set(item.path, workspaces.has(item.path) ? null : item)
    }
    const { items } = await ctx.sessionController.list({}, signal)
    const sessions = items.filter(row =>
      !archived.has(row.sessionId) && (!row.origin || row.origin === 'rewind') &&
      workspaces.get(row.cwd)?.sessionIds.includes(row.sessionId))
    return { workspaces, sessions }
  }
  throw new Refusal('native_error')
}

async function serve(ctx, socket, write, signal, active) {
  const req = await readLine(socket, signal)
  check(['list', 'history', 'watch', 'create', 'send'].includes(req?.action), 'unsupported')
  const { workspaces, sessions } = await catalog(ctx, signal)
  if (req.action === 'list') {
    return write({
      type: 'list', version: '',
      workspaces: [...workspaces.keys()].filter(path => workspaces.get(path)),
      sessions: sessions.map(row => ({
        id: row.sessionId, cwd: row.cwd, updatedAt: row.updatedAt, busy: row.running || active.has(row.sessionId),
        title: row.projections?.values.title ?? '',
      })),
    })
  }
  const workspace = workspaces.get(req.cwd)
  check(workspace)
  const creating = req.action === 'create'
  const sending = creating || req.action === 'send'
  if (sending) check(uuid.test(req.taskId) && typeof req.text === 'string' && req.text.trim(), 'unsupported')
  let id = req.sessionId
  if (creating) {
    check(!id, 'unsupported')
    signal.throwIfAborted()
    id = (await ctx.sessionController.create({ workspaceId: workspace.workspaceId })).sessionId
  }
  check(typeof id === 'string' && id)
  const row = sessions.find(item => item.sessionId === id && item.cwd === req.cwd)
  check(creating || row)
  if (sending) {
    check(!active.has(id) && !row?.running, 'busy')
    active.add(id)
  }
  try {
    const address = { kind: 'session', sessionId: id }
    const c = ctx.sessionController
    if (sending) await available(c, id, signal)
    if (creating) write({ type: 'bound', sessionId: id })
    else {
      const page = await history(c, address, signal, req)
      write({ type: 'history', ...page, ...(req.action === 'watch' && { busy: !!row.running || active.has(id) }) })
    }
    if (!sending) return
    socket.resume()
    const ack = await readLine(socket, signal)
    check(ack?.proceed === true, 'unsupported')
    socket.resume()
    socket.setTimeout(0)
    const updated = await catalog(ctx, signal)
    check(updated.workspaces.get(req.cwd)?.workspaceId === workspace.workspaceId)
    const target = updated.sessions.find(item => item.sessionId === id && item.cwd === req.cwd)
    check(target)
    check(!target.running, 'busy')
    await run(c, address, req, write, signal)
  } finally {
    if (sending) active.delete(id)
  }
}

function textOf(content) {
  return content.filter(block => block.type === 'text' && !block.hidden).map(block => block.text).join('')
}

// 只投影用户可见内容。工具的完成事件更新同一个消息和块。
function project(event, tools) {
  const { type, data, seq, time } = event
  if (event.surfaceOp && event.surfaceOp !== 'append') return
  const message = { messageId: 'dsh-' + seq, role: 'assistant', createdAt: new Date(time).toISOString() }
  if (type === 'user/message' && data.source?.kind === 'user') {
    message.role = 'user'
    message.text = textOf(data.content)
  } else if (type === 'assistant/message' && !data.interrupted) {
    message.text = textOf(data.message.content)
  } else if (type === 'tool/call' && !data.hidden) {
    const { callId, name } = data
    message.parts = [{ type: 'tool', id: message.messageId, callId, name, phase: 'started', input: data.arguments }]
    tools.set(callId, message)
    return message
  } else if (type === 'tool/result') {
    const result = data.message
    const original = tools.get(result.toolCallId)
    if (!original) return
    tools.delete(result.toolCallId)
    const part = original.parts[0]
    part.phase = result.isError ? 'failed' : 'finished'
    if (!data.hidden && !result.hidden) part.output = textOf(result.content)
    return original
  }
  if (message.text) return message
}

function checkReplay(records, taskId) {
  if (!taskId) return
  for (const { event: { type, data } } of records) {
    if (type === 'user/message') check(data.source?.rpcId !== taskId, 'busy')
    if (type === 'agent/inbox/spliced') check(!data.inserted.some(m => m.source?.rpcId === taskId), 'busy')
  }
}

// 并行调用可能分属两页，结果却都在锚点之后。仅当缺少配对时补读本轮，
// 每次最多向前看一个窗口，固定在首次读取的日志末尾。
async function readLaterResults(c, address, signal, results, start, cursor, maxMessages) {
  for (let from = start; from <= cursor; from += maxMessages) {
    signal.throwIfAborted()
    const window = { address, maxMessages, throughSeq: cursor }
    if (from + maxMessages <= cursor) window.beforeSeq = from + maxMessages
    const { records } = await c.events(window, signal)
    for (const { event } of records) {
      if (event.seq < from) continue
      if (event.type === 'turn/end' || event.type === 'turn/start') return
      if (event.type === 'tool/result') results.set(event.data.message.toolCallId, event)
    }
  }
}

// 从最新一页倒读。只保留当前窗口与尚未配对的可见工具结果。
async function history(c, address, signal, req) {
  const request = { address, maxMessages: 50 }
  let anchor = req.before
  if (anchor !== undefined) {
    check(req.action === 'history' && /^dsh-\d+$/.test(anchor), 'history_changed')
    request.beforeSeq = Number(anchor.slice(4)) + 1
    check(Number.isSafeInteger(request.beforeSeq), 'history_changed')
  }
  let later = request.beforeSeq
  const messages = []
  const results = new Map()
  let bytes = 0
  while (true) {
    signal.throwIfAborted()
    const page = await c.events(request, signal)
    if (req.action === 'send') checkReplay(page.records, req.taskId)
    for (let i = page.records.length - 1; i >= 0; i--) {
      const { event } = page.records[i]
      if (event.type === 'turn/start' || event.type === 'turn/end') {
        later = undefined
        results.clear()
      }
      if (event.type === 'tool/result') {
        results.set(event.data.message.toolCallId, event)
        continue
      }
      const tools = new Map()
      const message = project(event, tools)
      if (!message) continue
      if (anchor !== undefined) {
        check(message.messageId === anchor, 'history_changed')
        anchor = undefined
        continue
      }
      if (event.type === 'tool/call') {
        if (later !== undefined && !results.has(event.data.callId)) {
          await readLaterResults(c, address, signal, results, later, page.cursor, request.maxMessages)
          later = undefined
        }
        const result = results.get(event.data.callId)
        if (result) project(result, tools)
        results.delete(event.data.callId)
      }
      bytes += Buffer.byteLength(JSON.stringify(message)) + 1
      if (messages.length === request.maxMessages || bytes > limit - 1024) {
        check(messages.length, 'output_limit')
        return { messages: messages.reverse(), more: true }
      }
      messages.push(message)
    }
    if (!page.hasMore) {
      check(anchor === undefined, 'history_changed')
      return { messages: messages.reverse() }
    }
    request.throughSeq ??= page.cursor
    const first = page.records[0]?.event.seq
    check(first >= 0 && (request.beforeSeq === undefined || first < request.beforeSeq), 'native_error')
    request.beforeSeq = first
  }
}

async function available(c, sessionId, signal) {
  const state = await c.state({ sessionId }, signal)
  check(!state.pendingInput.length, 'approval_required')
  check(!state.running && !state.queue?.length, 'busy')
}

// wait 的超时只表示本次观察期结束。原生 turn/end 才能确认完成。
async function watchInput(c, sessionId, afterSeq, signal) {
  while (!signal.aborted) {
    const { reason } = await c.wait({ sessionId, afterSeq, maxMessages: 1 }, signal)
    check(reason !== 'input-required', 'approval_required')
    if (reason !== 'timeout') return
  }
}

async function run(c, address, req, write, parent) {
  const { sessionId } = address
  const stop = new AbortController()
  const signal = AbortSignal.any([parent, stop.signal])
  const events = c.follow({ address }, signal)[Symbol.asyncIterator]()
  try {
    const { value: first } = await events.next()
    check(first?.type === 'snapshot', 'native_error')
    check(first.header.id === sessionId && first.header.cwd === req.cwd)
    checkReplay(first.records, req.taskId)
    await available(c, sessionId, signal)
    signal.throwIfAborted()
    const receipt = await c.prompt({
      sessionId, requestId: req.taskId, mode: 'queue', content: [{ type: 'text', text: req.text }],
    }, signal)
    check(receipt.accepted, 'native_error')
    write({ type: 'accepted' })
    const output = forward(events, req.taskId, write, signal)
    const input = watchInput(c, sessionId, first.cursor, signal)
    await Promise.race([output, input.then(() => output)])
  } finally {
    stop.abort()
    await events.return?.()
  }
}

async function forward(events, taskId, write, signal) {
  const tools = new Map()
  let turn, owner
  for await (const item of events) {
    signal.throwIfAborted()
    check(item.type !== 'snapshot', 'native_error')
    if (item.type !== 'event') continue
    const { type, data } = item.event
    if (type === 'turn/start') {
      check(turn === undefined, 'native_error')
      turn = data.turn
    } else if (type === 'user/message' && data.source?.kind === 'user') {
      // 入队不是独占锁。桌面操作可能在空闲检查后抢先开始。
      check(turn !== undefined, 'native_error')
      const own = data.source.rpcId === taskId
      check(owner === undefined || owner === own, 'native_error')
      owner = own
    } else if (type === 'turn/end') {
      check(data.turn === turn, 'native_error')
      if (!owner) {
        turn = owner = undefined
        continue
      }
      check(data.reason?.kind === 'completed', 'native_error')
      return write({ type: 'done' })
    } else if (owner && data.turn === turn) {
      const message = project(item.event, tools)
      if (message) write({ type: 'message', message })
    }
  }
  throw new Refusal('native_error')
}
