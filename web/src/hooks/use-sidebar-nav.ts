"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { usePathname } from "next/navigation";
import { useAuth } from "@/lib/auth-context";
import { DEFAULT_SHORTCUTS, isNavItemActive, NAV_GROUPS, resolveNavGroups } from "@/lib/nav";
import {
  localDay,
  openSidebar,
  readSidebar,
  recordVisit,
  togglePin,
  type SidebarState,
} from "@/lib/sidebar-nav";

function read(key: string) {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function save(key: string, state: SidebarState) {
  const raw = JSON.stringify(state);
  try {
    localStorage.setItem(key, raw);
    return null;
  } catch {
    // 超出配额时缓存仍可读，但旧内容不能覆盖本次固定操作。
    return raw;
  }
}

const fixedHrefs = NAV_GROUPS.flatMap((group) => group.items)
  .filter((item) => item.fixed)
  .map((item) => item.href);

// PermissionGuard 以账号和权限为 key 重建控制台，路由切换则复用同一份常用位。
export function useSidebarNav() {
  const { user, isAdmin, isDemo, isModuleOpen } = useAuth();
  const pathname = usePathname();
  const admin = isAdmin();
  const demo = isDemo();
  const key = user && !demo ? `sidebar-nav.v2.${user.id}` : null;
  const groups = useMemo(
    () =>
      resolveNavGroups(NAV_GROUPS, {
        isAdmin: admin,
        isDemo: demo,
        isModuleOpen,
      }),
    [admin, demo, isModuleOpen],
  );
  const items = groups.flatMap((group) => group.items);
  const eligible = items.filter((item) => !item.fixed && !item.locked).map((item) => item.href);
  const [state, setState] = useState(() => {
    // 旧标签页写回时只保留两个位置。首次迁移后只读写新键，避免截断手动固定项。
    const raw = key && user ? (read(key) ?? read(`sidebar-nav.v1.${user.id}`)) : null;
    return openSidebar(raw, eligible, localDay());
  });
  const slots = key ? state.slots : DEFAULT_SHORTCUTS;
  // Demo 目录将锁定项后置，侧栏仍按原始顺序展示。
  const fixed = fixedHrefs.flatMap((href) => items.filter((item) => item.href === href));
  const shortcuts = slots.flatMap((href) => items.filter((item) => item.href === href));
  const active = items.find((item) => !item.locked && isNavItemActive(pathname, item.href));
  const href = active?.href ?? "";
  const previous = useRef<string | null>(null);
  const unsaved = useRef<string | null>(null);

  // 只按已到达的页面计数，忽略预取、接口轮询、同页查询参数和整页刷新。
  useEffect(() => {
    if (!key || previous.current === href) return;
    const first = previous.current === null;
    previous.current = href;
    if (first) {
      unsaved.current = save(key, state);
      // 首屏仅在浏览器明确报告主动导航时计数。刷新、恢复历史及无导航信息时不猜测。
      const navigation = performance.getEntriesByType("navigation")[0] as
        PerformanceNavigationTiming | undefined;
      if (navigation?.type !== "navigate") return;
    }
    if (!eligible.includes(href)) return;
    const day = localDay();
    const current = readSidebar(unsaved.current ?? read(key), eligible, day);
    const next = recordVisit(current, href, day);
    if (next !== current) unsaved.current = save(key, next);
  }, [key, href, eligible, state]);

  function onPin(href: string) {
    if (!key || !eligible.includes(href)) return;
    const day = localDay();
    const raw = unsaved.current ?? read(key);
    const current = raw ? readSidebar(raw, eligible, day) : state;
    // 其他标签页已经执行了界面提示的操作时，仅同步结果，不反向切换。
    if (current.pinned.includes(href) !== state.pinned.includes(href)) {
      setState(current);
      return;
    }
    const next = togglePin(current, href, day);
    unsaved.current = save(key, next);
    setState(next);
  }

  return { groups, fixed, shortcuts, active, pinned: state.pinned, onPin: key ? onPin : undefined };
}
