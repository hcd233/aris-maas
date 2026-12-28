import { act, useLayoutEffect, type ReactElement, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { AuthProvider } from "@/lib/auth-context";
import { api, ApiError } from "@/lib/api-client";
import { PermissionGuard } from "@/components/permission-guard";
import { stubLocalStorage } from "../../../test/render-hook";
import { MemoryWorkspace } from "./memory-workspace";
import type { Editor } from "./use-memory-editor";

// 实际挂载认证、守卫和工作区，只用探针代替需要浏览器布局或弹层的控件。
let editor: Editor | undefined;
let select: (name: string | null) => void;
let createProject: () => void;
let confirmDiscard: (() => void) | undefined;
let strip: { selection: string | null; projects: { name: string }[] };
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace: vi.fn() }) }));
vi.mock("@/lib/i18n", () => ({
  useT: () => (key: string) => key,
  translate: (key: string) => key,
  detectBrowserLocale: () => "zh",
}));
vi.mock("@/components/page-header", () => ({
  PageHeader: ({ actions }: { actions: ReactElement<{ onClick: () => void }> }) => {
    createProject = actions.props.onClick;
    return null;
  },
}));
vi.mock("@/components/list-empty-state", () => ({ ListEmptyState: () => null }));
vi.mock("@/components/ui/alert-dialog", () => {
  const pass = ({ children }: { children: ReactNode }) => children;
  return {
    AlertDialog: ({ open, children }: { open: boolean; children: ReactNode }) =>
      open ? children : null,
    AlertDialogContent: pass,
    AlertDialogHeader: () => null,
    AlertDialogTitle: () => null,
    AlertDialogDescription: () => null,
    AlertDialogFooter: pass,
    AlertDialogCancel: () => null,
    AlertDialogAction: ({ onClick }: { onClick: () => void }) => {
      useLayoutEffect(() => {
        confirmDiscard = onClick;
        return () => {
          confirmDiscard = undefined;
        };
      });
      return null;
    },
  };
});
vi.mock("./project-strip", () => ({
  ProjectStrip: ({ onSelect, projects, selection }: { onSelect: typeof select } & typeof strip) => {
    select = onSelect;
    strip = { projects, selection };
    return null;
  },
}));
vi.mock("./preference-pane", () => ({ PreferencePane: () => null }));
vi.mock("./memory-editor", () => ({
  MemoryEditor: ({ editor: next }: { editor: Editor }) => {
    useLayoutEffect(() => {
      editor = next;
      return () => {
        editor = undefined;
      };
    });
    return null;
  },
}));

const preference = {
  error: null,
  version: 2,
  body: "before",
  updatedAt: "",
  usedChars: 6,
  maxChars: 200,
};
const profile = (id: number, permission = "user") => Response.json({ user: { id, permission } });
const fetchMock = vi.fn<typeof fetch>();
let root: ReturnType<typeof createRoot>;
async function mountWorkspace(key: string) {
  await act(async () => {
    root.render(
      <AuthProvider>
        <PermissionGuard>
          <MemoryWorkspace key={key} />
        </PermissionGuard>
      </AuthProvider>,
    );
  });
  await act(async () => select(null));
}
beforeEach(async () => {
  vi.useFakeTimers();
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  vi.stubGlobal(
    "window",
    Object.assign(new EventTarget(), { HTMLIFrameElement: class {}, setTimeout, clearTimeout }),
  );
  const doc = Object.assign(new EventTarget(), { nodeType: 9, defaultView: window });
  function element(tag: string) {
    return Object.assign(new EventTarget(), {
      tagName: tag.toUpperCase(),
      nodeType: 1,
      ownerDocument: doc,
      style: { setProperty() {} },
      setAttribute() {},
      removeAttribute() {},
      appendChild() {},
      removeChild() {},
      closest: () => null,
    });
  }
  vi.stubGlobal(
    "document",
    Object.assign(doc, {
      body: element("body"),
      createElement: element,
      createElementNS: (_namespace: string, tag: string) => element(tag),
      createTextNode: (text: string) => ({ nodeType: 3, nodeValue: text }),
    }),
  );
  stubLocalStorage().set("access_token", "first");
  vi.stubGlobal("fetch", fetchMock.mockReset().mockResolvedValueOnce(profile(1)));
  vi.spyOn(api, "memoryListProjects").mockResolvedValue({
    error: null,
    items: [],
    nextCursor: null,
  });
  vi.spyOn(api, "memoryGetPreference").mockResolvedValue(preference);
  root = createRoot(element("div") as unknown as Element);
  await mountWorkspace("initial");
  await act(async () => {
    await editor!.open({ action: "preference", preference });
  });
  await act(() => editor!.change("body", "draft"));
  await act(async () => {
    await editor!.preview();
  });
  expect(editor?.state?.preview?.values.body).toBe("draft");
});
afterEach(async () => {
  await act(() => root.unmount());
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});
async function rotate(token: string) {
  await act(async () => {
    localStorage.setItem("access_token", token);
    window.dispatchEvent(Object.assign(new Event("storage"), { key: "access_token" }));
    await vi.runOnlyPendingTimersAsync();
  });
}

