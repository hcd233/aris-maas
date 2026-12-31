import { Activity, act, createElement, StrictMode, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { onTestFinished, expect, it, vi } from "vitest";
import { renderHook } from "../../test/render-hook";
import { useApiResource } from "./use-api-resource";

const ActivityBoundary = Activity as unknown as (props: {
  mode: "visible" | "hidden";
  children?: ReactNode;
}) => ReactNode;

function deferred<T>() {
  return Promise.withResolvers<T>();
}

function setupRoot() {
  const container = Object.assign(new EventTarget(), {
    nodeType: 1,
    nodeName: "DIV",
    tagName: "DIV",
    ownerDocument: Object.assign(new EventTarget(), { nodeType: 9, activeElement: null }),
  });
  vi.stubGlobal("window", { HTMLIFrameElement: class {} });
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  const root = createRoot(container as unknown as Element);
  onTestFinished(async () => {
    await act(() => root.unmount());
    vi.unstubAllGlobals();
  });
  return root;
}

it("key 为 null 时不请求且不 loading，key 变有效后才请求", async () => {
  const fetcher = vi.fn(async () => "ok");
  let key: string | null = null;
  const hook = await renderHook(() => useApiResource(key, fetcher));
  expect(fetcher).not.toHaveBeenCalled();
  expect(hook.current).toMatchObject({ data: undefined, loading: false, error: undefined });

  key = "a";
  await hook.rerender();
  expect(fetcher).toHaveBeenCalledTimes(1);
  await vi.waitFor(() => expect(hook.current.data).toBe("ok"));
  expect(hook.current.loading).toBe(false);
});

it("成功后写入 data、清 error、结束 loading", async () => {
  let fail = true;
  const onError = vi.fn();
  const fetcher = vi.fn(async () => {
    if (fail) throw new Error("boom");
    return 42;
  });
  const hook = await renderHook(() =>
    useApiResource<number, string>("a", fetcher, {
      mapError: (err) => (err as Error).message,
      onError,
    }),
  );
  await vi.waitFor(() => expect(hook.current.error).toBe("boom"));
  expect(hook.current.loading).toBe(false);
  expect(onError).toHaveBeenCalledTimes(1);
  expect(onError).toHaveBeenCalledWith("boom");

  fail = false;
  await act(async () => hook.current.reload());
  await vi.waitFor(() => expect(hook.current.data).toBe(42));
  expect(hook.current.error).toBeUndefined();
  expect(hook.current.loading).toBe(false);
});

it("未传 mapError 时原样写入 error 并触发 onError", async () => {
  const failure = { custom: true };
  const onError = vi.fn();
  const hook = await renderHook(() =>
    useApiResource<string>("a", async () => Promise.reject(failure), { onError }),
  );
  await vi.waitFor(() => expect(hook.current.error).toBe(failure));
  expect(onError).toHaveBeenCalledWith(failure);
  expect(hook.current.loading).toBe(false);
});

it("key 变化取消旧请求，乱序晚到的 resolve/reject 不覆盖新状态也不触发 onError", async () => {
  const first = deferred<string>();
  const signals: AbortSignal[] = [];
  const onError = vi.fn();
  let key = "old";
  const fetcher = vi.fn((signal: AbortSignal) => {
    signals.push(signal);
    return key === "old" ? first.promise : Promise.resolve("new-data");
  });
  const hook = await renderHook(() =>
    useApiResource(key, fetcher, { onError, mapError: (e) => e as Error }),
  );
  await vi.waitFor(() => expect(fetcher).toHaveBeenCalledTimes(1));
  expect(hook.current.loading).toBe(true);

  key = "new";
  await hook.rerender();
  expect(signals[0].aborted).toBe(true);
  await vi.waitFor(() => expect(hook.current.data).toBe("new-data"));

  await act(async () => {
    first.resolve("stale");
    await first.promise;
  });
  expect(hook.current.data).toBe("new-data");
  expect(hook.current.loading).toBe(false);
  expect(onError).not.toHaveBeenCalled();
});

it("reload 后旧请求迟到的 reject 不覆盖新请求也不关新请求 loading", async () => {
  const slow = deferred<string>();
  const fast = deferred<string>();
  const onError = vi.fn();
  let call = 0;
  const fetcher = vi.fn(() => (++call === 1 ? slow.promise : fast.promise));
  const hook = await renderHook(() => useApiResource("same", fetcher, { onError }));
  await vi.waitFor(() => expect(fetcher).toHaveBeenCalledTimes(1));

  await act(async () => hook.current.reload());
  await vi.waitFor(() => expect(fetcher).toHaveBeenCalledTimes(2));

  await act(async () => {
    slow.reject(new Error("old failure"));
    await slow.promise.catch(() => {});
  });
  expect(hook.current.error).toBeUndefined();
  expect(hook.current.loading).toBe(true);
  expect(onError).not.toHaveBeenCalled();

  await act(async () => fast.resolve("fresh"));
  expect(hook.current.data).toBe("fresh");
  expect(hook.current.loading).toBe(false);
  expect(onError).not.toHaveBeenCalled();
});

it("key 变 null 立即清空 data/error/loading 并中止在途请求、忽略取消 reject", async () => {
  let key: string | null = "a";
  let signal!: AbortSignal;
  const pending = deferred<string>();
  const onError = vi.fn();
  const hook = await renderHook(() =>
    useApiResource(
      key,
      (s) => {
        signal = s;
        return pending.promise;
      },
      { onError },
    ),
  );
  await vi.waitFor(() => expect(signal).toBeDefined());
  expect(hook.current.loading).toBe(true);

  key = null;
  await hook.rerender();
  expect(signal.aborted).toBe(true);
  expect(hook.current).toMatchObject({ data: undefined, loading: false, error: undefined });

  await act(async () => {
    pending.reject(new DOMException("aborted", "AbortError"));
    await pending.promise.catch(() => {});
  });
  expect(hook.current.data).toBeUndefined();
  expect(hook.current.error).toBeUndefined();
  expect(onError).not.toHaveBeenCalled();
});

it("非本 signal 取消的 AbortError（如换号 Session changed）按失败走 onError，本 signal abort 才静默忽略", async () => {
  const onError = vi.fn();
  const hook = await renderHook(() =>
    useApiResource(
      "a",
      async () => {
        throw new DOMException("Session changed", "AbortError");
      },
      { onError },
    ),
  );
  await vi.waitFor(() => expect(hook.current.error).toBeInstanceOf(DOMException));
  expect(hook.current.loading).toBe(false);
  expect(onError).toHaveBeenCalledTimes(1);
});

it("fetcher/options 每次 render 新引用不触发重拉，reload 引用稳定", async () => {
  const fetcher = vi.fn(async (signal: AbortSignal) => (signal.aborted ? "aborted" : "v"));
  const hook = await renderHook(() =>
    useApiResource("stable", (signal) => fetcher(signal), {
      mapError: (e) => String(e),
      onError: () => {},
    }),
  );
  await vi.waitFor(() => expect(hook.current.data).toBe("v"));
  const firstReload = hook.current.reload;
  await hook.rerender();
  await hook.rerender();
  expect(fetcher).toHaveBeenCalledTimes(1);
  expect(hook.current.reload).toBe(firstReload);
});

it("StrictMode 首轮 mount-cleanup-remount 只发一次有效请求", async () => {
  const fetcher = vi.fn(async () => "strict-ok");
  const root = setupRoot();
  let current: ReturnType<typeof useApiResource<string>> | undefined;
  function Probe() {
    current = useApiResource("k", fetcher);
    return null;
  }
  await act(async () => {
    root.render(createElement(StrictMode, null, createElement(Probe)));
    await Promise.resolve();
  });
  await act(async () => {});
  expect(current?.data).toBe("strict-ok");
  expect(fetcher).toHaveBeenCalledTimes(1);
});

it("<Activity> 隐藏取消在途请求且不请求，恢复同 key 保留已有 data 并重新拉取", async () => {
  let mode: "visible" | "hidden" = "visible";
  const fetches: Array<{ signal: AbortSignal; d: PromiseWithResolvers<string> }> = [];
  const root = setupRoot();

  let current: ReturnType<typeof useApiResource<string>> | undefined;
  function Probe() {
    current = useApiResource("tape", (signal) => {
      const d = Promise.withResolvers<string>();
      fetches.push({ signal, d });
      return d.promise;
    });
    return null;
  }
  const render = () =>
    act(async () => {
      root.render(createElement(ActivityBoundary, { mode }, createElement(Probe)));
      await Promise.resolve();
    });

  await render();
  expect(fetches).toHaveLength(1);
  await act(async () => fetches[0].d.resolve("first"));
  expect(current?.data).toBe("first");
  expect(current?.loading).toBe(false);

  mode = "hidden";
  await render();
  expect(fetches[0].signal.aborted).toBe(true);
  expect(fetches).toHaveLength(1);

  mode = "visible";
  await render();
  expect(fetches).toHaveLength(2);
  expect(current?.data).toBe("first");
  expect(current?.loading).toBe(true);

  await act(async () => fetches[1].d.resolve("resumed"));
  expect(current?.data).toBe("resumed");
  expect(current?.loading).toBe(false);
});

it("<Activity> 首次拉取未完成时隐藏会中止该请求，恢复重新拉取", async () => {
  let mode: "visible" | "hidden" = "visible";
  const fetches: Array<{ signal: AbortSignal; d: PromiseWithResolvers<string> }> = [];
  const root = setupRoot();
  let current: ReturnType<typeof useApiResource<string>> | undefined;
  function Probe() {
    current = useApiResource("slow", (signal) => {
      const d = Promise.withResolvers<string>();
      fetches.push({ signal, d });
      return d.promise;
    });
    return null;
  }
  const render = () =>
    act(async () => {
      root.render(createElement(ActivityBoundary, { mode }, createElement(Probe)));
      await Promise.resolve();
    });

  await render();
  expect(fetches).toHaveLength(1);
  mode = "hidden";
  await render();
  expect(fetches[0].signal.aborted).toBe(true);

  // 旧请求即使在隐藏后 resolve，也不得落地
  await act(async () => fetches[0].d.resolve("stale"));
  expect(current?.data).toBeUndefined();

  mode = "visible";
  await render();
  expect(fetches).toHaveLength(2);
  await act(async () => fetches[1].d.resolve("fresh"));
  expect(current?.data).toBe("fresh");
  expect(current?.loading).toBe(false);
});

it("手动 reload 在同步事件批次内立即进入 loading 并清 error，不等微任务执行", async () => {
  let fail = true;
  const second = deferred<string>();
  const hook = await renderHook(() =>
    useApiResource<string, string>(
      "k",
      async () => {
        if (fail) throw new Error("load failed");
        return second.promise;
      },
      { mapError: (e) => (e as Error).message },
    ),
  );
  await vi.waitFor(() => expect(hook.current.error).toBe("load failed"));
  fail = false;

  act(() => hook.current.reload());
  expect(hook.current.loading).toBe(true);
  expect(hook.current.error).toBeUndefined();

  await act(async () => second.resolve("done"));
  expect(hook.current.data).toBe("done");
  expect(hook.current.loading).toBe(false);
});

it("手动 reload 期间保留旧 data 直到新结果落定", async () => {
  const second = deferred<string>();
  let call = 0;
  const hook = await renderHook(() =>
    useApiResource("k", () => (++call === 1 ? Promise.resolve("v1") : second.promise)),
  );
  await vi.waitFor(() => expect(hook.current.data).toBe("v1"));
  await act(async () => hook.current.reload());
  expect(hook.current.data).toBe("v1");
  expect(hook.current.loading).toBe(true);
  await act(async () => second.resolve("v2"));
  expect(hook.current.data).toBe("v2");
  expect(hook.current.loading).toBe(false);
});

it("reload 失败保留旧 data 并记录 error", async () => {
  let fail = false;
  const hook = await renderHook(() =>
    useApiResource<string, string>(
      "k",
      async () => {
        if (fail) throw new Error("refresh failed");
        return "cached";
      },
      { mapError: (e) => (e as Error).message },
    ),
  );
  await vi.waitFor(() => expect(hook.current.data).toBe("cached"));
  fail = true;
  await act(async () => hook.current.reload());
  await vi.waitFor(() => expect(hook.current.error).toBe("refresh failed"));
  expect(hook.current.data).toBe("cached");
  expect(hook.current.loading).toBe(false);
});
