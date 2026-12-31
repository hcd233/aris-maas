import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { datasetApi } from "./dataset";
import { metricsApi } from "./metrics";
import { sessionApi } from "./session";
import { request } from "./core";

vi.mock("./core", () => ({
  API_BASE: "",
  API_PREFIX: "/api/web/v1",
  ApiError: class ApiError extends Error {},
  fetchWithAuth: vi.fn(),
  request: vi.fn(async () => ({})),
  responseTraceId: vi.fn(() => ""),
}));

beforeEach(() => {
  vi.mocked(request).mockClear();
});
afterEach(() => vi.unstubAllGlobals());

describe("recipeQuery 参数编码与顺序", () => {
  it("minScore 为 0 时省略，modelIds 逗号连接，保持插入顺序与 URLSearchParams 编码", async () => {
    await datasetApi.previewDataset({
      minScore: 0,
      modelIds: [],
      startTime: "2026-01-01T00:00:00Z",
      endTime: "2026-01-02T00:00:00Z",
    });
    expect(request).toHaveBeenLastCalledWith(
      "/api/web/v1/dataset/preview?startTime=2026-01-01T00%3A00%3A00Z&endTime=2026-01-02T00%3A00%3A00Z",
    );

    await datasetApi.previewDatasetFormat({
      minScore: 3,
      modelIds: ["m a", "m+b"],
      startTime: "s",
      endTime: "e",
      offset: 0,
    });
    expect(request).toHaveBeenLastCalledWith(
      "/api/web/v1/dataset/sample?minScore=3&modelIds=m+a%2Cm%2Bb&startTime=s&endTime=e&offset=0",
    );
  });

  it("四个读取方法仅在传入 signal 时给 request 第二个参数", async () => {
    const signal = new AbortController().signal;
    await datasetApi.previewDataset({ minScore: 3 }, signal);
    expect(request).toHaveBeenLastCalledWith("/api/web/v1/dataset/preview?minScore=3", { signal });
    await datasetApi.previewDatasetFormat({ minScore: 3, offset: 10 }, signal);
    expect(request).toHaveBeenLastCalledWith("/api/web/v1/dataset/sample?minScore=3&offset=10", {
      signal,
    });
    await sessionApi.getSessionMetadata(9, signal);
    expect(request).toHaveBeenLastCalledWith("/api/web/v1/session/metadata?id=9", { signal });
    await metricsApi.getRuntimeMetrics({ range: "1h", since: 5 }, signal);
    expect(request).toHaveBeenLastCalledWith("/api/web/v1/metrics/runtime?range=1h&since=5", {
      signal,
    });

    await sessionApi.getSessionMetadata(9);
    expect(request).toHaveBeenLastCalledWith("/api/web/v1/session/metadata?id=9");
    await metricsApi.getRuntimeMetrics({ range: "1h" });
    expect(request).toHaveBeenLastCalledWith("/api/web/v1/metrics/runtime?range=1h");
  });
});
