// 基于 web/out 的真实页面，所有请求仅进入本地受控响应。
const assert = require("node:assert/strict");
const { existsSync } = require("node:fs");
const { createServer } = require("node:http");
const path = require("node:path");
const { test } = require("node:test");
const { background, refresh, launchBrowser } = require("./chromium.cjs");

const root = path.resolve(__dirname, "../../../web/out");
const routePath = "agent/connections/";
const sseEvent = (event, taskId, seq) => `data: ${JSON.stringify({ ...event, taskId, seq })}\n\n`;
const storageKey = "aris.agent.selection.v1.8";
const time = "2026-12-23T06:20:16Z";
const target = {
  machineId: "1".repeat(64),
  harness: "codex",
  workspaceId: "2".repeat(64),
  sessionId: "3".repeat(64),
};
const second = "4".repeat(64);
const capabilities = ["send", "rename", "archive", "history"];
const scrollRoot = "[data-slot=message-scroller-viewport]";
const transcript = "[data-slot=message-scroller-item]";
const title = "修复流式重连";
const longTitle = "审查登录流程" + "与会话恢复".repeat(18);
const longName = "Linux-" + "build-server-".repeat(7);
const messages = [
  "网页关掉再打开，为什么回复中间会少一段？",
  "重连后，页面只收新消息，漏掉了关页期间已经生成的内容。\n\n我会让它先按上次收到的序号补齐缺口，再显示新回复。",
  "如果换一台设备打开呢？",
  "新设备也能接上原来的任务，不需要重新提问。\n\n- **同一页面断网**　从上次收到的序号继续。\n- **换设备或重新打开**　先恢复提问和已有回复，再接收后续内容。",
].map((text, i) => ({
  messageId: "native" + i,
  role: i % 2 ? "assistant" : "user",
  text,
  createdAt: new Date(Date.parse(time) + 64000 * i).toISOString(),
}));

function fixture() {
  const { machineId, workspaceId, sessionId } = target;
  const session = {
    workspaceId,
    sessionId,
    title,
    capabilities,
    busy: false,
    updatedAt: time,
  };
  const sessions = [
    session,
    { ...session, sessionId: second, title: longTitle },
    ...Array.from({ length: 16 }, (_, i) => ({
      ...session,
      sessionId: (i + 100).toString(16).padStart(64, "0"),
      title: "Project " + i,
    })),
  ];
  const machine = {
    machineId,
    name: "MacBook Pro",
    online: true,
    lastSeenAt: time,
    os: "darwin",
    arch: "arm64",
    version: "1.0",
    activeTasks: [],
    harnesses: ["codex", "pi"].map((harness) => ({
      harness,
      version: "1",
      status: "ready",
      capabilities: [...capabilities, "create"],
      catalogId: harness,
      parts: 1,
      sessionCount: sessions.length,
      workspaceCount: 1,
    })),
  };
  const calls = [],
    posts = [];
  const state = {
    machine,
    calls,
    posts,
    history: messages,
    before: null,
    machines: [
      machine,
      { ...machine, name: longName, machineId: "5".repeat(64), os:"linux",distro:"ubuntu",version:"v0.180.0-alpha.5.1" },
      { ...machine, name: "Offline", machineId: "6".repeat(64), online: false },
    ],
    sessions,
    respond(key, req, url) {
      if (!key.startsWith("agent/")) return;
      calls.push(url.pathname + url.search);
      const id = url.searchParams.get("id");
      if (key === "agent/machine/list") return { json: { machines: state.machines } };
      if (key === "agent/catalog")
        return {
          json: {
            catalogId: url.searchParams.get("catalogId"),
            ...(state.models && { modelSelection: true, models: state.models }),
            part: 0,
            parts: 1,
            workspaces: [{ workspaceId, path: "~/code/aris-proxy-api", available: true }],
            sessions,
          },
        };
      if (key === "agent/task/latest") return { json: { task: state.latest ?? null } };
      if (key === "agent/task" && req.method() === "POST") {
        const input = req.postDataJSON();
        posts.push(input);
        const { text, before, ...task } = input;
        return {
          json: {
            task: {
              ...task,
              createdAt: time,
              updatedAt: time,
              state: "queued",
              lastSeq: 0,
            },
          },
        };
      }
      if (key === "agent/task/stream") {
        const input = posts.find((p) => p.taskId === id);
        if (input?.action === "history") {
          const list = input.before
            ? state.older
            : input.sessionId === second
              ? [messages[1]]
              : state.history;
          return {
            contentType: "text/event-stream",
            body: [
              {
                type: "history",
                messages: list,
                before: input.before ? null : state.before,
              },
              { type: "done", sessionId: input.sessionId },
            ]
              .map((e, i) => sseEvent(e, id, i + 1))
              .join(""),
          };
        }
      }
      throw new Error("未预期的 Agent 请求 " + req.method() + " " + url);
    },
  };
  return state;
}

async function open(
  t,
  browser,
  data,
  {
    width = 1440,
    locale = "zh",
    theme = "anthropic",
    role = "user",
    selection = null,
    origin = "http://localhost:3012",
    view = routePath,
  } = {},
) {
  const touch = width < 768;
  const stored = { locale, theme, access_token: "mock-local" };
  if (selection) stored[storageKey] = JSON.stringify(selection);
  const context = await browser.newContext({
    locale,
    viewport: { width, height: touch ? 844 : 900 },
    hasTouch: touch,
    isMobile: touch,
    reducedMotion: "reduce",
    storageState: {
      cookies: [],
      origins: [
        {
          origin,
          localStorage: Object.entries(stored).map(([name, value]) => ({
            name,
            value,
          })),
        },
      ],
    },
  });
  const page = await context.newPage();
  page.setDefaultTimeout(5000);
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  t.after(async () => {
    await context.close();
    assert.deepEqual(errors, []);
  });
  await context.route("**/*", async (route) => {
    const req = route.request();
    const url = new URL(req.url());
    if (url.origin !== origin) return route.abort();
    if (url.pathname.startsWith("/web/")) {
      const file = url.pathname.slice(5) + (url.pathname.endsWith("/") ? "index.html" : "");
      return route.fulfill({ path: path.join(root, file) });
    }
    const key = url.pathname.split("/v1/").pop();
    if (key === "agent/live/stream") return route.fulfill({status:404,body:""}); // 旧版服务回退；真实流由 TestAgentBrowserLive 验证。
    if (key === "user/current" && data.user) return route.fulfill(await data.user(req));
    if (key === "user/current")
      return route.fulfill({
        json: {
          user: {
            id: 8,
            name: "Aris Demo",
            email: "local@example.org",
            permission: role,
          },
        },
      });
    if (key === "demo/config")
      return route.fulfill({
        json: { config: { loginEnabled: true, modules: [] } },
      });
    try {
      const result = await data.respond(key, req, url);
      if (result === "stream") return route.continue();
      return route.fulfill(result ?? { json: {} });
    } catch (error) {
      errors.push(error.message);
      return route.abort();
    }
  });
  const response = await page.goto(origin + "/web/" + view);
  assert.equal(response.status(), 200);
  return page;
}
async function shot(page, name) {
  if (process.env.AGENT_SCREENSHOTS)
    await page.screenshot({
      animations: "disabled",
      path: path.join(process.env.AGENT_SCREENSHOTS, name + ".png"),
    });
}
const current = (page) => page.evaluate((key) => JSON.parse(localStorage.getItem(key)), storageKey);
const trigger = (page, name) => page.locator('[data-level="' + name + '"]');
const closePanel = (page) => page.locator("[data-panel]").waitFor({ state: "hidden" });
async function scrollTo(root, top) {
  await root.evaluate(
    (el, top) =>
      new Promise((resolve) => {
        el.addEventListener("scroll", () => resolve(), { once: true });
        el.scrollTop = top;
      }),
    top,
  );
}
async function choose(page, name, label) {
  await trigger(page, name).click();
  await page
    .locator("[data-panel=" + name + "] [data-choice]")
    .filter({ hasText: label })
    .click();
  await closePanel(page);
}

