import { api, ApiError } from "@/lib/api-client";
import type { AgentLiveWindow, AgentTarget } from "@/lib/types";
import { selectedMachine } from "./catalog";
import { matchesTask, waitForRetry } from "./recovery";
import { asTarget, resumeOnly } from "./selection";
import { applyEvent, createTranscript, type TranscriptState } from "./transcript";
import type { AgentSessionView } from "./use-agent-session";

export function applyLiveWindow(
  previous: TranscriptState | null,
  frame: AgentLiveWindow,
): TranscriptState {
  const { target, seq, watchId, state, activeMessageIds, messages, before } = frame;
  if (
    previous?.live?.watchId === watchId &&
    (previous.live.seq > seq || (previous.live.seq === seq && !previous.live.disconnected))
  )
    return previous;
  const base = createTranscript({ ...target, taskId: watchId, action: "history" }, previous);
  const next = applyEvent(base, { taskId: watchId, seq: 1, type: "history", messages, before });
  return { ...next, terminal: true, live: { watchId, seq, state, activeMessageIds } };
}

export function liveTarget(view: AgentSessionView) {
  const { selection, catalog, status } = view;
  const target = asTarget(selection);
  // waiting 表示另一页的历史锁尚未释放，必须先核实最新 Web 任务。
  if (
    !target ||
    !view.observationReady ||
    !["idle", "history", "readonly", "error"].includes(status)
  )
    return null;
  const { machine, harness } = selectedMachine(view.machines, selection);
  if (!machine?.online || harness?.status !== "ready" || !harness.capabilities.includes("history"))
    return null;
  if (
    resumeOnly(target.harness) &&
    !catalog?.workspaces.some((w) => w.workspaceId === target.workspaceId && w.available)
  )
    return null;
  if (machine.activeTasks.some((t) => t.action !== "history" && matchesTask(selection, t)))
    return null;
  return catalog?.sessions.some(
    (s) =>
      s.workspaceId === target.workspaceId &&
      s.sessionId === target.sessionId &&
      s.capabilities.includes("history"),
  )
    ? target
    : null;
}

// 每个前台页面只持有一条订阅。首帧后补查清单，消除请求与监听建立之间的空档。
export function connectLive(
  target: AgentTarget | null,
  refresh: () => Promise<void>,
  accept: (frame: AgentLiveWindow) => void,
  disconnected: (unsupported?: boolean) => void,
) {
  let active: AbortController | undefined;
  let refreshing = false,
    pending = false;
  async function sync() {
    if (refreshing) {
      pending = true;
      return;
    }
    refreshing = true;
    try {
      do {
        pending = false;
        await refresh();
      } while (pending && active && !active.signal.aborted);
    } finally {
      refreshing = false;
    }
  }
  async function run(signal: AbortSignal) {
    let delay = 500;
    while (!signal.aborted) {
      try {
        for await (const frame of api.streamAgentLive(target, signal)) {
          if (signal.aborted) return;
          if (frame.type === "window") {
            accept(frame);
            delay = 500;
          } else {
            void sync();
            if (frame.type === "unavailable") break;
          }
        }
      } catch (error) {
        if (signal.aborted) return;
        if (error instanceof ApiError && (error.status === 404 || error.status === 405)) {
          disconnected(true);
          return;
        }
      }
      if (signal.aborted) return;
      disconnected();
      await waitForRetry(signal, delay);
      delay = Math.min(delay * 2, 15000);
    }
  }
  function visible() {
    active?.abort();
    active = undefined;
    if (document.visibilityState === "hidden") return;
    active = new AbortController();
    const { signal } = active;
    void run(signal).catch(() => {
      if (!signal.aborted) disconnected();
    });
  }
  document.addEventListener("visibilitychange", visible);
  visible();
  return () => {
    document.removeEventListener("visibilitychange", visible);
    active?.abort();
  };
}
