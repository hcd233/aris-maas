import { expect, it, vi } from "vitest";
import { readNdjsonLines, type NdjsonLinesOptions } from "./ndjson-lines";

function options(overrides: Partial<NdjsonLinesOptions> = {}): NdjsonLinesOptions {
  return {
    maxLineBytes: 1024,
    limitError: "line too long",
    skipEmpty: false,
    checkEof: ({ line }) => (line ? new Error("incomplete tail") : null),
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

async function collect(
  stream: ReadableStream<Uint8Array>,
  opts: NdjsonLinesOptions,
  signal?: AbortSignal,
) {
  const out: string[] = [];
  for await (const line of readNdjsonLines(stream, signal ?? new AbortController().signal, opts)) {
    out.push(line);
  }
  return out;
}

it("跨 chunk 拆开的 emoji 与中文多字节字符正确拼接，连续多行与 chunk 边界换行都能切分", async () => {
  const text = "🚀 中文\n第二行🌙\n\n最后一行\n";
  const bytes = new TextEncoder().encode(text);
  // 按 1 字节粒度切分成碎 chunk，强制多字节字符在任意字节位置被切开
  const oneByteChunks = Array.from(bytes, (_, i) => bytes.subarray(i, i + 1));
  const stream = chunkedStream(oneByteChunks);
  const lines = await collect(stream, options());
  expect(lines).toEqual(["🚀 中文", "第二行🌙", "", "最后一行"]);
  expect(stream.locked).toBe(false);
});

it("最后一行有换行符时 EOF 不残留半行（{line:'', bytes:0}），跨 chunk 解码器正确 flush", async () => {
  const bytes = new TextEncoder().encode("甲\nb\n");
  let rest: { line: string; bytes: number } | undefined;
  const stream = chunkedStream([bytes.subarray(0, 2), bytes.subarray(2, 4), bytes.subarray(4)]);
  await expect(
    collect(
      stream,
      options({
        checkEof: (r) => {
          rest = r;
          return r.line || r.bytes ? new Error("incomplete tail") : null;
        },
      }),
    ),
  ).resolves.toEqual(["甲", "b"]);
  expect(rest).toEqual({ line: "", bytes: 0 });
  expect(stream.locked).toBe(false);
});

it("未换行尾行不 yield 为完整行，原样把残留文本与字节数交给 checkEof 决定是否报错", async () => {
  const bytes = new TextEncoder().encode("ok\n残行🚀");
  let rest: { line: string; bytes: number } | undefined;
  const stream = chunkedStream([bytes.subarray(0, 4), bytes.subarray(4)]);
  await expect(
    collect(
      stream,
      options({
        checkEof: (r) => {
          rest = r;
          return new Error("unterminated");
        },
      }),
    ),
  ).rejects.toThrow("unterminated");
  expect(rest).toEqual({ line: "残行🚀", bytes: new TextEncoder().encode("残行🚀").length });
  expect(stream.locked).toBe(false);
});

it("EOF 残行策略显式可控：拒绝未换行尾行或交由调用方处理", async () => {
  const rejectStream = chunkedStream([new TextEncoder().encode('{"a":1}\n{"b":')]);
  await expect(collect(rejectStream, options())).rejects.toThrow("incomplete tail");
  expect(rejectStream.locked).toBe(false);

  // 调用方若容忍无换行尾行，可在 onLine 侧处理或按自身策略返回 null
  const allowStream = chunkedStream([new TextEncoder().encode("a\nb")]);
  await expect(collect(allowStream, options({ checkEof: () => null }))).resolves.toEqual(["a"]);
  expect(allowStream.locked).toBe(false);
});

it("skipEmpty=true 跳过空行与纯空白行，skipEmpty=false 原样产出空行", async () => {
  const input = "a\n\n  \n\tb\n";
  await expect(
    collect(chunkedStream([new TextEncoder().encode(input)]), options({ skipEmpty: true })),
  ).resolves.toEqual(["a", "\tb"]);
  await expect(
    collect(chunkedStream([new TextEncoder().encode(input)]), options({ skipEmpty: false })),
  ).resolves.toEqual(["a", "", "  ", "\tb"]);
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

it("单行字节上限按原始 UTF-8 字节数跨 chunk 累计，超限立即抛错且释放资源", async () => {
  const cancel = vi.fn();
  const bytes = new TextEncoder().encode("中中中中"); // 12 字节
  const stream = new ReadableStream<Uint8Array>({
    start(c) {
      c.enqueue(bytes.subarray(0, 6));
      c.enqueue(bytes.subarray(6));
    },
    cancel,
  });
  await expect(
    collect(stream, options({ maxLineBytes: 11, limitError: "CUSTOM_LIMIT" })),
  ).rejects.toThrow("CUSTOM_LIMIT");
  expect(stream.locked).toBe(false);
  expect(cancel).toHaveBeenCalledOnce();
});

it("恰好等于 maxLineBytes 的一行（不含换行符）被接受", async () => {
  const input = "中中\n"; // 6 字节内容 + 1 字节换行
  await expect(
    collect(chunkedStream([new TextEncoder().encode(input)]), options({ maxLineBytes: 6 })),
  ).resolves.toEqual(["中中"]);
});

it("阻塞在 reader.read 时 abort 立即抛 AbortError，释放锁且底层 cancel 只调一次", async () => {
  const cancel = vi.fn();
  const stream = new ReadableStream<Uint8Array>({ cancel });
  const ctrl = new AbortController();
  const next = readNdjsonLines(stream, ctrl.signal, options()).next();
  ctrl.abort();
  await expect(next).rejects.toMatchObject({ name: "AbortError" });
  expect(cancel).toHaveBeenCalledOnce();
  expect(stream.locked).toBe(false);
});

it("signal 预先 aborted 时不产出且不泄漏 reader 锁", async () => {
  const stream = chunkedStream([new TextEncoder().encode("a\n")]);
  const ctrl = new AbortController();
  ctrl.abort();
  await expect(collect(stream, options(), ctrl.signal)).rejects.toMatchObject({
    name: "AbortError",
  });
  expect(stream.locked).toBe(false);
});

it("消费方 for await 提前 break 时关闭内层迭代器并释放锁、取消一次", async () => {
  const cancel = vi.fn();
  const bytes = new TextEncoder().encode("a\nb\nc\n");
  const stream = new ReadableStream<Uint8Array>({
    start(c) {
      c.enqueue(bytes);
    },
    cancel,
  });
  const seen: string[] = [];
  for await (const line of readNdjsonLines(stream, new AbortController().signal, options())) {
    seen.push(line);
    break;
  }
  expect(seen).toEqual(["a"]);
  expect(stream.locked).toBe(false);
  expect(cancel).toHaveBeenCalledOnce();
});
