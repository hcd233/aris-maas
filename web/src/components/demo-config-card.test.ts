import { describe, expect, it } from "vitest";
import { applyDemoConfigDraft, type DemoConfigLocalState } from "./demo-config-card";
import type { DemoConfig } from "@/lib/types";

function cfg(modules: DemoConfig["modules"], loginEnabled = false): DemoConfig {
  return { loginEnabled, modules } as DemoConfig;
}

describe("demo 配置本地草稿收敛", () => {
  it("保存请求在途时用户又改了草稿：回包落地保留新草稿，引用不等于 saved 以回到未保存态", () => {
    const fetched = cfg(["sessions"]);
    const d1 = cfg(["sessions", "audit"]);
    const d2 = cfg(["sessions", "audit", "cron"]);
    const saved = cfg(["sessions", "audit"]);
    const submitted = { base: fetched, value: d1 };

    // 用户在 d1 已发起保存，尚未返回前又勾选成 d2
    const prevD2: DemoConfigLocalState = { base: fetched, value: d2 };
    const next = applyDemoConfigDraft(prevD2, fetched, () => saved, submitted);

    expect(next.value).toBe(d2);
    expect(next.value).not.toBe(saved);
    expect(next).toBe(prevD2);
  });

  it("同账号重拉后，旧保存回执不得覆盖新基准上的勾选", () => {
    const oldBase = cfg(["sessions"]);
    const draft = cfg(["sessions", "audit"]);
    const saved = cfg(["sessions", "audit"]);
    const newer = { base: cfg([]), value: cfg(["monitor"]) };

    const next = applyDemoConfigDraft(newer, oldBase, () => saved, { base: oldBase, value: draft });
    expect(next).toBe(newer);
  });

  it("用户在保存期间未继续修改：回包落地替换为服务端返回的 saved 引用", () => {
    const fetched = cfg(["sessions"]);
    const d1 = cfg(["sessions", "audit"]);
    const saved = cfg(["sessions", "audit"]);
    const prev: DemoConfigLocalState = { base: fetched, value: d1 };

    const next = applyDemoConfigDraft(prev, fetched, () => saved, prev);
    expect(next.value).toBe(saved);
    expect(next.base).toBe(fetched);
  });

  it("本地状态基于旧 fetched 或初始空 base 时，以最新 fetched 为当前基准计算 next", () => {
    const fetched = cfg(["sessions"]);
    const next = applyDemoConfigDraft({ base: undefined, value: null }, fetched, (current) =>
      current ? { ...current, loginEnabled: true } : current,
    );
    expect(next.base).toBe(fetched);
    expect(next.value).toEqual({ ...fetched, loginEnabled: true });
  });
});
