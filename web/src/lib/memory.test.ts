import { describe, expect, it } from "vitest";
import { checkEntryBudget, creationAction, memoryChars, normalizeMemoryText } from "./memory";
import type { MemoryPartition } from "./types";

describe("记忆文本预览", () => {
  it("按服务端 Unicode 空白规则去首尾空白，保留内部空白和多行内容", () => {
    expect(normalizeMemoryText("\u0085 甲 \r\n乙\r丁 \t\u3000")).toBe("甲 \n乙\n丁");
    expect(normalizeMemoryText("\uFEFF甲")).toBe("\uFEFF甲");
    expect(memoryChars(" \r\n ")).toBe(0);
  });

  it("计 Unicode 码点，不计 UTF-16 单元或字形簇", () => {
    expect(memoryChars(" 甲\r\n😀 ")).toBe(3);
    expect(memoryChars("👩‍💻")).toBe(3);
    expect(memoryChars("e\u0301")).toBe(2);
    expect(memoryChars("\uFFFD")).toBe(1);
  });

  it.each(["\0", "\ud800", "\udc00", "\ud800a\udc00"])("拒绝 NUL 或孤立代理项 %j", (bad) => {
    expect(() => normalizeMemoryText(`私密${bad}正文`)).toThrow(TypeError);
    expect(() => memoryChars(bad)).toThrow(TypeError);
  });
});

describe("记忆分区用量预检", () => {
  const full: MemoryPartition = {
    limit: { kind: "knowledge", perItem: 6, count: 2, chars: 10 },
    used: { count: 2, chars: 10 },
    remaining: { count: 0, chars: 0 },
  };
  const short = { title: " 甲 ", description: " 乙 ", body: "😀" };
  const longer = { ...short, body: "丙\r\n😀" };

  it("先查三字段合计单条字符，再查条数，最后查累计字符", () => {
    expect(checkEntryBudget(full, { ...short, body: "123456" })).toEqual({
      dimension: "itemChars",
      overBy: 2,
    });
    expect(checkEntryBudget(full, short)).toEqual({ dimension: "count", overBy: 1 });
  });

  it("满额仍能编辑，累计只计算相对旧条目的差额", () => {
    expect(checkEntryBudget(full, short, longer)).toBeNull();
    expect(checkEntryBudget(full, short, short)).toBeNull();
    expect(checkEntryBudget(full, longer, short)).toEqual({ dimension: "totalChars", overBy: 2 });
  });

  it("恰好用尽服务端给出的单条、总量和条数额度可以新增", () => {
    const partition = { ...full, used: { count: 1, chars: 4 }, remaining: { count: 1, chars: 6 } };
    expect(checkEntryBudget(partition, { ...short, body: "1234" })).toBeNull();
    expect(
      checkEntryBudget(
        { ...partition, used: { count: 1, chars: 9 }, remaining: { count: 1, chars: 1 } },
        short,
      ),
    ).toEqual({ dimension: "totalChars", overBy: 2 });
  });
});

it.each([
  ["created", "refresh"],
  ["absent", "reconfirm"],
  ["renamed", "stop"],
  ["deleted", "stop"],
  ["unknown", "check"],
  ["__proto__", "check"],
  ["", "check"],
])("创建回执 %s 仅允许 %s", (state, action) => {
  expect(creationAction(state)).toBe(action);
});
