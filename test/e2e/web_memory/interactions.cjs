// NODE_PATH 指向已安装 playwright 的 node_modules，使用本地 web/out 静态导出。
const assert = require("node:assert/strict");
const path = require("node:path");
const { test, before, after } = require("node:test");
const { chromium } = require("playwright");
const { memory, entry, failure, limits } = require("./fixtures/memory.cjs");

const root = path.resolve(__dirname, "../../../web/out");
const origin = "http://localhost:3012";
const prefix = "/api/web/v1/memory";
const track = "[data-slot=memory-projects]";
const button = (scope, name) => scope.getByRole("button", { name, exact: true });
const tab = (page, name) => page.getByRole("tab", { name, exact: true });
const names = Array.from({ length: 25 }, (_, i) => `工作区-${i + 1}`);
let browser;
before(async () => {
  browser = await chromium.launch({ channel: process.env.CHROME_CHANNEL || "chrome" });
});
after(() => browser?.close());

async function open(t, db, { width = 1280, locale = "zh", theme = "moonshot" } = {}) {
  const session = { db, token: "mock-local" };
  const context = await browser.newContext({
    viewport: { width, height: 820 },
    isMobile: width < 768,
    hasTouch: width < 768,
    locale,
    reducedMotion: "reduce",
    serviceWorkers: "block",
    storageState: {
      cookies: [],
      origins: [
        {
          origin,
          localStorage: [
            { name: "access_token", value: session.token },
            { name: "locale", value: locale },
            { name: "theme", value: theme },
          ],
        },
      ],
    },
  });
  const page = await context.newPage();
  const errors = [];
  page.setDefaultTimeout(6000);
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("console", (message) => {
    if (/合成偏好草稿|甲的私有草稿|不可展示的原始错误|sentinel\.invalid/.test(message.text()))
      errors.push("控制台出现了测试正文或原始错误");
  });
  t.after(async () => {
    await context.close();
    assert.deepEqual(errors, []);
  });
  await page.context().routeWebSocket(/.*/, (socket) => socket.close());
  await page.context().route("**/*", async (route) => {
    const req = route.request();
    const url = new URL(req.url());
    if (url.origin !== origin) {
      if (url.hostname === "sentinel.invalid") errors.push("正文触发了外部请求");
      return route.abort();
    }
    const key = url.pathname;
    if (key.startsWith(prefix) || key === "/api/web/v1/user/current") {
      if (req.headers().authorization !== `Bearer ${session.token}`)
        return route.fulfill({ status: 401, body: "" });
      if (key === "/api/web/v1/user/current")
        return route.fulfill({ json: { user: session.db.user } });
      const call = {
        op: (req.method() + " " + key.slice(prefix.length)).trim(),
        query: Object.fromEntries(url.searchParams),
      };
      if (req.postData()) call.body = req.postDataJSON();
      const json = await session.db.request(call);
      if (json === "timeout") return route.abort("timedout");
      return route.fulfill({ json, headers: { "cache-control": "no-store" } });
    }
    if (key.startsWith("/api/") && req.method() !== "GET") errors.push(`意外写入 ${key}`);
    if (key.startsWith("/api/"))
      return route.fulfill({
        json: { items: [], data: [], config: { loginEnabled: true, modules: [] } },
      });
    if (!key.startsWith("/web/")) return route.abort();
    const file = key.slice(5) + (key.endsWith("/") ? "index.html" : "");
    return route.fulfill({ path: path.join(root, file) });
  });
  await page.goto(origin + "/web/memory/");
  const panel = page.locator("#memory-panel");
  await page.getByRole("tablist").waitFor();
  await page.evaluate(() => document.fonts.ready);
  return { page, panel, session, dialog: page.getByRole("dialog"), strip: page.locator(track) };
}

async function openProject(t, db, options = {}) {
  const ctx = await open(t, db, options);
  const name = options.project ?? db.projects[0].name;
  await tab(ctx.page, name).click();
  await ctx.panel.getByRole("heading", { name, exact: true }).waitFor();
  return ctx;
}

function geometry(strip) {
  return strip.evaluate((el) => {
    const list = el.closest("[role=tablist]");
    const pref = list.querySelector("[role=tab]").getBoundingClientRect();
    const line = list.querySelector("[data-slot=separator]").getBoundingClientRect();
    return {
      fixedX: [pref.x, line.x],
      scrollLeft: el.scrollLeft,
      selected: [...list.querySelectorAll("[aria-selected=true]")].map((tab) => tab.innerText),
      overflow: document.documentElement.scrollWidth - window.innerWidth,
    };
  });
}

test("左右翻动只滚动项目，偏好和竖线固定、不改变选择", async (t) => {
  const db = memory(names);
  const { page, panel, strip } = await openProject(t, db);
  await panel.getByRole("heading", { name: names[0], exact: true }).waitFor();
  const left = button(page, "向左滚动项目");
  const right = button(page, "向右滚动项目");
  await right.waitFor();
  const start = await geometry(strip);
  assert.ok(await left.isDisabled());
  await right.click();
  const middle = await geometry(strip);
  assert.deepEqual(middle.fixedX, start.fixedX);
  assert.ok(middle.scrollLeft > start.scrollLeft);
  assert.deepEqual(middle.selected, start.selected);
  assert.equal(middle.overflow, 0);
  await left.click();
  assert.equal((await geometry(strip)).scrollLeft, 0);
});

const readCalls = (db, op) => db.calls.filter((c) => c.op === op).map((c) => c.query);
const row = (panel, title) =>
  panel.locator("li > button[aria-expanded]").filter({ hasText: title });
const visible = (scope, text) => scope.getByText(text, { exact: true }).waitFor();
const toggle = (panel, text) =>
  panel.locator("[data-slot=toggle-group-item]").filter({ hasText: text });
const longName = "Project-" + "x".repeat(56);
const longToken = "a".repeat(360);
const markdownBody =
  "## 小节原文\n\n**加粗原文**\n\n- 列表一\n- 列表二\n\n" +
  longToken +
  '\n\n<script>window.__xss=1</script>\n\n[坏链接](javascript:window.__xss=2)\n\n<img src="/should-not-load.png">';

async function fill(scope, values) {
  for (const [key, value] of Object.entries(values))
    await scope.locator("#memory-" + key).fill(value);
}

async function fits(scope) {
  const box = await scope.evaluate((el) => {
    const { left, right } = el.getBoundingClientRect();
    return {
      width: innerWidth,
      left,
      right,
      overflow: el.scrollWidth - el.clientWidth,
      pageOverflow: document.documentElement.scrollWidth - innerWidth,
    };
  });
  assert.equal(box.pageOverflow, 0, JSON.stringify(box));
  assert.equal(box.overflow, 0, JSON.stringify(box));
  assert.ok(box.left >= -0.5 && box.right <= box.width + 0.5, JSON.stringify(box));
}

