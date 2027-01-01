// 复用 test/e2e/web_glass 的 Chrome、Playwright 和静态构建环境。所有请求都由本地拦截。
const assert = require("node:assert/strict");
const path = require("node:path");
const { test } = require("node:test");
const { chromium } = require("playwright");

const origin = "http://localhost:3012";
const root = path.resolve(__dirname, "../../../web/out");

test("演示账号只播放本地任务，切换概览才请求指标", async (t) => {
  const browser = await chromium.launch({ channel: "chrome", headless: true });
  t.after(() => browser.close());
  for (const theme of ["anthropic", "moonshot"]) {
    const page = await browser.newPage({
      viewport: { width: 1360, height: 900 },
      locale: "zh-CN",
      reducedMotion: "reduce",
      hasTouch: true,
    });
    const errors = [];
    const calls = [];
    page.on("pageerror", (err) => errors.push(err.message));
    page.setDefaultTimeout(8000);
    await page.route("**/*", async (route) => {
      const url = new URL(route.request().url());
      if (url.origin !== origin) return route.abort();
      if (url.pathname.startsWith("/web/")) {
        const file =
          url.pathname.slice(5) +
          (url.pathname.endsWith("/") ? "index.html" : "");
        return route.fulfill({ path: path.join(root, file) });
      }
      const key = url.pathname.split("/v1/").pop();
      if (key === "user/current")
        return route.fulfill({
          json: {
            user: {
              id: 1,
              name: "Luna",
              permission: "demo",
              email: "local@example.org",
            },
          },
        });
      if (key === "demo/config")
        return route.fulfill({
          json: { config: { loginEnabled: true, modules: ["monitor"] } },
        });
      if (key.startsWith("metrics/runtime")) calls.push(key);
      return route.fulfill({ json: { latestTime: 0, series: {} } });
    });
    await page.addInitScript((theme) => {
      localStorage.setItem("theme", theme);
      localStorage.setItem("access_token", "mock-local");
    }, theme);
    await page.goto(origin + "/web/monitor/?tab=goroutine");
    const panel = page.getByRole("tabpanel");
    await panel.getByText("模拟数据", { exact: true }).waitFor();
    await panel.getByText("已暂停", { exact: true }).waitFor();
    assert.equal(await panel.getByRole("button", { name: /录制/ }).count(), 0);
    const lane = panel.getByRole("button", { name: /^T41 · / });
    await lane.press("Enter");
    await panel.getByText(/任务实况 · T41/).waitFor();
    await panel.getByRole("radio", { name: "上游变慢" }).click();
    await panel.getByRole("radio", { name: "异步积压" }).click();
    const canvas = panel.locator("canvas[aria-label]");
    for (const width of [1360, 768, 390, 320]) {
      await page.setViewportSize({ width, height: 900 });
      await canvas.waitFor();
      const geometry = await canvas.evaluate(async (element) => {
        await new Promise((resolve) =>
          requestAnimationFrame(() => requestAnimationFrame(resolve)),
        );
        const bounds = element.getBoundingClientRect();
        const panel = element.closest('[role="tabpanel"]');
        return {
          canvas: bounds.width,
          overflow: panel.scrollWidth - panel.clientWidth,
        };
      });
      assert.ok(
        geometry.canvas > 80 && geometry.overflow <= 1,
        JSON.stringify({ width, theme, geometry }),
      );
    }
    await canvas.tap({ position: { x: 35, y: 65 } });
    await panel.getByText(/任务实况 · T42/).waitFor();
    assert.deepEqual(calls, []);
    await page.getByRole("tab", { name: "概览" }).click();
    await page.waitForURL(origin + "/web/monitor/");
    await page.getByRole("tab", { name: "概览", selected: true }).waitFor();
    await page.getByRole("tab", { name: "Goroutine 活动" }).click();
    await panel.getByText("模拟数据", { exact: true }).waitFor();
    assert.deepEqual(calls, ["metrics/runtime"]);
    assert.deepEqual(errors, []);
    await page.close();
  }
});

