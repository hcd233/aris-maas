"use client";

import { useState } from "react";
import { usePaginatedList } from "@/hooks/use-paginated-list";
import { api } from "@/lib/api-client";
import type { MemoryEntryMeta, MemoryListProjectsReq, MemoryProject } from "@/lib/types";
import { canRestore, mergeDirectory, type Problem, type Report, type View } from "./memory-state";

type Page<T> = { items: T[]; nextCursor: string | null };
type Query<T, Q> = { params: Q; prior: T[]; cursor: string | null };

function useDirectory<T, Q>(
  fetch: (params: Q & MemoryListProjectsReq, signal: AbortSignal) => Promise<Page<T>>,
  key: (item: T) => string,
  report: Report,
  current: () => boolean,
) {
  const [cursor, setCursor] = useState<string | null>(null);
  const [ready, setReady] = useState(false);
  const [error, setError] = useState<Problem>();
  const { items, loading, setItems, load, cancel } = usePaginatedList<
    T,
    Query<T, Q>,
    string | null
  >({
    async fetchPage(_, limit, { params, prior, cursor }, signal) {
      try {
        const page = await fetch({ ...params, limit, cursor }, signal);
        if (!current()) throw new DOMException("Session changed", "AbortError");
        return { items: mergeDirectory(prior, page.items ?? [], key), extra: page.nextCursor };
      } catch (err) {
        if (!signal.aborted && current()) setError(report(err));
        throw err;
      }
    },
  });
  function reset() {
    cancel();
    setItems([]);
    setCursor(null);
    setReady(false);
    setError(undefined);
  }
  async function read(params: Q, append = false) {
    if (!current()) return;
    if (!append) reset();
    setError(undefined);
    const result = await load(1, 20, {
      params,
      prior: append ? items : [],
      cursor: append ? cursor : null,
    });
    if (result && current()) {
      setReady(true);
      setCursor(result.extra ?? null);
    }
    return result?.items;
  }
  return {
    items,
    loading,
    ready,
    error,
    cursor,
    read,
    more: (params: Q) => read(params, true),
    reset,
    cancel,
    setItems,
  };
}

export function useMemoryDirectory(
  report: Report,
  current: () => boolean = () => true,
  invalidate?: (problem: Problem) => void,
) {
  const projects = useDirectory<MemoryProject, MemoryListProjectsReq>(
    api.memoryListProjects,
    (p) => p.name,
    report,
    current,
  );
  const entries = useDirectory<MemoryEntryMeta, View>(
    async ({ project, kind, status, limit, cursor }, signal) => {
      const page = await api.memoryList(
        {
          project: project.name,
          kind,
          ...(kind === "task" && status !== "all" && { status }),
          limit,
          cursor,
        },
        signal,
      );
      if (signal.aborted || !current()) throw new DOMException("Session changed", "AbortError");
      // 列表只按名称取数；配额核对后仍可能同名重建，合并每页前再次核对。
      const latest = await api.memoryGetProject({ name: project.name }, signal);
      if (page.project !== project.name || !canRestore(project, latest)) {
        if (!signal.aborted && current()) invalidate?.({ reason: "version_conflict" });
        throw new DOMException("Project changed", "AbortError");
      }
      return page;
    },
    (e) => e.id,
    report,
    current,
  );
  return { projects, entries };
}
