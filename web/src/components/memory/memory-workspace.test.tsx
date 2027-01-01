import { act, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it, vi } from "vitest";
import * as dialog from "@/components/ui/dialog";
import { I18nProvider } from "@/lib/i18n";
import { readMemoryTab, saveMemoryTab } from "@/lib/memory";
import { api, ApiError } from "@/lib/api-client";
import { MEMORY_DIAGNOSTIC_REASONS } from "@/lib/types";
import zh from "@/locales/zh.json";
import ja from "@/locales/ja.json";
import en from "@/locales/en.json";
import { renderHook, stubLocalStorage } from "../../../test/render-hook";
import { ProjectStrip } from "./project-strip";
import { EntryList } from "./entry-list";
import { PreferencePane } from "./preference-pane";
import { MemoryWorkspace } from "./memory-workspace";
import { MemoryEditor } from "./memory-editor";
import { QuotaMeter } from "./memory-display";
import { useMemoryEditor } from "./use-memory-editor";
import { problemOf } from "./memory-state";
import { useMemoryDirectory } from "./use-memory-directory";
import { useMemoryView } from "./use-memory-view";

const project = { name: "p1", description: "d", version: 1, updatedAt: "2026-12-27T11:00:00Z" };
const task = {
  id: "m1",
  kind: "task" as const,
  title: "title",
  description: "description",
  status: "active" as const,
  version: 2,
  updatedAt: project.updatedAt,
};
const detail = { ...task, project: "p1", body: '<img src="unsafe">\ntext', error: null };
const noop = () => {};
const render = (children: ReactNode) =>
  renderToStaticMarkup(<I18nProvider>{children}</I18nProvider>);
afterEach(() => vi.restoreAllMocks());
it("ships the same localized page and all known diagnostics in three languages", () => {
  expect(typeof MemoryWorkspace).toBe("function");
  expect(zh["nav.memory"]).toBe("记忆管理");
  const keys = (dict: Record<string, string>) =>
    Object.keys(dict)
      .filter((k) => k.startsWith("memory."))
      .sort();
  for (const lang of [en, ja, zh]) {
    expect(keys(lang)).toEqual(keys(zh));
    for (const reason of MEMORY_DIAGNOSTIC_REASONS)
      expect(keys(lang)).toContain("memory.error." + reason);
  }
});
it("keeps the preference tab before the scroller including when no project is selected", () => {
  const props = { onSelect: noop, onMore: noop, loading: false, disabled: false, hasMore: true };
  const html = render(<ProjectStrip {...props} projects={[project]} selection="p1" />);
  expect(html.indexOf('role="tab"')).toBeGreaterThan(0);
  expect(html.indexOf("overflow-x-auto")).toBeGreaterThan(html.indexOf('role="tab"'));
  expect(html.indexOf("p1")).toBeGreaterThan(html.indexOf("overflow-x-auto"));
  expect(html.match(/aria-selected="true"/g)).toHaveLength(1);
  expect(render(<ProjectStrip {...props} selection="" projects={[]} />)).not.toContain(
    'aria-selected="true"',
  );
});
it("uses the theme progress track with the exact quota range", () => {
  const html = render(
    <QuotaMeter
      part={{
        used: { count: 2 },
        remaining: { count: 8 },
        limit: { kind: "task", count: 10, perItem: 20 },
      }}
    />,
  );
  expect(html).toContain('role="progressbar"');
  expect(html).toContain('aria-valuenow="2"');
  expect(html).toContain('aria-valuemax="10"');
  expect(html).toContain("rounded-full");
  expect(html).toContain("bg-primary");
});

