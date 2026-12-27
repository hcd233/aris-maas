import { parseISO } from "date-fns";
import { assertMemoryText } from "../memory";
import { MEMORY_DIAGNOSTIC_REASONS, type MemoryDiagnostic } from "../types";
import type * as dto from "../types";
import { API_PREFIX, ApiError, request } from "./core";

const prefix = `${API_PREFIX}/memory`;

export function memoryDiagnostic(error: unknown): MemoryDiagnostic | undefined {
  if (!(error instanceof ApiError) || !error.body) return;
  let raw: MemoryDiagnostic | undefined;
  try {
    raw = JSON.parse(error.body)?.diagnostic;
  } catch {
    return;
  }
  if (!raw || !MEMORY_DIAGNOSTIC_REASONS.includes(raw.reason)) return;
  const diagnostic: MemoryDiagnostic = { reason: raw.reason };
  if (raw.reason !== "quota_exceeded") return diagnostic;
  const { kind, dimension } = raw;
  if (kind === "knowledge" || kind === "task" || kind === "experience") diagnostic.kind = kind;
  if (dimension === "itemChars" || dimension === "count" || dimension === "totalChars") {
    diagnostic.dimension = dimension;
  }
  for (const key of ["used", "delta", "limit", "remaining", "overBy"] as const) {
    const value = raw[key];
    if (typeof value === "number" && Number.isSafeInteger(value) && value >= 0) {
      diagnostic[key] = value;
    }
  }
  return diagnostic;
}

// parseISO 会接受 24:00 和越界的时区小时；先限定 Go time.Time 的输出格式。
const stampTime =
  /^\d{4}-\d\d-\d\dT(?:[01]\d|2[0-3]):\d\d:\d\d(?:\.\d{1,9})?(?:Z|[+-](?:[01]\d|2[0-3]):\d\d)$/;

function validStamp({ version, updatedAt }: dto.MemoryPutPreferenceRsp, expected = 0) {
  return (
    Number.isSafeInteger(version) &&
    version > 0 &&
    version >= expected &&
    typeof updatedAt === "string" &&
    stampTime.test(updatedAt) &&
    parseISO(updatedAt).getTime() > 0
  );
}

async function memoryRequest<T extends dto.CommonRsp>(
  path: string,
  query: Record<string, string | number | null | undefined>,
  options: RequestInit,
  valid?: (result: T) => boolean,
): Promise<T> {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value == null || value === "") continue;
    // URLSearchParams 会悄悄把孤立代理项替换为 U+FFFD，可能指向另一项目。
    if (typeof value === "string") assertMemoryText(value);
    params.set(key, String(value));
  }
  const search = params.toString();
  const url = `${prefix}${path}${search ? `?${search}` : ""}`;
  try {
    const result = await request<T>(url, { cache: "no-store", ...options });
    if (
      !result ||
      typeof result !== "object" ||
      Array.isArray(result) ||
      result.error != null ||
      (valid && !valid(result))
    ) {
      throw new ApiError(200, "");
    }
    return result;
  } catch (error) {
    if (!(error instanceof ApiError) || !error.body) throw error;
    // 共享 ApiError 同时保留 body 和 structured.rawBody，不向页面传递可能含正文的原响应。
    const body = JSON.stringify({
      error: { code: error.structured?.code },
      diagnostic: memoryDiagnostic(error),
    });
    const safe = new ApiError(error.status, body, error.traceId);
    safe.notified = error.notified;
    throw safe;
  }
}