test("跨标签换账号不依赖已有选择，同账号续期保留草稿", async (t) => {
  const browser = await launchBrowser();
  t.after(() => browser.close());
  const data = fixture();
  const checked = [];
  const calls = [];
  const gate = Promise.withResolvers();
  const respond = data.respond;
  data.respond = (key, req, url) => {
    if (key.startsWith("agent/")) calls.push(req.headers().authorization);
    return respond(key, req, url);
  };
  data.user = async (req) => {
    const auth = req.headers().authorization;
    checked.push(auth);
    if (auth === "Bearer next") await gate.promise;
    const id = auth === "Bearer mock-local" ? 8 : 9;
    return { json: { user: { id, name: "user-" + id, permission: "user" } } };
  };
  const page = await open(t, browser, data);
  const other = await page.context().newPage();
  await other.route("**/*", (route) => route.fulfill({ body: "<html></html>" }));
  await other.goto(new URL("/other", page.url()).href);
  const switchToken = (token) =>
    other.evaluate((token) => {
      localStorage.setItem("access_token", token);
      localStorage.setItem("refresh_token", token + "-refresh");
    }, token);
  await page.getByText("user-8", { exact: true }).waitFor();
  await trigger(page, "device").waitFor();
  assert.equal(await current(page), null);
  await background(page, true);
  const verifying = page.waitForRequest("**/user/current");
  await switchToken("next");
  await verifying;
  await background(page, false);
  await trigger(page, "device").waitFor({ state: "hidden" });
  assert.ok(!calls.includes("Bearer next"));
  gate.resolve();
  await page.getByText("user-9", { exact: true }).waitFor();
  await choose(page, "device", "MacBook Pro");
  await choose(page, "harness", "Codex");
  await choose(page, "session", title);
  await page.locator(transcript).nth(3).waitFor();
  await page.locator("textarea").fill("下一条草稿");
  const ready = page.waitForResponse(
    (response) =>
      response.url().endsWith("/agent/machine/list") &&
      response.request().headers().authorization === "Bearer rotated",
  );
  await switchToken("rotated");
  await ready;
  await page.waitForFunction(() => document.querySelector("textarea")?.value === "下一条草稿");
  assert.equal(await current(page), null);
  const nextKey = "aris.agent.selection.v1.9";
  assert.equal(
    await page.evaluate((key) => JSON.parse(localStorage.getItem(key)).sessionId, nextKey),
    target.sessionId,
  );
  assert.deepEqual(checked, ["Bearer mock-local", "Bearer next", "Bearer rotated"]);
  await page.reload();
  await page.locator(transcript).nth(3).waitFor();
  assert.equal(await current(page), null);
  assert.equal(calls.at(-1), "Bearer rotated");
  await other.evaluate(() => localStorage.clear());
  await page.waitForURL("**/login/");
  assert.equal(await page.locator("[data-level]").count(), 0);
});

test("同账号续期保留两个连接页各自的会话和草稿", async (t) => {
  const browser = await launchBrowser();
  t.after(() => browser.close());
  const page = await open(t, browser, fixture(), {
    selection: { ...target, taskId: null },
  });
  await page.locator(transcript).nth(3).waitFor();
  await page.locator("textarea").fill("第一份草稿");
  const other = await page.context().newPage();
  other.setDefaultTimeout(5000);
  await other.goto(page.url());
  await other.locator(transcript).nth(3).waitFor();
  await choose(other, "session", longTitle);
  await other.locator("textarea").fill("第二份草稿");
  assert.equal((await current(page)).sessionId, second);

  const reloaded = page.waitForResponse(
    (r) =>
      r.url().includes("/agent/task/latest?") &&
      r.request().headers().authorization === "Bearer renewed",
  );
  await other.evaluate(() => {
    localStorage.setItem("access_token", "renewed");
    localStorage.setItem("refresh_token", "renewed-refresh");
  });
  assert.equal(new URL((await reloaded).url()).searchParams.get("sessionId"), target.sessionId);
  await page.locator(transcript).nth(3).waitFor();
  assert.equal(await page.locator("textarea").inputValue(), "第一份草稿");
  assert.equal(await other.locator("textarea").inputValue(), "第二份草稿");
  assert.ok((await trigger(other, "session").textContent()).includes(longTitle));
});

test("会话列表收起时收到新增提示，后台换版保留当前草稿与焦点", async (t) => {
  const browser = await launchBrowser();
  t.after(() => browser.close());
  const data = fixture();
  const selection = { ...target, taskId: null };
  const page = await open(t, browser, data, { selection });
  const draft = page.locator("textarea");
  await page.getByText("已是最新消息", { exact: true }).waitFor();
  await draft.fill("待补充的草稿");
  const next = { ...data.sessions[0], sessionId: "7".repeat(64), title: "从终端创建" };
  data.sessions.push(next);
  data.machine.harnesses[0].catalogId = "updated";
  const gate = Promise.withResolvers();
  const respond = data.respond;
  data.respond = async (key, ...args) => {
    if (key === "agent/catalog") await gate.promise;
    return respond(key, ...args);
  };
  const loading = page.waitForRequest("**/agent/catalog?*");
  await refresh(page);
  await loading;
  const send = page.getByRole("button", { name: "发送", exact: true });
  await send.and(page.locator(":disabled")).waitFor();
  assert.ok(await draft.evaluate((el) => el === document.activeElement));
  gate.resolve();
  await page.locator("[data-level=session][data-unread]").waitFor();
  assert.deepEqual(await current(page), selection);
  assert.equal(await draft.inputValue(), "待补充的草稿");
  assert.ok(await draft.evaluate((el) => el === document.activeElement));
  await choose(page, "session", next.title);
  await page.locator("[data-level=session][data-unread]").waitFor({ state: "detached" });
  await choose(page, "session", title);
  assert.equal(await draft.inputValue(), "待补充的草稿");
});