it("only renders explicitly opened body with the session Markdown renderer and sanitizes unsafe content", () => {
  const props = { rows: [task], onToggle: noop, onRetry: noop, onEdit: noop };
  const mdDetail = {
    ...detail,
    body: '## 小节标题\n\n**加粗正文** 与普通文字\n\n- 第一项\n- 第二项\n\n<script>alert(1)</script>\n\n[坏链接](javascript:alert(1))\n\n<img src="unsafe">\ntext',
  };
  const closed = render(<EntryList {...props} expanded={null} />);
  expect(closed).toContain('aria-expanded="false"');
  expect(closed).not.toContain("小节标题");
  const loading = render(<EntryList {...props} expanded={task} />);
  expect(loading).toContain('role="status"');
  expect(loading).toContain('data-slot="spinner"');
  expect(loading).toContain(en["common.loading"]);
  const open = render(<EntryList {...props} expanded={task} detail={mdDetail} />);
  expect(open).not.toContain('data-slot="spinner"');
  expect(open).toContain('aria-expanded="true"');
  expect(open).toContain("<h2");
  expect(open).toContain("小节标题");
  expect(open).toContain("<strong");
  expect(open).toContain("加粗正文");
  expect(open).toContain("<ul");
  expect(open).toContain("第一项");
  expect(open).toContain("text");
  expect(open).not.toContain("<script");
  expect(open).not.toContain("javascript:");
  expect(open).not.toContain("<img");
  const prefHtml = render(
    <PreferencePane
      preference={{
        error: null,
        version: 1,
        updatedAt: project.updatedAt,
        body: "## 偏好标题\n\n- **规则一**",
        usedChars: 10,
        maxChars: 750,
      }}
      onEdit={noop}
      onRefresh={noop}
    />,
  );
  expect(prefHtml).toContain("<h2");
  expect(prefHtml).toContain("偏好标题");
  expect(prefHtml).toContain("<strong");
  expect(prefHtml).toContain("规则一");
});
it("项目名按原文预览，保留未配对的星号和可逐字核对的 Markdown 正文", async () => {
  stubLocalStorage();
  const h = await renderHook(() =>
    useMemoryEditor(
      problemOf,
      () => true,
      async () => {},
    ),
  );
  await act(async () => {
    await h.current.open({ action: "newProject" });
  });
  await act(async () => {
    h.current.change("name", "release**");
    h.current.change("description", "**sources** src/**");
  });
  await act(async () => {
    await h.current.preview();
  });
  expect(h.current.state?.preview).toBeDefined();
  vi.spyOn(dialog, "DialogContent").mockImplementation(({ children }) => <>{children}</>);
  const html = render(
    <MemoryEditor account="account-1" editor={h.current} onDeleteProject={noop} onCancel={noop} />,
  );
  expect(html).toContain("release**");
  expect(html.match(/<details/g)).toHaveLength(1);
  expect(html).toContain("<strong");
  expect(html).toContain("</strong> src/**");
  expect(html).toContain("**sources** src/**");
});

it("shows a cleared preference without a zero timestamp or project controls", () => {
  const html = render(
    <PreferencePane
      preference={{
        error: null,
        version: 4,
        updatedAt: "0001-01-01T00:00:00Z",
        body: "",
        usedChars: 0,
        maxChars: 750,
      }}
      onEdit={noop}
      onRefresh={noop}
    />,
  );
  expect(html).toContain("750");
  expect(html).not.toContain("0001");
  expect(html).not.toContain(en["memory.editProject"]);
});
it("keeps the full local preference preview and latest limit on the page until confirmation", async () => {
  stubLocalStorage();
  const preference = {
    error: null,
    version: 4,
    usedChars: 3,
    maxChars: 485,
    updatedAt: "",
    body: "old",
  };
  const write = vi.spyOn(api, "memoryPutPreference");
  vi.spyOn(api, "memoryGetPreference").mockResolvedValue({ ...preference, maxChars: 490 });
  const h = await renderHook(() =>
    useMemoryEditor(
      problemOf,
      () => true,
      async () => {},
    ),
  );
  await act(async () => {
    await h.current.open({ action: "preference", preference });
  });
  await act(async () => h.current.change("body", " final\r\n<not-html> "));
  await act(async () => {
    await h.current.preview();
  });
  const html = render(
    <MemoryEditor account="account-1" editor={h.current} onDeleteProject={noop} onCancel={noop} />,
  );
  expect(html).not.toContain('role="dialog"');
  expect(html).toContain("account-1");
  expect(html).toContain("final");
  expect(html).not.toContain("<not-html");
  expect(html).toContain("&lt;not-html&gt;");
  expect(html).toContain("490");
  expect(html).toContain("old");
  expect(html).toContain(en["memory.confirmSave"]);
  expect(write).not.toHaveBeenCalled();
});

