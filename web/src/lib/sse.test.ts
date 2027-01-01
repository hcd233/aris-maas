import { expect, it, vi } from "vitest";
import { readSSEData, type SSEOptions } from "./sse";

function options(overrides: Partial<SSEOptions> = {}): SSEOptions {
  return {
    maxDataBytes: 1024,
    limitError: "event too long",
    incompleteError: "incomplete event",
    ...overrides,
  };
}

function chunkedStream(chunks: Uint8Array[]) {
  return new ReadableStream<Uint8Array>({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(chunk);
      controller.close();
    },
  });
}

async function collect(stream: ReadableStream<Uint8Array>, opts: SSEOptions, signal?: AbortSignal) {
  const out: string[] = [];
  for await (const line of readSSEData(stream, signal ?? new AbortController().signal, opts)) {
    out.push(line);
  }
  return out;
}

it("逐字节读取 UTF-8 与 CRLF，按空行派发并忽略保活、未知字段和空事件", async () => {
  const text =
    "\uFEFF: ping\r\n\r\nevent: message\nid: 7\ndata: 🚀 中文\r\ndata:第二行🌙\r\n\r\n\ndata:  最后一行\n\n";
  const bytes = new TextEncoder().encode(text);
  const stream = chunkedStream(Array.from(bytes, (_, i) => bytes.subarray(i, i + 1)));
  await expect(collect(stream, options())).resolves.toEqual(["🚀 中文\n第二行🌙", " 最后一行"]);
  expect(stream.locked).toBe(false);
});

it("空 data 字段仍派发，支持单独 CR 和同块内多个事件", async () => {
  const stream = chunkedStream([new TextEncoder().encode("data\r\rdata:\n\ndata: a\r\r")]);
  await expect(collect(stream, options())).resolves.toEqual(["", "", "a"]);
});

it.each(["data: 残行", "data: 未派发\n", ": ping\n\ndata: 发送\n\ndata: 未派发\n"])(
  "EOF 缺少事件分隔符时报告不完整并释放读取锁 %#",
  async (text) => {
    const stream = chunkedStream([new TextEncoder().encode(text)]);
    await expect(collect(stream, options())).rejects.toThrow("incomplete event");
    expect(stream.locked).toBe(false);
  },
);

it("多行 data 的累积上限按 UTF-8 字节计算，包含行间拼接的换行", async () => {
  const make = () => chunkedStream([new TextEncoder().encode("data: 甲\r\ndata:乙\r\n\r\n")]);
  await expect(collect(make(), options({ maxDataBytes: 7 }))).resolves.toEqual(["甲\n乙"]);
  await expect(collect(make(), options({ maxDataBytes: 6 }))).rejects.toThrow("event too long");
});

it("非法 UTF-8 在 fatal 解码下抛错并释放锁、取消底层流一次", async () => {
  const cancel = vi.fn();
  const stream = new ReadableStream<Uint8Array>({
    start(c) {
      c.enqueue(Uint8Array.of(0xff, 0xfe, 10));
    },
    cancel,
  });
  await expect(collect(stream, options())).rejects.toThrow();
  expect(stream.locked).toBe(false);
  expect(cancel).toHaveBeenCalledOnce();
});

it.each([0, 6])("单行超限立即抛错且释放资源，首块字节数 %i", async (split) => {
  const cancel = vi.fn();
  const bytes = new TextEncoder().encode("data: 中中中中"); // 12 字节 data
  const stream = new ReadableStream<Uint8Array>({
    start(c) {
      c.enqueue(bytes.subarray(0, split));
      c.enqueue(bytes.subarray(split));
    },
    cancel,
  });
  await expect(
    collect(stream, options({ maxDataBytes: 11, limitError: "CUSTOM_LIMIT" })),
  ).rejects.toThrow("CUSTOM_LIMIT");
  expect(stream.locked).toBe(false);
  expect(cancel).toHaveBeenCalledOnce();
});

it("恰好等于 maxDataBytes 的一行（不含换行符）被接受", async () => {
  const input = "data: 中中\r\n\r\n"; // 6 字节 data
  await expect(
    collect(chunkedStream([new TextEncoder().encode(input)]), options({ maxDataBytes: 6 })),
  ).resolves.toEqual(["中中"]);
});

it("阻塞在 reader.read 时 abort 立即抛 AbortError，释放锁且底层 cancel 只调一次", async () => {
  const cancel = vi.fn();
  const stream = new ReadableStream<Uint8Array>({ cancel });
  const ctrl = new AbortController();
  const next = readSSEData(stream, ctrl.signal, options()).next();
  ctrl.abort();
  await expect(next).rejects.toMatchObject({ name: "AbortError" });
  expect(cancel).toHaveBeenCalledOnce();
  expect(stream.locked).toBe(false);
});

it("signal 预先 aborted 时不产出且不泄漏 reader 锁", async () => {
  const stream = chunkedStream([new TextEncoder().encode("data: a\n\n")]);
  const ctrl = new AbortController();
  ctrl.abort();
  await expect(collect(stream, options(), ctrl.signal)).rejects.toMatchObject({
    name: "AbortError",
  });
  expect(stream.locked).toBe(false);
});

it("消费方 for await 提前 break 时关闭内层迭代器并释放锁、取消一次", async () => {
  const cancel = vi.fn();
  const bytes = new TextEncoder().encode("data: a\n\ndata: b\n\ndata: c\n\n");
  const stream = new ReadableStream<Uint8Array>({
    start(c) {
      c.enqueue(bytes);
    },
    cancel,
  });
  const seen: string[] = [];
  for await (const line of readSSEData(stream, new AbortController().signal, options())) {
    seen.push(line);
    break;
  }
  expect(seen).toEqual(["a"]);
  expect(stream.locked).toBe(false);
  expect(cancel).toHaveBeenCalledOnce();
});
