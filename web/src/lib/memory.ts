import type { MemoryPartition, MemoryText } from "./types";

export function assertMemoryText(value: string): void {
  if (value.includes("\0") || /\p{Surrogate}/u.test(value))
    throw new TypeError("Invalid memory text");
}

export function normalizeMemoryText(value: string): string {
  assertMemoryText(value);
  // 对齐 Go strings.TrimSpace：包括 U+0085，不去掉 U+FEFF。
  // 尾部只从最后一个非空白字符处匹配，避免长段内部空白逐位回溯。
  return value
    .replace(/\r\n?/g, "\n")
    .replace(/^\p{White_Space}+|(\P{White_Space})\p{White_Space}+$/gu, "$1");
}

export function memoryChars(value: string): number {
  return [...normalizeMemoryText(value)].length;
}

export function entryChars({ title, description, body }: MemoryText) {
  return memoryChars(title) + memoryChars(description) + memoryChars(body);
}

export function checkEntryBudget(
  { limit, used }: MemoryPartition,
  next: MemoryText,
  previous?: MemoryText,
): { dimension: "itemChars" | "count" | "totalChars"; overBy: number } | null {
  const chars = entryChars(next);
  if (chars > limit.perItem) return { dimension: "itemChars", overBy: chars - limit.perItem };
  const count = used.count + (previous ? 0 : 1);
  if (count > limit.count) return { dimension: "count", overBy: count - limit.count };
  const total = used.chars + chars - (previous ? entryChars(previous) : 0);
  if (total > limit.chars) return { dimension: "totalChars", overBy: total - limit.chars };
  return null;
}

export function creationAction(state: string): "refresh" | "reconfirm" | "stop" | "check" {
  if (state === "created") return "refresh";
  if (state === "absent") return "reconfirm";
  if (state === "renamed" || state === "deleted") return "stop";
  return "check";
}
