export interface SSEOptions {
  maxDataBytes: number;
  limitError: string;
  incompleteError: string;
}

/** 逐个返回完整事件的 data，注释保活不交给业务解码器。 */
export async function* readSSEData(
  body: ReadableStream<Uint8Array>,
  signal: AbortSignal,
  options: SSEOptions,
): AsyncGenerator<string> {
  let data: string | undefined;
  let total = 0;
  for await (const { line, bytes } of readLines(body, signal, options)) {
    signal.throwIfAborted();
    if (!line) {
      if (data !== undefined) {
        yield data;
        signal.throwIfAborted();
        data = undefined;
        total = 0;
      }
      continue;
    }
    if (line !== "data" && !line.startsWith("data:")) continue;
    const offset = line === "data" ? 4 : line.startsWith("data: ") ? 6 : 5;
    total += bytes - offset + (data === undefined ? 0 : 1);
    if (total > options.maxDataBytes) throw new Error(options.limitError);
    const value = line.slice(offset);
    data = data === undefined ? value : data + "\n" + value;
  }
  if (data !== undefined) throw new Error(options.incompleteError);
}

async function* readLines(
  body: ReadableStream<Uint8Array>,
  signal: AbortSignal,
  { maxDataBytes, limitError, incompleteError }: SSEOptions,
) {
  const reader = body.getReader();
  const cancel = () => {
    void reader.cancel().catch(() => {});
  };
  signal.addEventListener("abort", cancel, { once: true });
  const decoder = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true });
  let first = true;
  let afterCR = false;
  let line = "";
  let bytes = 0;
  try {
    signal.throwIfAborted();
    while (true) {
      const { done, value } = await reader.read();
      signal.throwIfAborted();
      if (done) {
        if (bytes) throw new Error(incompleteError);
        return;
      }
      if (!value.length) continue;
      let start: number = afterCR && value[0] === 10 ? 1 : 0;
      afterCR = false;
      // 分别缓存 CR 与 LF 的位置，避免在只有一种换行符的大块中反复扫描。
      const next = (byte: number) => {
        const index = value.indexOf(byte, start);
        return index < 0 ? value.length : index;
      };
      for (let cr = -1, lf = -1; start < value.length;) {
        if (cr < start) cr = next(13);
        if (lf < start) lf = next(10);
        const end = Math.min(cr, lf);
        const partial = end === value.length;
        bytes += end - start;
        // data 前缀最多 6 字节，流首可能另有 3 字节 UTF-8 BOM。
        if (bytes > maxDataBytes + 6 + (first ? 3 : 0)) throw new Error(limitError);
        line += decoder.decode(value.subarray(start, end), { stream: partial });
        if (first && (line || !partial)) {
          if (line.startsWith("\uFEFF")) {
            line = line.slice(1);
            bytes -= 3;
          }
          first = false;
          if (bytes > maxDataBytes + 6) throw new Error(limitError);
        }
        if (partial) break;
        yield { line, bytes };
        line = "";
        bytes = 0;
        start = end + 1;
        if (end === cr) {
          afterCR = start === value.length;
          if (start === lf) start++;
        }
      }
    }
  } finally {
    signal.removeEventListener("abort", cancel);
    cancel();
    reader.releaseLock();
  }
}
