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
      const geometry = await canvas.evaluate((element) => {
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
