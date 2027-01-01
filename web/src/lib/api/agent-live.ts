import type { AgentLiveFrame, AgentTarget } from "../types";
import { readSSEData } from "../sse";
import { record, only, validID } from "./agent-wire";
import { isAgentEvent } from "./agent-stream";

function validFrame(value: unknown, target: AgentTarget | null): value is AgentLiveFrame {
  if (!record(value)) return false;
  if (value.type !== "window")
    return (
      only(value, "type") &&
      (value.type === "ready" || value.type === "catalog" || value.type === "unavailable")
    );
  const { target: scope, seq, state, watchId, before, messages, activeMessageIds } = value;
  if (
    !target ||
    !record(scope) ||
    !only(scope, "machineId", "harness", "workspaceId", "sessionId") ||
    scope.machineId !== target.machineId ||
    scope.harness !== target.harness ||
    scope.workspaceId !== target.workspaceId ||
    scope.sessionId !== target.sessionId
  )
    return false;
  if (
    !only(
      value,
      "type",
      "target",
      "watchId",
      "seq",
      "state",
      "before",
      "messages",
      "activeMessageIds",
      "historyRequired",
    ) ||
    !validID(watchId) ||
    typeof state !== "string" ||
    !["idle", "running", "failed", "interrupted", "unknown"].includes(state)
  )
    return false;
  const history = { type: "history", taskId: watchId, seq, before, messages };
  if (
    new TextEncoder().encode(JSON.stringify({ state, before, messages, activeMessageIds })).length >
    128 * 1024
  )
    return false;
  if (
    !isAgentEvent(history, watchId) ||
    history.type !== "history" ||
    !Array.isArray(activeMessageIds)
  )
    return false;
  return (
    (value.historyRequired === undefined ||
      (value.historyRequired === true &&
        history.messages.length === 0 &&
        before === null &&
        activeMessageIds.length === 0)) &&
    (state === "running" || activeMessageIds.length === 0) &&
    activeMessageIds.length <= history.messages.length &&
    new Set(activeMessageIds).size === activeMessageIds.length &&
    activeMessageIds.every((id) =>
      history.messages.some((m) => m.messageId === id && m.role === "assistant"),
    )
  );
}

export async function* decodeAgentLive(
  body: ReadableStream<Uint8Array>,
  target: AgentTarget | null,
  signal: AbortSignal,
): AsyncIterable<AgentLiveFrame> {
  let ready = false;
  let watch: string | undefined;
  let last = 0;
  for await (const data of readSSEData(body, signal, {
    maxDataBytes: 256 * 1024,
    limitError: "Agent live window exceeds byte limit",
    incompleteError: "Incomplete agent live window",
  })) {
    let value: unknown;
    try {
      value = JSON.parse(data);
    } catch {
      throw new Error("Invalid agent live JSON");
    }
    if (!validFrame(value, target) || ready === (value.type === "ready"))
      throw new Error("Invalid agent live frame");
    ready = true;
    if (value.type === "window") {
      if (watch && watch !== value.watchId) throw new Error("Agent subscription changed");
      watch = value.watchId;
      if (value.seq <= last) continue;
      last = value.seq;
    }
    yield value;
  }
}
