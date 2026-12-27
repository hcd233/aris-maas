import { ApiError, memoryDiagnostic } from "@/lib/api-client";
import { BusinessErrorCode } from "@/lib/api-errors";
import type {
  MemoryDiagnostic,
  MemoryKind,
  MemoryProject,
  MemoryQuotaRsp,
  MemoryTaskStatus,
} from "@/lib/types";

export const kinds = ["knowledge", "task", "experience"] as const;
export type Status = "all" | MemoryTaskStatus;
export type View = { project: MemoryProject; kind: MemoryKind; status: Status };
export type Problem = Omit<MemoryDiagnostic, "reason"> & {
  reason:
    | MemoryDiagnostic["reason"]
    | "unchanged"
    | "required"
    | "too_long"
    | "single_line"
    | "quota_unavailable"
    | "auth_refresh"
    | "unknown_result"
    | "target_changed";
  traceId?: string;
  field?: "name" | "description" | "title" | "body";
};
export type Report = (error: unknown) => Problem;

export function mergeDirectory<T>(prior: T[], page: T[], key: (item: T) => string): T[] {
  const seen = new Set<string>();
  return [...prior, ...page].filter((item) => {
    const id = key(item);
    if (seen.has(id)) return false;
    seen.add(id);
    return true;
  });
}

// 暂时补出尚未翻到的当前项目，只用于标签展示，不作为下一页的 prior。
export function projectsForStrip(rows: MemoryProject[], project?: MemoryProject) {
  if (!project || rows.some((p) => p.name === project.name)) return rows;
  return [...rows, project];
}

export function canRestore(saved: MemoryProject, current: MemoryProject) {
  return (
    saved.name === current.name &&
    Number.isSafeInteger(saved.version) &&
    saved.version > 0 &&
    saved.version === current.version
  );
}

export function partitionFor(quota: MemoryQuotaRsp | undefined, kind: MemoryKind) {
  return quota?.partitions.find((part) => part.limit.kind === kind);
}

export function problemOf(error: unknown): Problem {
  if (!(error instanceof ApiError)) return { reason: "request_failed" };
  const { traceId, status, structured } = error;
  if (status === 403 || structured?.code === BusinessErrorCode.PermissionDenied)
    return { reason: "permission_denied", traceId };
  if (status === 401 || structured?.code === BusinessErrorCode.Unauthorized)
    return { reason: "auth_refresh", traceId };
  const diagnostic = memoryDiagnostic(error);
  return { reason: "request_failed", ...diagnostic, traceId };
}
