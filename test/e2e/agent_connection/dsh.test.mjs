import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import { EventEmitter, once } from 'node:events'
import { lstatSync, mkdtempSync, readFileSync, realpathSync, rmSync, utimesSync } from 'node:fs'
import { createConnection } from 'node:net'
import { join } from 'node:path'
import { createInterface } from 'node:readline'
import test from 'node:test'
import { setTimeout as delay } from 'node:timers/promises'
import { apply } from '../../../internal/client/agent/dsh/bridge.mjs'

const actualId = 'desktop-native-id'
const sessionId = 'existing'
const taskId = randomUUID()
const block = text => ({ type: 'text', text })
const event = (seq, type, data) => ({
  type: 'event', event: { seq, type, data, time: 1700000000000 + seq, surfaceOp: 'append' },
})
const user = (seq, rpcId, text) => event(seq, 'user/message', {
  source: { kind: 'user', rpcId }, content: [block(text)],
})
const assistant = (seq, text) => event(seq, 'assistant/message', {
  turn: 1, message: { content: [{ type: 'reasoning', text: 'private' }, block(text)] },
})

async function host(t) {
  const home = realpathSync(mkdtempSync('/tmp/aris-dsh-'))
  const previous = process.env.HOME
  process.env.HOME = home
  const socketPath = join(home, '.aris/agent/dsh/bridge.sock')
  const cleanups = []
  t.after(async () => {
    for (const stop of cleanups.reverse()) await stop()
    process.env.HOME = previous
    rmSync(home, { recursive: true, force: true })
  })
  const request = { action: 'send', sessionId, taskId, text: 'continue', cwd: home }
  const rows = [{ sessionId, cwd: home, updatedAt: 42, running: false, projections: { values: { title: 'project' } } }]
  const archivedSessionIds = []
  const records = [user(0, 'old', 'before'), assistant(1, 'reply')]
  const calls = []
  const events = new EventEmitter()
  const ctx = {
    effect: start => cleanups.push(start()),
    on: (event, listener) => events.on(event, listener),
    workspaceController: {
      async *follow(signal) {
        signal.throwIfAborted()
        yield { type: 'baseline', value: { items: [{ path: home, workspaceId: 'workspace', sessionIds: rows.map(r => r.sessionId) }], archivedSessionIds } }
      },
    },
    sessionController: {
      async list() { return { items: rows } },
      async create(input) {
        assert.deepEqual(input, { workspaceId: 'workspace' })
        rows.push({ ...rows[0], sessionId: actualId, blank: true })
        return { sessionId: actualId }
      },
      async state() { return { running: false, queue: [], pendingInput: [] } },
      async wait() { return { reason: 'idle' } },
      async events({ address }) {
        return { records: address.sessionId === sessionId ? records : [], hasMore: false, cursor: 1 }
      },
      async *follow({ address }, signal) {
        const page = await this.events({ address })
        yield { type: 'snapshot', ...page, header: { id: address.sessionId, cwd: home } }
        signal.throwIfAborted()
        yield event(2, 'turn/start', { turn: 1 })
        yield user(3, taskId, request.text)
        yield assistant(4, 'ready')
        yield event(5, 'turn/end', { turn: 1, reason: { kind: 'completed' } })
      },
      async prompt(input, signal) {
        signal.throwIfAborted()
        calls.push(input)
        return { accepted: true }
      },
    },
  }
  await apply(ctx)
  async function connect(input) {
    const socket = createConnection(socketPath)
    await once(socket, 'connect')
    const lines = createInterface({ input: socket })[Symbol.asyncIterator]()
    const next = async () => JSON.parse((await lines.next()).value)
    socket.write(JSON.stringify(input) + '\n')
    return { socket, next, proceed: () => socket.write('{"proceed":true}\n') }
  }
  return { ctx, connect, request, calls, records, rows, archivedSessionIds, socketPath, events }
}

test('桌面新建使用真实 ID，经客户端确认后仅提交一次，直到原生回合结束', async t => {
  const { connect, request, calls, socketPath } = await host(t)
  assert.equal(lstatSync(socketPath).mode & 0o777, 0o600)
  const { socket, next, proceed } = await connect({ action: 'create', cwd: request.cwd, taskId, text: request.text })
  const created = await next()
  assert.equal(created.sessionId, actualId)
  assert.equal(calls.length, 0)
  proceed()
  assert.equal((await next()).type, 'accepted')
  const answer = await next()
  assert.equal(answer.type, 'message')
  assert.match(JSON.stringify(answer), /ready/)
  assert.doesNotMatch(JSON.stringify(answer), /private/)
  assert.equal((await next()).type, 'done')
  const promptCalls = calls.length
  assert.equal(promptCalls, 1)
  assert.deepEqual(calls[0], { requestId: taskId, sessionId: actualId, mode: 'queue', content: [block(request.text)] })
  socket.destroy()
})

