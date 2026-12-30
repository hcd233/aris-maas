import { afterEach, describe, expect, it, vi } from "vitest";
import { stubLocalStorage } from "../../test/render-hook";
import {
  checkEntryBudget,
  creationAction,
  memoryChars,
  normalizeMemoryText,
  readMemoryTab,
  saveMemoryTab,
} from "./memory";
import type { MemoryPartition } from "./types";

afterEach(() => vi.unstubAllGlobals());

describe("记忆页签本地记忆", () => {
  it("无记录、个人偏好、空串、非字符串或损坏 JSON 都解析为个人偏好，项目名原样恢复", () => {
    const store = stubLocalStorage();
    expect(readMemoryTab(77)).toBeNull();
    for (const raw of ["null", '""', "123", "true", "{bad"]) {
      store.set("aris.memory.tab.v1.77", raw);
      expect(readMemoryTab(77)).toBeNull();
    }
    saveMemoryTab(77, null);
    expect(readMemoryTab(77)).toBeNull();
    saveMemoryTab(77, "aris-mass");
    expect(store.get("aris.memory.tab.v1.77")).toBe(JSON.stringify("aris-mass"));
    expect(readMemoryTab(77)).toBe("aris-mass");
  });

  it("按账号隔离并允许存储不可用时不抛错", () => {
    const store = stubLocalStorage();
    saveMemoryTab(77, "p77");
    saveMemoryTab(88, "p88");
    expect(readMemoryTab(77)).toBe("p77");
    expect(readMemoryTab(88)).toBe("p88");
    expect(store.size).toBe(2);

    vi.stubGlobal("localStorage", {
      getItem() {
        throw new Error("denied");
      },
      setItem() {
        throw new Error("denied");
      },
    });
    expect(() => saveMemoryTab(77, "next")).not.toThrow();
    expect(readMemoryTab(77)).toBeNull();
  });
});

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
    limit: { kind: "knowledge", perItem: 6, count: 2 },
    used: { count: 2 },
    remaining: { count: 0 },
  };
  const short = { title: " 甲 ", description: " 乙 ", body: "😀" };
  const longer = { ...short, body: "丙\r\n😀" };

  it("先查三字段合计单条字符，再查条数", () => {
    expect(checkEntryBudget(full, { ...short, body: "123456" })).toEqual({
      dimension: "itemChars",
      overBy: 2,
    });
    expect(checkEntryBudget(full, short)).toEqual({ dimension: "count", overBy: 1 });
  });

  it("满额仍能编辑既有条目，不受累计字符限制", () => {
    expect(checkEntryBudget(full, short, longer)).toBeNull();
    expect(checkEntryBudget(full, short, short)).toBeNull();
    expect(checkEntryBudget(full, longer, short)).toBeNull();
  });

  it("恰好用尽服务端给出的单条和条数额度可以新增", () => {
    const partition = { ...full, used: { count: 1 }, remaining: { count: 1 } };
    expect(checkEntryBudget(partition, { ...short, body: "1234" })).toBeNull();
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
