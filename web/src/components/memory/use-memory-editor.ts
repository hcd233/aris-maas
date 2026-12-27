"use client";

import { useLayoutEffect, useRef, useState } from "react";
import { api, ApiError } from "@/lib/api-client";
import { BusinessErrorCode } from "@/lib/api-errors";
import { creationAction } from "@/lib/memory";
import type { Problem, Report } from "./memory-state";
import {
  draftFields,
  editable,
  initialDraft,
  prepare,
  readForReview,
  validateDraft,
  writeMemory,
  type Confirmation,
  type Draft,
  type Preview,
  type Target,
} from "./memory-command";

type EditorState = {
  target: Target;
  draft: Draft;
  preview?: Preview;
  problem?: Problem;
  recovery?: "receipt" | "absent" | "verify" | "compare" | "stopped";
  latest?: Target;
  requestId?: string;
};

export function useMemoryEditor(
  report: Report,
  current: () => boolean,
  afterSave: (command: Confirmation) => Promise<void>,
) {
  const [state, setState] = useState<EditorState>();
  const [busy, setBusy] = useState(false);
  const [typedName, setTypedName] = useState("");
  const pending = useRef<AbortController | null>(null);
  useLayoutEffect(
    () => () => {
      if (pending.current) {
        pending.current.abort();
        pending.current = null;
        setBusy(false);
      }
    },
    [],
  );
  const dirty =
    !!state &&
    (draftFields(state.target).some(
      (key) => state.draft[key] !== initialDraft(state.target)[key],
    ) ||
      !!state.requestId);
  const canSubmit =
    !!state?.preview &&
    (!state.recovery || state.recovery === "absent") &&
    (state.target.action !== "removeProject" || typedName === state.target.project.name);

  async function run(job: (signal: AbortSignal, valid: () => boolean) => Promise<void>) {
    if (pending.current || !current()) return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    const valid = () => !controller.signal.aborted && current();
    try {
      await job(controller.signal, valid);
    } finally {
      if (pending.current === controller) {
        pending.current = null;
        setBusy(false);
      }
    }
  }
  function change(field: keyof Draft, value: string) {
    if (pending.current) return;
    setState((prev) =>
      prev && !prev.preview && !prev.recovery
        ? { target: prev.target, draft: { ...prev.draft, [field]: value } }
        : prev,
    );
  }
  function fail(base: EditorState, problem: Problem) {
    const { target, draft } = base;
    if (problem.reason === "project_name_conflict") problem = { ...problem, field: "name" };
    const missing = ["project_not_found", "memory_not_found", "target_changed"].includes(
      problem.reason,
    );
    setState({
      target,
      draft,
      problem,
      recovery: missing ? "stopped" : problem.reason === "version_conflict" ? "verify" : undefined,
    });
  }
  function preview(base = state) {
    if (!base || base.recovery || base.preview) return;
    return run(async (signal, valid) => {
      try {
        const result = await prepare(base.target, base.draft, signal);
        if (!valid()) return;
        if (result.problem) fail(base, result.problem);
        else setState({ ...base, problem: undefined, preview: result.preview });
      } catch (err) {
        if (valid()) fail(base, report(err));
      }
    });
  }
  function open(target: Target) {
    if (pending.current || !current()) return;
    const base = { target, draft: initialDraft(target) };
    setState(base);
    setTypedName("");
    if (!editable(target)) return preview(base);
  }
  function close() {
    if (!pending.current) {
      setState(undefined);
      setTypedName("");
    }
  }
  function back() {
    if (!state || pending.current || state.recovery || !editable(state.target)) return;
    setState({ target: state.target, draft: state.draft });
  }
  function revise() {
    if (!state?.latest || pending.current || !editable(state.target)) return;
    const draft = initialDraft(state.latest);
    const original = initialDraft(state.target);
    const { values } = validateDraft(state.target, state.draft);
    // 与预览、PATCH 用同一份规范化结果，只保留实际变更的字段。
    for (const key of draftFields(state.target)) {
      if (values[key] !== original[key]) draft[key] = state.draft[key];
    }
    setState({ target: state.latest, draft });
  }
  async function saved(command: Confirmation) {
    setState(undefined);
    setTypedName("");
    await afterSave(command);
  }
  async function check(base: EditorState, signal: AbortSignal, valid: () => boolean) {
    const { target, draft, requestId, preview } = base;
    try {
      if (requestId && preview) {
        const receipt = await api.memoryCreation(
          {
            type: target.action === "newProject" ? "project" : "memory",
            project: target.action === "publish" ? target.project.name : preview.values.name,
            requestId,
          },
          signal,
        );
        if (!valid()) return;
        switch (creationAction(receipt.state)) {
          case "refresh":
            return saved({ target, preview, requestId });
          case "stop":
            setState({ ...base, recovery: "stopped", problem: { reason: "target_changed" } });
            return;
          case "reconfirm": {
            const result = await prepare(target, preview.values, signal);
            if (!valid()) return;
            // 只允许原快照再次确认，不能用旧请求 ID 发布新版本或改过的内容。
            setState({
              ...base,
              recovery: result.problem ? "stopped" : "absent",
              problem: result.problem,
              preview: result.preview ?? preview,
            });
            return;
          }
          case "check":
            setState({ ...base, recovery: "receipt", problem: { reason: "request_failed" } });
            return;
        }
      }
      const latest = await readForReview(target, signal, valid);
      if (!valid()) return;
      setState({
        target,
        draft,
        latest,
        recovery: latest ? "compare" : "stopped",
        problem: latest ? base.problem : { reason: "target_changed" },
      });
    } catch (err) {
      if (!valid()) return;
      const problem = report(err);
      const gone = problem.reason === "project_not_found" || problem.reason === "memory_not_found";
      setState({ ...base, problem, recovery: gone ? "stopped" : requestId ? "receipt" : "verify" });
    }
  }
  function recheck() {
    if (state && (state.recovery === "receipt" || state.recovery === "verify"))
      return run((signal, valid) => check(state, signal, valid));
  }
  function submit() {
    if (!state?.preview || !canSubmit) return;
    const { target, draft, preview } = state;
    return run(async (signal, valid) => {
      const creating = target.action === "newProject" || target.action === "publish";
      if (creating && !globalThis.crypto?.randomUUID) {
        fail(state, { reason: "request_failed" });
        return;
      }
      const requestId = state.requestId ?? (creating ? crypto.randomUUID() : undefined);
      const command = { target, preview, requestId };
      // 跨标签续期会暂停 Activity。已发出的请求可能已落库，恢复时只能核对。
      const interrupted = () =>
        setState({
          ...command,
          draft,
          recovery: creating ? "receipt" : "verify",
          problem: { reason: "unknown_result" },
        });
      signal.addEventListener("abort", interrupted, { once: true });
      try {
        await writeMemory(command, signal);
      } catch (err) {
        if (!valid()) return;
        const problem = report(err);
        if (problem.reason === "auth_refresh") {
          setState({ ...state, requestId, problem });
          return;
        }
        const uncertain =
          problem.reason === "request_failed" &&
          (!(err instanceof ApiError) ||
            err.status >= 500 ||
            !err.structured?.code ||
            err.structured.code === BusinessErrorCode.Internal);
        if (!uncertain) {
          fail(state, problem);
          return;
        }
        await check(
          { ...command, draft, problem: { reason: "unknown_result", traceId: problem.traceId } },
          signal,
          valid,
        );
        return;
      } finally {
        // 凭据可能先变、storage 通知后到；不能等到暂停时才保留原请求。
        if (!signal.aborted && !current()) interrupted();
        signal.removeEventListener("abort", interrupted);
      }
      if (valid()) await saved(command);
    });
  }
  return {
    state,
    busy,
    typedName,
    setTypedName,
    dirty,
    canSubmit,
    open,
    close,
    change,
    preview: () => preview(),
    back,
    revise,
    submit,
    recheck,
  };
}

export type Editor = ReturnType<typeof useMemoryEditor>;