it("does not auto-page; retains rows and cursor on append failure and rejects a late page after reset", async () => {
  stubLocalStorage();
  const list = vi
    .spyOn(api, "memoryListProjects")
    .mockResolvedValueOnce({ error: null, items: [project], nextCursor: "more" })
    .mockRejectedValueOnce(new ApiError(200, '{"diagnostic":{"reason":"invalid_cursor"}}'));
  const hook = await renderHook(() => useMemoryDirectory(problemOf));
  await act(async () => {
    await hook.current.projects.read({});
  });
  expect(list).toHaveBeenCalledTimes(1);
  await act(async () => {
    await hook.current.projects.more({});
  });
  expect(list.mock.calls[1][0]).toMatchObject({ limit: 20, cursor: "more" });
  expect(hook.current.projects.items).toEqual([project]);
  expect(hook.current.projects.error?.reason).toBe("invalid_cursor");
  const late = Promise.withResolvers<Awaited<ReturnType<typeof api.memoryListProjects>>>();
  list.mockReturnValueOnce(late.promise);
  await act(async () => {
    void hook.current.projects.more({});
    hook.current.projects.reset();
    late.resolve({ error: null, items: [project], nextCursor: "stale" });
  });
  expect(hook.current.projects.items).toEqual([]);
  expect(hook.current.projects.cursor).toBeNull();
});
it("ignores even a successful directory response when verified credentials changed during flight", async () => {
  stubLocalStorage();
  let current = true;
  const late = Promise.withResolvers<Awaited<ReturnType<typeof api.memoryListProjects>>>();
  vi.spyOn(api, "memoryListProjects").mockReturnValue(late.promise);
  const h = await renderHook(() => useMemoryView(problemOf, () => current));
  current = false;
  await act(async () => late.resolve({ error: null, items: [project], nextCursor: "old-account" }));
  expect(h.current.projects.items).toEqual([]);
  expect(h.current.projects.cursor).toBeNull();
});

it("retries only reads after a saved preference could not refresh", async () => {
  stubLocalStorage();
  vi.spyOn(api, "memoryListProjects").mockResolvedValue({
    error: null,
    items: [],
    nextCursor: null,
  });
  const pref = { error: null, version: 3, body: "", maxChars: 200, usedChars: 0, updatedAt: "" };
  const read = vi.spyOn(api, "memoryGetPreference").mockResolvedValue(pref);
  const write = vi.spyOn(api, "memoryClearPreference");
  const h = await renderHook(() => useMemoryView(problemOf));
  read.mockClear().mockRejectedValueOnce(new Error("raw"));
  await act(async () => {
    await h.current.afterSave({
      target: { action: "clear", preference: { ...pref, version: 2, body: "old" } },
      preview: { values: { name: "", description: "", title: "", body: "old" } },
    });
  });
  expect(h.current.notice).toBe("refresh_failed");
  expect(h.current.preference).toBeUndefined();
  await act(async () => {
    await h.current.retryRefresh();
  });
  expect(h.current.preference?.version).toBe(3);
  expect(read).toHaveBeenCalledTimes(2);
  expect(write).not.toHaveBeenCalled();
});

