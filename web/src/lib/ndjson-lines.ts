/**
 * NDJSON 字节分帧：按 \n 切分 ReadableStream，跨 chunk 流式 UTF-8 解码（fatal），
 * 统计单行原始字节数并限制上限；不负责 JSON 解析与业务校验。
 * 消费方提前 break/return、抛错或 signal abort 时均会取消底层流并释放 reader 锁。
 */
export interface NdjsonLinesOptions {
  /** 单行最大 UTF-8 字节数（不含换行符 LF） */
  maxLineBytes: number;
  /** 单行超过 maxLineBytes 时抛出的错误消息 */
  limitError: string;
  /** 是否跳过纯空白行（包括空行） */
  skipEmpty: boolean;
  /** EOF 时校验残留未换行缓冲；返回 Error 则抛出，返回 null 表示正常结束 */
  checkEof: (rest: { line: string; bytes: number }) => Error | null;
}

export async function* readNdjsonLines(
  body: ReadableStream<Uint8Array>,
  signal: AbortSignal,
  options: NdjsonLinesOptions,
): AsyncGenerator<string> {
  const { maxLineBytes, limitError, skipEmpty, checkEof } = options;
  const reader = body.getReader();
  const cancel = () => {
    void reader.cancel().catch(() => {});
  };
  signal.addEventListener("abort", cancel, { once: true });
  const decoder = new TextDecoder("utf-8", { fatal: true });
  let line = "";
  let bytes = 0;
  try {
    signal.throwIfAborted();
    while (true) {
      const { done, value } = await reader.read();
      signal.throwIfAborted();
      if (done) {
        const failure = checkEof({ line, bytes });
        if (failure) throw failure;
        return;
      }
      for (let start = 0; start < value.length;) {
        const lf = value.indexOf(10, start);
        const chunk = value.subarray(start, lf === -1 ? value.length : lf);
        bytes += chunk.length;
        if (bytes > maxLineBytes) throw new Error(limitError);
        line += decoder.decode(chunk, { stream: lf === -1 });
        if (lf === -1) break;
        if (!skipEmpty || line.trim()) yield line;
        start = lf + 1;
        line = "";
        bytes = 0;
      }
    }
  } finally {
    signal.removeEventListener("abort", cancel);
    cancel();
    reader.releaseLock();
  }
}