test("缺少模型时只在可操作的会话要求确认", async (t) => {
  const browser = await launchBrowser();
  t.after(() => browser.close());
  const data = fixture();
  data.models = [{ key: "plain", name: "Plain", efforts: [] }];
  data.sessions[0].busy = true;
  const page = await open(t, browser, data, { selection: { ...target, taskId: null } });
  const prompt = page.getByText(/无法确认此会话的模型/);
  await page.getByText("已是最新消息", { exact: true }).waitFor();
  assert.ok(await trigger(page, "model").isDisabled());
  assert.equal(await prompt.count(), 0);
  await page.getByText("此会话正在执行任务", { exact: true }).waitFor();
  await choose(page, "session", "Project 0");
  await prompt.waitFor();
  await page.locator("textarea").fill("续聊");
  const send = page.getByRole("button", { name: "发送", exact: true });
  assert.ok(await send.isDisabled());
  await choose(page, "model", "跟随本机");
  assert.equal(await prompt.count(), 0);
  assert.ok(await send.isEnabled());
});

test("DSH 未连接时可以选择工具，但不能发起任务", async (t) => {
  const browser = await launchBrowser();
  t.after(() => browser.close());
  const data = fixture();
  data.machine.harnesses.push({ harness: "dsh", status: "missing", capabilities: [] });
  const page = await open(t, browser, data);
  await choose(page, "device", "MacBook Pro");
  await choose(page, "harness", "DSH");
  assert.ok(await page.locator("textarea").isDisabled());
  assert.ok((await trigger(page, "harness").textContent()).includes("DSH"));
  assert.deepEqual(data.posts, []);
});

test("旧设备不显示 DSH，支持的设备按原生 ID 区分同名会话的读写权限", async (t) => {
  const browser = await launchBrowser();
  t.after(() => browser.close());
  const data = fixture();
  data.machine.harnesses = [
    ...data.machine.harnesses,
    {
      ...data.machine.harnesses[0],
      harness: "dsh",
      version: "0.4.0-rc.2",
      catalogId: "dsh",
      capabilities: ["create", "history", "send"],
      sessionCount: 2,
    },
  ];
  data.sessions.splice(2);
  data.sessions[0].capabilities = ["history", "send"];
  Object.assign(data.sessions[1], { title, capabilities: ["history"] });
  const respond = data.respond;
  data.respond = (key, req, url) => {
    if (key === "agent/task/stream") {
      const id = url.searchParams.get("id");
      if (data.posts.some((p) => p.taskId === id && p.action === "send"))
        return {
          contentType: "text/event-stream",
          body: sseEvent({ type: "error", reason: "approval_required" }, id, 1),
        };
    }
    return respond(key, req, url);
  };
  const page = await open(t, browser, data, { width: 390 });
  await choose(page, "device", longName);
  await trigger(page, "harness").click();
  const tools = page.locator("[data-panel=harness]");
  await tools.getByRole("button", { name: /^Pi / }).waitFor();
  assert.equal(await tools.getByRole("button", { name: /^DSH / }).count(), 0);
  await page.keyboard.press("Escape");
  await closePanel(page);
  await choose(page, "device", "MacBook Pro");
  await choose(page, "harness", "DSH");
  const input = page.locator("textarea");
  for (const id of [second, target.sessionId]) {
    await trigger(page, "session").click();
    const row = page
      .locator("[data-session-row]")
      .filter({ hasText: id.slice(0, 8) });
    await row.getByText(title, { exact: true }).waitFor();
    assert.equal(await row.getByRole("button").count(), 1);
    await row.locator("[data-choice]").click();
    await closePanel(page);
    await page.getByText("已是最新消息", { exact: true }).waitFor();
    assert.deepEqual(await current(page), {
      ...target,
      harness: "dsh",
      sessionId: id,
      taskId: null,
    });
    assert.ok(
      (await trigger(page, "session").innerText()).includes(id.slice(0, 8)),
    );
    assert.equal(await input.isDisabled(), id === second);
    assert.equal(await trigger(page, "model").count(), 0);
  }
  const reply = page.locator(transcript).last();
  assert.match(
    await reply.locator("[data-slot=message-header]").innerText(),
    /DSH\s*·/,
  );
  assert.equal(
    await reply.locator("[data-slot=message-avatar] title").textContent(),
    "DeepSeek",
  );
  await page.reload();
  await page.locator(transcript).nth(3).waitFor();
  await page.getByText("已是最新消息", { exact: true }).waitFor();
  await input.fill("继续检查");
  await page.getByRole("button", { name: "发送", exact: true }).click();
  await page
    .getByText("请在本机确认工具权限", { exact: true })
    .first()
    .waitFor();
  const sent = data.posts.filter((post) => post.action !== "history");
  assert.equal(sent.length, 1);
  const { taskId, ...message } = sent[0];
  assert.ok(taskId);
  assert.deepEqual(message, {
    ...target,
    harness: "dsh",
    action: "send",
    text: "继续检查",
  });
});

test("Pi 新会话一次展开选模，支持切回跟随设备", async (t) => {
  const browser = await launchBrowser();
  t.after(() => browser.close());
  const data = fixture();
  data.models = [{ key: "plain", name: "Plain", efforts: [] }];
  const page = await open(t, browser, data, {
    locale: "en",
    theme: "moonshot",
    selection: { ...target, harness: "pi", sessionId: null, taskId: null },
  });
  const model = trigger(page, "model");
  const panel = page.locator("[data-panel=model]");
  const current = panel.locator('[data-choice][aria-current="true"]');
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.locator("[data-level=model][data-glass-anchor]").waitFor();
  await model.click();
  await page.waitForFunction(() => {
    const popup = document.querySelector("[data-panel=model][data-glass-popup]");
    const list = popup?.querySelector("[data-glass-list]");
    return list && getComputedStyle(list).opacity === "1" && popup.querySelector("canvas")?.width > 0;
  });
  await shot(page, "model-glass");
  assert.equal(await panel.locator("[data-choice]").count(), 2);
  assert.equal(await current.innerText(), "Follow device");
  await panel.getByText("Plain", { exact: true }).click();
  await closePanel(page);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.locator("[data-level=model][data-glass-anchor]").waitFor({ state: "detached" });
  await model.press("Enter");
  assert.equal(await current.innerText(), "Plain");
  await panel.locator("[data-choice-search]:focus").waitFor();
  await page.keyboard.press("Enter");
  await closePanel(page);
  assert.equal(await model.innerText(), "Follow device");
  await page.locator("[data-level=model]:focus").waitFor();
  assert.deepEqual(data.posts, []);
});