it("does not report a late failed preference read after another selection replaces it", async () => {
  stubLocalStorage();
  vi.spyOn(api, "memoryListProjects").mockResolvedValue({
    error: null,
    items: [project],
    nextCursor: null,
  });
  vi.spyOn(api, "memoryGetProject").mockResolvedValue({ ...project, error: null });
  vi.spyOn(api, "memoryQuota").mockResolvedValue({
    error: null,
    projectVersion: 1,
    partitions: [],
  });
  vi.spyOn(api, "memoryList").mockResolvedValue({
    error: null,
    project: "p1",
    items: [],
    nextCursor: null,
  });
  const late = Promise.withResolvers<Awaited<ReturnType<typeof api.memoryGetPreference>>>();
  vi.spyOn(api, "memoryGetPreference")
    .mockResolvedValueOnce({
      error: null,
      version: 1,
      body: "",
      maxChars: 100,
      usedChars: 0,
      updatedAt: "",
    })
    .mockReturnValue(late.promise);
  const h = await renderHook(() => useMemoryView(problemOf));
  await act(async () => {
    void h.current.afterSave({
      target: {
        action: "preference",
        preference: {
          error: null,
          version: 1,
          body: "",
          usedChars: 0,
          maxChars: 100,
          updatedAt: "",
        },
      },
      preview: { values: { name: "", description: "", title: "", body: "new" } },
    });
  });
  await act(async () => {
    await h.current.select(project.name);
  });
  await act(async () => {
    late.reject(new Error("old"));
  });
  expect(h.current.notice).toBeUndefined();
  expect(h.current.issue).toBeUndefined();
});

it("allows tabbing to preferences without selecting them when the old project is missing", () => {
  const html = render(
    <ProjectStrip
      projects={[]}
      selection="missing"
      disabled={false}
      hasMore={false}
      loading={false}
      onMore={noop}
      onSelect={noop}
    />,
  );
  expect(html).toMatch(/role="tab"[^>]*tabindex="0"/i);
  expect(html).not.toContain('aria-selected="true"');
});

function mockProject() {
  stubLocalStorage();
  const projects = vi
    .spyOn(api, "memoryListProjects")
    .mockResolvedValue({ error: null, items: [project], nextCursor: null });
  const get = vi
    .spyOn(api, "memoryGetProject")
    .mockImplementation(async ({ name }) => ({ ...project, name, error: null }));
  const quota = vi
    .spyOn(api, "memoryQuota")
    .mockResolvedValue({ error: null, projectVersion: project.version, partitions: [] });
  const list = vi.spyOn(api, "memoryList").mockImplementation(async ({ project }) => ({
    error: null,
    project,
    items: [task],
    nextCursor: null,
  }));
  return { projects, get, quota, list };
}

it.each(["first", "append"])(
  "checks the project again before accepting the %s page when it changes after quota",
  async (page) => {
    const { get, list } = mockProject();
    const read = vi.spyOn(api, "memoryGet").mockResolvedValue(detail);
    const replacement = { ...task, id: "new", title: "replacement" };
    const late = Promise.withResolvers<Awaited<ReturnType<typeof api.memoryList>>>();
    if (page === "append")
      list.mockResolvedValueOnce({ error: null, project: "p1", items: [task], nextCursor: "more" });
    list.mockReturnValueOnce(late.promise);
    const h = await renderHook(() => useMemoryView(problemOf));
    if (page === "append") {
      await act(async () => {
        await h.current.select(project.name);
      });
      await act(async () => {
        await h.current.toggle(task);
      });
      expect(h.current.detail?.body).toBe(detail.body);
      await act(async () => {
        void h.current.moreEntries();
      });
      await vi.waitFor(() => expect(list).toHaveBeenCalledTimes(2));
      expect(list.mock.calls.at(-1)?.[0].cursor).toBe("more");
    } else {
      await act(async () => {
        void h.current.select(project.name);
      });
      await vi.waitFor(() => expect(list).toHaveBeenCalledTimes(1));
    }
    expect(h.current.quota?.projectVersion).toBe(1);
    expect(list).toHaveBeenCalledTimes(page === "append" ? 2 : 1);
    const verification = Promise.withResolvers<Awaited<ReturnType<typeof api.memoryGetProject>>>();
    get.mockReturnValueOnce(verification.promise);
    await act(async () =>
      late.resolve({ error: null, project: "p1", items: [replacement], nextCursor: "new-page" }),
    );
    expect(h.current.entries.items).not.toContainEqual(replacement);
    await act(async () => verification.resolve({ ...project, error: null, version: 9 }));
    await act(async () => {
      await h.current.toggle(replacement);
    });
    expect(read).toHaveBeenCalledTimes(page === "append" ? 1 : 0);
    expect(h.current.issue?.reason).toBe("version_conflict");
    expect(h.current.view).toBeUndefined();
    expect(h.current.detail).toBeUndefined();
    expect(h.current.entries.items).toEqual([]);
    expect(h.current.entries.cursor).toBeNull();
  },
);

