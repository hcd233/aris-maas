import type { RuntimeMetricsRsp } from "../types";
import type {
  RuntimeTraceCaptureReqBody,
  CaptureRuntimeTraceResponse,
} from "./generated/types.gen";
import { API_BASE, API_PREFIX, decodeResponseStream, fetchWithAuth, request } from "./core";
import { decodeActivity } from "../runtime-activity";

export const metricsApi = {
  async *streamRuntimeActivity(signal: AbortSignal, onOpen?: (traceId?: string) => void) {
    const contentType = "application/x-ndjson";
    const response = await fetchWithAuth(
      (headers) =>
        fetch(`${API_BASE}${API_PREFIX}/metrics/runtime/activity/stream`, {
          signal,
          headers: { ...headers, Accept: contentType },
          cache: "no-store",
        }),
      contentType,
    );
    yield* decodeResponseStream(response, signal, (body) => decodeActivity(body, signal), onOpen);
  },

  captureRuntimeTrace(body: RuntimeTraceCaptureReqBody, signal: AbortSignal) {
    return request<CaptureRuntimeTraceResponse>(`${API_PREFIX}/metrics/runtime/trace/capture`, {
      method: "POST",
      body: JSON.stringify(body),
      signal,
    });
  },

  async getRuntimeMetrics(
    params: { range: string; since?: number },
    signal?: AbortSignal,
  ): Promise<RuntimeMetricsRsp> {
    const sp = new URLSearchParams({ range: params.range });
    if (params.since && params.since > 0) sp.set("since", String(params.since));
    const url = `${API_PREFIX}/metrics/runtime?${sp}`;
    return signal !== undefined
      ? request<RuntimeMetricsRsp>(url, { signal })
      : request<RuntimeMetricsRsp>(url);
  },
};
