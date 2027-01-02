import { appendFileSync, mkdirSync } from 'node:fs'
import { homedir } from 'node:os'
import { join } from 'node:path'
import { createInterface } from 'node:readline'
import { pathToFileURL } from 'node:url'

// 只替代桌面宿主的控制器。真实插件负责创建端点、核对归属、投影历史和监听回合。
const home = homedir()
const { apply } = await import(pathToFileURL(join(home, '.aris/agent/dsh/bridge.mjs')))
const empty = join(home, 'empty')
mkdirSync(empty, { mode: 0o700 })
const workspaces = [
  { workspaceId: 'main', path: join(home, 'project') },
  { workspaceId: 'empty', path: empty },
]
const rows = new Map()
const logs = new Map()
function add(sessionId, cwd, title) {
  rows.set(sessionId, { sessionId, cwd, projections: { values: { title } }, updatedAt: Date.now(), running: false })
  logs.set(sessionId, [])
}
function record(sessionId, type, data) {
  const log = logs.get(sessionId)
  log.push({ type: 'event', event: { type, data, seq: log.length, time: Date.now(), surfaceOp: 'append' } })
  rows.get(sessionId).updatedAt = Date.now()
}
const content = text => [{ type: 'text', text }]
function user(id, text, rpcId) {
  record(id, 'user/message', { source: { kind: 'user', rpcId }, content: content(text) })
}
function answer(id, text) {
  record(id, 'assistant/message', {
    turn: 1, message: { content: [{ type: 'reasoning', text: 'PRIVATE' }, ...content(text)] },
  })
}
for (const id of ['first', 'second']) {
  add(id, workspaces[0].path, '同名会话')
  if (id === 'first') for (let i = 0; i < 55; i++) user(id, '旧消息 ' + i)
  user(id, '问题 ' + id)
  answer(id, '回答 ' + id)
}
function logCall(harness, id, text) {
  appendFileSync(join(home, 'prompts.jsonl'), JSON.stringify({ harness, id, text }) + '\n')
}
const cleanups = []
let changed
await apply({
  effect: start => cleanups.push(start()),
  on(name, callback) {
    if (name === 'session/event') changed = callback
  },
  workspaceController: {
    async *follow(signal) {
      signal.throwIfAborted()
      const items = workspaces.map(w => ({
        ...w, sessionIds: [...rows.values()].filter(row => row.cwd === w.path).map(row => row.sessionId),
      }))
      yield { type: 'baseline', value: { items, archivedSessionIds: [] } }
    },
  },
  sessionController: {
    async list() { return { items: [...rows.values()] } },
    async wait() { return { reason: 'idle' } },
    async state() { return { running: false, queue: [], pendingInput: [] } },
    async create({ workspaceId }) {
      const id = 'created-' + rows.size
      add(id, workspaces.find(w => w.workspaceId === workspaceId).path, '新会话')
      logCall('create', id, workspaceId)
      return { sessionId: id }
    },
    async events({ address, beforeSeq }) {
      const records = logs.get(address.sessionId)
      if (beforeSeq !== undefined) return { records: records.slice(0, beforeSeq), cursor: records.length - 1, hasMore: false }
      return { records, cursor: records.length - 1, hasMore: false }
    },
    async *follow({ address }, signal) {
      const row = rows.get(address.sessionId)
      const page = await this.events({ address })
      yield { type: 'snapshot', ...page, header: { id: row.sessionId, cwd: row.cwd } }
      signal.throwIfAborted()
      yield* page.records.slice(page.cursor + 1)
    },
    async prompt({ sessionId: id, requestId, content }, signal) {
      signal.throwIfAborted()
      const text = content[0].text
      logCall('dsh', id, text)
      record(id, 'turn/start', { turn: 1 })
      user(id, text, requestId)
      answer(id, '收到 ' + text)
      record(id, 'turn/end', { turn: 1, reason: { kind: 'completed' } })
      changed()
      return { accepted: true }
    },
  },
})
console.log('ready')
for await (const line of createInterface({ input: process.stdin })) {
  if (line === 'external') {
    user('second', '桌面追问')
    answer('second', '桌面更新')
    changed()
  }
}
for (const cleanup of cleanups.reverse()) await cleanup()