it("does not accept unverified pages or query the new account after a late list", async () => {
  const { get, list } = mockProject();
  let current = true;
  const h = await renderHook(() => useMemoryView(problemOf, () => current));
  get
    .mockImplementationOnce(async ({ name }) => ({ ...project, name, error: null }))
    .mockRejectedValueOnce(new TypeError("offline"));
  await act(async () => {
    void h.current.select(project.name);
  });
  await vi.waitFor(() => expect(h.current.entries.error?.reason).toBe("request_failed"));
  const late = Promise.withResolvers<Awaited<ReturnType<typeof api.memoryList>>>();
  list.mockReturnValueOnce(late.promise);
  await act(async () => {
    void h.current.filter("task");
  });
  get.mockClear();
  current = false;
  await act(async () =>
    late.resolve({ error: null, project: "p1", items: [task], nextCursor: null }),
  );
  expect(get).not.toHaveBeenCalled();
  expect(h.current.entries.items).toEqual([]);
});

it("invalidates a recreated project before any row can open and requires a verified reload", async () => {
  const { get, quota } = mockProject();
  const read = vi.spyOn(api, "memoryGet").mockResolvedValue(detail);
  const h = await renderHook(() => useMemoryView(problemOf));
  await act(async () => {
    await h.current.select(project.name);
  });
  quota.mockResolvedValue({ error: null, projectVersion: 9, partitions: [] });
  await act(async () => {
    await h.current.filter("task", "done");
  });
  await act(async () => {
    await h.current.toggle(task);
  });
  expect(read).not.toHaveBeenCalled();
  expect(h.current.entries.items).toEqual([]);
  expect(h.current.view).toBeUndefined();
  expect(h.current.issue?.reason).toBe("version_conflict");
  get.mockResolvedValue({ ...project, error: null, version: 9, description: "replacement" });
  await act(async () => {
    await h.current.refresh();
  });
  expect(h.current.view?.project.description).toBe("replacement");
  expect(h.current.view?.kind).toBe("task");
  expect(h.current.entries.items).toEqual([task]);
});

it("does not expose rows while the project version is still being checked; ordinary quota errors keep rows readable", async () => {
  const { quota } = mockProject();
  const read = vi.spyOn(api, "memoryGet").mockResolvedValue(detail);
  const h = await renderHook(() => useMemoryView(problemOf));
  await act(async () => {
    await h.current.select(project.name);
  });
  const pending = Promise.withResolvers<Awaited<ReturnType<typeof api.memoryQuota>>>();
  quota.mockReturnValueOnce(pending.promise);
  await act(async () => {
    void h.current.filter("task");
  });
  expect(h.current.entries.items).toEqual([]);
  await act(async () => pending.reject(new Error("offline")));
  expect(h.current.quotaError?.reason).toBe("request_failed");
  expect(h.current.entries.items).toEqual([task]);
  await act(async () => {
    await h.current.toggle(task);
  });
  expect(read).toHaveBeenCalledTimes(1);
});

