import type { CaptureRuntimeTraceResponse } from "./api/generated/types.gen";
import { readNdjsonLines } from "./ndjson-lines";

// 覆盖最大实时时间窗口（60s），并允许暂停后回看同一范围。
export const HISTORY_MS = 60_000;
const MAX_LANES = 2048;
const MAX_STEPS = 256;

export interface Step {
  start: number;
  end?: number;
  state: string;
  reason?: string;
  op?: string;
  route?: string;
  taskId?: string;
  parentTaskId?: string;
  attempt?: number;
}
export interface Lane {
  id: string;
  start?: number;
  end?: number;
  outcome?: string;
  route?: string;
  steps: Step[];
  pulses: number[];
}

export interface ActivityTape {
  pod: string;
  bootId: string;
  seq: number;
  atMs: number;
  sampleRate: number;
  dropped: number;
  lanes: Map<string, Lane>;
  captureId?: string;
  focusMs?: number;
  truncated?: boolean;
}

export function traceRecording(trace: CaptureRuntimeTraceResponse): ActivityTape {
  const lanes = new Map<string, Lane>();
  let lastMarked = 0;
  for (const { goId, startUs, endUs, ...annotation } of trace.segments ?? []) {
    if (annotation.taskId) lastMarked = Math.max(lastMarked, endUs);
    const id = "g" + goId;
    let lane = lanes.get(id);
    if (!lane) {
      lane = { id, steps: [], pulses: [] };
      lanes.set(id, lane);
    }
    lane.steps.push({ ...annotation, start: startUs / 1000, end: endUs / 1000 });
  }
  return {
    lanes,
    pod: trace.pod,
    bootId: trace.bootId,
    captureId: trace.captureId,
    // 区间右开。首次停在最近的业务片段里，避免在所有 G 都已结束的位置开场。
    focusMs: Math.max(0, (lastMarked || trace.durationUs) - 1) / 1000,
    seq: 0,
    atMs: trace.durationUs / 1000,
    sampleRate: 1,
    dropped: 0,
    truncated: trace.truncated,
  };
}

export type VisibleLane = Lane & { step: Step; state: string; lastTask?: Step };
export function visibleLanes(tape: ActivityTape, cursor: number, windowMs: number): VisibleLane[] {
  const now = Math.min(cursor, tape.atMs);
  const visible: VisibleLane[] = [];
  for (const lane of tape.lanes.values()) {
    const step = lane.steps.findLast((part) => part.start <= now);
    if (!step || (step.end ?? now) < now - windowMs) continue;
    const state =
      step.end !== undefined && step.end <= now ? (lane.outcome ?? "unknown") : step.state;
    const lastTask = step.taskId
      ? step
      : lane.steps.findLast((part) => part.taskId && part.start <= now);
    visible.push({ ...lane, state, step, lastTask });
  }
  return visible;
}

export function activityCounts(rows: VisibleLane[], replay: boolean) {
  let activeCount = 0,
    waitingCount = 0;
  for (const row of rows) {
    if (replay ? row.state === "waiting" : waiting(row.state)) waitingCount++;
    else if (replay ? row.state === "running" : row.state === row.step.state) activeCount++;
  }
  return { activeCount, waitingCount };
}