for (const width of [1280, 390]) {
  test(`${width} 短列表不显示翻页箭头，方向键只聚焦，空格、回车才切换`, async (t) => {
    const db = memory(["A", "B"], [entry(1)]);
    const { page, panel, strip } = await open(t, db, { width });
    await button(panel, "设置偏好").waitFor();
    assert.equal(await page.getByRole("button", { name: /滚动项目/ }).count(), 0);
    assert.equal(await strip.evaluate((el) => el.scrollWidth - el.clientWidth), 0);
    assert.deepEqual((await geometry(strip)).selected, ["个人偏好"]);
    await tab(page, "个人偏好").focus();
    await page.keyboard.press("ArrowRight");
    assert.ok(await tab(page, "A").evaluate((el) => el === document.activeElement));
    assert.deepEqual((await geometry(strip)).selected, ["个人偏好"]);
    assert.deepEqual(readCalls(db, "GET /project"), []);
    await page.keyboard.press("Enter");
    await row(panel, "条目-1").waitFor();
    assert.deepEqual((await geometry(strip)).selected, ["A"]);
    await tab(page, "A").focus();
    await page.keyboard.press("ArrowRight");
    assert.ok(await tab(page, "B").evaluate((el) => el === document.activeElement));
    assert.deepEqual((await geometry(strip)).selected, ["A"]);
    await page.keyboard.press("Space");
    await visible(panel, "这里还没有记忆");
    assert.deepEqual((await geometry(strip)).selected, ["B"]);
    await page.keyboard.press("ArrowLeft");
    assert.deepEqual((await geometry(strip)).selected, ["B"]);
    await page.keyboard.press("Enter");
    await row(panel, "条目-1").press("Enter");
    await visible(panel, "正文-1");
    assert.deepEqual(readCalls(db, "GET /project").map((q) => q.name), [
      "A",
      "A",
      "B",
      "B",
      "A",
      "A",
    ]);
    assert.deepEqual(readCalls(db, "GET"), [
      { project: "A", id: "opaque+1/=", expectedVersion: "11" },
    ]);
    await row(panel, "条目-1").press("Space");
    assert.equal(await panel.getByText("正文-1").count(), 0);
  });

  test(`${width} ${width === 390 ? "触摸滑动" : "鼠标拖动和滚轮"}不选中，追加项目保留位置`, async (t) => {
    const db = memory(names, [entry(1)]);
    const { page, panel, strip } = await openProject(t, db, { width });
    await row(panel, "条目-1").waitFor();
    await button(page, "向右滚动项目").waitFor();
    assert.equal(await strip.getByRole("tab").count(), 20);
    const start = await geometry(strip);
    const box = await tab(page, names[1]).boundingBox();
    const area = await strip.boundingBox();
    const x = Math.min(box.x + box.width / 2, area.x + area.width - 8);
    const y = box.y + box.height / 2;
    assert.ok(x > box.x && x < box.x + box.width, "拖动起点必须落在尚未选中的第二项上");
    if (width === 390) {
      const cdp = await page.context().newCDPSession(page);
      const touch = (type, dx) =>
        cdp.send("Input.dispatchTouchEvent", {
          type,
          touchPoints: type === "touchEnd" ? [] : [{ x: x - dx, y }],
        });
      // 触摸惯性未结束时 Chrome 会吞掉紧跟的滚轮位移。
      const stopped = page.waitForFunction(
        (s) =>
          new Promise((resolve) => {
            document
              .querySelector(s)
              .addEventListener("scrollend", () => resolve(true), { once: true });
          }),
        track,
      );
      await touch("touchStart", 0);
      for (let dx = 10; dx <= 90; dx += 10) await touch("touchMove", dx);
      await touch("touchEnd");
      await stopped;
      await cdp.detach();
    } else {
      await page.mouse.move(x, y);
      await page.mouse.down();
      await page.mouse.move(x - 80, y, { steps: 8 });
      await page.mouse.up();
    }
    await page.waitForFunction((s) => document.querySelector(s).scrollLeft > 0, track);
    const middle = await geometry(strip);
    assert.deepEqual(middle.fixedX, start.fixedX);
    assert.deepEqual(middle.selected, [names[0]]);
    assert.deepEqual(readCalls(db, "GET /project/list"), [{ limit: "20" }]);
    await page.mouse.move(x, y);
    await page.mouse.wheel(10000, 0);
    await page.waitForFunction((s) => {
      const el = document.querySelector(s);
      return el.scrollWidth - el.clientWidth - el.scrollLeft <= 1;
    }, track);
    const end = await geometry(strip);
    assert.ok(end.scrollLeft > start.scrollLeft);
    assert.deepEqual(end.fixedX, start.fixedX);
    assert.deepEqual(end.selected, [names[0]]);
    assert.equal(end.overflow, 0);
    assert.ok(await button(page, "向右滚动项目").isDisabled());
    assert.ok(await row(panel, "条目-1").isVisible());
    await button(strip, "加载更多").click();
    await tab(page, names[24]).waitFor();
    assert.equal(await strip.getByRole("tab").count(), 25);
    assert.equal(await button(strip, "加载更多").count(), 0);
    assert.equal((await geometry(strip)).scrollLeft, end.scrollLeft);
    assert.deepEqual(readCalls(db, "GET /project/list"), [
      { limit: "20" },
      { limit: "20", cursor: "projects+/=20" },
    ]);
    assert.deepEqual(readCalls(db, "GET /project"), Array(2).fill({ name: names[0] }));
    if (width === 390) {
      await tab(page, names[20]).tap();
      await visible(panel, names[20]);
      assert.deepEqual((await geometry(strip)).selected, [names[20]]);
    }
  });
}

test("窄屏方向键刚好露出超长项目名，未确认前不加载项目", async (t) => {
  const db = memory(["甲", longName, ...names]);
  const { page, panel, strip } = await openProject(t, db, { width: 320 });
  await visible(panel, "甲");
  await visible(panel, "这里还没有记忆");
  await button(page, "向右滚动项目").waitFor();
  const before = await geometry(strip);
  const area = await strip.boundingBox();
  const next = tab(page, longName);
  const box = await next.boundingBox();
  const delta = box.x + box.width - area.x - area.width;
  assert.ok(delta > 0);
  await tab(page, "甲").press("ArrowRight");
  assert.ok(await next.evaluate((el) => el === document.activeElement));
  const focused = await geometry(strip);
  assert.ok(Math.abs(focused.scrollLeft - before.scrollLeft - delta) < 1);
  assert.deepEqual(focused.fixedX, before.fixedX);
  assert.deepEqual(focused.selected, ["甲"]);
  assert.deepEqual(readCalls(db, "GET /project"), Array(2).fill({ name: "甲" }));
  await page.keyboard.press("Enter");
  await visible(panel, longName);
  await visible(panel, "这里还没有记忆");
  assert.equal((await geometry(strip)).scrollLeft, focused.scrollLeft);
  assert.deepEqual(readCalls(db, "GET /project"), [
    { name: "甲" },
    { name: "甲" },
    { name: longName },
    { name: longName },
  ]);
});

