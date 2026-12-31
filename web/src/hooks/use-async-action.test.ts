import { act } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { showErrorToast } from "@/lib/api-error-handler";
import { renderHook } from "../../test/render-hook";
import { useAsyncAction } from "./use-async-action";

vi.mock("@/lib/api-error-handler", () => ({
  showErrorToast: vi.fn(),
}));

afterEach(() => {
  vi.clearAllMocks();
});

it("初始 busy=false，成功后 busy 复位并返回结果，onSuccess 收到 result 与 args", async () => {
  const onSuccess = vi.fn();
  const fn = vi.fn(async (a: number, b: string) => ({ sum: a + b.length }));
  const hook = await renderHook(() => useAsyncAction(fn, { onSuccess }));

  expect(hook.current.busy).toBe(false);
  let out: { sum: number } | undefined;
  await act(async () => {
    out = await hook.current.run(3, "abcd");
  });
  expect(out).toEqual({ sum: 7 });
  expect(fn).toHaveBeenCalledTimes(1);
  expect(fn).toHaveBeenCalledWith(3, "abcd");
  expect(onSuccess).toHaveBeenCalledWith({ sum: 7 }, [3, "abcd"]);
  expect(hook.current.busy).toBe(false);
  expect(showErrorToast).not.toHaveBeenCalled();
});

it("同 tick 连续两次调用只执行一次 fn，在途期间第二次返回 undefined", async () => {
  const d = Promise.withResolvers<string>();
  const fn = vi.fn(() => d.promise);
  const onSuccess = vi.fn();
  const hook = await renderHook(() => useAsyncAction(fn, { onSuccess }));

  let first!: Promise<string | undefined>;
  let second!: Promise<string | undefined>;
  await act(async () => {
    first = hook.current.run();
    second = hook.current.run();
  });
  expect(hook.current.busy).toBe(true);
  expect(fn).toHaveBeenCalledTimes(1);
  await expect(second).resolves.toBeUndefined();

  await act(async () => d.resolve("done"));
  await expect(first).resolves.toBe("done");
  expect(onSuccess).toHaveBeenCalledTimes(1);
  expect(hook.current.busy).toBe(false);

  // settle 后恢复可再次执行
  const d2 = Promise.withResolvers<string>();
  fn.mockReturnValueOnce(d2.promise);
  await act(async () => {
    void hook.current.run();
  });
  expect(fn).toHaveBeenCalledTimes(2);
  expect(hook.current.busy).toBe(true);
  await act(async () => d2.resolve("done2"));
  expect(hook.current.busy).toBe(false);
});

it("fn reject 时调用自定义 onError、返回 undefined 并复位 busy，可再次执行", async () => {
  const failure = new Error("bad");
  const onError = vi.fn();
  const onSuccess = vi.fn();
  const fn = vi.fn().mockRejectedValueOnce(failure).mockResolvedValueOnce("ok");
  const hook = await renderHook(() => useAsyncAction(fn, { onError, onSuccess }));

  let out: string | undefined = "sentinel";
  await act(async () => {
    out = await hook.current.run();
  });
  expect(out).toBeUndefined();
  expect(onError).toHaveBeenCalledTimes(1);
  expect(onError).toHaveBeenCalledWith(failure);
  expect(onSuccess).not.toHaveBeenCalled();
  expect(showErrorToast).not.toHaveBeenCalled();
  expect(hook.current.busy).toBe(false);

  await act(async () => {
    out = await hook.current.run();
  });
  expect(out).toBe("ok");
  expect(hook.current.busy).toBe(false);
});

it.each([{ errorTitle: "保存失败" }, {}])(
  "未传 onError 时默认走 showErrorToast（options=%j）",
  async ({ errorTitle }) => {
    const failure = new Error("network");
    const fn = vi.fn().mockRejectedValue(failure);
    const hook = await renderHook(() => useAsyncAction(fn, { errorTitle }));
    await act(async () => {
      await hook.current.run();
    });
    expect(showErrorToast).toHaveBeenLastCalledWith(
      failure,
      errorTitle ? { title: errorTitle } : undefined,
    );
    expect(hook.current.busy).toBe(false);
  },
);

it.each([
  {
    mode: "sync",
    makeError: () => new Error("refresh sync failed"),
  },
  { mode: "async", makeError: () => new Error("refresh async failed") },
])(
  "onSuccess $mode 抛错时不调用 onError、不误弹 toast，busy 仍复位且错误向上抛出",
  async ({ mode, makeError }) => {
    const expectedErr = makeError();
    const onError = vi.fn();
    const fn = vi.fn(async () => "saved");
    const hook = await renderHook(() =>
      useAsyncAction(fn, {
        onError,
        onSuccess:
          mode === "sync"
            ? () => {
                throw expectedErr;
              }
            : async () => {
                throw expectedErr;
              },
      }),
    );

    await act(async () => {
      await expect(hook.current.run()).rejects.toBe(expectedErr);
    });
    expect(onError).not.toHaveBeenCalled();
    expect(showErrorToast).not.toHaveBeenCalled();
    expect(hook.current.busy).toBe(false);
  },
);

it("run 调用最新的 fn 与 options 闭包，且 run 引用稳定", async () => {
  const firstFn = vi.fn(async () => "first");
  const secondFn = vi.fn(async () => "second");
  let currentFn = firstFn;
  let label = "a";
  const onSuccess = vi.fn();
  const hook = await renderHook(() =>
    useAsyncAction(currentFn, { onSuccess: (r) => onSuccess(r, label) }),
  );
  const firstRun = hook.current.run;
  currentFn = secondFn;
  label = "b";
  await hook.rerender();
  expect(hook.current.run).toBe(firstRun);

  await act(async () => {
    await hook.current.run();
  });
  expect(firstFn).not.toHaveBeenCalled();
  expect(secondFn).toHaveBeenCalledTimes(1);
  expect(onSuccess).toHaveBeenCalledWith("second", "b");
});