test("选模和长工具结果适应触屏及键盘", async (t) => {
  const browser = await launchBrowser();
  t.after(() => browser.close());
  for (const [width, locale, theme] of [
    [320, "ja", "moonshot"],
    [390, "zh", "anthropic"],
    [768, "en", "moonshot"],
    [1280, "en", "anthropic"],
  ]) {
    await t.test([width, locale, theme].join(" "), async (t) => {
      const data = fixture();
      data.models = ["east", "west"].map((provider) => ({
        key: provider, name: longName, provider, efforts: ["low", "medium", "high"], defaultEffort: "medium",
      }));
      Object.assign(data.sessions[0], { modelKey: "east", effort: "low" });
      const output = "token=visible " + "一行很长的工具输出\n".repeat(25_000) + "末尾";
      const input = "echo --token visible " + "长参数".repeat(3_000);
      const tool = {
        id: "result", type: "tool", name: "commandExecution", callId: "one", phase: "finished",
        input, output,
      };
      data.history = [{ messageId: "reply", role: "assistant", createdAt: time, parts: [tool] }];
      const page = await open(t, browser, data, { width, locale, theme, selection: { ...target, taskId: null } });
      const use = (el) => width < 768 ? el.tap() : el.click();
      const model = trigger(page, "model");
      await page.locator("[data-level=model]:enabled").waitFor();
      await use(model);
      const panel = page.locator("[data-panel=model]");
      const slider = panel.locator("input[type=range]");
      await panel.waitFor();
      assert.equal(await panel.locator("[data-choice]").count(), 3);
      assert.match(await panel.locator('[aria-current="true"]').innerText(), /east$/);
      const search = panel.locator("[data-choice-search]");
      await search.fill("west");
      const option = panel.locator("[data-choice]");
      assert.equal(await option.count(), 1);
      assert.ok(await option.evaluate((el) => el.scrollWidth <= el.clientWidth + 1));
      if (width < 768) await option.tap();
      else await search.press("Enter");
      await panel.locator('input[aria-valuetext="low"]').waitFor({ state: "attached" });
      await slider.press("End");
      await panel.locator('input[aria-valuetext="high"]').waitFor({ state: "attached" });
      await use(panel.locator("button[aria-label]"));
      await panel.locator('input[aria-valuetext="medium"]').waitFor({ state: "attached" });
      const rect = await panel.boundingBox();
      assert.ok(rect.x >= 0 && rect.x + rect.width <= width);
      await page.keyboard.press("Escape");
      await closePanel(page);
      assert.match(await model.getAttribute("aria-label"), /west · medium$/);
      await use(page.locator(scrollRoot).getByText(tool.name, { exact: true }));
      const detail = page.locator("[data-slot=tool-io]:visible");
      await detail.waitFor();
      const text = await detail.textContent();
      assert.ok(text.includes(input) && text.includes(output));
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
      assert.deepEqual(data.posts.map((p) => p.action), ["history"]);
      assert.deepEqual(await current(page), { ...target, taskId: null });
    });
  }
});

