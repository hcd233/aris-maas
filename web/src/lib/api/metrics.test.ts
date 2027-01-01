import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { api } from "../api-client";
import { saveTokens } from "../token-store";
import { watchActivity } from "../../components/monitor/use-runtime-activity";

const send = vi.fn<typeof fetch>();
const snapshot = {
  type: "snapshot",
  seq: 0,
  atMs: 100,
  dropped: 0,
  sampleRate: 1,
  pod: "pod-1",
  bootId: "b1",
  tasks: [],
};
const ndjson = (body: BodyInit, traceId?: string) => {
  const res = new Response(body, { headers: { "Content-Type": "application/x-ndjson" } });
  if (traceId) res.headers.set("X-Trace-Id", traceId);
  return res;
};

beforeEach(() => {
  const data = new Map<string, string>([["locale", "en"]]);
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => data.set(key, value),
    removeItem: (key: string) => data.delete(key),
  });
  vi.stubGlobal("window", new EventTarget());
  vi.stubGlobal("fetch", send.mockReset());
  saveTokens({ accessToken: "active", refreshToken: "refresh" });
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("鉴权订阅，15 秒无帧后取消并重连，实例变更会通知界面", async () => {
  const cancel = vi.fn();
  const encoder = new TextEncoder();
  const traceId = crypto.randomUUID();
  send
    .mockResolvedValueOnce(
      ndjson(
        new ReadableStream({
          start(c) {
            c.enqueue(encoder.encode(JSON.stringify(snapshot) + "\n"));
          },
          cancel,
        }),
        traceId,
      ),
    )
    .mockResolvedValueOnce(ndjson(JSON.stringify({ ...snapshot, bootId: "b2" }) + "\n"));
  const states: string[] = [];
  const stop = watchActivity((update) =>
    states.push(update.tape?.bootId ?? update.traceId ?? update.status),
  );
  await vi.advanceTimersByTimeAsync(14999);
  expect(states).toEqual(["b1"]);
  expect(send.mock.calls[0][0]).toBe("/api/web/v1/metrics/runtime/activity/stream");
  expect(new Headers(send.mock.calls[0][1]?.headers).get("Authorization")).toBe("Bearer active");
  await vi.advanceTimersByTimeAsync(1001);
  expect(cancel).toHaveBeenCalledOnce();
  expect(states).toEqual(["b1", traceId, "b2", "gap"]);
  stop();
  await vi.advanceTimersByTimeAsync(30000);
  expect(send).toHaveBeenCalledTimes(2);
});
it("网络失败递增退避，管理员权限拒绝停止重试", async () => {
  send
    .mockRejectedValueOnce(new TypeError())
    .mockRejectedValueOnce(new TypeError())
    .mockResolvedValueOnce(Response.json({ error: { code: 10002, message: "forbidden" } }));
  const status: string[] = [];
  const stop = watchActivity((update) => status.push(update.status));
  await vi.advanceTimersByTimeAsync(2999);
  expect(send).toHaveBeenCalledTimes(2);
  await vi.advanceTimersByTimeAsync(30000);
  expect(status).toEqual(["gap", "gap", "denied"]);
  expect(send).toHaveBeenCalledTimes(3);
  stop();
});
it("活动流解码错误关联请求追踪号，不透传服务端帧", async () => {
  const traceId = crypto.randomUUID();
  send.mockResolvedValueOnce(ndjson("invalid\n", traceId));
  const stream = api.streamRuntimeActivity(new AbortController().signal);
  await expect(stream.next()).rejects.toMatchObject({ name: "ApiError", traceId, body: "" });
});

it("握手失败和流内坏帧保留各自的追踪号，重连成功时清空", async () => {
  const first = crypto.randomUUID();
  const second = crypto.randomUUID();
  const broken = ndjson("{\n", second);
  send
    .mockResolvedValueOnce(new Response("", { status: 503, headers: { "X-Trace-Id": first } }))
    .mockResolvedValueOnce(broken)
    .mockResolvedValueOnce(ndjson(JSON.stringify(snapshot) + "\n"));
  const states: [string, string | undefined][] = [];
  const stop = watchActivity(({ status, traceId }) => states.push([status, traceId]));
  await vi.advanceTimersByTimeAsync(3000);
  stop();
  expect(states).toEqual([
    ["gap", first],
    ["gap", second],
    ["live", undefined],
    ["gap", undefined],
  ]);
});

it("录制传本次请求和实例标识，超时不重放", async () => {
  const body = { durationMs: 3000, expectedBootId: "b1", requestId: crypto.randomUUID() };
  const { signal } = new AbortController();
  send.mockRejectedValueOnce(new TypeError("timeout"));
  await expect(api.captureRuntimeTrace(body, signal)).rejects.toThrow("timeout");
  await vi.advanceTimersByTimeAsync(30000);
  expect(send).toHaveBeenCalledExactlyOnceWith(
    "/api/web/v1/metrics/runtime/trace/capture",
    expect.objectContaining({ method: "POST", body: JSON.stringify(body), signal }),
  );
});
