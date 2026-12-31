import type { ActivityTape, Lane, Step } from "@/lib/runtime-activity";

// 仅演示账号使用本地任务片段，刻意不提供任何 Go 调度数据。
export function demoActivity(scene: string): ActivityTape {
  const lanes = new Map<string, Lane>();
  const upstream = scene === "slow" ? 3700 : 980;
  const queue = scene === "backlog" ? 3100 : 240;
  function job(
    start: number,
    op: string,
    parentTaskId: string | undefined,
    parts: [string, number][],
    outcome = "ok",
  ) {
    const taskId = "T" + (41 + lanes.size);
    let end = start;
    const steps: Step[] = [];
    const pulses: number[] = [];
    for (const [state, duration] of parts) {
      const at = end;
      end += duration;
      steps.push({ state, op, taskId, parentTaskId, start: at, end });
      if (state === "streaming") for (let p = at; p < end; p += 157) pulses.push(p);
    }
    lanes.set(taskId, { id: taskId, start, end, steps, pulses, outcome });
    return { id: taskId, end };
  }
  for (const [i, op] of ["messages", "responses", "chat_completions"].entries()) {
    const request = job(
      300 + i * 2300,
      op,
      undefined,
      [
        ["processing", 390],
        ["waiting_headers", upstream + i * 230],
        ["headers_received", 195],
      ],
      "handed_off",
    );
    const stream = job(request.end, "sse", request.id, [
      ["waiting_first_chunk", 640],
      ["streaming", 1740 + i * 250],
    ]);
    job(stream.end, "message_store", stream.id, [
      ["queued", queue],
      ["processing", 1520],
    ]);
    job(stream.end, "audit", stream.id, [
      ["queued", queue + 120],
      ["processing", 870],
    ]);
  }
  return { lanes, pod: "demo", bootId: scene, seq: 0, sampleRate: 1, dropped: 0, atMs: 16000 };
}