test('归档、子代理、目录错配、忙碌和任意控制动作均不会提交', async t => {
  const { connect, request, calls, rows, archivedSessionIds } = await host(t)
  rows.push({ ...rows[0], sessionId: 'child', origin: 'subagent' }, { ...rows[0], sessionId: 'running', running: true })
  archivedSessionIds.push(sessionId)
  for (const [input, reason] of [
    [request, 'target_changed'],
    [{ ...request, sessionId: 'child' }, 'target_changed'],
    [{ ...request, cwd: '/' }, 'target_changed'],
    [{ ...request, sessionId: 'running' }, 'busy'],
    [{ action: 'workspace.delete' }, 'unsupported'],
  ]) {
    const { next } = await connect(input)
    assert.deepEqual(await next(), { type: 'error', reason })
  }
  assert.equal(calls.length, 0)
})

test('历史和旁观只提供用户正文、助手正文和可见工具结果，首次发送需等待确认', async t => {
  const { connect, request, records, calls } = await host(t)
  records.push(
    event(2, 'user/message', { source: { kind: 'context' }, content: [block('private')] }),
    event(3, 'tool/call', { name: 'read', callId: 'c', arguments: '{"path":"a"}' }),
    event(4, 'tool/result', { message: { toolCallId: 'c', content: [block('result')] } }),
  )
  const listed = await (await connect({ action: 'list' })).next()
  assert.deepEqual(listed.workspaces, [request.cwd])
  assert.deepEqual(listed.sessions, [{ id: sessionId, title: 'project', updatedAt: 42, cwd: request.cwd, busy: false }])
  for (const action of ['history', 'watch', 'send']) {
    const { next, socket } = await connect(action === 'send' ? request : { action, sessionId, cwd: request.cwd })
    const result = await next()
    assert.equal(result.type, 'history')
    assert.doesNotMatch(JSON.stringify(result), /private/)
    assert.deepEqual(result.messages.map(m => m.role), ['user', 'assistant', 'assistant'])
    assert.equal(result.messages.at(-1).parts[0].phase, 'finished')
    assert.equal(result.messages.at(-1).parts[0].output, 'result')
    if (action === 'watch') assert.equal(result.busy, false)
    socket.destroy()
  }
  assert.equal(calls.length, 0)
})

test('只接受所属回合，不能把另一个用户的回答发给当前任务', async t => {
  const { connect, request, ctx } = await host(t)
  ctx.sessionController.follow = async function* () {
    yield { type: 'snapshot', records: [], cursor: 1, header: { id: sessionId, cwd: request.cwd } }
    yield event(2, 'turn/start', { turn: 1 })
    yield user(3, 'other', 'private')
    yield assistant(4, 'private')
    yield event(5, 'turn/end', { turn: 1, reason: { kind: 'completed' } })
  }
  const { next, proceed } = await connect(request)
  assert.equal((await next()).type, 'history')
  proceed()
  assert.equal((await next()).type, 'accepted')
  assert.deepEqual(await next(), { type: 'error', reason: 'native_error' })
})

test('已入队后其他回合先开始，等待自己的请求并忽略中断前缀', async t => {
  const { connect, request, ctx, records } = await host(t)
  records.push(event(2,'assistant/message',{ interrupted:true, message:{content:[block('partial')]} }))
  const c = ctx.sessionController
  const follow = c.follow.bind(c)
  c.follow = async function* (...args) {
    const own = follow(...args)
    yield (await own.next()).value
    yield event(4, 'turn/start', { turn: 0 })
    yield user(5, 'other', 'foreign')
    yield assistant(6, 'foreign reply')
    yield event(7, 'turn/end', { turn: 0, reason: { kind: 'completed' } })
    yield* own
  }
  const { next, proceed }=await connect(request)
  assert.equal((await next()).messages.length,2)
  proceed()
  assert.equal((await next()).type,'accepted')
  assert.equal((await next()).message.text,'ready')
  assert.equal((await next()).type,'done')
})

test('旁观与翻页只读取当前窗口，并校验上一页的锚点', async t => {
  const { ctx, connect, request }=await host(t)
  let reads=0
  ctx.sessionController.events=async ({beforeSeq})=>{
    reads++
    const end=beforeSeq ?? 2000
    const start=Math.max(0,end-25)
    return {cursor:1999,hasMore:start>0,records:Array.from({length:end-start},(_,i)=>assistant(i+start,'ok'))}
  }
  const last=await (await connect({...request,action:'watch'})).next()
  assert.equal(last.messages.length,50)
  assert.ok(reads<=3)
  const before=last.messages[0].messageId
  const older=await (await connect({...request,action:'history',before})).next()
  assert.equal(older.messages.at(-1).messageId,'dsh-1949')
  assert.equal(older.more,true)
  const bad=await (await connect({...request,action:'history',before:'invalid'})).next()
  assert.equal(bad.reason,'history_changed')
})