const languages = {
  zh: ["个人偏好", "新建记忆", "预览", "确认发布"],
  en: ["Preferences", "New memory", "Preview", "Confirm publication"],
  ja: ["個人設定", "メモリを作成", "プレビュー", "公開を確定"],
};
for (const [locale, [pref, add, preview, confirm]] of Object.entries(languages)) {
  for (const theme of ["moonshot", "anthropic"]) {
    for (const width of [320, 390, 768, 1280]) {
      test(`${locale} ${theme} ${width} 长名、Markdown 与完整预览不撑宽页面`, async (t) => {
        const db = memory([longName, ...names], [entry(1, "knowledge", markdownBody)]);
        const { page, panel, strip, dialog } = await openProject(t, db, { width, locale, theme });
        await row(panel, "条目-1").waitFor();
        assert.equal(await page.locator("html").getAttribute("data-theme"), theme);
        assert.equal(await page.evaluate(() => innerWidth), width);
        const prefBox = await tab(page, pref).boundingBox();
        const separator = await page
          .getByRole("tablist")
          .locator("[data-slot=separator]")
          .boundingBox();
        const area = await strip.boundingBox();
        assert.ok(
          prefBox.x + prefBox.width <= separator.x && separator.x < area.x && separator.height > 0,
        );
        assert.equal(prefBox.y + prefBox.height / 2, area.y + area.height / 2);
        const name = tab(page, longName);
        assert.ok(
          await name.evaluate((el) =>
            [...el.querySelectorAll("*")].some(
              (child) =>
                child.scrollWidth > child.clientWidth &&
                getComputedStyle(child).textOverflow === "ellipsis",
            ),
          ),
        );
        await visible(panel, longName);
        assert.deepEqual(readCalls(db, "GET"), []);
        await row(panel, "条目-1").click();
        const body = panel.locator("li .memory-body");
        await body.locator("h2").waitFor();
        assert.equal(await body.locator("h2").innerText(), "小节原文");
        assert.equal(await body.locator("strong").innerText(), "加粗原文");
        assert.equal(await body.locator("ul li").count(), 2);
        assert.ok((await body.innerText()).includes(longToken));
        assert.equal(await body.locator("script").count(), 0);
        assert.ok(!(await body.innerHTML()).includes("javascript:"));
        assert.equal(await panel.locator("li img").count(), 0);
        assert.equal(await page.evaluate(() => window.__xss ?? 0), 0);
        await fits(body);
        await fits(panel);
        await button(panel, add).click();
        await fill(dialog, { title: "说明", description: "范围", body: markdownBody });
        await fits(dialog);
        await button(dialog, preview).click();
        await button(dialog, confirm).waitFor();
        const full = dialog.locator("dd .memory-body").last();
        await full.locator("h2").waitFor();
        assert.equal(await full.locator("strong").innerText(), "加粗原文");
        assert.ok((await full.innerText()).includes(longToken));
        await fits(full);
        await fits(dialog);
        assert.equal(db.writes.length, 0);
      });
    }
  }
}

async function choose(panel, label) {
  const option = toggle(panel, label);
  await option.click();
  assert.equal(await option.getAttribute("aria-pressed"), "true");
}

// 让真实请求在浏览器中悬而未决；切换后允许其返回或由应用主动取消。
async function hold(db, page, op, action, result) {
  const gate = Promise.withResolvers();
  const [method, suffix = ""] = op.split(" ");
  db.intercept = async (call, next) => {
    if (call.op !== op) return next();
    delete db.intercept;
    const snapshot = structuredClone(result ?? next());
    await gate.promise;
    return snapshot;
  };
  const [pending] = await Promise.all([
    page.waitForRequest(
      (req) => req.method() === method && new URL(req.url()).pathname === prefix + suffix,
    ),
    action(),
  ]);
  return async () => {
    gate.resolve();
    const response = await pending.response();
    if (response) await response.finished();
    await page.evaluate(
      () => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
    );
    return response?.status() ?? pending.failure()?.errorText;
  };
}

test("临时查看偏好保留横纵位置、进行中筛选及展开行；版本变化时只读新目录", async (t) => {
  const selected = names[9];
  const tasks = Array.from({ length: 9 }, (_, i) => ({ ...entry(i, "task"), project: selected }));
  tasks[8].status = "done";
  const db = memory(names, tasks);
  db.preference = { ...db.preference, body: "全局约定", version: 4 };
  const { page, panel, strip } = await open(t, db);
  await tab(page, selected).click();
  await visible(panel, selected);
  await choose(panel, "任务记忆");
  await choose(panel, "进行中");
  await row(panel, "条目-0").click();
  await visible(panel, "正文-0");
  assert.deepEqual(readCalls(db, "GET /preference"), [{}]);
  assert.equal(await panel.locator("li").count(), 8);
  await visible(panel, "9 / 10 条");
  assert.equal(await panel.getByRole("progressbar").getAttribute("aria-valuenow"), "9");
  const before = await geometry(strip);
  assert.ok(before.scrollLeft > 0);
  const top = await panel.evaluate((el) => {
    const scroll = el.closest(".overflow-y-auto");
    scroll.scrollTop = 32;
    return scroll.scrollTop;
  });
  assert.ok(top > 0);
  const lists = readCalls(db, "GET /list");
  assert.deepEqual(lists.at(-1), {
    project: selected,
    kind: "task",
    status: "active",
    limit: "20",
  });
  await tab(page, "个人偏好").click();
  await visible(panel, "全局约定");
  assert.deepEqual((await geometry(strip)).selected, ["个人偏好"]);
  assert.equal((await geometry(strip)).scrollLeft, before.scrollLeft);
  assert.equal(
    await panel
      .locator("li, [aria-label=记忆类型], [aria-label=任务状态], [role=progressbar]")
      .count(),
    0,
  );
  assert.equal(await button(panel, "项目设置").count(), 0);
  await tab(page, selected).click();
  await visible(panel, "正文-0");
  assert.equal(await panel.evaluate((el) => el.closest(".overflow-y-auto").scrollTop), top);
  assert.equal((await geometry(strip)).scrollLeft, before.scrollLeft);
  assert.equal(await toggle(panel, "进行中").getAttribute("aria-pressed"), "true");
  assert.deepEqual(readCalls(db, "GET /list"), lists);
  assert.deepEqual(
    readCalls(db, "GET"),
    Array(2).fill({ project: selected, id: "opaque+0/=", expectedVersion: "10" }),
  );
  await tab(page, "个人偏好").click();
  await visible(panel, "全局约定");
  db.projects[9].version++;
  db.entries.shift();
  await tab(page, selected).click();
  await visible(panel, "项目版本已变化，已刷新目录并收起原正文。");
  await row(panel, "条目-1").waitFor();
  assert.equal(await panel.getByText("正文-0").count(), 0);
  assert.equal(readCalls(db, "GET").length, 2);
  await choose(panel, "进行中");
  await tab(page, names[10]).click();
  await visible(panel, "这里还没有记忆");
  assert.deepEqual(readCalls(db, "GET /list").at(-1), {
    project: names[10],
    kind: "task",
    limit: "20",
  });
});

