import { api, ApiError } from "@/lib/api-client";
import { BusinessErrorCode, parseError } from "@/lib/api-errors";
import type { SessionMetadata } from "@/lib/types";

export type MetadataResult =
  | { status: "ready"; session: SessionMetadata }
  | { status: "not-found" | "unavailable" | "failed"; messageKey?: string; traceId?: string };

export type MetadataFailure = Exclude<MetadataResult, { status: "ready" }>;

export async function loadSessionMetadata(
  sessionId: number,
  isAdmin: boolean,
  signal?: AbortSignal,
): Promise<MetadataResult> {
  try {
    const rsp = await api.getSessionMetadata(sessionId, signal);
    return rsp?.session ? { status: "ready", session: rsp.session } : { status: "failed" };
  } catch (err) {
    return classifyMetadataFailure(err, isAdmin);
  }
}

/** 供 useApiResource 消费：成功只返回 session，失败抛出已分类的 MetadataFailure。 */
export async function fetchSessionMetadata(
  sessionId: number,
  isAdmin: boolean,
  signal?: AbortSignal,
): Promise<SessionMetadata> {
  const result = await loadSessionMetadata(sessionId, isAdmin, signal);
  if (result.status === "ready") return result.session;
  throw result;
}

export function classifyMetadataFailure(err: unknown, isAdmin: boolean): MetadataFailure {
  const parsed = (err instanceof ApiError && err.structured) || parseError(err);
  const { traceId } = parsed;
  const http = err instanceof ApiError ? err.status : parsed.httpStatus;
  if (!http || http < 500) {
    if (parsed.code === BusinessErrorCode.NotFound || (!parsed.code && http === 404)) {
      return { traceId, status: isAdmin ? "not-found" : "unavailable" };
    }
    if (
      parsed.code === BusinessErrorCode.PermissionDenied ||
      parsed.code === BusinessErrorCode.Unauthorized ||
      (!parsed.code && (http === 401 || http === 403))
    ) {
      return isAdmin && (parsed.code === BusinessErrorCode.PermissionDenied || http === 403)
        ? { traceId, status: "unavailable", messageKey: "error.no_permission" }
        : { traceId, status: "unavailable" };
    }
  }
  return { traceId, status: "failed", messageKey: parsed.messageKey };
}
