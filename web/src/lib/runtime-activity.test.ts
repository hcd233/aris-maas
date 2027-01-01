import { describe, expect, it, vi } from "vitest";
import {
  activityGroup,
  activityPage,
  activityCounts,
  decodeActivity,
  durationsAt,
  visibleLanes,
  traceRecording,
  type ActivityTape,
} from "./runtime-activity";

const snapshot = {
  type: "snapshot",
  seq: 0,
  atMs: 100,
  dropped: 3,
  sampleRate: 0.5,
  pod: "实例-1",
  bootId: "b1",
  tasks: [{ taskId: "T1", op: "responses", phase: "waiting_headers", phaseMs: 75, startedMs: 10 }],
};
const batch = {
  type: "batch",
  seq: 1,
  atMs: 200,
  dropped: 3,
  events: [
    {
      type: "start",
      taskId: "T2",
      parentTaskId: "T1",
      op: "sse",
      phase: "waiting_first_chunk",
      atMs: 104,
    },
    { type: "end", taskId: "T1", outcome: "handed_off", atMs: 104 },
    { type: "phase", taskId: "T2", phase: "streaming", atMs: 120 },
    { type: "pulse", taskId: "T2", atMs: 165 },
  ],
};
const heartbeat = { type: "heartbeat", seq: 2, atMs: 60_200, dropped: 3 };

function stream(...frames: unknown[]) {
  const bytes = new TextEncoder().encode(
    frames.map((f) => `data: ${JSON.stringify(f)}\n\n`).join(""),
  );
  return new ReadableStream<Uint8Array>({
    start(controller) {
      const split = bytes.indexOf(0xe5) + 1;
      controller.enqueue(bytes.subarray(0, split));
      controller.enqueue(bytes.subarray(split));
      controller.close();
    },
  });
}
async function collect(...frames: unknown[]) {
  const tapes: ActivityTape[] = [];
  for await (const tape of decodeActivity(stream(...frames), new AbortController().signal))
    tapes.push(tape);
  return tapes;
}

describe("任务实况", () => {
  it("跨块解码、同毫秒交接，后续事件不会篡改暂停时的快照", async () => {
    const [before, after, late] = await collect(snapshot, batch, heartbeat);
    expect(before.pod).toBe("实例-1");
    expect(before.lanes.size).toBe(1);
    expect(before.lanes.get("T1")?.outcome).toBeUndefined();
    expect(after.lanes.get("T1")).toMatchObject({ outcome: "handed_off", end: 104 });
    expect(after.lanes.get("T2")).toMatchObject({
      pulses: [165],
      steps: [
        { start: 104, end: 120, state: "waiting_first_chunk", parentTaskId: "T1" },
        { start: 120, state: "streaming" },
      ],
    });
    expect([...late.lanes.keys()]).toEqual(["T2"]);
    expect(late.lanes.get("T2")?.pulses).toEqual([]);
  });
  it("游标之前只给出当时可证实的阶段", async () => {
    const [, tape] = await collect(snapshot, batch);
    expect(visibleLanes(tape, 101, 1000)).toMatchObject([{ id: "T1", state: "waiting_headers" }]);
    expect(visibleLanes(tape, 104, 1000)).toMatchObject([
      { id: "T1", state: "handed_off" },
      { id: "T2", state: "waiting_first_chunk" },
    ]);
    expect(visibleLanes(tape, 500, 50)).toMatchObject([{ id: "T2", state: "streaming" }]);
  });
  it.each([
    { ...batch, seq: 2 },
    { ...batch, dropped: 4 },
    { ...batch, atMs: 90 },
    { ...batch, events: [{}] },
    { ...batch, events: [{ ...batch.events[0], atMs: 201 }] },
    { ...batch, type: "other" },
  ])("缺帧、丢弃、损坏或越过播放边界时停止应用帧 %#", async (frame) => {
    await expect(collect(snapshot, frame)).rejects.toThrow();
  });
  it("按 SSE 空行派发，支持 CRLF、注释和多行 data", async () => {
    const data = JSON.stringify(snapshot).replace(",", ",\r\ndata:");
    const body = new Response(`: ping\r\n\r\nevent: message\r\ndata: ${data}\r\n\r\n`).body!;
    const frames = decodeActivity(body, new AbortController().signal);
    await expect(frames.next()).resolves.toMatchObject({ value: { pod: "实例-1" } });
    await expect(frames.next()).resolves.toMatchObject({ done: true });
  });
  it("按 UTF-8 字节限制整个 SSE 事件，多行 data 不能绕过 1 MiB 上限", async () => {
    const text = "中".repeat(180_000);
    const data = JSON.stringify({ extra: text, ...snapshot, more: text }).replace(",", ",\ndata: ");
    const body = new Response(`data: ${data}\n\n`).body!;
    await expect(decodeActivity(body, new AbortController().signal).next()).rejects.toThrow(
      "Invalid runtime activity",
    );
  });
  it("拒绝缺快照、坏 JSON 和未闭合的 SSE 事件", async () => {
    await expect(collect(batch)).rejects.toThrow();
    for (const body of [
      "data: {\n\n",
      `data: ${JSON.stringify(snapshot)}\n`,
      JSON.stringify(snapshot) + "\n",
    ]) {
      await expect(
        decodeActivity(new Response(body).body!, new AbortController().signal).next(),
      ).rejects.toThrow();
    }
  });
  it("取消时释放阻塞读取", async () => {
    const cancel = vi.fn();
    const ctrl = new AbortController();
    const next = decodeActivity(new ReadableStream({ cancel }), ctrl.signal).next();
    ctrl.abort();
    await expect(next).rejects.toMatchObject({ name: "AbortError" });
    expect(cancel).toHaveBeenCalledOnce();
  });
});