it("uses the destination task filter, not the previous project filter, after failure", async () => {
  const { get, list } = mockProject();
  const h = await renderHook(() => useMemoryView(problemOf));
  await act(async () => {
    await h.current.select(project.name);
  });
  await act(async () => {
    await h.current.filter("task", "done");
  });
  get.mockRejectedValueOnce(new Error("offline"));
  await act(async () => {
    await h.current.select("B");
  });
  await act(async () => {
    await h.current.refresh();
  });
  expect(h.current.view).toMatchObject({ project: { name: "B" }, kind: "task", status: "all" });
  expect(list.mock.calls.at(-1)?.[0]).not.toHaveProperty("status");
});

it.each(["refresh", "retryRefresh"] as const)(
  "retries a saved experience through %s without issuing a write",
  async (method) => {
    const { get, list } = mockProject();
    const write = vi.spyOn(api, "memoryPublish");
    const h = await renderHook(() => useMemoryView(problemOf));
    await act(async () => {
      await h.current.select(project.name);
    });
    await act(async () => {
      await h.current.filter("experience");
    });
    get.mockRejectedValueOnce(new Error("offline"));
    await act(async () => {
      await h.current.afterSave({
        target: { action: "publish", kind: "experience", project },
        preview: { values: { title: "n", description: "ctx", body: "b", name: "" } },
      });
    });
    expect(h.current.notice).toBe("refresh_failed");
    await act(async () => {
      await h.current[method]();
    });
    expect(list.mock.calls.at(-1)?.[0]).toMatchObject({ project: "p1", kind: "experience" });
    expect(write).not.toHaveBeenCalled();
  },
);

it.each(["refresh", "retryRefresh"] as const)(
  "does not redirect a saved B to the first project after B disappears (%s)",
  async (method) => {
    const { get, list } = mockProject();
    const write = vi.spyOn(api, "memoryPublish");
    const h = await renderHook(() => useMemoryView(problemOf));
    await act(async () => {
      await h.current.select("B");
    });
    await act(async () => {
      await h.current.filter("experience");
    });
    const target = { ...project, name: "B" };
    get
      .mockClear()
      .mockRejectedValue(new ApiError(200, '{"diagnostic":{"reason":"project_not_found"}}'));
    list.mockClear();
    await act(async () => {
      await h.current.afterSave({
        target: { action: "publish", kind: "experience", project: target },
        preview: { values: { title: "n", description: "d", body: "b", name: "" } },
      });
    });
    expect(h.current.issue?.reason).toBe("project_not_found");
    expect(h.current.notice).toBe("refresh_failed");
    await act(async () => {
      await h.current[method]();
    });
    expect(h.current.view).toBeUndefined();
    expect(h.current.issue?.reason).toBe("project_not_found");
    expect(h.current.notice).not.toBe("saved");
    expect(get.mock.calls.map(([req]) => req.name)).toEqual(["B", "B"]);
    expect(list).not.toHaveBeenCalled();
    expect(write).not.toHaveBeenCalled();
  },
);

it("does not put a second-page selection before the actual second page after refresh", async () => {
  const { projects } = mockProject();
  const rows = Array.from({ length: 30 }, (_, i) => ({ ...project, name: `P${i + 1}` }));
  projects.mockImplementation(async ({ cursor }) => ({
    error: null,
    items: cursor ? rows.slice(20) : rows.slice(0, 20),
    nextCursor: cursor ? null : "more",
  }));
  const h = await renderHook(() => useMemoryView(problemOf));
  await act(async () => {
    await h.current.projects.more({});
  });
  await act(async () => {
    await h.current.select("P30");
  });
  await act(async () => {
    await h.current.refresh();
  });
  expect(h.current.selection).toBe("P30");
  await act(async () => {
    await h.current.projects.more({});
  });
  expect(h.current.projects.items.map((p) => p.name)).toEqual(rows.map((p) => p.name));
});