export const memoryApi = {
  memoryListProjects({ limit = 20, cursor }: dto.MemoryListProjectsReq, signal?: AbortSignal) {
    return memoryRequest<dto.MemoryListProjectsRsp>("/project/list", { limit, cursor }, { signal });
  },

  memoryGetProject({ name }: dto.MemoryGetProjectReq, signal?: AbortSignal) {
    return memoryRequest<dto.MemoryGetProjectRsp>("/project", { name }, { signal });
  },

  memoryCreateProject(input: dto.MemoryCreateProjectReq, signal?: AbortSignal) {
    const { requestId, name, description } = input;
    return memoryRequest<dto.MemoryCreateProjectRsp>(
      "/project",
      {},
      {
        signal,
        method: "POST",
        body: JSON.stringify({ requestId, name, description }),
      },
      (r) => validStamp(r) && r.name === name,
    );
  },

  memoryUpdateProject(input: dto.MemoryUpdateProjectReq, signal?: AbortSignal) {
    const { name, expectedVersion, newName, description } = input;
    return memoryRequest<dto.MemoryUpdateProjectRsp>(
      "/project",
      { name },
      {
        signal,
        method: "PATCH",
        body: JSON.stringify({ expectedVersion, newName, description }),
      },
      (r) => validStamp(r, expectedVersion) && r.name === (newName ?? name),
    );
  },

  memoryDeleteProject({ name, expectedVersion }: dto.MemoryDeleteProjectReq, signal?: AbortSignal) {
    return memoryRequest<dto.MemoryDeleteProjectRsp>(
      "/project",
      { name, expectedVersion },
      { signal, method: "DELETE" },
    );
  },

  memoryQuota({ project }: dto.MemoryQuotaReq, signal?: AbortSignal) {
    return memoryRequest<dto.MemoryQuotaRsp>("/quota", { project }, { signal });
  },

  memoryList(
    { project, kind, status, limit = 20, cursor }: dto.MemoryListReq,
    signal?: AbortSignal,
  ) {
    const filter = kind === "task" && status !== "all" ? status : undefined;
    return memoryRequest<dto.MemoryListRsp>(
      "/list",
      { project, kind, status: filter, limit, cursor },
      { signal },
    );
  },

  memoryGet({ project, id, expectedVersion }: dto.MemoryGetReq, signal?: AbortSignal) {
    return memoryRequest<dto.MemoryGetRsp>("", { project, id, expectedVersion }, { signal });
  },

  memoryPublish(input: dto.MemoryPublishReq, signal?: AbortSignal) {
    const { project, requestId, expectedProjectVersion, kind, title, description, body } = input;
    return memoryRequest<dto.MemoryPublishRsp>(
      "",
      { project },
      {
        signal,
        method: "POST",
        body: JSON.stringify({ requestId, expectedProjectVersion, kind, title, description, body }),
      },
      (r) => validStamp(r) && r.project === project && typeof r.id === "string" && !!r.id.trim(),
    );
  },

  memoryUpdate(input: dto.MemoryUpdateReq, signal?: AbortSignal) {
    const { project, id, expectedVersion, title, description, body, status } = input;
    return memoryRequest<dto.MemoryUpdateRsp>(
      "",
      { project, id },
      {
        signal,
        method: "PATCH",
        body: JSON.stringify({ expectedVersion, title, description, body, status }),
      },
      (r) => validStamp(r, expectedVersion) && r.project === project && r.id === id,
    );
  },

  memoryDelete({ project, id, expectedVersion }: dto.MemoryDeleteReq, signal?: AbortSignal) {
    return memoryRequest<dto.MemoryDeleteRsp>(
      "",
      { project, id, expectedVersion },
      { signal, method: "DELETE" },
    );
  },

  memoryGetPreference(_input: dto.MemoryGetPreferenceReq, signal?: AbortSignal) {
    return memoryRequest<dto.MemoryGetPreferenceRsp>("/preference", {}, { signal });
  },

  memoryPutPreference({ body, expectedVersion }: dto.MemoryPutPreferenceReq, signal?: AbortSignal) {
    return memoryRequest<dto.MemoryPutPreferenceRsp>(
      "/preference",
      {},
      {
        signal,
        method: "PUT",
        body: JSON.stringify({ body, expectedVersion }),
      },
      (r) => validStamp(r, expectedVersion),
    );
  },

  memoryClearPreference({ expectedVersion }: dto.MemoryClearPreferenceReq, signal?: AbortSignal) {
    return memoryRequest<dto.MemoryClearPreferenceRsp>(
      "/preference",
      { expectedVersion },
      { signal, method: "DELETE" },
      (r) => validStamp(r, expectedVersion),
    );
  },

  memoryCreation({ type, project, requestId }: dto.MemoryCreationReq, signal?: AbortSignal) {
    return memoryRequest<dto.MemoryCreationRsp>(
      "/creation",
      { type, project, requestId },
      { signal },
    );
  },
};
