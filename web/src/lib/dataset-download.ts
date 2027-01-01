import type { StructuredError } from "./api-errors";
import { readSSEData } from "./sse";

// 与服务端 DatasetExportLineMaxBytes 一致，预留文件行尾。
const MAX_SESSION_BYTES = 64 * 1024 * 1024 - 1;

export const DATASET_EXPORT_MEMORY_LIMIT = 64 * 1024 * 1024;

type DownloadFailure =
  | { reason: "incomplete"; lines: number; total: number }
  | { reason: "session_too_large"; sessionId: string }
  | { reason: "memory_limit" };

export class DatasetDownloadError extends Error {
  readonly structured?: StructuredError;

  constructor(
    readonly failure: DownloadFailure,
    traceId?: string,
  ) {
    super(failure.reason);
    if (traceId) this.structured = { code: 0, severity: "error", message: failure.reason, traceId };
  }
}

interface DatasetFileWriter {
  write(chunk: Uint8Array): Promise<void>;
  close(): Promise<void>;
  abort(): Promise<void>;
}

type ReportProgress = (lines: number, total: number) => void;

export async function openDatasetFile(file: string): Promise<DatasetFileWriter | null> {
  const browser = window as Window & {
    showSaveFilePicker?: (options: { suggestedName: string }) => Promise<FileSystemFileHandle>;
  };
  if (typeof browser.showSaveFilePicker !== "function") return null;

  const handle = await browser.showSaveFilePicker({ suggestedName: file });
  if (typeof handle.createWritable !== "function") return null;
  const stream = await handle.createWritable();
  return {
    write: (chunk) => stream.write(chunk as Uint8Array<ArrayBuffer>),
    close: () => stream.close(),
    abort: () => stream.abort(),
  };
}

export async function writeDatasetDownload(
  body: ReadableStream<Uint8Array>,
  total: number,
  file: DatasetFileWriter,
  onProgress: ReportProgress,
  signal: AbortSignal,
  traceId?: string,
): Promise<number> {
  try {
    const bytes = await readDatasetDownload(
      body,
      total,
      (chunk) => file.write(chunk),
      onProgress,
      signal,
      traceId,
    );
    signal.throwIfAborted();
    await file.close();
    return bytes;
  } catch (err) {
    await file.abort().catch(() => {});
    throw err;
  }
}

export async function collectDatasetDownload(
  body: ReadableStream<Uint8Array>,
  total: number,
  onProgress: ReportProgress,
  signal: AbortSignal,
  limit = DATASET_EXPORT_MEMORY_LIMIT,
  traceId?: string,
): Promise<Blob> {
  let buffer = new Uint8Array(0);
  let bytes = 0;
  await readDatasetDownload(
    body,
    total,
    (chunk) => {
      const next = bytes + chunk.byteLength;
      if (next > limit) throw new DatasetDownloadError({ reason: "memory_limit" });
      if (next > buffer.length) {
        const expanded = new Uint8Array(Math.min(limit, Math.max(next, buffer.length * 2)));
        expanded.set(buffer);
        buffer = expanded;
      }
      buffer.set(chunk, bytes);
      bytes = next;
    },
    onProgress,
    signal,
    traceId,
  );
  return new Blob([buffer.subarray(0, bytes)], { type: "application/jsonl" });
}

async function readDatasetDownload(
  body: ReadableStream<Uint8Array>,
  total: number,
  write: (chunk: Uint8Array) => void | Promise<void>,
  onProgress: ReportProgress,
  signal: AbortSignal,
  traceId?: string,
): Promise<number> {
  let lines = 0;
  let bytes = 0;
  const encoder = new TextEncoder();
  const incomplete = () =>
    new DatasetDownloadError({ reason: "incomplete", lines, total }, traceId);
  const messages = readSSEData(body, signal, {
    maxDataBytes: MAX_SESSION_BYTES,
    limitError: "Dataset session exceeds byte limit",
    incompleteError: "Incomplete dataset event",
  });
  try {
    for (;;) {
      const { done, value } = await messages.next().catch((err) => {
        signal.throwIfAborted();
        if (err instanceof Error && err.name === "AbortError") throw err;
        throw incomplete();
      });
      if (done) break;
      let row: { conversations?: unknown; error?: unknown; sessionId?: unknown } | null;
      try {
        row = JSON.parse(value);
      } catch {
        throw incomplete();
      }
      if (
        row?.error === "session_too_large" &&
        typeof row.sessionId === "string" &&
        /^\d+$/.test(row.sessionId)
      ) {
        throw new DatasetDownloadError(
          { reason: "session_too_large", sessionId: row.sessionId },
          traceId,
        );
      }
      if (!Array.isArray(row?.conversations) || lines >= total) throw incomplete();
      // 保留原始 JSON 的数值精度，合并多行 data 时只替换 JSON 字符串外的换行。
      const chunk = encoder.encode(value.replaceAll("\n", " ") + "\n");
      await write(chunk);
      bytes += chunk.byteLength;
      lines++;
      onProgress(lines, total);
    }
    if (!Number.isSafeInteger(total) || total <= 0 || lines !== total) throw incomplete();
    return bytes;
  } finally {
    await messages.return(undefined);
  }
}
