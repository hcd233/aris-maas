import { act } from "react";
import { expect, it, vi } from "vitest";
import { renderHook, stubLocalStorage } from "../../test/render-hook";
import { useFilterListLoad, usePaginatedList } from "./use-paginated-list";
import { useOptimisticUpdate } from "./use-optimistic-update";

it.each([
  [true, false],
  [false, false],
  [true, true],
  [false, true],
])("删除后旧快照不能覆盖其他行的乐观写（写成功：%s，写先发：%s）", async (success, writeFirst) => {
  const rows = [
    { id: 1, value: 10, hits: 0 },
    { id: 2, value: 20, hits: 0 },
  ];
  const pending = Promise.withResolvers<{ items: typeof rows }>();
  const write = Promise.withResolvers<void>();
  const fetchPage = vi
    .fn()
    .mockResolvedValueOnce({ items: rows })
    .mockReturnValueOnce(pending.promise);
  const list = await renderHook(() => {
    const page = usePaginatedList<(typeof rows)[number]>({ fetchPage });
    const change = useOptimisticUpdate({
      setItems: page.setItems,
      getKey: (row) => row.id,
      update: () => write.promise,
    });
    return { ...page, change };
  });
  await act(async () => {
    await list.current.load(1, 10, undefined);
  });
  const update = () => act(() => list.current.change.apply(rows[1], { value: 21 }));
  if (writeFirst) await update();
  await act(async () => {
    void list.current.reload(undefined, undefined, { silent: true });
  });
  if (!writeFirst) await update();
  expect(list.current.loading).toBe(false);
  expect(list.current.items[1].value).toBe(21);
  if (success) await act(async () => write.resolve());
  await act(async () => pending.resolve({ items: [{ ...rows[1], hits: 5 }] }));
  expect(list.current.items).toEqual([{ id: 2, value: 21, hits: 5 }]);
  if (!success) {
    await act(async () => write.reject(new Error("failed")));
    expect(list.current.items).toEqual([{ id: 2, value: 20, hits: 5 }]);
  }
});

it("reload silent 不切 loading，刷新在途时保留旧列表", async () => {
  const first = Promise.withResolvers<{
    items: number[];
    pageInfo: { page: number; pageSize: number; total: number };
  }>();
  const second = Promise.withResolvers<{
    items: number[];
    pageInfo: { page: number; pageSize: number; total: number };
  }>();
  const fetchPage = vi.fn().mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);
  const list = await renderHook(() => usePaginatedList({ fetchPage }));

  await act(async () => {
    void list.current.load(1, 10, undefined);
  });
  await act(async () =>
    first.resolve({ items: [1, 2], pageInfo: { page: 1, pageSize: 10, total: 2 } }),
  );
  expect(list.current.loading).toBe(false);
  expect(list.current.items).toEqual([1, 2]);

  let reloaded: ReturnType<typeof list.current.reload> | undefined;
  await act(async () => {
    reloaded = list.current.reload(undefined, undefined, { silent: true });
  });
  expect(list.current.loading).toBe(false);
  expect(list.current.items).toEqual([1, 2]);

  await act(async () =>
    second.resolve({ items: [1], pageInfo: { page: 1, pageSize: 10, total: 1 } }),
  );
  await reloaded;
  expect(list.current.items).toEqual([1]);
  expect(list.current.loading).toBe(false);
});

it.each([
  { firstPage: "one" as const, expectedInitialPage: 1, expectedNextPage: 1 },
  { firstPage: "stored" as const, expectedInitialPage: 4, expectedNextPage: 3 },
])(
  "useFilterListLoad $firstPage 档首屏页码与切 query 沿用 pageSize、显式传最新 query",
  async ({ firstPage, expectedInitialPage, expectedNextPage }) => {
    stubLocalStorage();
    localStorage.setItem("filter-test.page", "4");
    localStorage.setItem("filter-test.pageSize", "50");
    const fetchPage = vi.fn(async (page: number, pageSize: number, query: string) => ({
      items: [`${query}:${page}:${pageSize}`],
      pageInfo: { page, pageSize, total: 500 },
    }));
    let query = "first";
    const hook = await renderHook(() => {
      const list = usePaginatedList<string, string>({
        fetchPage,
        persistKey: "filter-test",
        defaultPageSize: 20,
      });
      useFilterListLoad(list, query, { firstPage });
      return list;
    });
    await vi.waitFor(() => expect(hook.current.items).toEqual([`first:${expectedInitialPage}:50`]));
    expect(fetchPage).toHaveBeenLastCalledWith(
      expectedInitialPage,
      50,
      "first",
      expect.any(AbortSignal),
    );

    await act(async () => {
      await hook.current.load(3, 25, "intermediate");
    });
    query = "second";
    await hook.rerender();
    await vi.waitFor(() => expect(hook.current.items).toEqual([`second:${expectedNextPage}:25`]));
    expect(fetchPage).toHaveBeenLastCalledWith(
      expectedNextPage,
      25,
      "second",
      expect.any(AbortSignal),
    );
  },
);

it("useFilterListLoad 只认最新响应，旧查询晚到不覆盖新列表", async () => {
  const slow = Promise.withResolvers<{
    items: string[];
    pageInfo: { page: number; pageSize: number; total: number };
  }>();
  let query = "slow";
  const fetchPage = vi.fn((page: number, pageSize: number, q: string) =>
    q === "slow"
      ? slow.promise
      : Promise.resolve({ items: [q], pageInfo: { page, pageSize, total: 1 } }),
  );
  const hook = await renderHook(() => {
    const list = usePaginatedList<string, string>({ fetchPage });
    useFilterListLoad(list, query, { firstPage: "one" });
    return list;
  });
  await vi.waitFor(() => expect(fetchPage).toHaveBeenCalledTimes(1));
  query = "fast";
  await hook.rerender();
  await vi.waitFor(() => expect(hook.current.items).toEqual(["fast"]));

  await act(async () => {
    slow.resolve({ items: ["stale"], pageInfo: { page: 1, pageSize: 20, total: 1 } });
    await slow.promise;
  });
  expect(hook.current.items).toEqual(["fast"]);
  expect(hook.current.loading).toBe(false);
});

it("useFilterListLoad 的 reloadCurrent 沿用当前查询与页码，onPageChange 携带当前 query", async () => {
  const calls: Array<[number, number, string]> = [];
  const fetchPage = vi.fn(async (page: number, pageSize: number, q: string) => {
    calls.push([page, pageSize, q]);
    return { items: [`${q}-${page}`], pageInfo: { page, pageSize, total: 100 } };
  });
  let query = "alpha";
  const hook = await renderHook(() => {
    const list = usePaginatedList<string, string>({ fetchPage });
    const filterLoad = useFilterListLoad(list, query, { firstPage: "one" });
    return { ...list, ...filterLoad };
  });
  await vi.waitFor(() => expect(hook.current.items).toEqual(["alpha-1"]));

  await act(async () => hook.current.onPageChange(3, 10));
  await vi.waitFor(() => expect(hook.current.items).toEqual(["alpha-3"]));
  expect(calls.at(-1)).toEqual([3, 10, "alpha"]);

  query = "beta";
  await hook.rerender();
  await vi.waitFor(() => expect(hook.current.items).toEqual(["beta-1"]));

  await act(async () => {
    await hook.current.reloadCurrent();
  });
  expect(calls.at(-1)).toEqual([1, 10, "beta"]);
  expect(hook.current.items).toEqual(["beta-1"]);
});
