"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { showErrorToast } from "@/lib/api-error-handler";

export interface UseAsyncActionOptions<A extends unknown[], R> {
  /** 默认错误提示的标题；传了自定义 onError 时忽略 */
  errorTitle?: string;
  onSuccess?: (result: R, args: A) => void | Promise<void>;
  /** 未传时默认 showErrorToast(err, errorTitle ? { title: errorTitle } : undefined) */
  onError?: (err: unknown) => void;
}

/**
 * 单飞异步变更：inFlight ref 防同 tick 重入，busy 驱动按钮态。
 * fn 失败走 onError（已处理，run 返回 undefined）；onSuccess 在 fn 的 catch 之外执行，
 * 其内部错误直接向上抛出（调用方需自行处理，避免被误报成保存失败），busy 始终复位。
 */
export function useAsyncAction<A extends unknown[], R>(
  fn: (...args: A) => Promise<R>,
  options?: UseAsyncActionOptions<A, R>,
): { run: (...args: A) => Promise<R | undefined>; busy: boolean } {
  const [busy, setBusy] = useState(false);
  const inFlightRef = useRef(false);
  const latestRef = useRef({ fn, options });
  useEffect(() => {
    latestRef.current = { fn, options };
  });

  const run = useCallback(async (...args: A): Promise<R | undefined> => {
    if (inFlightRef.current) return undefined;
    inFlightRef.current = true;
    setBusy(true);
    const { fn: runFn, options: opts } = latestRef.current;

    let result: R;
    try {
      result = await runFn(...args);
    } catch (err) {
      try {
        if (opts?.onError) opts.onError(err);
        else showErrorToast(err, opts?.errorTitle ? { title: opts.errorTitle } : undefined);
      } finally {
        inFlightRef.current = false;
        setBusy(false);
      }
      return undefined;
    }

    try {
      await opts?.onSuccess?.(result, args);
      return result;
    } finally {
      inFlightRef.current = false;
      setBusy(false);
    }
  }, []);

  return { run, busy };
}
