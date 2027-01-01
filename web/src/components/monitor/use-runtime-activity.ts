"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { api } from "@/lib/api-client";
import { BusinessErrorCode, parseError } from "@/lib/api-errors";
import type { ActivityTape } from "@/lib/runtime-activity";

interface LiveState {
  status: "connecting" | "live" | "gap" | "denied";
  tape?: ActivityTape;
  traceId?: string;
  notice?: "switched" | "resumed";
}

export function watchActivity(update: (next: LiveState) => void) {
  let timer: ReturnType<typeof setTimeout>;
  let stream: AbortController;
  let stopped = false;
  let backoff = 1000;
  async function subscribe() {
    stream = new AbortController();
    const timeout = () => stream.abort();
    timer = setTimeout(timeout, 15000);
    let traceId: string | undefined;
    const onOpen = (id?: string) => {
      traceId = id;
    };
    try {
      for await (const tape of api.streamRuntimeActivity(stream.signal, onOpen)) {
        if (stopped) return;
        clearTimeout(timer);
        timer = setTimeout(timeout, 15000);
        update({ status: "live", tape });
        if (tape.seq > 0) backoff = 1000;
      }
    } catch (err) {
      if (stopped) return;
      const { code, httpStatus, traceId: errorTraceId } = parseError(err);
      traceId = errorTraceId ?? traceId;
      if (
        httpStatus === 401 ||
        httpStatus === 403 ||
        code === BusinessErrorCode.PermissionDenied ||
        code === BusinessErrorCode.Unauthorized
      ) {
        clearTimeout(timer);
        update({ status: "denied", traceId });
        return;
      }
    }
    if (stopped) return;
    clearTimeout(timer);
    update({ status: "gap", traceId });
    timer = setTimeout(subscribe, backoff);
    backoff = Math.min(15000, backoff * 2);
  }
  void subscribe();
  return () => {
    stopped = true;
    clearTimeout(timer);
    stream.abort();
  };
}

function subscribeVisibility(change: () => void) {
  document.addEventListener("visibilitychange", change);
  return () => document.removeEventListener("visibilitychange", change);
}

export function usePageVisible() {
  return useSyncExternalStore(
    subscribeVisibility,
    () => !document.hidden,
    () => false,
  );
}

export function useRuntimeActivity(enabled: boolean) {
  const [live, setLive] = useState<LiveState>({ status: "connecting" });
  useEffect(() => {
    if (!enabled) return;
    let first = true;
    return watchActivity((next) => {
      const snapshot = first && next.status === "live";
      if (snapshot) first = false;
      setLive((prev) => {
        if (next.status === "denied") return next;
        const changed = next.tape && prev.tape && next.tape.bootId !== prev.tape.bootId;
        const resumed = prev.tape && (snapshot || prev.status === "gap");
        return {
          ...next,
          tape: next.tape ?? prev.tape,
          notice: changed ? "switched" : resumed ? "resumed" : prev.notice,
        };
      });
    });
  }, [enabled]);
  return live;
}
