import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import APIKeysPage from "./page";
import { ThemeProvider } from "@/lib/theme";

const state = vi.hoisted(() => ({ mobile: false }));
vi.mock("@/lib/i18n", () => ({ useT: () => (key: string) => key }));
vi.mock("@/components/permission-guard", () => ({
  PermissionGuard: ({ children }: { children: React.ReactNode }) => children,
}));
vi.mock("@/components/filter-bar/filter-bar", () => ({ FilterBar: () => null }));
vi.mock("@/components/filter-bar/use-filter-bar", () => ({
  useFilterBar: () => ({ tokens: [], queryParams: {} }),
}));
vi.mock("@/hooks/use-mobile", () => ({ useIsMobile: () => state.mobile }));
vi.mock("@/hooks/use-paginated-list", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/hooks/use-paginated-list")>()),
  usePaginatedList: () => ({
    load: () => Promise.resolve(undefined),
    reload: () => Promise.resolve(undefined),
    items: [
      {
        id: 1,
        name: "mine",
        key: "m***",
        createdAt: "2026-12-27T00:00:00Z",
        canEditMemoryAccess: true,
        memoryAccess: "read",
      },
      {
        id: 2,
        name: "other",
        key: "o***",
        createdAt: "2026-12-27T00:00:00Z",
        canEditMemoryAccess: false,
        memoryAccess: "write",
      },
    ],
    pageInfo: { page: 1, pageSize: 10, total: 2 },
  }),
}));

describe("API Key 列表", () => {
  it.each([false, true])("旧响应也不显示记忆授权操作，移动端 %s", (mobile) => {
    state.mobile = mobile;
    const markup = renderToStaticMarkup(
      <ThemeProvider>
        <APIKeysPage />
      </ThemeProvider>,
    );
    expect(markup).toContain("other");
    expect(markup).toContain("mine");
    expect(markup).not.toContain("apikeys.memory");
  });
});
