import { expect, it, vi } from "vitest";
import { api } from "@/lib/api-client";
import type { AgentLiveWindow, AgentMessage } from "@/lib/types";
import { applyLiveWindow, connectLive } from "./live";
import { toMessages } from "./messages";

const target = { machineId: "mac", harness: "pi", workspaceId: "w", sessionId: "s" } as const;
const createdAt = "2027-01-02T00:00:00Z";

it.each([
  { name: "纯目录订阅正常到期", lifetime: 60_000, last: "ready", retry: 500 },
  { name: "握手后立即断流", lifetime: 0, last: "ready", retry: 1000 },
  { name: "重放同一缓存窗口后立即断流", lifetime: 0, last: "window", retry: 1000 },
  { name: "收到不可用通知", lifetime: 60_000, last: "unavailable", retry: 1000 },
])("$name 后按预期重连", async ({ lifetime, last, retry }) => {
  vi.useFakeTimers();
  vi.stubGlobal("document", Object.assign(new EventTarget(), { visibilityState: "visible" }));
  const stream = vi.spyOn(api, "streamAgentLive").mockImplementation(async function* () {
    yield { type: "ready" } as const;
    if (lifetime) await new Promise((resolve) => setTimeout(resolve, lifetime));
    if (last === "window") yield frame;
    if (last === "unavailable") yield { type: "unavailable" } as const;
  });
  const stop = connectLive(last === "window" ? target : null, async () => {}, vi.fn(), vi.fn());
  try {
    await vi.advanceTimersByTimeAsync(lifetime + 500);
    expect(stream).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(lifetime + retry - 1);
    expect(stream).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(1);
    expect(stream).toHaveBeenCalledTimes(3);
  } finally {
    stop();
    stream.mockRestore();
    vi.unstubAllGlobals();
    vi.useRealTimers();
  }
});

function tool(id: string): AgentMessage {
  return {
    messageId: id,
    createdAt,
    role: "assistant",
    parts: [{ type: "tool", id, callId: id, name: "read", phase: "started" }],
  };
}
const frame: AgentLiveWindow = {
  type: "window",
  target,
  watchId: "watch1",
  seq: 1,
  state: "running",
  before: null,
  messages: [
    tool("old"),
    { messageId: "q", createdAt, role: "user", text: "外部输入" },
    tool("new"),
  ],
  activeMessageIds: ["new"],
};

it("只有当前回合保留运行态，去重且接受完整跳序窗口", () => {
  const first = applyLiveWindow(null, frame);
  const view = toMessages(first);
  expect(view[0].agentParts?.[0]).toMatchObject({ phase: "interrupted" });
  expect(view[2].agentParts?.[0]).toMatchObject({ phase: "started" });
  expect(applyLiveWindow(first, frame)).toBe(first);
  const replay = applyLiveWindow(first, { ...structuredClone(frame), watchId: "watch2" });
  expect(toMessages(replay)[2]).toBe(view[2]);
  expect(replay.history).toBe(first.history);
  const result = applyLiveWindow(first, {
    ...frame,
    seq: 4,
    state: "idle",
    activeMessageIds: [],
    messages: [
      ...frame.messages.slice(0, 2),
      {
        ...tool("new"),
        parts: [
          {
            id: "new",
            type: "tool",
            name: "read",
            callId: "new",
            phase: "finished",
            output: "done",
          },
        ],
      } as AgentMessage,
    ],
  });
  expect(result.ids.history).toEqual(first.ids.history);
  expect(toMessages(result)[2].agentParts?.[0]).toMatchObject({
    phase: "finished",
    output: "done",
  });
  expect(applyLiveWindow(result, frame)).toBe(result);
});

it("新尾页只保留连续重叠的已翻历史，分支切换不拼旧消息", () => {
  const first = applyLiveWindow(null, frame);
  const next = applyLiveWindow(first, {
    ...frame,
    seq: 2,
    before: "cursor",
    messages: frame.messages.slice(1),
  });
  expect(next.history.map((m) => m.messageId)).toEqual(["old", "q", "new"]);
  expect(
    applyLiveWindow(next, {
      ...frame,
      seq: 3,
      before: "other",
      messages: [tool("branch")],
    }).history.map((m) => m.messageId),
  ).toEqual(["branch"]);
});