test("偏好草稿离开、Esc 和取消都先询问；预览不持久化、不发写请求", async (t) => {
  const db = memory();
  const { page, panel, dialog } = await open(t, db, { width: 390 });
  const draft = "合成偏好草稿-秘密哨兵";
  await tab(page, "个人偏好").click();
  await button(panel, "设置偏好").click();
  await fill(panel, { body: draft });
  const warning = page.getByRole("alertdialog");
  for (const leave of [
    () => tab(page, "星河").click(),
    () => page.keyboard.press("Escape"),
    () => button(panel, "取消").click(),
  ]) {
    await leave();
    await button(warning, "继续编辑").click();
    await warning.waitFor({ state: "hidden" });
    assert.equal(await panel.locator("textarea").inputValue(), draft);
    assert.equal(await tab(page, "个人偏好").getAttribute("aria-selected"), "true");
  }
  await button(panel, "预览").click();
  await visible(panel, draft);
  assert.equal(await dialog.count(), 0);
  await button(page, "新建项目").first().click();
  await button(warning, "继续编辑").click();
  await visible(panel, draft);
  await tab(page, "星河").click();
  await button(warning, "放弃修改").click();
  await visible(panel, "星河");
  assert.equal(await page.getByText(draft).count(), 0);
  const storage = await page.evaluate(() =>
    JSON.stringify([localStorage, sessionStorage, location.href]),
  );
  assert.ok(!storage.includes(draft));
  assert.ok(!JSON.stringify(db.calls).includes(draft));
  assert.deepEqual(db.writes, []);
});

test("跨标签同号续期保留草稿，换号丢弃旧预览、目录和正文", async (t) => {
  const db = memory(["同名"], [entry(1)]);
  const second = memory(["同名"], [entry(2)]);
  second.user = { ...second.user, id: 78, email: "second@example.invalid" };
  const { page, panel, session } = await openProject(t, db);
  const other = await page.context().newPage();
  await other.route(origin + "/session", (route) =>
    route.fulfill({ contentType: "text/html", body: "<!doctype html>" }),
  );
  await other.goto(origin + "/session");
  async function change(token, account) {
    session.token = token;
    session.db = account;
    const verified = page.waitForResponse(origin + "/api/web/v1/user/current");
    await other.evaluate((token) => localStorage.setItem("access_token", token), token);
    const response = await verified;
    assert.equal(response.status(), 200);
    assert.equal((await response.json()).user.id, account.user.id);
  }
  await row(panel, "条目-1").click();
  await visible(panel, "正文-1");
  await tab(page, "个人偏好").click();
  await button(panel, "设置偏好").click();
  await fill(panel, { body: "甲的私有草稿" });
  await button(panel, "预览").click();
  await visible(panel, "甲的私有草稿");
  const late = await hold(
    db,
    page,
    "GET /preference",
    () => change("mock-renewal", db),
    failure("request_failed"),
  );
  await visible(panel, "甲的私有草稿");
  const previousCount = db.calls.length;
  await change("mock-second", second);
  await tab(page, "同名").click();
  await row(panel, "条目-2").click();
  await visible(panel, "正文-2");
  await late();
  assert.equal(await panel.getByRole("alert").count(), 0);
  assert.doesNotMatch(await panel.innerText(), /甲的私有草稿|条目-1|正文-1|mock@example/);
  await tab(page, "个人偏好").click();
  await button(panel, "设置偏好").click();
  assert.equal(await panel.locator("textarea").inputValue(), "");
  assert.match(await panel.innerText(), /second@example.invalid/);
  assert.deepEqual(db.writes, []);
  const denied = await other.evaluate(async (prefix) => {
    const results = [];
    for (const headers of [{}, { Authorization: "Bearer mock-renewal" }]) {
      for (const path of ["/api/web/v1/user/current", prefix + "/project/list"]) {
        const response = await fetch(path, { headers });
        results.push([response.status, (await response.text()).length]);
      }
    }
    return results;
  }, prefix);
  assert.deepEqual(denied, Array(4).fill([401, 0]));
  assert.equal(db.calls.length, previousCount);
  assert.deepEqual(readCalls(second, "GET"), [
    { project: "同名", id: "opaque+2/=", expectedVersion: "12" },
  ]);
  assert.deepEqual(readCalls(second, "GET /preference"), [{}, {}]);
  assert.deepEqual(second.writes, []);
});

test("A→B→A 不可取消的旧详情在新正文后成功送达并被读取，也不能覆盖新正文", async (t) => {
  const db = memory(["甲", "乙"], [entry(1)]);
  const { page, panel } = await openProject(t, db);
  // 只观察此页的 A 详情；记录请求层真正调用 Response.text() 读到的版本，不预读响应。
  await page.evaluate((prefix) => {
    const fetch = window.fetch.bind(window);
    window.detailReads = [];
    window.fetch = async (input, init) => {
      const url = new URL(input, location.href);
      if (
        url.pathname !== prefix ||
        url.searchParams.get("project") !== "甲" ||
        (init?.method ?? "GET") !== "GET"
      )
        return fetch(input, init);
      // 仅旧版本的传输忽略取消；保留业务代码持有的原 signal。
      const old = url.searchParams.get("expectedVersion") === "11";
      const response = await fetch(input, old ? { ...init, signal: undefined } : init);
      const read = response.text.bind(response);
      response.text = async () => {
        const text = await read();
        window.detailReads.push([response.status, JSON.parse(text).version, init.signal.aborted]);
        return text;
      };
      return response;
    };
  }, prefix);
  const release = await hold(db, page, "GET", () => row(panel, "条目-1").click());
  await tab(page, "乙").click();
  await visible(panel, "这里还没有记忆");
  db.entries[0] = { ...db.entries[0], version: 23, body: "新的正文" };
  await tab(page, "甲").click();
  await row(panel, "条目-1").click();
  await visible(panel, "新的正文");
  assert.deepEqual(await page.evaluate(() => window.detailReads), [[200, 23, false]]);
  assert.equal(await release(), 200, "旧 A 必须实际送达，取消不算成功");
  await page.waitForFunction(() => window.detailReads.length === 2);
  assert.deepEqual(await page.evaluate(() => window.detailReads), [
    [200, 23, false],
    [200, 11, true],
  ]);
  assert.equal(await panel.locator("li p").innerText(), "新的正文");
});

test("切换行取消前一个请求；旧详情和迟到的偏好错误不能回填", async (t) => {
  const db = memory(["甲", "乙"], [entry(1), entry(2)]);
  const { page, panel } = await openProject(t, db);
  const release = await hold(db, page, "GET", () => row(panel, "条目-1").click());
  await row(panel, "条目-2").click();
  await visible(panel, "正文-2");
  await tab(page, "乙").click();
  await visible(panel, "这里还没有记忆");
  db.entries[0] = { ...db.entries[0], version: 23, body: "新的正文" };
  await tab(page, "甲").click();
  await row(panel, "条目-1").click();
  await visible(panel, "新的正文");
  assert.equal(await release(), "net::ERR_ABORTED");
  assert.equal(await panel.getByText(/正文-[12]/).count(), 0);
  assert.equal(await panel.locator("li > [aria-expanded=true]").count(), 1);
  assert.ok(await panel.getByText("新的正文").isVisible());
  const late = await hold(
    db,
    page,
    "GET /preference",
    () => tab(page, "个人偏好").click(),
    failure("request_failed"),
  );
  await tab(page, "乙").click();
  await visible(panel, "这里还没有记忆");
  await late();
  assert.equal(await panel.getByRole("alert").count(), 0);
  assert.equal(await panel.getByText("新的正文").count(), 0);
});