it("回放按真实 goId 分组，复用同一 G 不会沿用前一任务的业务名", () => {
  const tape = traceRecording({
    pod: "api-1",
    bootId: "A",
    captureId: "C1",
    truncated: true,
    durationUs: 3000000,
    segments: [
      {
        goId: "9007199254740993",
        startUs: 40,
        endUs: 99,
        state: "running",
        taskId: "T1",
        op: "responses",
      },
      { goId: "9007199254740993", startUs: 99, endUs: 120, state: "waiting", reason: "network" },
      {
        goId: "9007199254740993",
        startUs: 120,
        endUs: 900,
        state: "running",
        taskId: "T2",
        op: "audit",
      },
    ],
  });
  expect(tape.lanes.size).toBe(1);
  expect(tape.atMs).toBe(3000);
  expect(tape.focusMs).toBe(0.899);
  expect(tape.truncated).toBe(true);
  const current = visibleLanes(tape, 0.099, 3000);
  expect(current).toMatchObject([
    { id: "g9007199254740993", state: "waiting", step: { reason: "network" } },
  ]);
  expect(current[0].step.op).toBeUndefined();
  expect(visibleLanes(tape, 0.12, 3000)[0].step.taskId).toBe("T2");
  expect(visibleLanes(tape, 0.9, 3000)[0].state).toBe("unknown");
});

it("关联跨已交接父任务，耗时不含尚未发生的阶段", async () => {
  const [, tape] = await collect(snapshot, batch);
  const visible = visibleLanes(tape, 150, 1000);
  expect([...activityGroup(visible, "T2")].sort()).toEqual(["T1", "T2"]);
  expect([...durationsAt(visible[1], 150)]).toEqual([
    ["waiting_first_chunk", 16],
    ["streaming", 30],
  ]);
  expect([...durationsAt(visible[1], 110)]).toEqual([["waiting_first_chunk", 6]]);
});

