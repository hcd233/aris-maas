import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, ApiError } from "../api-client";
import { parseError } from "../api-errors";
import { memoryDiagnostic } from "./memory";

const fetchMock = vi.fn<typeof fetch>();
const signal = new AbortController().signal;
const project = "A+B / #&中文";
const id = "m+1/23?&=#";
const requestId = "11111111-1111-4111-8111-111111111111";
const cursor = "c +/=&#";
const secret = "私密正文";
const stamp = { version: 6, updatedAt: "2026-12-28T03:00:00.123456+08:00" };
const extra = { userId: 12, keyId: 2, draft: secret };

beforeEach(() => {
  fetchMock.mockReset().mockImplementation(async () => Response.json({ error: null }));
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

async function check(
  call: Promise<unknown>,
  method: string,
  path: string,
  query: Record<string, string>,
  body?: unknown,
) {
  await call;
  expect(fetchMock).toHaveBeenCalledTimes(1);
  const [target, init] = fetchMock.mock.calls[0];
  const url = new URL(String(target), "https://example.test");
  expect(init?.signal).toBe(signal);
  expect(init?.method ?? "GET").toBe(method);
  expect(url.pathname).toBe(`/api/web/v1/memory${path}`);
  expect(url.hash).toBe("");
  expect([...url.searchParams]).toHaveLength(Object.keys(query).length);
  expect(Object.fromEntries(url.searchParams)).toEqual(query);
  expect(init?.body === undefined ? undefined : JSON.parse(String(init.body))).toEqual(body);
  fetchMock.mockClear();
}

describe("记忆 API 只发送各操作允许的查询和扁平 JSON 字段", () => {
  it("项目目录、详情、创建、改名和删除", async () => {
    const target = { ...extra, name: project, expectedVersion: 5 };
    await check(api.memoryListProjects({ cursor: "" }, signal), "GET", "/project/list", {
      limit: "20",
    });
    await check(
      api.memoryListProjects({ ...extra, limit: 8, cursor }, signal),
      "GET",
      "/project/list",
      { limit: "8", cursor },
    );
    await check(api.memoryGetProject(target, signal), "GET", "/project", { name: project });
    fetchMock.mockResolvedValueOnce(Response.json({ ...stamp, name: project }));
    await check(
      api.memoryCreateProject({ ...target, requestId, description: "说明" }, signal),
      "POST",
      "/project",
      {},
      { requestId, name: project, description: "说明" },
    );
    fetchMock.mockResolvedValueOnce(Response.json({ ...stamp, name: "新名" }));
    await check(
      api.memoryUpdateProject({ ...target, newName: "新名" }, signal),
      "PATCH",
      "/project",
      { name: project },
      { expectedVersion: 5, newName: "新名" },
    );
    fetchMock.mockResolvedValueOnce(Response.json({ ...stamp, name: project }));
    await check(
      api.memoryUpdateProject({ ...target, description: "新说明" }, signal),
      "PATCH",
      "/project",
      { name: project },
      { expectedVersion: 5, description: "新说明" },
    );
    await check(api.memoryDeleteProject(target, signal), "DELETE", "/project", {
      name: project,
      expectedVersion: "5",
    });
  });

  it("按分区读取配额与目录，只有任务可筛选状态，空游标和全部状态省略", async () => {
    const target = { ...extra, project, kind: "task" } as const;
    await check(api.memoryQuota(target, signal), "GET", "/quota", { project });
    await check(api.memoryList({ ...target, cursor: "", status: "all" }, signal), "GET", "/list", {
      project,
      kind: "task",
      limit: "20",
    });
    await check(
      api.memoryList({ ...target, kind: "knowledge", status: "done" }, signal),
      "GET",
      "/list",
      { project, kind: "knowledge", limit: "20" },
    );
    await check(
      api.memoryList({ ...target, limit: 7, cursor, status: "active" }, signal),
      "GET",
      "/list",
      { project, kind: "task", status: "active", limit: "7", cursor },
    );
  });

  it("根资源无尾斜杠，读取、发布、修改、切换任务状态、删除使用各自的版本", async () => {
    const target = { ...extra, project, id, expectedVersion: 3 };
    const text = { title: "说明", description: "场景", body: secret };
    const publish = { requestId, expectedProjectVersion: 5, kind: "experience", ...text } as const;
    await check(api.memoryGet(target, signal), "GET", "", { project, id, expectedVersion: "3" });
    fetchMock.mockResolvedValueOnce(Response.json({ ...stamp, project, id, version: 1 }));
    await check(
      api.memoryPublish({ ...target, ...publish }, signal),
      "POST",
      "",
      { project },
      publish,
    );
    fetchMock.mockResolvedValueOnce(Response.json({ ...stamp, project, id, version: 4 }));
    await check(
      api.memoryUpdate({ ...target, ...text }, signal),
      "PATCH",
      "",
      { project, id },
      { expectedVersion: 3, ...text },
    );
    fetchMock.mockResolvedValueOnce(Response.json({ ...stamp, project, id, version: 4 }));
    await check(
      api.memoryUpdate({ ...target, status: "done" }, signal),
      "PATCH",
      "",
      { project, id },
      { expectedVersion: 3, status: "done" },
    );
    await check(api.memoryDelete(target, signal), "DELETE", "", {
      project,
      id,
      expectedVersion: "3",
    });
  });

  it("偏好不传项目，首次保存保留版本 0，清空只传当前版本", async () => {
    const target = { ...extra, project, body: secret, expectedVersion: 0 };
    await check(api.memoryGetPreference({}, signal), "GET", "/preference", {});
    fetchMock.mockResolvedValueOnce(Response.json({ ...stamp, version: 1 }));
    await check(
      api.memoryPutPreference(target, signal),
      "PUT",
      "/preference",
      {},
      { expectedVersion: 0, body: secret },
    );
    fetchMock.mockResolvedValueOnce(Response.json({ ...stamp, version: 5 }));
    await check(
      api.memoryClearPreference({ ...target, expectedVersion: 4 }, signal),
      "DELETE",
      "/preference",
      { expectedVersion: "4" },
    );
  });

  it.each(["project", "memory"] as const)("%s 创建回执只携带原目标和请求 ID", async (type) => {
    const query = { type, project, requestId };
    await check(api.memoryCreation({ ...extra, ...query }, signal), "GET", "/creation", query);
  });

  it("不把孤立代理项编码为另一个合法项目名", async () => {
    await expect(api.memoryDeleteProject({ name: "甲\ud800", expectedVersion: 3 })).rejects.toThrow(
      TypeError,
    );
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("返回顶层正文和版本，不读取 data 包装", async () => {
    const reply = {
      error: null,
      body: secret,
      version: 8,
      updatedAt: "2026-12-01T00:00:00Z",
      usedChars: 4,
      maxChars: 10000,
    };
    fetchMock.mockResolvedValueOnce(Response.json(reply));
    await expect(api.memoryGetPreference({})).resolves.toEqual(reply);
  });

  it("URLSearchParams 不提供 size 时仍保留项目、游标和版本", async () => {
    class LegacyParams extends URLSearchParams {}
    Object.defineProperty(LegacyParams.prototype, "size", { value: undefined });
    vi.stubGlobal("URLSearchParams", LegacyParams);

    await check(api.memoryList({ project, kind: "task", cursor }, signal), "GET", "/list", {
      project,
      kind: "task",
      limit: "20",
      cursor,
    });
    await check(api.memoryDelete({ project, id, expectedVersion: 3 }, signal), "DELETE", "", {
      project,
      id,
      expectedVersion: "3",
    });
  });
});

describe("写入回执必须包含可信的版本、时间和本次目标", () => {
  const create = () => api.memoryCreateProject({ name: project, requestId, description: "d" });
  const rename = () =>
    api.memoryUpdateProject({ name: project, newName: "新名", expectedVersion: 5 });
  const publish = () =>
    api.memoryPublish({
      project,
      requestId,
      expectedProjectVersion: 5,
      kind: "knowledge",
      title: "x",
      description: "d",
      body: secret,
    });
  const edit = () => api.memoryUpdate({ project, id, expectedVersion: 5, body: secret });
  const put = () => api.memoryPutPreference({ body: secret, expectedVersion: 5 });
  const clear = () => api.memoryClearPreference({ expectedVersion: 5 });

  it.each([create, rename, publish, edit, put, clear])(
    "拒绝没有写入戳的响应 (%#)",
    async (call) => {
      for (const result of [{}, { error: null }]) {
        fetchMock.mockResolvedValueOnce(Response.json(result));
        await expect(call()).rejects.toBeInstanceOf(ApiError);
      }
    },
  );

  it.each([
    [create, { ...stamp, name: "其他" }],
    [rename, { ...stamp, name: project }],
    [publish, { ...stamp, project }],
    [publish, { ...stamp, project, id: "  " }],
    [publish, { ...stamp, project: "其他", id }],
    [edit, { ...stamp, project, id: "其他" }],
    [edit, { ...stamp, project: "其他", id }],
    [edit, { ...stamp, project, id, version: 4 }],
    [put, { ...stamp, version: 0 }],
    [put, { ...stamp, version: 6.5 }],
    [put, { ...stamp, version: 2 ** 53 }],
    [clear, { ...stamp, updatedAt: "" }],
    [clear, { ...stamp, updatedAt: "0001-01-01T00:00:00Z" }],
    [clear, { ...stamp, updatedAt: "2026-02-30T08:00:00Z" }],
    [clear, { ...stamp, updatedAt: "2026-12-28T24:00:00Z" }],
    [clear, { ...stamp, updatedAt: "2026-12-28T00:00:00+99:00" }],
  ] as const)("拒绝错误目标、无效版本或无效时间 (%#)", async (call, result) => {
    fetchMock.mockResolvedValueOnce(Response.json({ ...result, body: secret, traceId: requestId }));
    const error = await call().catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).traceId).toBeUndefined();
    expect(JSON.stringify(error)).not.toContain(secret);
  });

  it("仅项目和条目删除允许无写入戳的空对象", async () => {
    fetchMock.mockResolvedValueOnce(Response.json({}));
    await expect(api.memoryDeleteProject({ name: project, expectedVersion: 5 })).resolves.toEqual(
      {},
    );
    await expect(api.memoryDelete({ project, id, expectedVersion: 5 })).resolves.toEqual({
      error: null,
    });
  });
});

describe("记忆错误不携带原始响应", () => {
  it("HTTP 200 的业务失败只保留可用的诊断、业务码和响应头追踪号", async () => {
    const quota = {
      reason: "quota_exceeded",
      kind: "task",
      dimension: "itemChars",
      used: 100,
      delta: 5,
      limit: 100,
      remaining: 0,
      overBy: 5,
    };
    fetchMock.mockResolvedValueOnce(
      Response.json(
        {
          error: { code: 10008, message: secret },
          diagnostic: { ...quota, body: secret },
          body: secret,
        },
        { headers: { "X-Trace-Id": requestId } },
      ),
    );
    const error = await api
      .memoryPutPreference({ body: secret, expectedVersion: 2 })
      .catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiError);
    expect(parseError(error)).toMatchObject({ code: 10008, traceId: requestId });
    expect(memoryDiagnostic(error)).toEqual(quota);
    expect(JSON.stringify(error)).not.toContain(secret);
  });

  it.each([200, 503])("未知原因和远端文本不会进入可展示的错误或序列化错误 (%i)", async (status) => {
    fetchMock.mockResolvedValueOnce(
      Response.json(
        { error: { code: 12345, message: secret }, diagnostic: { reason: secret } },
        { status },
      ),
    );
    const error = await api.memoryGetPreference({}).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiError);
    expect(memoryDiagnostic(error)).toBeUndefined();
    expect(parseError(error).message).not.toContain(secret);
    expect(JSON.stringify(error)).not.toContain(secret);
  });

  it("非标准错误或不可读的 HTTP 200 响应不能视为写入成功", async () => {
    for (const text of [secret, JSON.stringify({ error: secret })]) {
      fetchMock.mockResolvedValueOnce(new Response(text));
      await expect(api.memoryClearPreference({ expectedVersion: 7 })).rejects.toBeInstanceOf(
        ApiError,
      );
    }
  });

  it("仅从 ApiError 的白名单原因提取诊断，拒绝非法枚举和非安全配额数字", () => {
    const diagnostic = (value: unknown) =>
      memoryDiagnostic(new ApiError(200, JSON.stringify({ diagnostic: value })));
    expect(diagnostic({ reason: "version_conflict", body: secret })).toEqual({
      reason: "version_conflict",
    });
    expect(
      diagnostic({
        reason: "quota_exceeded",
        kind: secret,
        dimension: secret,
        used: "1",
        delta: -1,
        limit: 0.2,
        overBy: 2 ** 53,
        remaining: 0,
      }),
    ).toEqual({ reason: "quota_exceeded", remaining: 0 });
    expect(diagnostic({ reason: "__proto__" })).toBeUndefined();
    expect(memoryDiagnostic(new ApiError(500, secret))).toBeUndefined();
    expect(memoryDiagnostic(new Error(secret))).toBeUndefined();
    expect(memoryDiagnostic(null)).toBeUndefined();
  });
});
