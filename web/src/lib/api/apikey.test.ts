import { describe, expect, it, vi } from "vitest";
import { apiKeyApi } from "./apikey";
import { request } from "./core";

vi.mock("./core", () => ({ API_PREFIX: "/api/web/v1", request: vi.fn() }));

it("只提交当前 Key 的记忆权限", async () => {
  await apiKeyApi.updateMemoryAccess(7, "read");
  expect(request).toHaveBeenLastCalledWith("/api/web/v1/apikey?id=7", {
    method: "PATCH",
    body: JSON.stringify({ memoryAccess: "read" }),
  });
  vi.mocked(request).mockRejectedValueOnce(new Error("forbidden"));
  await expect(apiKeyApi.updateMemoryAccess(7, "write")).rejects.toThrow("forbidden");
});

describe("API Key 列表范围", () => {
  it("Playground 的个人范围独立于管理列表的默认范围", async () => {
    const signal = new AbortController().signal;
    await apiKeyApi.listAPIKeys(2, 50, "team key", "mine", signal);
    expect(request).toHaveBeenLastCalledWith(
      "/api/web/v1/apikey/list?page=2&pageSize=50&query=team+key&scope=mine",
      { signal },
    );
    await apiKeyApi.listAPIKeys(1, 20);
    expect(request).toHaveBeenLastCalledWith("/api/web/v1/apikey/list?page=1&pageSize=20", {
      signal: undefined,
    });
  });
});