it("回放定位到最近的已标注片段内，计数区分就绪、等待和系统调用", () => {
  const states = ["running", "runnable", "waiting", "syscall", "unknown"];
  const tape = traceRecording({
    pod: "api-1",
    bootId: "b",
    captureId: "C",
    truncated: false,
    durationUs: 200,
    segments: [
      ...states.map((state, i) => ({ goId: String(i + 1), state, startUs: 0, endUs: 200 })),
      { goId: "6", state: "running", op: "sse", taskId: "T6", startUs: 0, endUs: 40 },
      { goId: "6", state: "waiting", startUs: 40, endUs: 200 },
    ],
  });
  expect(tape.focusMs).toBe(0.039);
  const rows = visibleLanes(tape, tape.focusMs!, 200);
  expect(rows.at(-1)?.step.taskId).toBe("T6");
  expect(activityCounts(rows, true)).toEqual({ activeCount: 2, waitingCount: 1 });
});
it("实况历史覆盖 60s 时间窗口，暂停回看仍保留窗口内已结束的轨道", async () => {
  const ended = {
    type: "batch",
    seq: 1,
    atMs: 200,
    dropped: 3,
    events: [{ type: "end", taskId: "T1", outcome: "ok", atMs: 200 }],
  };
  const [, , kept, expired] = await collect(
    snapshot,
    ended,
    { type: "heartbeat", seq: 2, atMs: 60_199, dropped: 3 },
    { type: "heartbeat", seq: 3, atMs: 60_201, dropped: 3 },
  );
  expect(kept.lanes.has("T1")).toBe(true);
  expect(visibleLanes(kept, 60_199, 60_000)).toMatchObject([{ id: "T1", state: "ok" }]);
  expect(expired.lanes.has("T1")).toBe(false);
});

it("有界实况历史只淘汰已结束的轨道，超限明确提示", async () => {
  const tasks = Array.from({ length: 1024 }, (_, i) => ({
    taskId: "T" + i,
    op: "api",
    phase: "processing",
    phaseMs: 0,
    startedMs: 0,
  }));
  const events = Array.from({ length: 1024 }, (_, i) => [
    { type: "start", taskId: "T" + (i + 1024), op: "api", phase: "processing", atMs: 199 },
    { type: "end", taskId: "T" + (i + 1024), outcome: "ok", atMs: 200 },
  ]).flat();
  const [, first, latest] = await collect(
    { ...snapshot, tasks },
    { ...batch, events },
    {
      ...batch,
      seq: 2,
      events: [
        { type: "start", taskId: "T2048", op: "api", phase: "processing", atMs: 200 },
        { type: "end", taskId: "T2048", outcome: "ok", atMs: 200 },
      ],
    },
  );
  expect(first.lanes.size).toBe(2048);
  expect(latest.truncated).toBe(true);
  expect(latest.lanes.size).toBe(2048);
  expect(latest.lanes.has("T0")).toBe(true);
  expect(latest.lanes.has("T1024")).toBe(false);
});

it("实况优先显示正在等待的任务和已交接祖先，翻页不漏行", async () => {
  const extra = Array.from({ length: 12 }, (_, i) => ({
    type: "start",
    taskId: "T" + (i + 10),
    op: "cron",
    phase: "processing",
    atMs: 119,
  }));
  const [, tape] = await collect(snapshot, {
    ...batch,
    events: [...batch.events.slice(0, 2), ...extra],
  });
  const lanes = visibleLanes(tape, 200, 1000);
  const first = activityPage(lanes, "", 0, 12, false);
  expect(first.selected.id).toBe("T2");
  expect(first.rows.slice(0, 2).map((row) => row.id)).toEqual(["T1", "T2"]);
  const second = activityPage(lanes, "", 1, 12, false);
  expect(new Set([...first.rows, ...second.rows].map((row) => row.id)).size).toBe(14);
});

it("回放回跳使目标从第二页排到第一页时，显示和选中同一个协程", () => {
  const tape = traceRecording({
    pod: "api-1",
    bootId: "b",
    captureId: "C",
    truncated: false,
    durationUs: 200,
    segments: [
      ...Array.from({ length: 12 }, (_, i) => ({
        goId: String(i + 1),
        state: "running",
        taskId: "T" + (i + 1),
        startUs: 0,
        endUs: 200,
      })),
      { goId: "13", state: "running", taskId: "T13", startUs: 50, endUs: 100 },
      { goId: "13", state: "waiting", startUs: 100, endUs: 200 },
    ],
  });
  const second = activityPage(visibleLanes(tape, 0.15, 1), "", 1, 12, true);
  expect(second.rows[0].id).toBe("g13");
  const jumped = activityPage(visibleLanes(tape, 0.099, 1), "g13", 1, 12, true);
  expect(jumped.selected.id).toBe("g13");
  expect(jumped.rows).toContain(jumped.selected);
  expect(jumped.group.has("g13")).toBe(true);
  expect(jumped.current).toBe(0);
});

