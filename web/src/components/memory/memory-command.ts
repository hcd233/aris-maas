import { api, memoryDiagnostic } from "@/lib/api-client";
import { checkEntryBudget, memoryChars, normalizeMemoryText } from "@/lib/memory";
import type {
  MemoryEntry,
  MemoryGetPreferenceRsp,
  MemoryKind,
  MemoryProject,
  MemoryQuotaRsp,
  MemoryTaskStatus,
  MemoryText,
} from "@/lib/types";
import { canRestore, kinds, partitionFor, problemOf, type Problem } from "./memory-state";

export type Target =
  | { action: "newProject" }
  | { action: "editProject" | "removeProject"; project: MemoryProject }
  | { action: "publish"; project: MemoryProject; kind: MemoryKind }
  | { action: "edit" | "remove" | "status"; project: MemoryProject; entry: MemoryEntry }
  | { action: "preference" | "clear"; preference: MemoryGetPreferenceRsp };
export type Draft = MemoryText & { name: string };
export type Preview = {
  values: Draft;
  quota?: MemoryQuotaRsp;
  preference?: MemoryGetPreferenceRsp;
};
export type Confirmation = { target: Target; preview: Preview; requestId?: string };

export function initialDraft(target: Target): Draft {
  const draft = { name: "", title: "", description: "", body: "" };
  if ("preference" in target) draft.body = target.preference.body;
  else if ("entry" in target) {
    const { title, description, body } = target.entry;
    return { ...draft, title, description, body };
  } else if (target.action === "editProject" || target.action === "removeProject") {
    draft.name = target.project.name;
    draft.description = target.project.description;
  }
  return draft;
}

export function editable(target: Target) {
  return !["removeProject", "remove", "clear", "status"].includes(target.action);
}

export function draftFields(target: Target): (keyof Draft)[] {
  if ("preference" in target) return ["body"];
  if ("entry" in target || target.action === "publish") return ["title", "description", "body"];
  return ["name", "description"];
}

export function validateDraft(target: Target, draft: Draft): { values: Draft; problem?: Problem } {
  const values = { ...draft };
  if (!editable(target)) return { values };
  const initial = initialDraft(target);
  const fields = draftFields(target);
  const limits = { name: 64, title: 80, description: fields.includes("name") ? 200 : 120, body: 0 };
  for (const field of fields) {
    try {
      values[field] = normalizeMemoryText(draft[field]);
    } catch {
      return { values, problem: { reason: "invalid_input", field } };
    }
    if (!values[field]) return { values, problem: { reason: "required", field } };
    if (field === "name" && values.name.includes("\n"))
      return { values, problem: { reason: "single_line", field } };
    const limit = limits[field];
    const overBy = memoryChars(values[field]) - limit;
    if (limit && overBy > 0)
      return { values, problem: { reason: "too_long", field, limit, overBy } };
  }
  if (fields.every((key) => values[key] === initial[key]))
    return { values, problem: { reason: "unchanged" } };
  return { values };
}

export function nextStatus(status?: MemoryTaskStatus): MemoryTaskStatus {
  return status === "active" ? "done" : "active";
}

// 撤权必须立即上报；普通失败等另一项预检完成，不能遮住稍后返回的撤权。
function preflightFailure(error: unknown) {
  if (problemOf(error).reason === "permission_denied") throw error;
  return { failure: error };
}