it("isolates A → preferences → A, restores unchanged task state and drops changed project details", async () => {
  stubLocalStorage();
  vi.spyOn(api, "memoryListProjects").mockResolvedValue({
    error: null,
    items: [project],
    nextCursor: null,
  });
  const get = vi.spyOn(api, "memoryGetProject").mockResolvedValue({ ...project, error: null });
  vi.spyOn(api, "memoryQuota").mockResolvedValue({
    error: null,
    projectVersion: 1,
    partitions: [],
  });
  const list = vi
    .spyOn(api, "memoryList")
    .mockResolvedValue({ error: null, project: "p1", items: [task], nextCursor: null });
  const late = Promise.withResolvers<typeof detail>();
  const read = vi
    .spyOn(api, "memoryGet")
    .mockReturnValueOnce(late.promise)
    .mockResolvedValue(detail);
  const pref = vi.spyOn(api, "memoryGetPreference").mockResolvedValue({
    error: null,
    body: "private",
    version: 2,
    maxChars: 250,
    usedChars: 7,
    updatedAt: "",
  });
  const h = await renderHook(() => useMemoryView(problemOf));
  expect(h.current.selection).toBeNull();
  expect(pref).toHaveBeenCalledTimes(1);
  expect(h.current.view).toBeUndefined();
  await act(async () => {
    await h.current.select("p1");
  });
  expect(h.current.view?.kind).toBe("knowledge");
  await act(async () => {
    await h.current.filter("task", "active");
  });
  await act(async () => {
    void h.current.toggle(task);
  });
  await act(async () => {
    await h.current.select(null);
  });
  expect(h.current.detail).toBeUndefined();
  await act(async () => {
    await h.current.select("p1");
  });
  expect(h.current.view?.status).toBe("active");
  expect(read).toHaveBeenCalledTimes(2);
  await act(async () => late.resolve({ ...detail, body: "stale" }));
  expect(h.current.detail?.body).toBe(detail.body);
  expect(list).toHaveBeenCalledTimes(2);
  await act(async () => {
    await h.current.select(null);
  });
  get.mockResolvedValue({ ...project, error: null, version: 5 });
  vi.mocked(api.memoryQuota).mockResolvedValueOnce({
    error: null,
    projectVersion: 5,
    partitions: [],
  });
  await act(async () => {
    await h.current.select("p1");
  });
  expect(h.current.expanded).toBeNull();
  expect(h.current.detail).toBeUndefined();
  expect(list).toHaveBeenCalledTimes(3);
  expect(h.current.view?.project.version).toBe(5);
  expect(h.current.entries.items).toEqual([task]);
});

it("首次进入默认选中个人偏好并加载项目页签，不自动打开第一个项目", async () => {
  stubLocalStorage();
  const projects = vi
    .spyOn(api, "memoryListProjects")
    .mockResolvedValue({ error: null, items: [project], nextCursor: null });
  const getProject = vi
    .spyOn(api, "memoryGetProject")
    .mockResolvedValue({ ...project, error: null });
  const pref = vi.spyOn(api, "memoryGetPreference").mockResolvedValue({
    error: null,
    body: "偏好正文",
    version: 1,
    maxChars: 100,
    usedChars: 4,
    updatedAt: "",
  });
  const list = vi.spyOn(api, "memoryList").mockResolvedValue({
    error: null,
    project: "p1",
    items: [],
    nextCursor: null,
  });
  const h = await renderHook(() => useMemoryView(problemOf, () => true, 77));
  expect(h.current.selection).toBeNull();
  expect(h.current.preference?.body).toBe("偏好正文");
  expect(h.current.projects.items).toEqual([project]);
  expect(h.current.view).toBeUndefined();
  expect(getProject).not.toHaveBeenCalled();
  expect(list).not.toHaveBeenCalled();
  expect(projects).toHaveBeenCalledTimes(1);
  expect(pref).toHaveBeenCalledTimes(1);
});

