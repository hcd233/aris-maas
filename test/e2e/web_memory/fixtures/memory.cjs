// 只模拟 HTTP 边界。每页独立，允许测试延迟、拒绝或丢弃某次响应。
const updatedAt = "2026-12-28T01:00:00+08:00";
const limits = [
  { kind: "task", count: 10, perItem: 2000, chars: 12000 },
  { kind: "experience", count: 50, perItem: 1200, chars: 30000 },
  { kind: "knowledge", count: 20, perItem: 1000, chars: 12000 },
];
const failure = (reason) => ({
  error: { code: 400, message: "不可展示的原始错误" },
  diagnostic: { reason },
});

function entry(i, kind = "knowledge", body = `正文-${i}`) {
  return {
    id: `opaque+${i}/=`,
    kind,
    body,
    title: `条目-${i}`,
    description: `场景-${i}`,
    ...(kind === "task" && { status: "active" }),
    version: 10 + i,
    updatedAt,
  };
}

function directory(rows, cursor, token) {
  const offset = cursor ? Number(cursor.slice(token.length)) : 0;
  if (cursor && (!cursor.startsWith(token) || !Number.isSafeInteger(offset) || offset <= 0))
    return failure("invalid_cursor");
  const next = offset + 20;
  return {
    items: rows.slice(offset, next),
    nextCursor: rows.length > next ? `${token}${next}` : null,
  };
}

function memory(names = ["星河"], items = []) {
  const db = {
    user: { id: 77, email: "mock@example.invalid", name: "Local", permission: "user" },
    projects: names.map((name, i) => ({
      name,
      description: `说明-${i}`,
      version: i + 1,
      updatedAt,
    })),
    entries: items.map((item) => ({ project: names[0], ...item })),
    preference: { body: "", version: 0, updatedAt },
    calls: [],
    writes: [],
  };
  function respond({ op, query: q, body }) {
    const project = db.projects.find((p) => p.name === (q.name ?? q.project));
    const rows = db.entries.filter((e) => e.project === q.project);
    const item = rows.find((e) => e.id === q.id);
    switch (op) {
      case "GET /project/list":
        return directory(db.projects, q.cursor, "projects+/=");
      case "GET /project":
        return project ?? failure("project_not_found");
      case "GET /quota":
        return {
          projectVersion: project.version,
          partitions: limits.map((limit) => {
            const entries = rows.filter((e) => e.kind === limit.kind);
            const chars = entries.reduce(
              (sum, e) => sum + [...(e.title + e.description + e.body)].length,
              0,
            );
            const count = entries.length;
            return {
              limit,
              used: { count, chars },
              remaining: { count: limit.count - count, chars: limit.chars - chars },
            };
          }),
        };
      case "GET /list": {
        const meta = rows
          .filter((e) => e.kind === q.kind && (!q.status || q.status === e.status))
          .map(({ project, body, ...rest }) => rest);
        return { project: q.project, ...directory(meta, q.cursor, "entries+/=") };
      }
      case "GET":
        if (!item) return failure("memory_not_found");
        return String(item.version) === q.expectedVersion ? item : failure("version_conflict");
      case "GET /preference":
        return { ...db.preference, usedChars: [...db.preference.body].length, maxChars: 1000 };
      case "PUT /preference":
      case "DELETE /preference":
        db.preference.body = body?.body ?? "";
        return { version: ++db.preference.version, updatedAt };
      case "POST /project": {
        const { name, description } = body;
        db.projects.unshift({ name, description, version: 7, updatedAt });
        return { name, version: 7, updatedAt };
      }
      case "PATCH /project": {
        const name = body.newName ?? q.name;
        for (const e of db.entries) if (e.project === q.name) e.project = name;
        project.name = name;
        project.description = body.description ?? project.description;
        return { name, version: ++project.version, updatedAt };
      }
      case "DELETE /project":
        db.projects = db.projects.filter((p) => p.name !== q.name);
        db.entries = db.entries.filter((e) => e.project !== q.name);
        return {};
      case "POST": {
        const { kind, title, description } = body;
        project.version++;
        const added = {
          ...entry(db.entries.length + 1, kind, body.body),
          version: 1,
          project: q.project,
          title,
          description,
        };
        db.entries.unshift(added);
        return { project: q.project, id: added.id, version: added.version, updatedAt };
      }
      case "PATCH": {
        const { expectedVersion, ...changes } = body;
        project.version++;
        Object.assign(item, changes);
        return { project: q.project, id: q.id, version: ++item.version, updatedAt };
      }
      case "DELETE":
        project.version++;
        db.entries = db.entries.filter((e) => e !== item);
        return {};
      default:
        throw new Error(`未预期的记忆请求: ${op}`);
    }
  }
  db.request = async (call) => {
    db.calls.push(call);
    if (!call.op.startsWith("GET")) db.writes.push(call);
    const next = () => respond(call);
    return db.intercept ? db.intercept(call, next) : next();
  };
  return db;
}

module.exports = { memory, entry, failure };