export function activityPage(
  lanes: VisibleLane[],
  picked: string,
  page: number,
  size: number,
  replay: boolean,
) {
  const rank = (row: VisibleLane) => {
    if (replay) {
      if (row.state !== "unknown" && row.step.taskId) return 0;
      if (row.lastTask) return 1;
      return row.state === "unknown" ? 3 : 2;
    }
    if (waiting(row.state)) return 0;
    return row.state === row.step.state ? 1 : 2;
  };
  const ranked = lanes
    .slice()
    .sort(
      (a, b) =>
        rank(a) - rank(b) ||
        (waiting(a.state) && waiting(b.state)
          ? a.step.start - b.step.start
          : b.step.start - a.step.start),
    );
  const locked = lanes.find((lane) => lane.id === picked);
  const primary = (page === 0 && locked) || ranked[0];
  const group = activityGroup(lanes, primary?.id ?? "");
  // 展示活动链时包含已经交接的祖先，列表里其余任务保留原来的相对位置。
  ranked.sort((a, b) => Number(group.has(b.id)) - Number(group.has(a.id)));
  // 回跳到业务片段会改变排序，页码、列表和详情必须跟随同一个 G。
  const current = replay && locked ? Math.floor(ranked.indexOf(locked) / size) : page;
  const slice = ranked.slice(current * size, (current + 1) * size);
  const included = new Set(slice);
  const rows = replay ? slice : lanes.filter((row) => included.has(row));
  const selected = locked && included.has(locked) ? locked : slice[0];
  return {
    current,
    rows,
    selected,
    group: selected === primary ? group : activityGroup(lanes, selected?.id ?? ""),
  };
}

type Fields = Record<string, unknown>;

function check(value: unknown): asserts value {
  if (!value) throw new Error("Invalid runtime activity");
}

function record(value: unknown): asserts value is Fields {
  check(value && typeof value === "object" && !Array.isArray(value));
}
function time(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 0;
}
function identifier(value: unknown): value is string {
  return typeof value === "string" && /^[a-z0-9_.-]{1,128}$/i.test(value);
}

const MAX_ROUTE_LEN = 160;
const ROUTE_PATTERN = /^[A-Z]{3,8} \/[A-Za-z0-9\/_.:*{}~-]*$/;

function validRoute(value: unknown): value is string {
  return typeof value === "string" && value.length <= MAX_ROUTE_LEN && ROUTE_PATTERN.test(value);
}

function parseRoute(value: unknown): string | undefined {
  if (value === undefined) return undefined;
  if (!validRoute(value)) throw new Error("Invalid runtime activity");
  return value;
}

function startLane(item: Fields, at: number, start?: number): Lane {
  const { taskId, op, phase, parentTaskId, attempt } = item;
  check(identifier(taskId) && identifier(op) && identifier(phase));
  check(parentTaskId === undefined || identifier(parentTaskId));
  check(attempt === undefined || time(attempt));
  const route = parseRoute(item.route);
  return {
    id: taskId,
    start,
    ...(route === undefined ? {} : { route }),
    steps: [{ start: at, state: phase, taskId, op, parentTaskId, attempt }],
    pulses: [],
  };
}