async function startPreflight() {
  const project = { name: "A", version: 1, description: "old", updatedAt: "" };
  const info = Promise.withResolvers<Awaited<ReturnType<typeof api.memoryGetProject>>>();
  const quota = Promise.withResolvers<Awaited<ReturnType<typeof api.memoryQuota>>>();
  vi.spyOn(api, "memoryGetProject").mockReturnValueOnce(info.promise);
  vi.spyOn(api, "memoryQuota").mockReturnValueOnce(quota.promise);
  await act(async () => {
    editor!.close();
    await editor!.open({ action: "editProject", project });
  });
  await act(() => editor!.change("description", "private draft"));
  await act(async () => {
    void editor!.preview();
  });
  return { info, quota };
}

it.each(["network first", "denial first"])(
  "clears the workspace on either preflight denial (%s)",
  async (order) => {
    const { info, quota } = await startPreflight();
    const offline = async () => info.reject(new TypeError("offline"));
    if (order === "network first") await act(offline);
    await act(async () => quota.reject(new ApiError(200, '{"error":{"code":10002}}')));
    expect(editor).toBeUndefined();
    if (order === "denial first") await act(offline);
    expect(editor).toBeUndefined();
  },
);

it("keeps the draft for transient preflight failures", async () => {
  const { info, quota } = await startPreflight();
  await act(async () => info.reject(new ApiError(200, '{"error":{"code":10000}}')));
  await act(async () => quota.reject(new TypeError("offline")));
  expect(editor?.state?.problem?.reason).toBe("request_failed");
  expect(editor?.state?.draft.description).toBe("private draft");
  expect(editor?.canSubmit).toBe(false);
});

it("ignores a delayed preflight denial after switching accounts", async () => {
  const { info, quota } = await startPreflight();
  await act(async () => info.reject(new TypeError("offline")));
  fetchMock.mockResolvedValueOnce(profile(2));
  await rotate("different");
  await act(async () => {
    await editor!.open({ action: "newProject" });
  });
  await act(() => editor!.change("name", "second"));
  await act(async () => quota.reject(new ApiError(200, '{"error":{"code":10002}}')));
  expect(editor?.state?.draft.name).toBe("second");
});

it("pauses for a storage check and preserves the preference preview only for the same identity", async () => {
  const pending = Promise.withResolvers<Response>();
  fetchMock.mockReturnValueOnce(pending.promise);
  const put = vi
    .spyOn(api, "memoryPutPreference")
    .mockResolvedValue({ error: null, version: 3, updatedAt: "" });
  const previous = editor!;
  await rotate("renewed");
  expect(editor).toBeUndefined();
  await act(async () => pending.resolve(profile(1)));
  expect(editor?.dirty).toBe(true);
  expect(editor?.state?.draft.body).toBe("draft");
  expect(editor?.state?.preview?.values.body).toBe("draft");
  await act(async () => {
    await previous.submit();
  });
  expect(put).not.toHaveBeenCalled();
  await act(async () => {
    await editor?.submit();
  });
  expect(put).toHaveBeenCalledTimes(1);
});
it.each([
  [2, "user"],
  [1, "admin"],
] as const)(
  "drops the preview on identity or permission change (%s %s)",
  async (id, permission) => {
    fetchMock.mockResolvedValueOnce(profile(id, permission));
    await rotate("different");
    expect(editor?.state).toBeUndefined();
    expect(editor?.dirty).toBe(false);
  },
);
it.each(["logout", "pending"])("clears all editor state after %s", async (outcome) => {
  if (outcome === "pending") fetchMock.mockResolvedValueOnce(profile(1, "pending"));
  await rotate(outcome === "logout" ? "" : "withdrawn");
  expect(editor).toBeUndefined();
});