function startMockAdminServer() {
  const http = require("node:http");
  const fs = require("node:fs");
  const viewers = new Map();
  let atMs = 1000;
  const mime = {
    ".html": "text/html; charset=utf-8",
    ".js": "application/javascript; charset=utf-8",
    ".mjs": "application/javascript; charset=utf-8",
    ".css": "text/css; charset=utf-8",
    ".json": "application/json; charset=utf-8",
    ".woff2": "font/woff2",
    ".svg": "image/svg+xml",
    ".png": "image/png",
    ".txt": "text/plain; charset=utf-8",
  };
  const writeJson = (res, obj) => {
    res.writeHead(200, { "Content-Type": "application/json; charset=utf-8" });
    res.end(JSON.stringify(obj));
  };
  const server = http.createServer((req, res) => {
    const url = new URL(req.url, "http://127.0.0.1");
    const p = url.pathname;
    if (p === "/api/web/v1/user/current") {
      return writeJson(res, {
        user: { id: 1, name: "Admin", permission: "admin", email: "admin@example.org" },
      });
    }
    if (p === "/api/web/v1/demo/config") {
      return writeJson(res, { config: { loginEnabled: true, modules: ["monitor"] } });
    }
    if (p === "/api/web/v1/metrics/runtime/activity/stream") {
      res.writeHead(200, {
        "Content-Type": "application/x-ndjson",
        "Cache-Control": "no-store",
      });
      res.flushHeaders();
      const entry = { res, seq: 0 };
      viewers.set(res, entry);
      // 与后端 Subscription 一致：新连接先立即收到快照，重连后序号从 0 重新开始。
      res.write(
        JSON.stringify({
          type: "snapshot",
          seq: 0,
          atMs,
          dropped: 0,
          pod: "api-01",
          bootId: "boot-admin-1",
          sampleRate: 1,
          tasks: [],
        }) + "\n",
      );
      res.on("close", () => viewers.delete(res));
      return;
    }
    if (p.startsWith("/api/")) return writeJson(res, { latestTime: 0, series: {} });
    if (p.startsWith("/web/")) {
      const rel = p.slice(5) + (p.endsWith("/") ? "index.html" : "");
      const file = path.join(root, rel);
      if (fs.existsSync(file) && fs.statSync(file).isFile()) {
        res.writeHead(200, {
          "Content-Type": mime[path.extname(file)] || "application/octet-stream",
        });
        return fs.createReadStream(file).pipe(res);
      }
    }
    res.writeHead(404);
    res.end("not found");
  });
  return {
    listen: () =>
      new Promise((resolve) => {
        server.listen(0, "127.0.0.1", () =>
          resolve("http://" + server.address().address + ":" + server.address().port),
        );
      }),
    pushBatch: (events) => {
      atMs = Math.max(atMs + 10, ...events.map((e) => e.atMs));
      for (const entry of viewers.values()) {
        entry.seq += 1;
        entry.res.write(
          JSON.stringify({ type: "batch", seq: entry.seq, atMs, dropped: 0, events }) + "\n",
        );
      }
    },
    close: () =>
      new Promise((resolve) => {
        for (const res of viewers.keys()) res.end();
        viewers.clear();
        server.closeAllConnections?.();
        server.close(() => resolve());
      }),
  };
}

function settleFrames(locator) {
  return locator.evaluate(
    () =>
      new Promise((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(resolve)),
      ),
  );
}

