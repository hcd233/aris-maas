"use client";

import { useCallback, useEffect, useRef, useState } from "react";

export interface UseApiResourceOptions<E> {
  mapError?: (err: unknown) => E;
  onError?: (err: E) => void;
}

export interface ApiResource<T, E> {
  data: T | undefined;
  loading: boolean;
  error: E | undefined;
  reload: () => void;
}

interface ResourceState<T, E> {
  data: T | undefined;
  loading: boolean;
  error: E | undefined;
}

/**
 * 非分页单资源拉取：key 为 null 时不请求，key 变化清空旧数据并重拉，reload 与
 * <Activity> 暂停/恢复触发的同 key effect 重跑保留已有 data。只认最新未取消请求的结果。
 */
export function useApiResource<T, E = unknown>(
  key: string | null,
  fetcher: (signal: AbortSignal) => Promise<T>,
  options?: UseApiResourceOptions<E>,
): ApiResource<T, E> {
  const [state, setState] = useState<ResourceState<T, E>>({
    data: undefined,
    loading: key !== null,
    error: undefined,
  });
  const [prevKey, setPrevKey] = useState(key);
  if (prevKey !== key) {
    setPrevKey(key);
    setState({ data: undefined, loading: key !== null, error: undefined });
  }

  const [attempt, setAttempt] = useState(0);
  const reload = useCallback(() => {
    setState((prev) => ({ ...prev, loading: true, error: undefined }));
    setAttempt((n) => n + 1);
  }, []);

  const latestRef = useRef({ fetcher, options });
  useEffect(() => {
    latestRef.current = { fetcher, options };
  });

  useEffect(() => {
    if (key === null) return;
    const controller = new AbortController();
    const { signal } = controller;
    // 微任务发起可跳过 StrictMode 首轮同步 cleanup，避免重复请求与同步 setState
    void Promise.resolve().then(async () => {
      if (signal.aborted) return;
      setState((prev) => ({ ...prev, loading: true, error: undefined }));
      try {
        const data = await latestRef.current.fetcher(signal);
        if (signal.aborted) return;
        setState({ data, loading: false, error: undefined });
      } catch (err) {
        if (signal.aborted) return;
        const { mapError, onError } = latestRef.current.options ?? {};
        const mapped = mapError ? mapError(err) : (err as E);
        setState((prev) => ({ ...prev, error: mapped, loading: false }));
        onError?.(mapped);
      }
    });
    return () => controller.abort();
  }, [key, attempt]);

  return { data: state.data, loading: state.loading, error: state.error, reload };
}