test("同名重建先核对配额快照，冲突前后不混读条目；项目消失后必须重选", async (t) => {
  const db = memory(["甲", "乙"], [entry(1)]);
  const { page, panel } = await openProject(t, db);
  await row(panel, "条目-1").click();
  await visible(panel, "正文-1");
  db.projects[0].version = 9;
  db.entries = [{ project: "甲", ...entry(8, "experience") }];
  const release = await hold(db, page, "GET /quota", () => choose(panel, "工程经验"));
  assert.equal(await panel.locator("li").count(), 0);
  assert.equal(readCalls(db, "GET /list").length, 1);
  await release();
  await panel.getByRole("alert").filter({ hasText: "数据已变化" }).waitFor();
  assert.equal(readCalls(db, "GET /list").length, 1);
  assert.equal(readCalls(db, "GET").length, 1);
  await button(panel, "重试").click();
  await row(panel, "条目-8").click();
  await visible(panel, "正文-8");
  await tab(page, "个人偏好").click();
  await visible(panel, "所有项目共用");
  db.projects.shift();
  await tab(page, "甲").click();
  await panel.getByRole("alert").filter({ hasText: "项目不存在或已改名" }).waitFor();
  assert.equal(await tab(page, "甲").count(), 0);
  assert.equal(await panel.getByText("正文-8").count(), 0);
  assert.equal(await tab(page, "乙").getAttribute("aria-selected"), "false");
});

test("配额已返回后同名项目重建，旧快照下不能展示新目录或正文", async (t) => {
  const db = memory(["甲"]);
  db.intercept = ({ op }, next) => {
    if (op === "GET /list") {
      delete db.intercept;
      db.projects[0] = { ...db.projects[0], description: "重建后", version: 9 };
      db.entries = [{ project: "甲", ...entry(9) }];
    }
    return next();
  };
  const { page, panel } = await open(t, db);
  await tab(page, "甲").click();
  await panel.getByRole("alert").filter({ hasText: "数据已变化" }).waitFor();
  assert.equal(await panel.locator("li").count(), 0);
  assert.deepEqual(readCalls(db, "GET"), []);
  await button(panel, "重试").click();
  await visible(panel, "重建后");
  await row(panel, "条目-9").click();
  await visible(panel, "正文-9");
});

test("工程经验 50 条按游标逐页加载，第三页为第 41–50 条且没有更多", async (t) => {
  const db = memory(
    ["甲"],
    Array.from({ length: 50 }, (_, i) => entry(i + 1, "experience")),
  );
  const { panel } = await openProject(t, db);
  await choose(panel, "工程经验");
  const more = button(panel, "加载更多");
  await more.waitFor();
  assert.equal(await panel.locator("li").count(), 20);
  await more.click();
  await row(panel, "条目-40").waitFor();
  assert.equal(await panel.locator("li").count(), 40);
  await more.click();
  await row(panel, "条目-50").waitFor();
  assert.equal(await panel.locator("li").count(), 50);
  for (let i = 41; i <= 50; i++) await visible(panel, `条目-${i}`);
  assert.equal(await more.count(), 0);
  const pages = readCalls(db, "GET /list").filter((q) => q.kind === "experience");
  assert.equal(pages.length, 3);
  assert.notEqual(pages[1].cursor, pages[2].cursor);
});

test("记忆目录手动分页；无效游标保留行、首页重载，不重复追加同一 ID", async (t) => {
  const db = memory(
    names,
    Array.from({ length: 22 }, (_, i) => entry(i, "experience")),
  );
  const { page, panel } = await openProject(t, db);
  await choose(panel, "工程经验");
  const more = button(panel, "加载更多");
  await more.waitFor();
  const query = { project: names[0], kind: "experience", limit: "20" };
  const requests = () => readCalls(db, "GET /list").filter((q) => q.kind === "experience");
  assert.deepEqual(requests(), [query]);
  await visible(panel, "22 / 50 条");
  db.intercept = ({ query: q }, next) => (q.cursor ? failure("invalid_cursor") : next());
  await more.click();
  await panel.getByRole("alert").filter({ hasText: "目录游标已失效" }).waitFor();
  assert.equal(await panel.locator("li").count(), 20);
  db.intercept = ({ query: q }, next) => {
    const response = next();
    if (q.cursor) response.items.unshift(response.items[0]);
    return response;
  };
  await button(panel, "从第一页重载").click();
  await more.click();
  await row(panel, "条目-21").waitFor();
  const next = { ...query, cursor: "entries+/=20" };
  assert.deepEqual(requests(), [query, next, query, next]);
  assert.equal(await panel.locator("li").count(), 22);
  assert.equal(await more.count(), 0);
  assert.deepEqual(readCalls(db, "GET /project/list"), [{ limit: "20" }]);
  assert.deepEqual(readCalls(db, "GET"), []);
});

