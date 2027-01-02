import { expect, it } from "vitest";
import type { AgentLiveWindow, AgentMessage } from "@/lib/types";
import { applyLiveWindow } from "./live";
import { toMessages } from "./messages";

const target = { machineId: "mac", harness: "pi", workspaceId: "w", sessionId: "s" } as const;
const createdAt = "2027-01-02T00:00:00Z";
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