export async function prepare(
  target: Target,
  draft: Draft,
  signal: AbortSignal,
): Promise<{ preview?: Preview; problem?: Problem }> {
  const { values, problem } = validateDraft(target, draft);
  if (problem) return { problem };
  const conflict: Problem = { reason: "version_conflict" };
  if (target.action === "newProject") return { preview: { values } };
  if ("preference" in target) {
    const latest = await api.memoryGetPreference({}, signal);
    if (latest.version !== target.preference.version) return { problem: conflict };
    const overBy = memoryChars(values.body) - latest.maxChars;
    if (target.action !== "clear" && overBy > 0)
      return {
        problem: {
          reason: "quota_exceeded",
          dimension: "itemChars",
          overBy,
          limit: latest.maxChars,
        },
      };
    return { preview: { values, preference: latest } };
  }
  const name = target.project.name;
  const needsQuota = target.action !== "remove" && target.action !== "status";
  const [current, quota] = await Promise.all([
    api.memoryGetProject({ name }, signal).catch(preflightFailure),
    needsQuota ? api.memoryQuota({ project: name }, signal).catch(preflightFailure) : undefined,
  ]);
  if ("failure" in current) throw current.failure;
  if (quota && "failure" in quota) throw quota.failure;
  if (!canRestore(target.project, current) || (quota && quota.projectVersion !== current.version))
    return { problem: conflict };
  if (target.action === "removeProject" && kinds.some((kind) => !partitionFor(quota, kind)))
    return { problem: { reason: "quota_unavailable" } };
  if (target.action === "publish" || target.action === "edit") {
    const previous = target.action === "edit" ? target.entry : undefined;
    const part = partitionFor(quota, target.action === "publish" ? target.kind : target.entry.kind);
    if (!part) return { problem: { reason: "quota_unavailable" } };
    const excess = checkEntryBudget(part, values, previous);
    if (excess) return { problem: { reason: "quota_exceeded", ...excess } };
  }
  return { preview: { values, quota } };
}

export function writeMemory(
  { target, preview: { values }, requestId }: Confirmation,
  signal: AbortSignal,
) {
  const { name, description, title, body } = values;
  switch (target.action) {
    case "newProject":
      return api.memoryCreateProject({ name, description, requestId: requestId! }, signal);
    case "editProject": {
      const old = target.project;
      return api.memoryUpdateProject(
        {
          name: old.name,
          expectedVersion: old.version,
          ...(name !== old.name && { newName: name }),
          ...(description !== old.description && { description }),
        },
        signal,
      );
    }
    case "removeProject":
      return api.memoryDeleteProject(
        { name: target.project.name, expectedVersion: target.project.version },
        signal,
      );
    case "preference":
      return api.memoryPutPreference({ body, expectedVersion: target.preference.version }, signal);
    case "clear":
      return api.memoryClearPreference({ expectedVersion: target.preference.version }, signal);
    case "publish":
      return api.memoryPublish(
        {
          project: target.project.name,
          kind: target.kind,
          title,
          description,
          body,
          expectedProjectVersion: target.project.version,
          requestId: requestId!,
        },
        signal,
      );
    default: {
      const { entry } = target;
      const ref = { project: target.project.name, id: entry.id, expectedVersion: entry.version };
      if (target.action === "remove") return api.memoryDelete(ref, signal);
      if (target.action === "status")
        return api.memoryUpdate({ ...ref, status: nextStatus(entry.status) }, signal);
      return api.memoryUpdate(
        {
          ...ref,
          ...(title !== entry.title && { title }),
          ...(description !== entry.description && { description }),
          ...(body !== entry.body && { body }),
        },
        signal,
      );
    }
  }
}

// 仅用于冲突后的显式比对。不遍历目录，也不把已删除的 ID 换成同名记录。
export async function readForReview(
  target: Target,
  signal: AbortSignal,
  valid: () => boolean,
): Promise<Target | undefined> {
  if (target.action === "newProject") return;
  if ("preference" in target)
    return { ...target, preference: await api.memoryGetPreference({}, signal) };
  const name = target.project.name;
  const project = await api.memoryGetProject({ name }, signal);
  if (!valid() || project.name !== name) return;
  if (!("entry" in target)) return { ...target, project };
  const { id, version, kind } = target.entry;
  const get = (expectedVersion: number) =>
    api.memoryGet({ project: name, id, expectedVersion }, signal);
  let entry;
  try {
    entry = await get(version);
  } catch (error) {
    if (!valid() || memoryDiagnostic(error)?.reason !== "version_conflict") throw error;
    const page = await api.memoryList({ project: name, kind, limit: 20 }, signal);
    const meta = page.items.find((item) => item.id === id);
    if (!meta || !valid()) return;
    entry = await get(meta.version);
  }
  if (entry.id !== id || entry.kind !== kind || entry.project !== name) return;
  return { ...target, project, entry };
}