it.each(["pause-first", "success-first", "failure-first", "switch-account"])(
  "requires an original receipt check when credentials change (%s)",
  async (order) => {
    const pending = Promise.withResolvers<Awaited<ReturnType<typeof api.memoryCreateProject>>>();
    const create = vi.spyOn(api, "memoryCreateProject").mockReturnValueOnce(pending.promise);
    const receipt = vi
      .spyOn(api, "memoryCreation")
      .mockResolvedValue({ error: null, state: "absent" });
    await act(async () => {
      editor!.close();
      await editor!.open({ action: "newProject" });
    });
    await act(() => {
      editor!.change("name", "target");
      editor!.change("description", "project");
    });
    await act(async () => {
      await editor!.preview();
    });
    await act(async () => {
      void editor!.submit();
    });
    const { requestId } = create.mock.calls[0][0];
    if (order !== "pause-first") {
      // 另一标签已写入凭据，本标签尚未收到 storage 通知。
      localStorage.setItem("access_token", "renewed");
      await act(async () => {
        if (order === "failure-first") pending.reject(new Error("old request"));
        else pending.resolve({ error: null, name: "target", version: 2, updatedAt: "" });
      });
      expect(receipt).not.toHaveBeenCalled();
      expect(api.memoryListProjects).toHaveBeenCalledTimes(1);
      expect(editor).toBeUndefined();
    }
    fetchMock.mockResolvedValueOnce(profile(order === "switch-account" ? 2 : 1));
    await rotate("renewed");
    if (order === "pause-first") await act(async () => pending.reject(new Error("old request")));
    if (order === "switch-account") {
      expect(editor?.state).toBeUndefined();
      expect(receipt).not.toHaveBeenCalled();
      return;
    }
    expect(editor?.state?.requestId).toBe(requestId);
    expect(editor?.state?.recovery).toBe("receipt");
    expect(editor?.canSubmit).toBe(false);
    await act(async () => {
      await editor?.submit();
    });
    expect(create).toHaveBeenCalledTimes(1);
    await act(async () => {
      await editor?.recheck();
    });
    expect(receipt.mock.calls[0][0]).toEqual({ type: "project", project: "target", requestId });
    expect(editor?.canSubmit).toBe(true);
    expect(create).toHaveBeenCalledTimes(1);
  },
);

it("recovers an interrupted first directory while staying in preferences after renewal", async () => {
  const late = Promise.withResolvers<Awaited<ReturnType<typeof api.memoryListProjects>>>();
  const project = { name: "B", description: "d", updatedAt: "", version: 1 };
  const list = vi
    .mocked(api.memoryListProjects)
    .mockClear()
    .mockReturnValueOnce(late.promise)
    .mockResolvedValue({ error: null, items: [project], nextCursor: "next" });
  await mountWorkspace("slow");
  expect(list).toHaveBeenCalledTimes(1);
  expect(strip.selection).toBeNull();
  expect(strip.projects).toEqual([]);
  fetchMock.mockResolvedValueOnce(profile(1));
  await rotate("renewed");
  expect(list.mock.calls[0][1]?.aborted).toBe(true);
  expect(list).toHaveBeenCalledTimes(2);
  expect(strip.projects).toEqual([project]);
  expect(strip.selection).toBeNull();
  await act(async () =>
    late.resolve({ error: null, items: [{ ...project, name: "old" }], nextCursor: null }),
  );
  expect(strip.projects).toEqual([project]);
});

it.each(["select", "create"])(
  "performs the pending %s intent using the renewed identity after discard",
  async (action) => {
    const get = vi
      .spyOn(api, "memoryGetProject")
      .mockReturnValue(
        Promise.withResolvers<Awaited<ReturnType<typeof api.memoryGetProject>>>().promise,
      );
    await act(() => {
      if (action === "select") select("B");
      else createProject();
    });
    expect(confirmDiscard).toBeDefined();
    expect(editor?.dirty).toBe(true);
    fetchMock.mockResolvedValueOnce(profile(1));
    await rotate("renewed");
    expect(editor?.state?.draft.body).toBe("draft");
    expect(confirmDiscard).toBeDefined();
    await act(() => confirmDiscard!());
    expect(editor?.dirty).toBe(false);
    if (action === "select") {
      expect(get.mock.calls[0]?.[0]).toEqual({ name: "B" });
      expect(strip.selection).toBe("B");
    } else {
      expect(editor?.state?.target.action).toBe("newProject");
      expect(get).not.toHaveBeenCalled();
    }
  },
);

it("never replays an interrupted write or leaves the editor locked after same-user renewal", async () => {
  const pending = Promise.withResolvers<Awaited<ReturnType<typeof api.memoryPutPreference>>>();
  const put = vi.spyOn(api, "memoryPutPreference").mockReturnValueOnce(pending.promise);
  await act(async () => {
    void editor!.submit();
  });
  expect(editor?.busy).toBe(true);
  fetchMock.mockResolvedValueOnce(profile(1));
  await rotate("renewed");
  await act(async () => pending.resolve({ error: null, version: 3, updatedAt: "" }));
  expect(editor?.busy).toBe(false);
  expect(editor?.state?.recovery).toBe("verify");
  expect(editor?.state?.draft.body).toBe("draft");
  await act(async () => {
    await editor?.submit();
  });
  expect(put).toHaveBeenCalledTimes(1);
});