async function preview(scope, db, fields, confirm = "确认保存") {
  const count = db.writes.length;
  await fill(scope, fields);
  await button(scope, "预览").click();
  const submit = button(scope, confirm);
  await submit.waitFor();
  assert.match(await scope.innerText(), /mock@example.invalid \(#77\)/);
  assert.match(await scope.innerText(), /API Key/);
  assert.equal(db.writes.length, count);
  return submit;
}

async function publish(panel, dialog, db, fields) {
  await button(panel, "新建记忆").first().click();
  const submit = await preview(dialog, db, fields, "确认发布");
  const previewBody = dialog.locator("dd .memory-body").last();
  await previewBody.waitFor();
  assert.equal((await previewBody.innerText()).replace(/\n{2,}/g, "\n"), fields.body.trim());
  return submit;
}

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const fields = { title: "合成交接", description: "仅供测试", body: "中文👩‍💻\n第二行" };

test("无项目也能设置、修订、清空偏好；清空后必须使用新版本", async (t) => {
  const db = memory([]);
  const { page, panel, dialog } = await open(t, db, { width: 320 });
  assert.equal(await tab(page, "个人偏好").getAttribute("aria-selected"), "true");
  await visible(panel, "所有项目共用");
  assert.equal(await panel.locator("time").count(), 0);
  async function save(label, body, expectedVersion) {
    await button(panel, label).click();
    const submit = await preview(panel, db, { body });
    await visible(panel, "所有项目共用");
    assert.equal(await dialog.count(), 0);
    await submit.press("Enter");
    await button(panel, "编辑偏好").waitFor();
    await visible(panel, body);
    assert.deepEqual(db.writes.at(-1), {
      op: "PUT /preference",
      query: {},
      body: { body, expectedVersion },
    });
  }
  await save("设置偏好", "第一版", 0);
  await save("编辑偏好", "修订版", 1);
  await button(panel, "清空偏好").click();
  await panel.getByText(/个人偏好将清空，无法恢复/).waitFor();
  assert.equal(db.writes.length, 2);
  await button(panel, "清空偏好").click();
  await button(panel, "设置偏好").waitFor();
  await visible(panel, "版本 3");
  assert.equal(await panel.locator("time").count(), 0);
  assert.deepEqual(db.writes[2], { op: "DELETE /preference", query: { expectedVersion: "2" } });
  await save("设置偏好", "清空后重设", 3);
  assert.equal(db.writes.length, 4);
  assert.deepEqual(readCalls(db, "GET /project/list"), [{ limit: "20" }]);
});

test("从新建项目到发布三类、改名、修改、完成和重开、逐条与整项目删除", async (t) => {
  const db = memory([]);
  db.preference = { ...db.preference, version: 5, body: "独立偏好" };
  const { page, panel, dialog } = await open(t, db);
  const initial = "项目 A +/?";
  const renamed = "项目 B &新";
  await visible(panel, "独立偏好");
  assert.equal(await tab(page, "个人偏好").getAttribute("aria-selected"), "true");
  await button(page, "新建项目").first().click();
  const create = await preview(dialog, db, { name: initial, description: "说明" });
  await create.press("Enter");
  await visible(panel, initial);
  await visible(panel, "这里还没有记忆");
  assert.match(db.writes[0].body.requestId, uuid);
  assert.deepEqual(db.writes[0], {
    op: "POST /project",
    query: {},
    body: { name: initial, description: "说明", requestId: db.writes[0].body.requestId },
  });
  for (const [label, kind, version] of [
    ["项目知识", "knowledge", 7],
    ["任务记忆", "task", 8],
    ["工程经验", "experience", 9],
  ]) {
    if (kind !== "knowledge") await choose(panel, label);
    if (kind === "task") await choose(panel, "已完成");
    const draft = { ...fields, title: label + "交接" };
    const submit = await publish(panel, dialog, db, draft);
    await submit.click();
    await row(panel, draft.title).waitFor();
    const requestId = db.writes.at(-1).body.requestId;
    assert.match(requestId, uuid);
    assert.deepEqual(db.writes.at(-1), {
      op: "POST",
      query: { project: initial },
      body: { ...draft, kind, requestId, expectedProjectVersion: version },
    });
    if (kind === "task") {
      assert.equal(await toggle(panel, "全部").getAttribute("aria-pressed"), "true");
      assert.match(await row(panel, draft.title).innerText(), /进行中/);
    }
  }
  assert.equal(new Set(db.writes.map((w) => w.body.requestId)).size, 4);
  await button(panel, "项目设置").click();
  const rename = await preview(dialog, db, { name: renamed });
  await visible(dialog, initial);
  await visible(dialog, renamed);
  await rename.click();
  await visible(panel, renamed);
  await row(panel, "工程经验交接").waitFor();
  assert.equal(await tab(page, initial).count(), 0);
  assert.deepEqual(db.writes[4], {
    op: "PATCH /project",
    query: { name: initial },
    body: { expectedVersion: 10, newName: renamed },
  });
  await choose(panel, "任务记忆");
  for (const [filter, action, status, version] of [
    ["进行中", "标记完成", "done", 1],
    ["已完成", "重新开启", "active", 2],
  ]) {
    await choose(panel, filter);
    await row(panel, "任务记忆交接").click();
    const count = db.writes.length;
    await button(panel, action).click();
    await visible(dialog, "任务记忆交接");
    assert.match(await dialog.innerText(), /进行中 → 已完成|已完成 → 进行中/);
    assert.equal(db.writes.length, count);
    await button(dialog, action).click();
    await visible(panel, "没有符合条件的任务");
    await visible(panel, "1 / 10 条");
    assert.deepEqual(db.writes.at(-1), {
      op: "PATCH",
      query: { project: renamed, id: "opaque+2/=" },
      body: { status, expectedVersion: version },
    });
  }
  await choose(panel, "项目知识");
  await row(panel, "项目知识交接").click();
  await button(panel, "编辑").click();
  const edit = await preview(dialog, db, { body: "修订正文" });
  await visible(dialog, fields.body);
  await edit.click();
  await dialog.waitFor({ state: "hidden" });
  await row(panel, "项目知识交接").click();
  await visible(panel, "修订正文");
  assert.deepEqual(db.writes[7], {
    op: "PATCH",
    query: { project: renamed, id: "opaque+1/=" },
    body: { body: "修订正文", expectedVersion: 1 },
  });
  await button(panel, "删除").click();
  await dialog.getByText(/删除后无法恢复/).waitFor();
  assert.match(await dialog.innerText(), /项目 B &新 \/ 项目知识/);
  await visible(dialog, "项目知识交接");
  assert.equal(db.writes.length, 8);
  await button(dialog, "删除记忆").click();
  await visible(panel, "这里还没有记忆");
  await visible(panel, "0 / 20 条");
  assert.deepEqual(db.writes[8], {
    op: "DELETE",
    query: { project: renamed, id: "opaque+1/=", expectedVersion: "2" },
  });
  await button(panel, "项目设置").click();
  await button(dialog, "删除项目").click();
  const typed = dialog.locator("#memory-confirm-name");
  await typed.fill(renamed + " ");
  const remove = button(dialog, "删除项目");
  assert.ok(await remove.isDisabled());
  assert.equal(db.writes.length, 9);
  assert.deepEqual(
    await dialog
      .getByRole("progressbar")
      .evaluateAll((bars) => bars.map((bar) => bar.getAttribute("aria-valuenow"))),
    ["0", "1", "1"],
  );
  await typed.fill(renamed);
  await remove.click();
  await visible(panel, "还没有项目");
  assert.deepEqual(db.writes[9], {
    op: "DELETE /project",
    query: { name: renamed, expectedVersion: "15" },
  });
  await tab(page, "个人偏好").click();
  await visible(panel, "独立偏好");
  assert.equal(db.writes.length, 10);
});

test("预览返回修改后必须重新预览；Esc 或取消需确认放弃，不能偷发写请求", async (t) => {
  const db = memory(["甲", "乙"]);
  const { page, panel, dialog } = await openProject(t, db);
  await publish(panel, dialog, db, fields);
  await button(dialog, "返回修改").click();
  const body = dialog.locator("#memory-body");
  assert.equal(await body.inputValue(), fields.body);
  assert.equal(await button(dialog, "确认发布").count(), 0);
  await body.fill("重新编辑");
  await page.keyboard.press("Escape");
  const warning = page.getByRole("alertdialog");
  await button(warning, "继续编辑").press("Enter");
  await warning.waitFor({ state: "hidden" });
  assert.equal(await body.inputValue(), "重新编辑");
  await preview(dialog, db, {}, "确认发布");
  await visible(dialog, "重新编辑");
  await button(dialog, "取消").click();
  await button(warning, "放弃修改").click();
  await dialog.waitFor({ state: "hidden" });
  assert.equal(await tab(page, "甲").getAttribute("aria-selected"), "true");
  assert.deepEqual(db.writes, []);
});

test("满 20 条禁止新增但可编辑；组合表情、中文和换行按码点预检", async (t) => {
  const db = memory(
    ["甲"],
    Array.from({ length: 20 }, (_, i) => entry(i)),
  );
  const { panel, page, dialog } = await openProject(t, db);
  await visible(panel, "20 / 20 条");
  await button(panel, "新建记忆").click();
  await fill(dialog, fields);
  await button(dialog, "预览").click();
  await dialog
    .getByRole("alert")
    .filter({ hasText: /超出配额。 条 .*超出 1/ })
    .waitFor();
  assert.equal(await button(dialog, "确认发布").count(), 0);
  await button(dialog, "取消").click();
  await button(page.getByRole("alertdialog"), "放弃修改").click();
  await row(panel, "条目-0").click();
  await button(panel, "编辑").click();
  const prefix = "中👩‍💻\n";
  const perItem = limits.find((l) => l.kind === "knowledge").perItem;
  const body = prefix + "文".repeat(perItem - 2 - [...prefix].length);
  await fill(dialog, { title: "甲", description: "乙", body: body + "超" });
  await button(dialog, "预览").click();
  await dialog
    .getByRole("alert")
    .filter({ hasText: /单条字符数 .*超出 1/ })
    .waitFor();
  const submit = await preview(dialog, db, { body: " " + body + " " });
  assert.equal(db.writes.length, 0);
  await submit.click();
  await visible(panel, "已保存");
  assert.deepEqual(db.writes[0].body, {
    expectedVersion: 10,
    title: "甲",
    description: "乙",
    body,
  });
});

test("配额不可读时目录正文仍能查看，不能确认整项目删除", async (t) => {
  const db = memory(["甲"], [entry(1)]);
  db.intercept = ({ op }, next) => (op === "GET /quota" ? failure("request_failed") : next());
  const { panel, dialog } = await openProject(t, db);
  await row(panel, "条目-1").click();
  await visible(panel, "正文-1");
  assert.equal(await panel.getByRole("progressbar").count(), 0);
  await button(panel, "项目设置").click();
  await button(dialog, "删除项目").click();
  await dialog.getByRole("alert").waitFor();
  assert.equal(await button(dialog, "删除项目").count(), 0);
  assert.deepEqual(db.writes, []);
});

test("第二页条目 HTTP 200 版本冲突保留草稿，按 ID 重读、编辑、预览后只提交改过的字段", async (t) => {
  const db = memory(
    ["甲"],
    Array.from({ length: 21 }, (_, i) => entry(i + 1, "experience")),
  );
  const { panel, dialog, page } = await openProject(t, db);
  await choose(panel, "工程经验");
  await button(panel, "加载更多").click();
  await row(panel, "条目-21").click();
  await button(panel, "编辑").click();
  const submit = await preview(dialog, db, { title: "条目-21 ", body: "我的改动" });
  db.intercept = ({ op }, next) => {
    if (op !== "PATCH") return next();
    delete db.intercept;
    db.projects[0].version++;
    Object.assign(db.entries.at(-1), { title: "并发改名", version: 32, body: "其他窗口改动" });
    return failure("version_conflict");
  };
  await submit.click();
  await dialog.getByRole("alert").filter({ hasText: "数据已变化" }).waitFor();
  await visible(dialog, "我的改动");
  assert.doesNotMatch(await page.locator("body").innerText(), /不可展示的原始错误/);
  assert.equal(await submit.count(), 0);
  const pages = readCalls(db, "GET /list");
  await button(dialog, "核对现状").click();
  await visible(dialog, "其他窗口改动");
  assert.deepEqual(readCalls(db, "GET /list"), pages);
  assert.deepEqual(readCalls(db, "GET"), [
    { project: "甲", id: "opaque+21/=", expectedVersion: "31" },
    { project: "甲", id: "opaque+21/=", expectedVersion: "0" },
  ]);
  await button(dialog, "按当前版本重新编辑").click();
  assert.equal(await dialog.locator("#memory-title").inputValue(), "并发改名");
  assert.equal(await dialog.locator("#memory-body").inputValue(), "我的改动");
  assert.equal(await submit.count(), 0);
  await preview(dialog, db, {});
  assert.equal(db.writes.length, 1);
  await submit.click();
  await button(panel, "加载更多").click();
  await row(panel, "并发改名").click();
  await visible(panel, "我的改动");
  assert.deepEqual(
    db.writes.map((w) => w.body),
    [
      { body: "我的改动", expectedVersion: 31 },
      { body: "我的改动", expectedVersion: 32 },
    ],
  );
});

for (const [state, type] of [
  ["created", "project"],
  ["created", "memory"],
  ["renamed", "project"],
  ["deleted", "memory"],
  ["absent", "memory"],
]) {
  test(`${type} 创建响应超时后先核对 ${state} 回执，只有 absent 可用原 UUID 二次确认`, async (t) => {
    const db = memory();
    const { page, panel, dialog } = await openProject(t, db);
    await visible(panel, "星河");
    const project = type === "project" ? "新项目 +&" : "星河";
    let submit;
    if (type === "project") {
      await button(page, "新建项目").click();
      submit = await preview(dialog, db, { name: project, description: "创建时" });
    } else {
      submit = await publish(panel, dialog, db, fields);
    }
    let receipt = { state };
    db.intercept = ({ op }, next) => {
      if (op.startsWith("POST") && db.writes.length === 1) {
        if (state === "created") {
          const { id, name, version } = next();
          receipt = { state, id: id ?? name, version };
          if (type === "project") db.projects[0].description = "创建后已被修改";
          else Object.assign(db.entries[0], { title: "创建后已被修改", version: 2 });
          db.projects[0].version++;
        }
        return "timeout";
      }
      if (op === "GET /creation") {
        if (state === "absent" && readCalls(db, op).length === 1) return failure("request_failed");
        return receipt;
      }
      return next();
    };
    await submit.click();
    if (state === "created") {
      await visible(panel, "创建后已被修改");
      assert.deepEqual(readCalls(db, "GET /project").at(-1), { name: project });
    } else if (state === "absent") {
      await dialog.getByText(/请再次核对回执/).waitFor();
      assert.equal(await submit.count(), 0);
      assert.equal(db.writes.length, 1);
      await button(dialog, "核对现状").click();
      await dialog.getByText(/未查到创建记录/).waitFor();
      assert.equal(db.writes.length, 1);
      assert.equal(await button(dialog, "返回修改").count(), 0);
      await submit.click();
      await row(panel, fields.title).waitFor();
      assert.deepEqual(db.writes[1], db.writes[0]);
    } else {
      await dialog.getByText(/此操作已停止/).waitFor();
      assert.equal(await submit.count(), 0);
      assert.equal(await button(dialog, "核对现状").count(), 0);
    }
    const { requestId } = db.writes[0].body;
    assert.match(requestId, uuid);
    const times = state === "absent" ? 2 : 1;
    assert.deepEqual(
      readCalls(db, "GET /creation"),
      Array(times).fill({ type, project, requestId }),
    );
    assert.equal(db.writes.length, times);
    assert.equal(new Set(db.writes.map((w) => w.body.requestId)).size, 1);
  });
}

test("发布返回空对象时保留原稿与 UUID，仅核对创建回执", async (t) => {
  const db = memory();
  const { panel, dialog } = await openProject(t, db);
  const submit = await publish(panel, dialog, db, fields);
  db.intercept = ({ op }, next) => {
    if (op === "POST") return {};
    if (op === "GET /creation") return failure("request_failed");
    return next();
  };
  await submit.click();
  await dialog.getByText(/请再次核对回执/).waitFor();
  await visible(dialog, fields.body);
  assert.equal(await submit.count(), 0);
  const { requestId } = db.writes[0].body;
  assert.match(requestId, uuid);
  assert.deepEqual(readCalls(db, "GET /creation"), [{ type: "memory", project: "星河", requestId }]);
  assert.equal(db.writes.length, 1);
});

test("absent 回执后发现同名项目已重建，不得重投旧草稿", async (t) => {
  const db = memory();
  const { panel, dialog } = await openProject(t, db);
  const submit = await publish(panel, dialog, db, fields);
  db.intercept = ({ op }, next) => {
    if (op === "POST") return "timeout";
    if (op === "GET /creation") {
      db.projects[0].version = 16;
      return { state: "absent" };
    }
    return next();
  };
  await submit.click();
  await dialog.getByText(/此操作已停止/).waitFor();
  await visible(dialog, fields.body);
  assert.equal(await submit.count(), 0);
  assert.equal(db.writes.length, 1);
  assert.equal(db.writes[0].body.expectedProjectVersion, 1);
});

test("双击发布只写一次，写后目录失败只允许重读原项目和工程经验", async (t) => {
  const db = memory(["甲", "乙"]);
  const { page, panel, dialog } = await open(t, db);
  await tab(page, "乙").click();
  await choose(panel, "工程经验");
  const submit = await publish(panel, dialog, db, fields);
  const release = await hold(db, page, "POST", () => submit.dblclick());
  assert.equal(db.writes.length, 1);
  assert.ok(await button(dialog, "处理中...").isDisabled());
  assert.ok(await button(dialog, "取消").isDisabled());
  db.intercept = ({ op }, next) => {
    if (op !== "GET /list") return next();
    delete db.intercept;
    return failure("request_failed");
  };
  await release();
  const notice = panel.getByRole("status").filter({ hasText: "已保存，刷新失败" });
  await notice.waitFor();
  assert.equal(db.writes.length, 1);
  await button(notice, "重试").click();
  await row(panel, fields.title).waitFor();
  await visible(panel, "已保存");
  assert.deepEqual(
    readCalls(db, "GET /list").slice(-2),
    Array(2).fill({ project: "乙", kind: "experience", limit: "20" }),
  );
  assert.equal(db.writes.length, 1);
  assert.deepEqual(readCalls(db, "GET /creation"), []);
});

test("偏好更新超时只读当前版本，不重放写入；项目目录失败也可进入偏好", async (t) => {
  const db = memory();
  db.intercept = ({ op }, next) => {
    if (op === "GET /project/list") return failure("request_failed");
    if (op === "PUT /preference") {
      next();
      return "timeout";
    }
    return next();
  };
  const { page, panel } = await open(t, db);
  await page.getByRole("alert").filter({ hasText: "请求失败" }).waitFor();
  await tab(page, "个人偏好").click();
  await button(panel, "设置偏好").click();
  const submit = await preview(panel, db, { body: "已提交偏好" });
  await submit.click();
  await visible(panel, "当前内容");
  await visible(panel, "版本 1");
  assert.equal(await submit.count(), 0);
  assert.equal(db.writes.length, 1);
  assert.deepEqual(
    db.calls.slice(-2).map((call) => call.op),
    ["PUT /preference", "GET /preference"],
  );
});

test("首次默认个人偏好并渲染 Markdown，刷新后恢复最后打开的页签", async (t) => {
  const db = memory(["星河", "乙项目"], [entry(1)]);
  db.preference = {
    ...db.preference,
    body: "## 全局偏好标题\n\n- **偏好要点**\n- 第二项",
    version: 3,
  };
  const { page, panel } = await open(t, db);
  await panel.getByRole("heading", { name: "全局偏好标题", exact: true }).waitFor();
  assert.equal(await tab(page, "个人偏好").getAttribute("aria-selected"), "true");
  assert.equal(await panel.locator("ul li").count(), 2);
  assert.equal(await panel.locator("ul li strong").count(), 1);
  assert.equal(readCalls(db, "GET /project").length, 0);
  assert.equal(readCalls(db, "GET /list").length, 0);

  await tab(page, "乙项目").click();
  await panel.getByRole("heading", { name: "乙项目", exact: true }).waitFor();
  await page.reload();
  await panel.getByRole("heading", { name: "乙项目", exact: true }).waitFor();
  assert.equal(await tab(page, "乙项目").getAttribute("aria-selected"), "true");
  assert.equal(await tab(page, "个人偏好").getAttribute("aria-selected"), "false");

  await tab(page, "个人偏好").click();
  await panel.getByRole("heading", { name: "全局偏好标题", exact: true }).waitFor();
  await page.reload();
  await panel.getByRole("heading", { name: "全局偏好标题", exact: true }).waitFor();
  assert.equal(await tab(page, "个人偏好").getAttribute("aria-selected"), "true");
});

test("记忆正文 Markdown 渲染清理危险内容；上次项目删除后回落个人偏好", async (t) => {
  const md = [
    "## 经验标题",
    "",
    "**关键结论** 与 `inline-code`",
    "",
    "- 步骤一",
    "- 步骤二",
    "",
    "| 列A | 列B |",
    "| --- | --- |",
    "| 1 | 2 |",
    "",
    "<script>window.__pwn=1</script>",
    "[危险](javascript:window.__pwn=2)",
  ].join("\n");
  const db = memory(["甲", "乙"], [entry(1, "knowledge", md)]);
  db.entries.push({ project: "乙", ...entry(2, "knowledge", md) });
  const { page, panel } = await openProject(t, db, { project: "乙" });
  await row(panel, "条目-2").click();
  const body = panel.locator("li .memory-body");
  await body.locator("h2").waitFor();
  assert.equal(await body.locator("strong").innerText(), "关键结论");
  assert.equal(await body.locator("p code").innerText(), "inline-code");
  assert.equal(await body.locator("ul li").count(), 2);
  assert.equal(await body.locator("table").count(), 1);
  assert.equal(await body.locator("script").count(), 0);
  assert.ok(!(await body.innerHTML()).includes("javascript:"));
  assert.equal(await page.evaluate(() => window.__pwn ?? 0), 0);

  db.projects = db.projects.filter((p) => p.name !== "乙");
  db.entries = db.entries.filter((e) => e.project !== "乙");
  await page.reload();
  await visible(panel, "所有项目共用");
  assert.equal(await tab(page, "个人偏好").getAttribute("aria-selected"), "true");
  assert.equal(await panel.getByRole("alert").count(), 0);
  assert.equal(await tab(page, "乙").count(), 0);
});
