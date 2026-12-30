"use client";

import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from "react";
import { api } from "@/lib/api-client";
import { readMemoryTab, saveMemoryTab } from "@/lib/memory";
import type {
  MemoryEntry,
  MemoryEntryMeta,
  MemoryGetPreferenceRsp,
  MemoryKind,
  MemoryProject,
  MemoryQuotaRsp,
} from "@/lib/types";
import { useMemoryDirectory } from "./use-memory-directory";
import { canRestore, type Problem, type Report, type View, type Status } from "./memory-state";
import type { Confirmation } from "./memory-command";

type Destination = { name?: string | null; kind: MemoryKind; status: Status };

export function useMemoryView(
  report: Report,
  current: () => boolean = () => true,
  userId?: number,
) {
  const { projects, entries } = useMemoryDirectory(report, current, invalidate);
  const root = useRef<HTMLDivElement>(null);
  const scroll = useRef(0);
  const restoreScroll = useRef(false);
  const scope = useRef<AbortController | null>(null);
  const row = useRef<AbortController | null>(null);
  const didInitial = useRef(false);
  // 记录本次请求的目的地，即使读取失败也不回退到上一个成功的视图。首次无本地记录时默认个人偏好。
  const [destination, setDestination] = useState<Destination>(() => ({
    name: userId === undefined ? null : readMemoryTab(userId),
    kind: "knowledge",
    status: "all",
  }));
  const selection = destination.name === undefined ? "" : destination.name;
  const [view, setView] = useState<View>();
  const [checking, setChecking] = useState(false);
  const [issue, setIssue] = useState<Problem>();
  const [notice, setNotice] = useState<"changed" | "saved" | "refresh_failed">();
  const [quota, setQuota] = useState<MemoryQuotaRsp>();
  const [quotaError, setQuotaError] = useState<Problem>();
  const [preference, setPreference] = useState<MemoryGetPreferenceRsp>();
  const [expanded, setExpanded] = useState<MemoryEntryMeta | null>(null);
  const [detail, setDetail] = useState<MemoryEntry>();
  const [detailError, setDetailError] = useState<Problem>();

  const valid = (signal: AbortSignal) => !signal.aborted && current();
  function clearDetail(keep = false) {
    row.current?.abort();
    setDetail(undefined);
    setDetailError(undefined);
    if (!keep) setExpanded(null);
  }
  function invalidate(problem: Problem) {
    entries.reset();
    clearDetail();
    setView(undefined);
    setQuota(undefined);
    setIssue(problem);
  }
  function begin(to: Destination, keep = false) {
    scope.current?.abort();
    const controller = new AbortController();
    scope.current = controller;
    restoreScroll.current = false;
    clearDetail(keep);
    if (keep) entries.cancel();
    else {
      entries.reset();
      setView(undefined);
    }
    setPreference(undefined);
    setQuota(undefined);
    setQuotaError(undefined);
    setDestination(to);
    if (userId !== undefined && to.name !== undefined) saveMemoryTab(userId, to.name);
    setChecking(true);
    setNotice(undefined);
    setIssue(undefined);
    return controller.signal;
  }
  async function readDetail(project: string, meta: MemoryEntryMeta) {
    if (!current()) return;
    clearDetail();
    setExpanded(meta);
    const controller = new AbortController();
    row.current = controller;
    const { signal } = controller;
    try {
      const entry = await api.memoryGet(
        { project, id: meta.id, expectedVersion: meta.version },
        signal,
      );
      if (!valid(signal)) return;
      if (
        entry.project !== project ||
        entry.id !== meta.id ||
        entry.kind !== meta.kind ||
        entry.version !== meta.version
      ) {
        setDetailError({ reason: "version_conflict" });
        return;
      }
      setDetail(entry);
    } catch (error) {
      if (valid(signal)) setDetailError(report(error));
    }
  }
  async function readQuota(
    project: MemoryProject,
    signal: AbortSignal,
  ): Promise<Problem | undefined> {
    try {
      const usage = await api.memoryQuota({ project: project.name }, signal);
      if (!valid(signal)) return;
      if (usage.projectVersion !== project.version) return { reason: "version_conflict" };
      setQuota(usage);
    } catch (error) {
      if (valid(signal)) return report(error);
    }
  }
  async function display(next: View, signal: AbortSignal, restore = false) {
    setDestination({ name: next.project.name, kind: next.kind, status: next.status });
    setView(next);
    const reuse = restore && entries.ready;
    if (!reuse) {
      clearDetail();
      entries.reset();
      setChecking(false);
    }
    // 目录只按项目名查询；同名重建时不能把新项目的正文挂在旧快照下。
    const problem = await readQuota(next.project, signal);
    if (!valid(signal)) return false;
    setChecking(false);
    if (
      problem &&
      ["version_conflict", "project_not_found", "permission_denied"].includes(problem.reason)
    ) {
      invalidate(problem);
      return false;
    }
    setQuotaError(problem);
    if (restore) restoreScroll.current = true;
    if (reuse) {
      if (expanded) await readDetail(next.project.name, expanded);
      return !problem;
    }
    const rows = await entries.read(next);
    return !problem && !!rows;
  }
  async function showPreference(signal: AbortSignal) {
    try {
      const data = await api.memoryGetPreference({}, signal);
      if (!valid(signal)) return false;
      setPreference(data);
      return true;
    } catch (error) {
      if (valid(signal)) setIssue(report(error));
      return false;
    } finally {
      if (valid(signal)) setChecking(false);
    }
  }
  async function resolveProject(
    name: string,
    signal: AbortSignal,
  ): Promise<{ project?: MemoryProject; problem?: Problem }> {
    try {
      const project = await api.memoryGetProject({ name }, signal);
      if (!valid(signal)) return {};
      if (project.name !== name) {
        const problem: Problem = { reason: "target_changed" };
        setIssue(problem);
        return { problem };
      }
      return { project };
    } catch (error) {
      if (!valid(signal)) return {};
      const problem = report(error);
      setIssue(problem);
      if (problem.reason === "project_not_found") {
        // 名称缺失不是首次进入。重试仍核对原项目，直到用户主动重选。
        setView(undefined);
        entries.reset();
        clearDetail();
        projects.setItems((items) => items.filter((p) => p.name !== name));
      }
      return { problem };
    }
  }
  async function select(name: string | null) {
    if (!current()) return;
    if (name === null) {
      if (selection && view && !checking)
        scroll.current = root.current?.closest(".overflow-y-auto")?.scrollTop ?? 0;
      return showPreference(begin({ ...destination, name: null }, true));
    }
    const returning = selection === null && view?.project.name === name;
    const signal = begin(
      { name, kind: destination.kind, status: returning ? view.status : "all" },
      returning,
    );
    const { project } = await resolveProject(name, signal);
    if (!valid(signal)) return;
    if (!project) {
      setChecking(false);
      return;
    }
    const restore = returning && canRestore(view.project, project);
    if (returning && !restore) setNotice("changed");
    await display(
      { project, kind: destination.kind, status: restore ? view.status : "all" },
      signal,
      restore,
    );
  }
  async function filter(kind: MemoryKind, status: Status = "all") {
    if (!view || !current()) return;
    const signal = begin({ name: view.project.name, kind, status });
    await display({ project: view.project, kind, status }, signal);
  }
  async function refresh(to: Destination = destination, saved = false, fallbackMissing = false) {
    if (!current()) return;
    if (to.name === null) {
      const signal = begin(to, true);
      const ok = await showPreference(signal);
      if (saved && valid(signal)) {
        setNotice(ok ? "saved" : "refresh_failed");
      }
      return;
    }
    const signal = begin(to);
    const list = await projects.read({});
    if (!valid(signal)) return;
    const resolved: { project?: MemoryProject; problem?: Problem } = to.name
      ? await resolveProject(to.name, signal)
      : { project: list?.[0] };
    if (!valid(signal)) return;
    const { project } = resolved;
    if (!project && fallbackMissing && resolved.problem?.reason === "project_not_found") {
      await select(null);
      return;
    }
    let success = !!list;
    if (project) {
      const loaded = await display({ kind: to.kind, status: to.status, project }, signal);
      success = success && loaded;
    } else {
      setChecking(false);
      setView(undefined);
      success = success && !to.name;
    }
    if (saved && valid(signal)) {
      setNotice(success ? "saved" : "refresh_failed");
    }
  }
  async function afterSave({ target, preview }: Confirmation) {
    let name: string | null | undefined;
    let { kind, status } = destination;
    if ("preference" in target) name = null;
    else if (target.action === "newProject") {
      name = preview.values.name;
      kind = "knowledge";
      status = "all";
    } else if (target.action === "editProject") name = preview.values.name;
    else if (target.action === "removeProject") status = "all";
    else {
      name = target.project.name;
      if (target.action === "publish") {
        kind = target.kind;
        status = "all";
      } else if ("entry" in target) kind = target.entry.kind;
    }
    await refresh({ name, kind, status }, true);
  }
  const initial = useEffectEvent(() => {
    // 续期暂停可能取消尚未完成的首屏目录；偏好刷新本身不读取项目。
    const first = !didInitial.current;
    didInitial.current = true;
    if (destination.name === null && !projects.ready) void projects.read({});
    void refresh(destination, false, first);
  });
  useEffect(() => {
    // 严格模式会立即卸载首轮 effect；只让仍在页面上的实例启动读取。
    let active = true;
    queueMicrotask(() => {
      if (active) initial();
    });
    return () => {
      active = false;
      scope.current?.abort();
      row.current?.abort();
    };
  }, []);
  useLayoutEffect(() => {
    if (!restoreScroll.current || checking || (expanded && !detail && !detailError)) return;
    const container = root.current?.closest(".overflow-y-auto");
    if (container) container.scrollTop = scroll.current;
    restoreScroll.current = false;
  }, [checking, expanded, detail, detailError, view]);

  return {
    root,
    projects,
    entries,
    view,
    selection,
    preference,
    issue,
    notice,
    checking,
    quota,
    quotaError,
    expanded,
    detail,
    detailError,
    select,
    filter,
    afterSave,
    refresh: () => refresh(destination, notice === "refresh_failed"),
    retryRefresh: () => refresh(destination, true),
    toggle: (meta: MemoryEntryMeta) =>
      expanded?.id === meta.id
        ? clearDetail()
        : view && !checking && entries.ready && readDetail(view.project.name, meta),
    retryDetail: () => view && expanded && readDetail(view.project.name, expanded),
    moreEntries: () => view && entries.more(view),
  };
}