test("agent connections layout", async (t) => {
  assert.ok(
    existsSync(path.join(root, routePath, "index.html")),
    "静态导出缺少 /web/agent/connections/",
  );
  const browser = await launchBrowser();
  t.after(() => browser.close());
  for (const role of ["demo", "pending"]) {
    await t.test(role + " 无权触发 Agent 请求", async (t) => {
      const data = fixture();
      const page = await open(t, browser, data, {
        role,
        selection: { ...target, taskId: null },
      });
      await page.getByText(role === "demo" ? "拒绝访问" : "待审批", { exact: true }).waitFor();
      assert.equal(await page.locator("[data-level]").count(), 0);
      assert.deepEqual(data.calls, []);
    });
  }
  await t.test("无设备时展示本机操作指引", async (t) => {
    const data = fixture();
    data.machines = [];
    const page = await open(t, browser, data, { width: 320 });
    await page.getByText("aris agent stop", { exact: true }).waitFor();
    await page.getByText("aris agent start", { exact: true }).waitFor();
    await page.getByText(/自动连接 DSH/).waitFor();
    assert.equal(await page.getByText(/--dsh|dsh-aris-bridge/).count(), 0);
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 320);
  });
  await t.test("上次的设备已移除时提供重新接入指引，拉取失败时保留重试", async (t) => {
    const data = fixture();
    data.machines = [];
    const respond = data.respond;
    let failed = true;
    data.respond = (key, ...args) =>
      key === "agent/machine/list" && failed
        ? { json: { error: { code: 10009, message: "设备列表暂不可用" } } }
        : respond(key, ...args);
    const page = await open(t, browser, data, { selection: { ...target, taskId: null } });
    await page.getByText("无法获取设备列表", { exact: true }).waitFor();
    assert.equal(await page.getByText("aris agent stop").count(), 0);
    failed = false;
    await page.locator("footer").getByRole("button", { name: "刷新" }).click();
    await page.getByText("aris agent stop", { exact: true }).waitFor();
    assert.deepEqual(data.posts, []);
  });
  await t.test("只读设备无回放时不误报空会话", async (t) => {
    const data = fixture();
    data.machine.online = false;
    const page = await open(t, browser, data, { selection: { ...target, taskId: null } });
    await page.getByText(/暂无可回放的消息/).waitFor();
    assert.ok(await page.locator("textarea").isDisabled());
    assert.deepEqual(data.posts, []);
  });
  await t.test("Pi 先选目录，首问受理后绑定会话并核对本机记录", async (t) => {
    const data = fixture();
    const nextId = "7".repeat(64);
    const respond = data.respond;
    data.respond = (key, req, url) => {
      const input = data.posts[0];
      if (key === "agent/task/stream" && input?.taskId === url.searchParams.get("id")) {
        const user = { messageId: "hello", role: "user", text: input.text, createdAt: time };
        const assistant = {
          messageId: "answer",
          role: "assistant",
          text: "已连接",
          createdAt: time,
        };
        data.history = [user, assistant];
        data.sessions.push({ ...data.sessions[0], sessionId: nextId, title: "Pi 工作区" });
        data.machine.harnesses[1].catalogId = "updated";
        return {
          contentType: "text/event-stream",
          body: [
            { type: "user", messageId: user.messageId, createdAt: time, text: user.text },
            { type: "bound", sessionId: nextId, title: "Pi 工作区" },
            { type: "delta", messageId: assistant.messageId, text: assistant.text },
            { type: "done", sessionId: nextId },
          ]
            .map((event, i) => sseEvent(event, input.taskId, i + 1))
            .join(""),
        };
      }
      return respond(key, req, url);
    };
    const page = await open(t, browser, data);
    await choose(page, "device", "MacBook Pro");
    await choose(page, "harness", "Pi");
    await trigger(page, "session").click();
    await page.locator('[data-panel=session] button[aria-label*="/aris-proxy-api"]').click();
    await closePanel(page);
    assert.deepEqual(data.posts, []);
    await page.locator("textarea").fill("第一次连接");
    await page.locator("textarea").press("Enter");
    await page.getByText("已是最新消息", { exact: true }).waitFor();
    assert.deepEqual(
      data.posts.map((p) => [p.harness, p.action, p.sessionId]),
      [
        ["pi", "create", undefined],
        ["pi", "history", nextId],
      ],
    );
    assert.equal(await page.locator(transcript).count(), 2);
    assert.equal((await current(page)).sessionId, nextId);
    assert.equal(await page.locator("header h2").textContent(), "Pi 工作区");
    assert.match(await page.locator("[data-slot=message-header]").innerText(), /Pi\s*·/);
  });
  await t.test("消息不足一屏时自动补读历史，游标耗尽后停止", async (t) => {
    const data = fixture();
    data.history = messages.slice(2);
    data.older = messages.slice(0, 2);
    data.before = "earlier";
    const page = await open(t, browser, data, {
      width: 390,
      selection: { ...target, taskId: null },
    });
    await page.locator(transcript).nth(3).waitFor();
    await page.getByText("已是最新消息", { exact: true }).waitFor();
    assert.deepEqual(data.posts.map((input) => input.before), [undefined, "earlier"]);
  });
  for (const short of [true, false]) {
    await t.test(
      short ? "短页补读失败可手动重试" : "触顶失败保留当前窗口，离开再回到顶部才重试",
      async (t) => {
        const data = fixture();
        data.history = Array.from({ length: short ? 1 : 12 }, (_, i) => ({
          ...messages[i % 4],
          messageId: "old" + i,
        }));
        data.older = [messages[0]];
        data.before = "earlier";
        const respond = data.respond;
        data.respond = (key, req, url) => {
          const result = respond(key, req, url);
          if (key === "agent/task/stream" && data.posts.length === 2)
            return {
              contentType: "text/event-stream",
              body: sseEvent({ type: "error", reason: "native_error" }, url.searchParams.get("id"), 1),
            };
          return result;
        };
        const page = await open(t, browser, data, {
          width: short ? 390 : 1440,
          selection: { ...target, taskId: null },
        });
        const root = page.locator(scrollRoot);
        if (!short) {
          await page.getByText("已是最新消息", { exact: true }).waitFor();
          await root.evaluate((el) => (el.scrollTop = 0));
        }
        await page
          .locator("footer")
          .getByText(/本机工具执行失败/)
          .waitFor();
        await root.evaluate((el) => el.dispatchEvent(new Event("scroll")));
        assert.equal(await page.locator(transcript).count(), data.history.length);
        assert.equal(data.posts.length, 2);
        const retry = root.getByRole("button", { name: "重试" });
        if (short) await retry.tap();
        else {
          assert.equal(await retry.count(), 0);
          await scrollTo(root, 100);
          await root.evaluate((el) => (el.scrollTop = 0));
        }
        await page.locator(transcript).nth(data.history.length).waitFor();
        await page
          .locator("footer")
          .getByText(/本机工具执行失败/)
          .waitFor({ state: "hidden" });
        assert.deepEqual(
          data.posts.map((input) => input.before),
          [undefined, "earlier", "earlier"],
        );
      },
    );
  }
  await t.test("向上滚动几像素也能在前插后保持原消息位置", async (t) => {
    const data = fixture();
    data.history = Array.from({ length: 10 }, (_, i) => ({
      ...messages[i % 4],
      messageId: "old" + i,
    }));
    data.older = messages;
    data.before = "earlier";
    const page = await open(t, browser, data, { selection: { ...target, taskId: null } });
    const root = page.locator(scrollRoot);
    await page.getByText("已是最新消息", { exact: true }).waitFor();
    await page.evaluate(() => document.fonts.ready);
    const overflow = await root.evaluate((el) => el.scrollHeight - el.clientHeight);
    await page.setViewportSize({ width: 1440, height: 900 + overflow - 4 });
    await page.waitForFunction((s) => document.querySelector(s).scrollTop === 4, scrollRoot);
    const first = page.locator(transcript).first();
    const y = (await first.boundingBox()).y + 4;
    await root.evaluate((el) => (el.scrollTop = 0));
    await page.locator(transcript).nth(13).waitFor();
    // 等待前插消息从预估高度切换到实际布局，覆盖校准引起的滚动事件。
    await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
    assert.ok(Math.abs((await page.locator(transcript).nth(4).boundingBox()).y - y) <= 1);
  });
  await t.test("滚到顶部只请求一次，前插消息保留阅读位置和提问定位", async (t) => {
    const data = fixture();
    const gate = Promise.withResolvers();
    const respond = data.respond;
    data.respond = async (key, ...args) => {
      const result = respond(key, ...args);
      if (key === "agent/task/stream" && data.posts.at(-1)?.before) await gate.promise;
      return result;
    };
    data.history = Array.from({ length: 24 }, (_, i) => ({
      ...messages[i % 4],
      text: "原消息 " + i,
      messageId: "old" + i,
    }));
    data.before = "earlier";
    data.older = Array.from({ length: 22 }, (_, i) => ({
      ...messages[i % 4],
      text: "更早消息 " + i,
      messageId: "earlier" + i,
    }));
    const page = await open(t, browser, data, {
      selection: { ...target, taskId: null },
    });
    const root = page.locator(scrollRoot);
    await page.locator(transcript).nth(23).waitFor();
    await page.waitForFunction((selector) => {
      const el = document.querySelector(selector);
      return el.scrollTop > 1000 && el.scrollHeight - el.scrollTop - el.clientHeight <= 1;
    }, scrollRoot);
    assert.equal(data.posts.length, 1);
    await root.evaluate((el) => (el.scrollTop = 0));
    const item = page.locator(transcript).first();
    const original = await item.getAttribute("data-message-index");
    assert.ok(original);
    await root.locator('[role="status"]').first().waitFor();
    assert.equal(await page.getByRole("button", { name: "加载更早的消息" }).count(), 0);
    await root.evaluate((el) => el.dispatchEvent(new Event("scroll")));
    // 用户在等待上一页时仍可继续向下阅读，以响应到达前的位置为准。
    await scrollTo(root, 60);
    const y = (await item.boundingBox()).y;
    gate.resolve();
    await page.locator(transcript).nth(45).waitFor();
    const first = page.locator('[data-message-index="' + original + '"]');
    assert.deepEqual(data.posts.map((input) => input.before), [undefined, "earlier"]);
    await page.waitForFunction(
      ({ id, y }) =>
        Math.abs(
          document.querySelector('[data-message-index="' + id + '"]').getBoundingClientRect().y - y,
        ) <= 1,
      { id: original, y },
    );
    assert.ok((await first.innerText()).includes("原消息 0"));
    await page.getByRole("navigation", { name: "用户提问" }).getByRole("button").first().click();
    await page.locator("[data-question-target]").filter({ hasText: "更早消息 0" }).waitFor();
    assert.ok(await root.evaluate((el) => el.scrollTop < 20));
  });
  await t.test("跨屏重建保留阅读位置和输入焦点，不重复跳转旧提问", async (t) => {
    const data = fixture();
    data.history = Array.from({ length: 28 }, (_, i) => ({
      ...messages[i % 4],
      messageId: "m" + i,
    }));
    const page = await open(t, browser, data, {
      width: 800,
      selection: { ...target, taskId: null },
    });
    const root = page.locator(scrollRoot);
    const reading = page.locator(transcript).nth(14);
    const input = page.locator("textarea");
    await page.getByRole("navigation", { name: "用户提问" }).getByRole("button").first().click();
    await page.locator("[data-question-target]:focus").waitFor();
    async function resize(width) {
      const old = await root.elementHandle();
      await page.setViewportSize({ width, height: 900 });
      await page.waitForFunction((node) => !node.isConnected, old);
      await root.waitFor();
      assert.ok(await input.evaluate((el) => el === document.activeElement), "保留输入焦点");
    }
    const offset = () =>
      reading.evaluate(
        (el, selector) =>
          el.getBoundingClientRect().y - el.closest(selector).getBoundingClientRect().y,
        scrollRoot,
      );
    await reading.scrollIntoViewIfNeeded();
    await root.evaluate(
      (el, delta) =>
        new Promise((resolve) => {
          el.addEventListener("scroll", () => resolve(), { once: true });
          el.scrollTop += delta;
        }),
      (await offset()) - 10,
    );
    await input.focus();
    const before = await offset();
    assert.ok(Math.abs(before - 10) <= 1, "当前消息已定位在阅读区顶部附近");
    await resize(750);
    const after = await offset();
    assert.ok(Math.abs(after - before) <= 1, JSON.stringify({ before, after }));
    const atEnd = (selector) => {
      const el = document.querySelector(selector);
      return el.scrollHeight - el.clientHeight - el.scrollTop <= 1;
    };
    await page.locator("[data-slot=message-scroller-button][data-direction=end]").click();
    await page.waitForFunction(atEnd, scrollRoot);
    await input.focus();
    await resize(800);
    await page.waitForFunction(atEnd, scrollRoot);
  });
  await t.test("跨前后台只从连续序号续读，离线冻结且重开拒读，上滚不抢位置，上线从零回放，退出清空定位", async (t) => {
    const data = fixture();
    const taskId = "30656afc-b279-4c85-b372-2ece91cb2d7b";
    const task = {
      ...target,
      taskId,
      action: "send",
      createdAt: time,
      updatedAt: time,
      state: "running",
      lastSeq: 3,
    };
    const history = Array.from({ length: 14 }, (_, i) => ({
      ...messages[i % 4],
      messageId: "m" + i,
    }));
    const question = "重连为什么会丢消息？";
    const answer = "重连时跳过了离线期间的消息。";
    const events = [
      { type: "history", messages: history, before: null },
      { type: "user", messageId: "u", text: question, createdAt: time },
      { type: "delta", messageId: "a", text: "重连时" },
      { type: "delta", messageId: "a", text: "跳过了离线期间的消息。" },
      { type: "done", sessionId: target.sessionId },
    ].map((e, i) => sseEvent(e, taskId, i + 1));
    const after = [];
    // 保持第一次 HTTP 读取挂起，服务端进度已前进时，前台必须主动撤销这个读者。
    const server = createServer((req, res) => {
      const url = new URL(req.url, "http://localhost");
      after.push(url.searchParams.get("after"));
      res.writeHead(200, { "Content-Type": "text/event-stream" });
      res.write(events.slice(Number(after.at(-1)), task.lastSeq).join(""));
      if (task.lastSeq === 5) res.end();
    });
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    t.after(() => {
      server.closeAllConnections();
      server.close();
    });
    data.machine.activeTasks = [task];
    const offlineRequests = [];
    let readback = Promise.withResolvers();
    const respond = data.respond;
    data.respond = (key, req, url) => {
      if (!data.machine.online && key.startsWith("agent/") && key !== "agent/machine/list")
        offlineRequests.push(key);
      if (url.searchParams.get("id") === taskId) {
        if (key === "agent/task/stream") return "stream";
        if (key === "agent/task") return { json: { task } };
      }
      // 先检查 delta 回放本身，避免随后返回的同文历史把漏帧遮住。
      if (key === "agent/task/stream") return readback.promise.then(() => respond(key, req, url));
      return respond(key, req, url);
    };
    const page = await open(t, browser, data, {
      selection: { ...target, taskId },
      origin: "http://127.0.0.1:" + server.address().port,
    });
    const root = page.locator(scrollRoot);
    await root.getByText("重连时", { exact: true }).waitFor();
    await root.evaluate((el) => (el.scrollTop = 0));
    await page
      .locator("[data-slot=message-scroller-button][data-direction=end][data-active=true]")
      .waitFor();
    await background(page, true);
    data.machine.activeTasks = [];
    data.machine.online = false;
    data.latest = Object.assign(task, { state: "succeeded", lastSeq: 5 });
    data.history = [
      ...history,
      { ...messages[0], messageId: "u", text: question },
      { ...messages[1], messageId: "a", text: answer },
    ];
    await background(page, false);
    await page.getByText(/设备离线，上次在线时间/).waitFor();
    assert.ok(await page.locator("textarea").isDisabled());
    assert.ok(await root.getByText("重连时", { exact: true }).isVisible());
    assert.equal(await root.getByText(answer, { exact: true }).count(), 0);
    assert.deepEqual(after, ["0"]);
    assert.deepEqual(offlineRequests, []);
    assert.deepEqual(data.posts, []);
    data.machine.online = true;
    await refresh(page);
    await root.getByText(answer, { exact: true }).waitFor();
    assert.ok(await root.evaluate((el) => el.scrollTop < 2));
    readback.resolve();
    await page.getByText("已是最新消息", { exact: true }).waitFor();
    assert.ok(await root.evaluate((el) => el.scrollTop < 2));
    assert.deepEqual(after, ["0", "3"]);
    assert.deepEqual(data.posts.map((p) => p.action), ["history"]);
    data.machine.online = false;
    await page.reload();
    await page.getByText("设备离线，暂无可回放的消息。请重新连接设备。").waitFor();
    assert.equal(await root.locator(transcript).count(), 0);
    assert.deepEqual(offlineRequests, []);
    assert.deepEqual(after, ["0", "3"]);
    assert.deepEqual(await current(page), { ...target, taskId });
    readback = Promise.withResolvers();
    data.machine.online = true;
    await refresh(page);
    await root.getByText(answer, { exact: true }).waitFor();
    assert.equal(await root.getByText(question, { exact: true }).count(), 1);
    readback.resolve();
    await page.getByText("已是最新消息", { exact: true }).waitFor();
    assert.equal(await root.getByText(question, { exact: true }).count(), 1);
    assert.deepEqual(after, ["0", "3", "0"]);
    assert.deepEqual(await current(page), { ...target, taskId });
    assert.deepEqual(data.posts.map((p) => p.action), ["history", "history"]);
    await page.goto(new URL("/web/profile/", page.url()).href);
    await page.getByRole("button", { name: "账户菜单" }).click();
    await page.getByRole("button", { name: "退出登录" }).click();
    await page.waitForFunction((key) => !localStorage.getItem(key), storageKey);
  });
  await t.test("分享页和会话详情保持模型头像并从头阅读", async (t) => {
    const list = Array.from({ length: 14 }, (_, id) => ({
      id,
      messageIndex: id,
      modelId: "gpt-4o",
      createdAt: time,
      message: { role: "assistant", content: "内容 " + id },
    }));
    const data = {
      respond: (key) => ({
        json: key.endsWith("/metadata")
          ? {
              session: {
                id: 1,
                createdAt: time,
                updatedAt: time,
                messageCount: list.length,
                toolCount: 0,
              },
            }
          : { messages: list, pageInfo: { total: list.length }, questions: [] },
      }),
    };
    const page = await open(t, browser, data, { view: "share/?id=s" });
    for (const view of ["share", "sessions/detail"]) {
      if (view !== "share") await page.goto(new URL("/web/sessions/detail/?id=1", page.url()).href);
      await page.locator(transcript).nth(13).waitFor();
      assert.equal(
        await page.locator("[data-slot=message-avatar] title").first().textContent(),
        "OpenAI",
      );
      assert.equal(await page.locator(scrollRoot).evaluate((el) => el.scrollTop), 0);
    }
  });
  for (const width of [1440, 320, 390, 768, 1024, 1280]) {
    for (const [locale, label] of [
      ["zh", "智能体连接"],
      ["en", "Agent Connections"],
      ["ja", "エージェント接続"],
    ]) {
      for (const theme of ["anthropic", "moonshot"]) {
        await t.test([width, locale, theme].join(" "), async (t) => {
          const data = fixture();
          const page = await open(t, browser, data, {
            width,
            locale,
            theme,
            role: theme === "anthropic" ? "user" : "admin",
          });
          const heading = page.getByRole("heading", {
            name: label,
            exact: true,
            level: 1,
          });
          await heading.waitFor();
          await heading.evaluate((el) =>
            Promise.all(el.getAnimations().map((animation) => animation.finished)),
          );
          const header = page.locator("header:has(h1)");
          assert.equal(await header.locator("button,[data-slot=badge],svg").count(), 0);
          assert.deepEqual(
            await heading.evaluate((el) => [
              Math.round(
                el.getBoundingClientRect().x - el.closest("header").getBoundingClientRect().x,
              ),
              parseFloat(getComputedStyle(el).fontSize),
              document.documentElement.dataset.theme,
              document.documentElement.dataset.motionTier,
            ]),
            [width >= 1024 ? 40 : width >= 768 ? 32 : 16, width >= 768 ? 30 : 24, theme, "still"],
          );
          const composer = page.locator("[data-slot=input-group]:has(textarea)");
          async function measure() {
            return composer.evaluate((el) => {
              const { x, width, height } = el.getBoundingClientRect();
              return [x, width, height, document.documentElement.scrollWidth];
            });
          }
          const rects = { empty: await measure() };
          if (width === 1440 && locale === "zh") {
            await page.locator('a[href="/web/agent/connections/"]').waitFor();
            await page.keyboard.press("Control+k");
            const palette = page.getByRole("dialog");
            await palette.getByRole("combobox").fill("agent/connections");
            await palette.getByText(label, { exact: true }).waitFor();
            await page.keyboard.press("Escape");
            await palette.waitFor({ state: "hidden" });
          }
          await choose(page, "device", "MacBook Pro");
          assert.ok(await trigger(page, "session").isDisabled());
          await choose(page, "harness", "Codex");
          await choose(page, "session", title);
          await page.locator(transcript).nth(3).waitFor();
          assert.equal(
            await heading.evaluate((el) => getComputedStyle(el).opacity),
            "1",
            "切换会话不应让页标题消失",
          );
          assert.equal(await header.locator("h2").innerText(), title);
          // 手机贴底后屏外条目会按 content-visibility 跳过渲染，检查最后一条可见回复。
          const lastAnswer = page.locator(transcript).last();
          const author = lastAnswer.locator("[data-slot=message-header]");
          await author.waitFor();
          assert.match(await author.textContent(), /Codex\s*·\s*\d/);
          assert.equal(
            await lastAnswer.locator("[data-slot=message-avatar] title").textContent(),
            "Codex",
          );
          assert.equal(await header.locator("button:visible").count(), width < 768 ? 1 : 0);
          rects.short = await measure();
          if (locale === "zh" && [390, 1440].includes(width)) await shot(page, width + "-" + theme);
          // 只替换显示文字，不改变真实选择、工具枚举或请求参数。
          const labels = page.locator("[data-level] .truncate");
          const originals = await labels.evaluateAll((nodes) => nodes.map((n) => n.textContent));
          const replace = (values) =>
            labels.evaluateAll(
              (nodes, values) =>
                nodes.map((node, i) => {
                  node.firstChild.nodeValue = values[i];
                  return (
                    node.clientWidth > 0 &&
                    node.scrollWidth > node.clientWidth &&
                    getComputedStyle(node).textOverflow === "ellipsis"
                  );
                }),
              values,
            );
          assert.deepEqual(await replace([longName, "Codex".repeat(20), longTitle]), [
            true,
            true,
            true,
          ]);
          rects.long = await measure();
          if (locale === "zh" && [390, 1440].includes(width))
            await shot(page, width + "-" + theme + "-long");
          await replace(originals);
          assert.deepEqual(await current(page), { ...target, taskId: null });
          await choose(page, "session", longTitle);
          await page.locator(transcript).first().waitFor();
          assert.equal(await page.locator(transcript).count(), 1);
          assert.equal(await header.locator("h2").textContent(), longTitle);
          assert.equal(await header.locator("button:visible").count(), 0);
          rects.switched = await measure();
          for (const r of Object.values(rects)) {
            assert.ok(
              r[3] <= width && r.slice(0, 3).every((n, i) => Math.abs(n - rects.short[i]) <= 1),
              JSON.stringify(rects),
            );
          }
          if (width === 768 || width === 1440)
            assert.equal(rects.short[1], width === 768 ? 416 : 720);
          if (locale === "zh") t.diagnostic(JSON.stringify(rects));
        });
      }
    }
  }
  await t.test("触屏长名、离线禁选、菜单记忆和行管理隔离", async (t) => {
    const data = fixture();
    data.machine.harnesses[0].version = "0.180.0-alpha.5.1";
    data.machine.harnesses[1].version = "1.6.1";
    const page = await open(t, browser, data, {
      width: 320,
      selection: { ...target, taskId: null },
    });
    await page.locator(transcript).nth(3).waitFor();
    const input = page.locator("textarea");
    await input.fill("草稿");
    await input.evaluate((el) =>
      el.dispatchEvent(
        new KeyboardEvent("keydown", {
          key: "Enter",
          isComposing: true,
          bubbles: true,
        }),
      ),
    );
    await input.press("Shift+Enter");
    assert.equal(await input.inputValue(), "草稿\n");
    const search = page.locator("[data-choice-search]");
    async function checkCorners(item, system) {
      const body = await item.locator("svg.lucide-laptop, svg.lucide-server").boundingBox();
      const badge = await item.getByRole("img", { name: system }).locator("svg").boundingBox();
      const dot = await item.locator("span.rounded-full[aria-hidden]").boundingBox();
      assert.ok(body && badge && dot && badge.width > 0 && badge.width <= 10);
      const x = badge.x + badge.width / 2;
      assert.equal(x, dot.x + dot.width / 2);
      assert.ok(x >= body.x + body.width * 0.75 && x < body.x + body.width);
      const top = badge.y + badge.height / 2;
      const bottom = dot.y + dot.height / 2;
      assert.ok(top >= body.y && top <= body.y + body.height / 4);
      assert.ok(bottom >= body.y + body.height * 0.75 && bottom < body.y + body.height);
      assert.ok(badge.y + badge.height < dot.y);
    }
    const device = trigger(page, "device");
    await checkCorners(device, "macOS");
    await device.tap();
    await search.waitFor();
    assert.ok(!(await search.evaluate((el) => el === document.activeElement)));
    const long = page.locator("[data-choice]").filter({ hasText: longName });
    assert.match(await long.innerText(),/Ubuntu.*Aris Agent v0.180.0-alpha.5.1/s);
    await checkCorners(long, "Ubuntu");
    await shot(page,"device-versions");
    assert.ok(
      await long.evaluate((el) => el.offsetHeight > 44 && el.scrollWidth <= el.clientWidth + 1),
    );
    await search.fill("offline");
    await search.press("Enter");
    assert.ok(await page.locator("[data-choice]").isDisabled());
    await search.press("Escape");
    await closePanel(page);
    await trigger(page, "harness").tap();
    for (const [name, version] of [["Codex", "0.180.0-alpha.5.1"], ["Pi", "1.6.1"]]) {
      const tool = page.locator("[data-panel=harness] [data-choice]").filter({ hasText: name });
      await tool.getByText(version, { exact: true }).waitFor();
      assert.ok(await tool.evaluate((el) => el.scrollWidth <= el.clientWidth + 1));
    }
    await shot(page, "harness-versions");
    await page.locator("[data-panel=harness] [data-choice-search]").fill("1.6.1");
    const result = page.locator("[data-panel=harness] [data-choice]");
    await result.filter({ hasText: "Codex" }).waitFor({ state: "detached" });
    assert.match(await result.innerText(), /Pi/);
    await page.keyboard.press("Escape");
    await closePanel(page);
    await trigger(page, "session").tap();
    const panel = page.locator("[data-panel=session]");
    await panel.waitFor();
    const list = panel.locator(".overflow-y-auto");
    await list.evaluate(
      (el) =>
        new Promise((resolve) => {
          el.addEventListener("scroll", () => resolve(), { once: true });
          el.scrollTop = 200;
        }),
    );
    await page.keyboard.press("Escape");
    await closePanel(page);
    await trigger(page, "session").tap();
    assert.equal(await list.evaluate((el) => el.scrollTop), 200);
    await search.fill("审查");
    const more = panel.locator("[aria-haspopup=menu]");
    async function action(i) {
      await more.tap();
      await page.locator("[data-slot=dropdown-menu-item]").nth(i).tap();
    }
    await action(0);
    const editor = panel.locator("input:not([data-choice-search])");
    assert.equal(await editor.inputValue(), longTitle);
    await editor.fill("取消修改");
    await editor.press("Escape");
    const dialog = page.getByRole("alertdialog");
    for (const cancel of ["Escape", "button"]) {
      await action(1);
      await dialog.waitFor();
      await page.locator("[data-slot=dropdown-menu-content]").waitFor({ state: "hidden" });
      assert.ok((await dialog.innerText()).includes(longTitle));
      const dismiss = dialog.getByRole("button", { name: "取消" });
      if (cancel === "Escape") await dismiss.press("Escape");
      else await dismiss.tap();
      await dialog.waitFor({ state: "hidden" });
    }
    assert.equal(await input.inputValue(), "草稿\n");
    assert.deepEqual(await current(page), { ...target, taskId: null });
    assert.deepEqual(
      data.posts.map((p) => p.action),
      ["history"],
    );
    for (const online of [false, true]) {
      await background(page, true);
      data.machine.online = online;
      await background(page, false);
      await page
        .locator(online ? "[data-level=session]:enabled" : "[data-level=session]:disabled")
        .waitFor();
      await closePanel(page);
    }
    assert.equal(await input.inputValue(), "草稿\n");
  });
});