function mockTwoProjects() {
  stubLocalStorage();
  const p2 = { ...project, name: "p2", version: 3 };
  vi.spyOn(api, "memoryListProjects").mockResolvedValue({
    error: null,
    items: [project, p2],
    nextCursor: null,
  });
  const versionOf = (name: string) => (name === "p2" ? 3 : 1);
  vi.spyOn(api, "memoryGetProject").mockImplementation(async ({ name }) => ({
    ...project,
    name,
    version: versionOf(name),
    error: null,
  }));
  vi.spyOn(api, "memoryQuota").mockImplementation(async ({ project: name }) => ({
    error: null,
    projectVersion: versionOf(name),
    partitions: [],
  }));
  vi.spyOn(api, "memoryList").mockImplementation(async ({ project: name }) => ({
    error: null,
    project: name,
    items: [],
    nextCursor: null,
  }));
  vi.spyOn(api, "memoryGetPreference").mockResolvedValue({
    error: null,
    body: "全局偏好",
    version: 2,
    maxChars: 100,
    usedChars: 4,
    updatedAt: "",
  });
}

it("切到项目页签后按账号写入本地记录，切回个人偏好也记录为偏好", async () => {
  mockTwoProjects();
  const first = await renderHook(() => useMemoryView(problemOf, () => true, 77));
  expect(first.current.selection).toBeNull();
  await act(async () => {
    await first.current.select("p2");
  });
  expect(first.current.selection).toBe("p2");
  expect(readMemoryTab(77)).toBe("p2");
  expect(readMemoryTab(88)).toBeNull();

  await act(async () => {
    await first.current.select(null);
  });
  expect(readMemoryTab(77)).toBeNull();
});

it("有本地项目页签记录时再次进入恢复该项目，其他账号不受影响", async () => {
  mockTwoProjects();
  saveMemoryTab(77, "p2");
  saveMemoryTab(88, "p1");
  const second = await renderHook(() => useMemoryView(problemOf, () => true, 77));
  expect(second.current.selection).toBe("p2");
  expect(second.current.view?.project.name).toBe("p2");
  expect(readMemoryTab(88)).toBe("p1");
});

it("首次恢复的上次项目已删除时回退个人偏好并更新本地记录", async () => {
  mockTwoProjects();
  saveMemoryTab(77, "gone");
  vi.spyOn(api, "memoryGetProject").mockRejectedValue(
    new ApiError(200, '{"diagnostic":{"reason":"project_not_found"}}'),
  );
  const h = await renderHook(() => useMemoryView(problemOf, () => true, 77));
  await vi.waitFor(() => expect(h.current.preference?.body).toBe("全局偏好"));
  expect(h.current.selection).toBeNull();
  expect(h.current.issue).toBeUndefined();
  expect(readMemoryTab(77)).toBeNull();
});

it("恢复上次项目遇到临时网络错误时保留该项目定位并可通过重试恢复", async () => {
  mockTwoProjects();
  saveMemoryTab(77, "p2");
  const getProject = vi
    .spyOn(api, "memoryGetProject")
    .mockRejectedValueOnce(new TypeError("offline"))
    .mockImplementation(async ({ name }) => ({
      ...project,
      name,
      version: name === "p2" ? 3 : 1,
      error: null,
    }));
  const h = await renderHook(() => useMemoryView(problemOf, () => true, 77));
  await vi.waitFor(() => expect(h.current.issue?.reason).toBe("request_failed"));
  expect(h.current.selection).toBe("p2");
  expect(readMemoryTab(77)).toBe("p2");

  await act(async () => {
    await h.current.refresh();
  });
  expect(h.current.issue).toBeUndefined();
  expect(h.current.view?.project.name).toBe("p2");
  expect(getProject).toHaveBeenLastCalledWith({ name: "p2" }, expect.any(AbortSignal));
});