it("回放优先显示业务 G，只有未标注区间才能看到最近一项工作的独立标识", () => {
  const tape = traceRecording({
    pod: "api-1",
    bootId: "b",
    captureId: "C",
    truncated: false,
    durationUs: 200,
    segments: [
      ...Array.from({ length: 20 }, (_, i) => ({
        goId: String(i + 1),
        state: "waiting",
        startUs: 0,
        endUs: 200,
      })),
      { goId: "123", state: "running", op: "sse", taskId: "T6", startUs: 50, endUs: 135 },
      { goId: "123", state: "waiting", startUs: 135, endUs: 200 },
    ],
  });
  expect(visibleLanes(tape, 0.025, 200).some((row) => row.id === "g123")).toBe(false);
  const rows = visibleLanes(tape, tape.focusMs!, 200);
  const first = activityPage(rows, "", 0, 12, true);
  expect(first.rows[0].id).toBe("g123");
  const latest = visibleLanes(tape, 0.185, 200).at(-1);
  expect(latest?.step.taskId).toBeUndefined();
  expect(latest?.lastTask?.taskId).toBe("T6");
});

describe("任务实况的具体接口路由标签", () => {
  it("快照与 route 事件更新 lane.route，不新增时间线阶段，后续阶段与结束保留路由", async () => {
    const withRoute = {
      ...snapshot,
      tasks: [
        {
          taskId: "T1",
          op: "web_api",
          route: "GET /api/web/v1/session/list",
          phase: "processing",
          phaseMs: 50,
          startedMs: 10,
        },
      ],
    };
    const batchWithRoute = {
      ...batch,
      events: [
        batch.events[0],
        { type: "route", taskId: "T2", route: "POST /api/cli/v1/agent/poll", atMs: 105 },
        { type: "phase", taskId: "T2", phase: "processing", atMs: 120 },
        { type: "end", taskId: "T2", outcome: "ok", atMs: 150 },
      ],
    };
    const [, after] = await collect(withRoute, batchWithRoute);
    const t1 = after.lanes.get("T1")!;
    expect(t1.route).toBe("GET /api/web/v1/session/list");
    const t2 = after.lanes.get("T2")!;
    expect(t2.route).toBe("POST /api/cli/v1/agent/poll");
    expect(t2.steps).toHaveLength(2);
    expect(t2.end).toBe(150);
  });

  it("拒绝包含查询串、空格、非字符串或超长路由的快照与事件", async () => {
    for (const bad of [
      "GET /api/web/v1/x?token=a",
      "GET /has space",
      "GET " + "a".repeat(200),
      42,
      "get /x",
    ]) {
      await expect(
        collect({
          ...snapshot,
          tasks: [{ taskId: "T1", op: "web_api", route: bad, phase: "processing", phaseMs: 50 }],
        }),
      ).rejects.toThrow();
      await expect(
        collect(snapshot, {
          ...batch,
          events: [{ type: "route", taskId: "T1", route: bad, atMs: 105 }],
        }),
      ).rejects.toThrow();
    }
  });

  it("调度录制片段把 route 写入 step.route", () => {
    const tape = traceRecording({
      pod: "p",
      bootId: "b",
      captureId: "c",
      truncated: false,
      durationUs: 100,
      segments: [
        {
          goId: "1",
          state: "running",
          startUs: 0,
          endUs: 100,
          taskId: "T1",
          op: "web_api",
          route: "GET /api/web/v1/session/list",
        },
      ],
    });
    expect(tape.lanes.get("g1")?.steps[0].route).toBe("GET /api/web/v1/session/list");
  });
});