test("管理员实况：无事件保留空图、显示具体接口路由、占满桌面视口且无全屏", async (t) => {
  const mock = startMockAdminServer();
  const origin = await mock.listen();
  t.after(() => mock.close());
  const browser = await chromium.launch({ channel: "chrome", headless: true });
  t.after(() => browser.close());

  for (const theme of ["anthropic", "moonshot"]) {
    const page = await browser.newPage({
      viewport: { width: 1440, height: 900 },
      locale: "zh-CN",
      reducedMotion: "reduce",
    });
    const errors = [];
    page.on("pageerror", (err) => errors.push(err.message));
    page.setDefaultTimeout(10000);
    await page.addInitScript((theme) => {
      localStorage.setItem("theme", theme);
      localStorage.setItem("access_token", "mock-admin-token");
    }, theme);
    await page.goto(origin + "/web/monitor/?tab=goroutine");
    const panel = page.getByRole("tabpanel");
    const canvas = panel.locator("canvas[aria-label]");

    // 连接中、空快照到达后均保持空图表；无全屏按钮
    await panel.getByText("api-01", { exact: true }).waitFor();
    await canvas.waitFor({ state: "visible" });
    for (const label of ["10s", "30s", "60s"]) {
      assert.equal(await panel.getByRole("radio", { name: label, exact: true }).count(), 1, label);
    }
    await panel.getByRole("radio", { name: "60s", exact: true }).click();
    await panel.getByRole("radio", { name: "60s", exact: true, checked: true }).waitFor();
    await panel.getByRole("radio", { name: "10s", exact: true }).click();
    assert.equal(await panel.getByText(/正在监听/).count(), 0);
    assert.equal(await panel.getByRole("button", { name: "切换全屏" }).count(), 0);

    const readGeometry = async () => {
      await settleFrames(canvas);
      return canvas.evaluate((el) => {
        const rect = el.getBoundingClientRect();
        const panelEl = el.closest('[role="tabpanel"]');
        const card = el.closest('[data-slot="card"]');
        const cardRect = card.getBoundingClientRect();
        const list = panelEl.querySelector(".border-l");
        const listRect = list.getBoundingClientRect();
        const main = panelEl.closest(".overflow-y-auto");
        return {
          canvasTop: rect.top,
          canvasHeight: rect.height,
          canvasWidth: rect.width,
          listTop: listRect.top,
          listBottom: listRect.bottom,
          cardBottom: cardRect.bottom,
          metaBottom: panelEl.parentElement.getBoundingClientRect().bottom,
          innerHeight: window.innerHeight,
          panelOverflowX: panelEl.scrollWidth - panelEl.clientWidth,
          mainOverflowY: main.scrollHeight - main.clientHeight,
        };
      });
    };

    for (const [width, height] of [
      [1366, 768],
      [1440, 900],
      [1920, 1080],
    ]) {
      await page.setViewportSize({ width, height });
      const g = await readGeometry();
      assert.ok(g.canvasHeight >= height * 0.5, JSON.stringify({ width, height, g }));
      assert.ok(
        g.cardBottom >= height - 40 - 80 && g.cardBottom <= height - 30,
        JSON.stringify({ width, height, g }),
      );
      assert.ok(g.mainOverflowY <= 1 && g.panelOverflowX <= 1, JSON.stringify({ width, height, g }));
      assert.ok(g.metaBottom <= height - 30, JSON.stringify({ width, height, g }));
      assert.ok(Math.abs(g.listTop - (g.canvasTop - 36)) <= 2, JSON.stringify({ g }));
      assert.ok(Math.abs(g.listBottom - (g.canvasTop + g.canvasHeight)) <= 2, JSON.stringify({ g }));
    }

    // 推入粗粒度 web_api/cli_api 与 route 事件后展示具体路由；后续 route 事件原地更新接口
    mock.pushBatch([
      { type: "start", taskId: "T101", op: "web_api", phase: "processing", atMs: 1020 },
      { type: "route", taskId: "T101", route: "GET /api/web/v1/session/list", atMs: 1025 },
      { type: "start", taskId: "T102", op: "cli_api", phase: "processing", atMs: 1030 },
      { type: "route", taskId: "T102", route: "POST /api/cli/v1/agent/poll", atMs: 1035 },
    ]);
    await panel.getByText("GET /api/web/v1/session/list", { exact: true }).first().waitFor();
    await panel.getByText("POST /api/cli/v1/agent/poll", { exact: true }).first().waitFor();

    mock.pushBatch([
      { type: "route", taskId: "T101", route: "GET /api/web/v1/apikey/list", atMs: 1050 },
    ]);
    await panel.getByText("GET /api/web/v1/apikey/list", { exact: true }).first().waitFor();

    const routeRow = panel.getByRole("button", { name: /GET \/api\/web\/v1\/apikey\/list/ });
    await routeRow.click();
    await panel.getByText(/任务实况 · T101/).waitFor();
    await panel.getByText(/GET \/api\/web\/v1\/apikey\/list · /).first().waitFor();

    // 小屏仍不出现横向溢出
    for (const width of [1360, 768, 390, 320]) {
      await page.setViewportSize({ width, height: 900 });
      await settleFrames(canvas);
      const overflow = await panel.evaluate((el) => el.scrollWidth - el.clientWidth);
      assert.ok(overflow <= 1, JSON.stringify({ theme, width, overflow }));
    }
    assert.deepEqual(errors, []);
    await page.close();
  }
});
