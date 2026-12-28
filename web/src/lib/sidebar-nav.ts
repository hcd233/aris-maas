import { DEFAULT_SHORTCUTS } from "./nav";

export interface SidebarState {
  slots: string[];
  pinned: string[];
  days: Record<string, number[]>;
  checked: number;
  lastSwap?: number;
}

// 取本地日历日的序号，跨夏令时仍按一天算。
export function localDay(date = new Date()): number {
  return Date.UTC(date.getFullYear(), date.getMonth(), date.getDate()) / 86_400_000;
}

function score(state: SidebarState, href: string, today: number) {
  return (state.days[href] ?? []).reduce((total, day) => {
    if (day === today) return total;
    return total + (today - day <= 7 ? 2 : 1);
  }, 0);
}

// 同分时保留靠前的入口，手动固定的入口永远不参与淘汰。
function weakest(state: SidebarState, today: number) {
  let index = -1;
  state.slots.forEach((href, i) => {
    if (state.pinned.includes(href)) return;
    if (index < 0 || score(state, href, today) <= score(state, state.slots[index], today))
      index = i;
  });
  return index;
}

/** 从当前可用路由重建状态，不信任缓存里的链接、权限和日期。 */
export function readSidebar(raw: string | null, eligible: string[], today: number): SidebarState {
  let saved: Partial<SidebarState> = {};
  try {
    if (raw) saved = JSON.parse(raw) ?? {};
  } catch {
    // 无效的本地数据视为首次访问。
  }
  const choices = [...new Set([...DEFAULT_SHORTCUTS, ...eligible])].filter((href) =>
    eligible.includes(href),
  );
  const cached = Array.isArray(saved.slots) ? saved.slots : [];
  const pinned = [...new Set(cached)].filter(
    (href) => eligible.includes(href) && Array.isArray(saved.pinned) && saved.pinned.includes(href),
  );
  // 超出常用位时只保留手动固定项；普通缓存保留原位置（含旧版两个常用位）。
  const slots =
    cached.length > DEFAULT_SHORTCUTS.length
      ? [...pinned]
      : cached.map((href, i) =>
          eligible.includes(href) && cached.indexOf(href) === i ? href : "",
        );
  for (let i = 0; i < DEFAULT_SHORTCUTS.length; i++) {
    if (!slots[i]) slots[i] = choices.find((href) => !slots.includes(href)) ?? "";
  }
  const days: SidebarState["days"] = {};
  for (const href of eligible) {
    const entries = saved.days?.[href];
    if (!Array.isArray(entries)) continue;
    const recent = entries.filter((d) => Number.isInteger(d) && d <= today && today - d <= 14);
    if (recent.length) days[href] = [...new Set(recent)];
  }
  return {
    slots: slots.filter(Boolean),
    pinned,
    days,
    checked: saved.checked === today ? today : -1,
    lastSwap:
      typeof saved.lastSwap === "number" &&
      Number.isInteger(saved.lastSwap) &&
      saved.lastSwap <= today
        ? saved.lastSwap
        : undefined,
  };
}

/** 只在打开控制台时评估已结束的 14 个自然日；不会在用户浏览中重排。 */
export function openSidebar(raw: string | null, eligible: string[], today: number): SidebarState {
  const state = readSidebar(raw, eligible, today);
  if (state.checked === today) return state;
  state.checked = today;
  if (state.lastSwap !== undefined && today - state.lastSwap < 7) return state;
  const index = weakest(state, today);
  if (index < 0) return state;
  const best = eligible
    .filter(
      (href) =>
        !state.slots.includes(href) &&
        (state.days[href]?.filter((day) => day < today).length ?? 0) >= 2,
    )
    .sort((a, b) => score(state, b, today) - score(state, a, today))[0];
  if (best && score(state, best, today) >= score(state, state.slots[index], today) + 2) {
    state.slots[index] = best;
    state.lastSwap = today;
  }
  return state;
}

export function recordVisit(state: SidebarState, href: string, day: number): SidebarState {
  const days = state.days[href] ?? [];
  if (days.includes(day)) return state;
  return { ...state, days: { ...state.days, [href]: [...days, day] } };
}

export function togglePin(state: SidebarState, href: string, day: number): SidebarState {
  if (state.pinned.includes(href)) {
    return {
      ...state,
      slots:
        state.slots.length > DEFAULT_SHORTCUTS.length
          ? state.slots.filter((slot) => slot !== href)
          : state.slots,
      pinned: state.pinned.filter((pin) => pin !== href),
    };
  }
  const slots = [...state.slots];
  if (!slots.includes(href)) {
    const index = weakest(state, day);
    if (index < 0) slots.push(href);
    else slots[index] = href;
  }
  return { ...state, slots, pinned: [...state.pinned, href] };
}
