import { expect, it } from "vitest";
import { fitSnapshotText } from "../liquid-glass/dom-snapshot";

it.each(["long words ", "没有分词的长文本", "x"])("快照只测量可见前缀 %s", (part) => {
  let measured = 0;
  const text = part.repeat(20000);
  const line = fitSnapshotText(text, 40, (s) => {
    measured += s.length;
    return s.length;
  });
  expect(line).toBe(text.slice(0, 40));
  expect(measured).toBeLessThan(1024);
});

it("按实际宽度截断，不拆开代理对", () => {
  const width = (s: string) => s.length;
  expect(fitSnapshotText("hello 中文混排", 8, width)).toBe("hello 中文");
  expect(fitSnapshotText("a😀世界", 2, width)).toBe("a");
  expect(fitSnapshotText("a😀世界", 3, width)).toBe("a😀");
  expect(fitSnapshotText("短标签", 20, width)).toBe("短标签");
  expect(fitSnapshotText("ABC", 0, width)).toBe("");
});

it("全文矩形或零宽字符也不能让单行绘制量随原文增长", () => {
  const line = fitSnapshotText("x".repeat(200000), 200000, (s) => {
    expect(s.length).toBeLessThanOrEqual(2048);
    return 0;
  });
  expect(line.length).toBe(2048);
});
