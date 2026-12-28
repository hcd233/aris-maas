import { act } from "react";
import { beforeEach, expect, it, vi } from "vitest";
import { renderHook, stubLocalStorage } from "../../test/render-hook";
import { useSidebarNav } from "./use-sidebar-nav";

let demo = false;
vi.mock("next/navigation", () => ({ usePathname: () => "/dashboard/" }));
vi.mock("@/lib/auth-context", () => ({
  useAuth: () => ({
    user: { id: 7 },
    isAdmin: () => !demo,
    isDemo: () => demo,
    isModuleOpen: (module: string) => module === "audit",
  }),
}));

beforeEach(() => {
  demo = false;
  stubLocalStorage();
});

it("从旧版迁移已有固定项后，旧标签页的两项回写不会截断新设置", async () => {
  const old = ["/shares/", "/harness/"];
  localStorage.setItem("sidebar-nav.v1.7", JSON.stringify({ slots: old, pinned: old }));
  const nav = await renderHook(useSidebarNav);
  expect(nav.current.pinned).toEqual(old);
  const pages = [...old, "/upstream/", "/agent/connections/", "/apikeys/", "/dataset/"];
  for (const href of pages.slice(2)) await act(() => nav.current.onPin?.(href));
  expect(nav.current.pinned).toEqual(pages);

  localStorage.setItem("sidebar-nav.v1.7", JSON.stringify({ slots: old, pinned: ["/harness/"] }));
  await act(() => nav.current.onPin?.("/monitor/"));
  expect(nav.current.pinned).toEqual([...pages, "/monitor/"]);
  expect(nav.current.shortcuts.map((item) => item.href)).toEqual([...pages, "/monitor/"]);
});

it("首次打开后存储写满，继续固定也不丢失本次已固定的页面", async () => {
  const nav = await renderHook(useSidebarNav);
  localStorage.setItem = () => {
    throw new DOMException("full", "QuotaExceededError");
  };
  await act(() => nav.current.onPin?.("/shares/"));
  await act(() => nav.current.onPin?.("/apikeys/"));
  expect(nav.current.pinned).toEqual(expect.arrayContaining(["/shares/", "/apikeys/"]));
});

it("两个标签页都选择固定时，后操作的页面不会反向取消另一个标签页的固定", async () => {
  const tabs = await renderHook(() => [useSidebarNav(), useSidebarNav()]);
  await act(() => tabs.current[0].onPin?.("/shares/"));
  expect(tabs.current[1].pinned).toEqual([]);
  await act(() => tabs.current[1].onPin?.("/shares/"));
  expect(tabs.current[1].pinned).toEqual(["/shares/"]);
});

it("Demo 分组中仅开放审计时，保留三个固定项的位置和锁定状态", async () => {
  demo = true;
  const nav = await renderHook(useSidebarNav);
  expect(nav.current.fixed.map((item) => [item.href, item.locked])).toEqual([
    ["/dashboard/", true],
    ["/sessions/", true],
    ["/audit/model/", false],
  ]);
  expect(nav.current.onPin).toBeUndefined();
});