// 每帧只复制有变化的轨道，暂停画面可以保留原来的引用。
function applyFrame(prev: ActivityTape | undefined, frame: unknown): ActivityTape {
  record(frame);
  const { type, atMs, seq, dropped } = frame;
  check(time(seq) && time(atMs) && time(dropped));
  if (type === "snapshot") {
    const { pod, bootId, sampleRate, tasks } = frame;
    check(
      !prev && typeof pod === "string" && pod.length > 0 && pod.length <= 256 && identifier(bootId),
    );
    check(
      typeof sampleRate === "number" &&
        sampleRate >= 0 &&
        sampleRate <= 1 &&
        (Array.isArray(tasks) || tasks === null),
    );
    const lanes = new Map<string, Lane>();
    for (const item of tasks ?? []) {
      record(item);
      const { phaseMs, startedMs } = item;
      check(
        time(phaseMs) &&
          phaseMs <= atMs &&
          (startedMs === undefined || (time(startedMs) && startedMs <= phaseMs)),
      );
      const lane = startLane(item, phaseMs, startedMs);
      check(!lanes.has(lane.id));
      lanes.set(lane.id, lane);
    }
    check(lanes.size <= MAX_LANES);
    return { seq, atMs, dropped, pod, bootId, sampleRate, lanes };
  }
  check(prev && seq === prev.seq + 1 && dropped === prev.dropped && atMs >= prev.atMs);
  check(type === "heartbeat" || (type === "batch" && Array.isArray(frame.events)));
  const lanes = new Map(prev.lanes);
  for (const event of type === "batch" ? (frame.events as unknown[]) : []) {
    record(event);
    const { type, taskId, atMs: at, phase, outcome, attempt } = event;
    check(identifier(taskId) && time(at) && at <= atMs);
    const lane = lanes.get(taskId);
    if (type === "start") {
      check(!lane);
      lanes.set(taskId, startLane(event, at, at));
      continue;
    }
    if (type === "route") {
      const route = parseRoute(event.route);
      check(lane && lane.end === undefined && route !== undefined);
      lanes.set(taskId, { ...lane, route });
      continue;
    }
    check(lane && lane.end === undefined);
    const last = lane.steps.at(-1)!;
    check(at >= last.start);
    if (type === "pulse") {
      lanes.set(taskId, { ...lane, pulses: [...lane.pulses, at].slice(-MAX_STEPS) });
      continue;
    }
    const steps = [...lane.steps.slice(1 - MAX_STEPS, -1), { ...last, end: at }];
    if (type === "phase") {
      check(identifier(phase) && (attempt === undefined || time(attempt)));
      steps.push({ ...last, start: at, state: phase, attempt: attempt ?? last.attempt });
      lanes.set(taskId, { ...lane, steps });
    } else {
      check(type === "end" && identifier(outcome));
      lanes.set(taskId, { ...lane, end: at, outcome, steps });
    }
  }
  const cutoff = atMs - HISTORY_MS;
  for (const [id, lane] of lanes) {
    if (lane.end !== undefined && lane.end < cutoff) {
      lanes.delete(id);
    } else if (lane.pulses[0] < cutoff) {
      lanes.set(id, { ...lane, pulses: lane.pulses.filter((at) => at >= cutoff) });
    }
  }
  let truncated = prev.truncated;
  if (lanes.size > MAX_LANES) {
    for (const [id, lane] of lanes) {
      if (lane.end !== undefined) lanes.delete(id);
      if (lanes.size <= MAX_LANES) break;
    }
    check(lanes.size <= MAX_LANES);
    truncated = true;
  }
  return { ...prev, seq, atMs, lanes, truncated };
}

export async function* decodeActivity(body: ReadableStream<Uint8Array>, signal: AbortSignal) {
  let tape: ActivityTape | undefined;
  for await (const line of readNdjsonLines(body, signal, {
    maxLineBytes: 1024 * 1024,
    limitError: "Invalid runtime activity",
    skipEmpty: false,
    checkEof: ({ line: rest }) => (!rest && tape ? null : new Error("Invalid runtime activity")),
  })) {
    tape = applyFrame(tape, JSON.parse(line));
    yield tape;
    signal.throwIfAborted();
  }
}

// 只沿当前片段的显式任务交接查找，不把同一 G 先后处理的任务串为同一条链。
export function activityGroup(rows: VisibleLane[], id: string) {
  const selected = rows.find((row) => row.id === id);
  if (!selected?.step.taskId) return new Set([id]);
  const tasks = new Set([selected.step.taskId]);
  const edges = new Map<string, Set<string>>();
  for (const {
    step: { taskId, parentTaskId },
  } of rows) {
    if (!taskId || !parentTaskId) continue;
    if (!edges.has(taskId)) edges.set(taskId, new Set());
    if (!edges.has(parentTaskId)) edges.set(parentTaskId, new Set());
    edges.get(taskId)!.add(parentTaskId);
    edges.get(parentTaskId)!.add(taskId);
  }
  for (const task of tasks) for (const adjacent of edges.get(task) ?? []) tasks.add(adjacent);
  return new Set(
    rows.filter((row) => row.step.taskId && tasks.has(row.step.taskId)).map((row) => row.id),
  );
}

export function durationsAt(lane: Lane, cursor: number) {
  const durations = new Map<string, number>();
  for (const step of lane.steps) {
    if (step.start > cursor) break;
    const time = Math.min(cursor, step.end ?? cursor) - step.start;
    durations.set(step.state, (durations.get(step.state) ?? 0) + time);
  }
  return durations;
}

export function waiting(state: string) {
  return state.startsWith("waiting") || state === "queued" || state === "runnable";
}