test('翻页在并行工具调用之间截断时，较早调用仍能读到锚点后的结果', async t => {
  const { ctx, connect, request } = await host(t)
  const rows = [
    event(0, 'tool/call', { name: 'read', callId: 'A', arguments: '{}' }),
    event(1, 'tool/call', { name: 'read', callId: 'B', arguments: '{}' }),
    event(2, 'tool/result', { message: { toolCallId: 'A', content: [block('first')] } }),
    event(3, 'tool/result', { message: { toolCallId: 'B', content: [block('second')] } }),
    ...Array.from({ length: 49 }, (_, i) => assistant(i + 4, 'ok')),
  ]
  ctx.sessionController.events = async ({ beforeSeq = rows.length, maxMessages }) => {
    const start = Math.max(0, beforeSeq - maxMessages)
    return { cursor: rows.length - 1, hasMore: start > 0, records: rows.slice(start, beforeSeq) }
  }
  const query = { ...request, action: 'history' }
  const last = await (await connect(query)).next()
  assert.equal(last.messages[0].parts[0].output, 'second')
  const older = await (await connect({ ...query, before: last.messages[0].messageId })).next()
  assert.equal(older.messages.length, 1)
  assert.equal(older.messages[0].parts[0].output, 'first')
})

test('重复快照不会提交第二次，已存在的任务也不会重新入队', async t => {
  const { connect, ctx, calls, request, records } = await host(t)
  ctx.sessionController.follow = async function* () {
    const first = { type: 'snapshot', records, cursor: 1, header: { id: sessionId, cwd: request.cwd } }
    yield first
    yield first
  }
  const { next, proceed } = await connect(request)
  assert.equal((await next()).type, 'history')
  proceed()
  assert.equal((await next()).type, 'accepted')
  assert.equal((await next()).type, 'error')
  assert.equal(calls.length, 1)
  records.push(user(2, taskId, request.text))
  assert.deepEqual(await (await connect(request)).next(), { type: 'error', reason: 'busy' })
  assert.equal(calls.length, 1)
})

test('宿主等待超时后继续监听，遇到审批立即结束转发，不代替用户处理', async t => {
  const { connect, ctx, calls, request } = await host(t)
  const controller = ctx.sessionController
  let waits = 0
  controller.wait = async input => {
    assert.deepEqual(input, { sessionId, afterSeq: 1, maxMessages: 1 })
    return { reason: ++waits === 1 ? 'timeout' : 'input-required' }
  }
  controller.follow = async function* (_, signal) {
    yield { type: 'snapshot', records: [], cursor: 1, header: { id: sessionId, cwd: request.cwd } }
    await delay(150, undefined, { signal })
    yield event(2, 'turn/start', { turn: 1 })
  }
  const { next, proceed } = await connect(request)
  assert.equal((await next()).type, 'history')
  proceed()
  assert.equal((await next()).type, 'accepted')
  assert.deepEqual(await next(), { type: 'error', reason: 'approval_required' })
  assert.equal(waits, 2)
  controller.state = async () => ({ running: true, pendingInput: ['approval'] })
  assert.deepEqual(await (await connect(request)).next(), { type: 'error', reason: 'approval_required' })
  assert.equal(calls.length, 1)
})

test('确认后断开即停止跟随并释放锁，旧订阅结束时不再向客户端写入', async t => {
  const { connect, ctx, calls, request } = await host(t)
  const ended = Promise.withResolvers()
  ctx.sessionController.follow = async function* (_, signal) {
    try {
      yield { type: 'snapshot', records: [], cursor: 1, header: { id: sessionId, cwd: request.cwd } }
      await delay(500, undefined, { signal })
    } finally {
      ended.resolve(signal.aborted)
    }
  }
  const { next, proceed, socket } = await connect(request)
  assert.equal((await next()).type, 'history')
  proceed()
  assert.equal((await next()).type, 'accepted')
  socket.destroy()
  assert.equal(await ended.promise, true)
  const retry = await connect({ ...request, taskId: randomUUID() })
  assert.equal((await retry.next()).type, 'history')
  retry.socket.destroy()
  assert.equal(calls.length, 1)
})

test('插件重复加载不会替换已有端点，宿主变更更新空通知文件', async t => {
  const { ctx, connect, request, socketPath, events } = await host(t)
  const st = lstatSync(socketPath)
  await assert.rejects(apply(ctx), /busy/)
  assert.equal(lstatSync(socketPath).ino, st.ino)
  assert.equal((await (await connect({ action: 'list' })).next()).type, 'list')
  const marker = join(request.cwd, '.aris/agent/dsh/changes.jsonl')
  await delay(150)
  for (const name of ['session/event', 'domain/changed']) {
    utimesSync(marker, new Date(0), new Date(0))
    events.emit(name, { text: 'private' })
    await delay(150)
    assert.ok(lstatSync(marker).mtimeMs > 0)
    assert.equal(readFileSync(marker).length, 0)
  }
})
