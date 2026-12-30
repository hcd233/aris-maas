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
): { dimension: "itemChars" | "count"; overBy: number } | null {
  const chars = entryChars(next);
  if (chars > limit.perItem) return { dimension: "itemChars", overBy: chars - limit.perItem };
  const count = used.count + (previous ? 0 : 1);
  if (count > limit.count) return { dimension: "count", overBy: count - limit.count };
  return null;
}

const memoryTabKey = (userId: number) => `aris.memory.tab.v1.${userId}`;

/** 本地记住最后打开的页签：null 表示个人偏好，项目名表示项目页签。存储不可用时退化为每次默认个人偏好。 */
export function readMemoryTab(userId: number): string | null {
  try {
    const raw = localStorage.getItem(memoryTabKey(userId));
    if (raw === null) return null;
    const value: unknown = JSON.parse(raw);
    return typeof value === "string" && value.length > 0 ? value : null;
  } catch {
    return null;
  }
}

export function saveMemoryTab(userId: number, name: string | null): void {
  try {
    localStorage.setItem(memoryTabKey(userId), JSON.stringify(name));
  } catch {
    // 禁用浏览器存储时仍可在当前页面内切换页签。
  }
}

export function creationAction(state: string): "refresh" | "reconfirm" | "stop" | "check" {
  if (state === "created") return "refresh";
  if (state === "absent") return "reconfirm";
  if (state === "renamed" || state === "deleted") return "stop";
  return "check";
}
