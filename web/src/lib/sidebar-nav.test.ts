import { describe, expect, it } from "vitest";
import { NAV_GROUPS, resolveNavGroups } from "./nav";
import { openSidebar, recordVisit, togglePin, localDay } from "./sidebar-nav";

const eligible = (admin = true) =>
  resolveNavGroups(NAV_GROUPS, { isAdmin: admin, isDemo: false, isModuleOpen: () => false })
    .flatMap((group) => group.items)
    .filter((item) => !item.fixed && !item.locked)
    .map((item) => item.href);
const today = 100;
const defaults = ["/upstream/", "/agent/connections/", "/apikeys/", "/playground/", "/dataset/"];
function open(data: object = {}, day = today, admin = true) {
  return openSidebar(JSON.stringify(data), eligible(admin), day);
}

describe("侧栏常用位", () => {
  it("本地自然日跨月切换，不按相隔 24 小时计算", () => {
    const a = new Date(2026, 1, 28, 23, 59);
    expect(localDay(new Date(2026, 2, 1, 0, 1)) - localDay(a)).toBe(1);
  });

  it("冷启动以及坏缓存使用默认值，跳过非法日期、未知和越权路由", () => {
    expect(openSidebar("{", eligible(), today).slots).toEqual(defaults);
    expect(openSidebar(null, eligible(), today).slots).toEqual(defaults);
    const state = open(
      {
        slots: ["/users/", "/users/"],
        pinned: ["/users/"],
        days: {
          "/users/": [98, 99],
          "/monitor/": [98, 99],
          "/sessions/": [99],
          "/x/": [99],
          "/apikeys/": [99, 99, 101, "98", 70],
          "/dataset/": false,
        },
      },
      today,
      false,
    );
    expect(state.slots).toEqual(defaults);
    expect(state.pinned).toEqual([]);
    expect(state.days).toEqual({ "/apikeys/": [99] });
  });

  it("同日只记一次；第二天访问也不即时换位，次日首次打开才评估", () => {
    const once = recordVisit(open(), "/monitor/", today);
    expect(recordVisit(once, "/monitor/", today).days).toEqual({ "/monitor/": [100] });
    const twice = recordVisit(once, "/monitor/", 101);
    expect(twice.slots).toEqual(defaults);
    expect(open(twice, 101).slots).toEqual(defaults);
    expect(open(twice, 102).slots).toEqual([...defaults.slice(0, 4), "/monitor/"]);
  });

  it("过去 1–7 天权重 2，8–14 天权重 1，领先 1 分不换，领先 2 分原位替换", () => {
    const base = {
      "/upstream/": [93, 92],
      "/agent/connections/": [97, 98, 99],
      "/apikeys/": [97, 98, 99],
      "/playground/": [97, 98, 99],
      "/dataset/": [97, 98, 99],
    };
    expect(open({ days: { ...base, "/monitor/": [99, 98, 85] } }).slots).toEqual(defaults);
    expect(open({ days: { ...base, "/monitor/": [99, 98, 86] } }).slots).toEqual([
      "/monitor/",
      ...defaults.slice(1),
    ]);
  });

  it("多个候选只升最高分，满七个自然日才允许下一次替换", () => {
    const first = open({ days: { "/harness/": [98, 99], "/monitor/": [97, 98, 99] } });
    expect(first.slots).toEqual([...defaults.slice(0, 4), "/monitor/"]);
    expect(open(first, 106).slots).toEqual(first.slots);
    expect(open(first, 107).slots).toEqual([...defaults.slice(0, 3), "/harness/", "/monitor/"]);
  });

  it("旧版两个常用位保留顺序和固定状态，空位补齐到五个且不重复", () => {
    const state = open({ slots: ["/shares/", "/apikeys/"], pinned: ["/apikeys/"] });
    expect(state.slots).toEqual([
      "/shares/",
      "/apikeys/",
      "/upstream/",
      "/agent/connections/",
      "/playground/",
    ]);
    expect(state.pinned).toEqual(["/apikeys/"]);
    expect(openSidebar(null, ["/shares/"], today).slots).toEqual(["/shares/"]);
  });

  it("固定已有项不移动；新固定优先替换未固定项，取消后恢复自动更新", () => {
    const one = togglePin(open(), "/dataset/", today);
    expect(one.slots).toEqual(defaults);
    const two = togglePin(one, "/shares/", today);
    expect(two.slots).toEqual([...defaults.slice(0, 3), "/shares/", "/dataset/"]);
    const busy = { ...two, days: { "/monitor/": [100, 101, 102] } };
    expect(open(busy, 103).slots).toEqual([
      ...defaults.slice(0, 2),
      "/monitor/",
      "/shares/",
      "/dataset/",
    ]);
    const unpinned = togglePin(busy, "/dataset/", 102);
    expect(open(unpinned, 103).slots).toEqual([...defaults.slice(0, 3), "/shares/", "/monitor/"]);
  });

  it("全固定后允许继续追加，刷新和自动评分不挤掉固定项；取消任意超额项后收缩", () => {
    const pages = [...defaults, "/shares/", "/harness/"];
    const all = pages.reduce((state, href) => togglePin(state, href, today), open());
    expect(all.slots).toEqual(pages);
    const restored = open({ ...all, days: { "/monitor/": [100, 101, 102] } }, 103);
    expect(restored.slots).toEqual(pages);
    expect(restored.pinned).toEqual(pages);
    const six = togglePin(restored, "/upstream/", 103);
    expect(six.slots).toEqual(pages.slice(1));
    expect(open(six, 103).pinned).toEqual(pages.slice(1));
    const five = togglePin(six, "/harness/", 103);
    expect(five.slots).toEqual(pages.slice(1, -1));
  });

  it("超额缓存去掉重复、未固定和越权项，保留后面的有效固定项", () => {
    const pages = ["/users/", ...defaults, "/shares/", "/shares/"];
    const state = open({ slots: [...pages, "/profile/"], pinned: pages }, today, false);
    expect(state.slots).toEqual([...defaults, "/shares/"]);
    expect(state.pinned).toEqual(state.slots);
  });

  it("新一天已评估后再打开也不重复计算，权限收回后保留另一个合法固定位置", () => {
    const state = open(
      {
        slots: ["/monitor/", "/shares/"],
        pinned: ["/shares/"],
        checked: today,
        days: { "/harness/": [98, 99] },
      },
      today,
      false,
    );
    expect(state.slots).toEqual([
      "/upstream/",
      "/shares/",
      "/agent/connections/",
      "/apikeys/",
      "/playground/",
    ]);
    expect(state.pinned).toEqual(["/shares/"]);
  });
});
