import { act } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderHook, stubLocalStorage } from "../../../test/render-hook";
import { api, ApiError } from "@/lib/api-client";
import { useMemoryEditor } from "./use-memory-editor";
import { readForReview } from "./memory-command";
import { problemOf } from "./memory-state";

const project = { name: "p", description: "d", version: 2, updatedAt: "" };
const entry = {
  id: "m",
  kind: "task" as const,
  status: "active" as const,
  title: "todo",
  description: "ctx",
  body: "abc",
  version: 4,
  updatedAt: "",
};
const part = {
  limit: { kind: "task" as const, count: 10, perItem: 100 },
  used: { count: 2 },
  remaining: { count: 8 },
};
const quota = { error: null, projectVersion: 2, partitions: [part] };
const stamp = { error: null, version: 3, updatedAt: "" };
const ok = () => true;
const after = vi.fn(async () => {});
beforeEach(() => {
  stubLocalStorage();
  after.mockClear();
  vi.spyOn(api, "memoryGetProject").mockResolvedValue({ ...project, error: null });
  vi.spyOn(api, "memoryQuota").mockResolvedValue(quota);
  vi.spyOn(api, "memoryGet").mockResolvedValue({ ...entry, error: null, project: "p" });
});
afterEach(() => vi.restoreAllMocks());
const setup = () => renderHook(() => useMemoryEditor(problemOf, ok, after));
it("requires a new preview after edits and only sends status + the version once", async () => {
  const write = vi
    .spyOn(api, "memoryUpdate")
    .mockResolvedValue({ ...stamp, project: "p", id: "m" });
  const h = await setup();
  await act(async () => {
    await h.current.open({ action: "status", project, entry });
  });
  expect(write).not.toHaveBeenCalled();
  await act(async () => {
    await Promise.all([h.current.submit(), h.current.submit()]);
  });
  expect(write).toHaveBeenCalledTimes(1);
  expect(write.mock.calls[0][0]).toEqual({
    project: "p",
    id: "m",
    expectedVersion: 4,
    status: "done",
  });
  expect(after).toHaveBeenCalledTimes(1);
});
it("normalizes multiline fields, invalidates preview on back and sends only changed fields", async () => {
  const write = vi
    .spyOn(api, "memoryUpdate")
    .mockResolvedValue({ ...stamp, project: "p", id: "m" });
  const h = await setup();
  await act(async () => {
    await h.current.open({ action: "edit", project, entry });
  });
  await act(async () => h.current.change("body", " x\r\ny "));
  expect(h.current.dirty).toBe(true);
  await act(async () => {
    await h.current.preview();
  });
  expect(h.current.state?.preview?.values.body).toBe("x\ny");
  await act(async () => h.current.back());
  await act(async () => {
    await h.current.submit();
  });
  expect(write).not.toHaveBeenCalled();
  await act(async () => {
    await h.current.preview();
  });
  await act(async () => {
    await h.current.submit();
  });
  expect(write.mock.calls[0][0]).toEqual({
    id: "m",
    project: "p",
    expectedVersion: 4,
    body: "x\ny",
  });
});
it.each(["absent", "created", "deleted", "renamed", "unavailable"])(
  "checks the %s receipt without replay",
  async (state) => {
    const id = vi.spyOn(crypto, "randomUUID");
    const publish = vi
      .spyOn(api, "memoryPublish")
      .mockRejectedValueOnce(new TypeError("private"))
      .mockResolvedValue({ ...stamp, id: "m", project: "p" });
    const receipt = vi.spyOn(api, "memoryCreation");
    if (state === "unavailable") receipt.mockRejectedValue(new Error("failed"));
    else receipt.mockResolvedValue({ error: null, state });
    const h = await setup();
    await act(async () => {
      await h.current.open({ action: "publish", project, kind: "task" });
    });
    await act(async () => {
      h.current.change("title", "todo");
      h.current.change("description", "ctx");
      h.current.change("body", "abc");
    });
    await act(async () => {
      await h.current.preview();
    });
    expect(id).not.toHaveBeenCalled();
    await act(async () => {
      await h.current.submit();
    });
    expect(receipt).toHaveBeenCalledTimes(1);
    expect(publish).toHaveBeenCalledTimes(1);
    expect(after).toHaveBeenCalledTimes(state === "created" ? 1 : 0);
    await act(async () => {
      await h.current.submit();
    });
    expect(publish).toHaveBeenCalledTimes(state === "absent" ? 2 : 1);
    if (state === "absent") {
      expect(publish.mock.calls[0][0]).toEqual(publish.mock.calls[1][0]);
      expect(id).toHaveBeenCalledTimes(1);
    }
  },
);
it("rejects stale quota and never binds an old draft to a different project version", async () => {
  vi.mocked(api.memoryQuota).mockResolvedValue({ ...quota, projectVersion: 3 });
  const h = await setup();
  await act(async () => {
    await h.current.open({ action: "edit", project, entry });
  });
  await act(async () => h.current.change("body", "private"));
  await act(async () => {
    await h.current.preview();
  });
  expect(h.current.state?.preview).toBeUndefined();
  expect(h.current.state?.draft.body).toBe("private");
  expect(h.current.state?.problem?.reason).toBe("version_conflict");
});
it("checks the original creation UUID after a malformed success and preserves the draft", async () => {
  const send = vi.fn<typeof fetch>().mockResolvedValueOnce(Response.json({}));
  vi.stubGlobal("fetch", send);
  const receipt = vi.spyOn(api, "memoryCreation").mockRejectedValue(new TypeError("offline"));
  const h = await setup();
  await act(async () => {
    await h.current.open({ action: "newProject" });
  });
  await act(() => {
    h.current.change("name", "target");
    h.current.change("description", "private");
  });
  await act(async () => {
    await h.current.preview();
  });
  await act(async () => {
    await h.current.submit();
  });
  const { requestId } = JSON.parse(String(send.mock.calls[0][1]?.body));
  expect(requestId).toBeTruthy();
  expect(receipt.mock.calls[0]?.[0]).toEqual({ type: "project", project: "target", requestId });
  expect(h.current.state?.requestId).toBe(requestId);
  expect(h.current.state?.draft.description).toBe("private");
  expect(h.current.state?.recovery).toBe("receipt");
  expect(h.current.canSubmit).toBe(false);
  expect(after).not.toHaveBeenCalled();
});

it("reads back an unconfirmed update without discarding or replaying the edit", async () => {
  const send = vi.fn<typeof fetch>().mockResolvedValueOnce(Response.json({ error: null }));
  vi.stubGlobal("fetch", send);
  const h = await setup();
  await act(async () => {
    await h.current.open({ action: "edit", project, entry });
  });
  await act(() => h.current.change("body", "private"));
  await act(async () => {
    await h.current.preview();
  });
  await act(async () => {
    await h.current.submit();
  });
  expect(h.current.state?.recovery).toBe("compare");
  expect(h.current.state?.draft.body).toBe("private");
  expect(h.current.canSubmit).toBe(false);
  expect(api.memoryGet).toHaveBeenCalledOnce();
  expect(send).toHaveBeenCalledOnce();
  expect(after).not.toHaveBeenCalled();
});

it("checks a timed out update and keeps the draft instead of replaying", async () => {
  const put = vi.spyOn(api, "memoryPutPreference").mockRejectedValue(new Error("private"));
  const pref = { error: null, version: 1, updatedAt: "", body: "old", usedChars: 3, maxChars: 500 };
  const read = vi.spyOn(api, "memoryGetPreference").mockResolvedValue(pref);
  const h = await setup();
  await act(async () => {
    await h.current.open({ action: "preference", preference: pref });
  });
  await act(async () => h.current.change("body", "new"));
  await act(async () => {
    await h.current.preview();
  });
  read.mockClear();
  await act(async () => {
    await h.current.submit();
  });
  expect(read).toHaveBeenCalled();
  expect(h.current.state?.draft.body).toBe("new");
  await act(async () => {
    await h.current.submit();
  });
  expect(put).toHaveBeenCalledTimes(1);
});
it("requires all three counts and the exact full name for project deletion", async () => {
  const remove = vi.spyOn(api, "memoryDeleteProject").mockResolvedValue({ error: null });
  const h = await setup();
  await act(async () => {
    await h.current.open({ action: "removeProject", project });
  });
  expect(h.current.state?.problem?.reason).toBe("quota_unavailable");
  expect(h.current.canSubmit).toBe(false);
  const partitions = (["experience", "knowledge", "task"] as const).map((kind) => ({
    ...part,
    limit: { ...part.limit, kind },
  }));
  vi.mocked(api.memoryQuota).mockResolvedValue({ ...quota, partitions });
  await act(async () => {
    await h.current.preview();
  });
  await act(async () => h.current.setTypedName("p "));
  await act(async () => {
    await h.current.submit();
  });
  expect(remove).not.toHaveBeenCalled();
  await act(async () => h.current.setTypedName("p"));
  await act(async () => {
    await h.current.submit();
  });
  expect(remove.mock.calls[0][0]).toEqual({ name: "p", expectedVersion: 2 });
});

it.each(["", "  ", "\r\n\u0085"])(
  "preserves a concurrent title when only the body changed after normalization (%#)",
  async (suffix) => {
    const conflict = new ApiError(200, '{"diagnostic":{"reason":"version_conflict"}}');
    const write = vi
      .spyOn(api, "memoryUpdate")
      .mockRejectedValueOnce(conflict)
      .mockResolvedValue({ ...stamp, id: "m", project: "p" });
    const h = await setup();
    await act(async () => {
      await h.current.open({ action: "edit", project, entry });
    });
    await act(async () => {
      h.current.change("title", entry.title + suffix);
      h.current.change("body", "edited");
    });
    await act(async () => {
      await h.current.preview();
    });
    await act(async () => {
      await h.current.submit();
    });
    expect(write.mock.calls[0][0]).toEqual({
      id: "m",
      project: "p",
      expectedVersion: 4,
      body: "edited",
    });
    vi.mocked(api.memoryGetProject).mockResolvedValue({ ...project, error: null, version: 7 });
    vi.mocked(api.memoryQuota).mockResolvedValue({ ...quota, projectVersion: 7 });
    vi.mocked(api.memoryGet).mockImplementation(async ({ expectedVersion }) => {
      if (expectedVersion) throw conflict;
      return { ...entry, error: null, project: "p", title: "renamed", version: 6 };
    });
    const list = vi.spyOn(api, "memoryList").mockResolvedValue({
      error: null,
      project: "p",
      items: [{ ...entry, id: "other" }],
      nextCursor: "later",
    });
    await act(async () => {
      await h.current.recheck();
    });
    expect(list).not.toHaveBeenCalled();
    expect(api.memoryGet).toHaveBeenLastCalledWith(
      { project: "p", id: "m", expectedVersion: 0 },
      expect.any(AbortSignal),
    );
    expect(h.current.canSubmit).toBe(false);
    await act(async () => h.current.revise());
    expect(h.current.state?.draft.title).toBe("renamed");
    expect(h.current.state?.draft.body).toBe("edited");
    await act(async () => {
      await h.current.preview();
    });
    await act(async () => {
      await h.current.submit();
    });
    expect(write.mock.calls[1][0]).toEqual({
      id: "m",
      project: "p",
      expectedVersion: 6,
      body: "edited",
    });
  },
);

it.each([
  { project: "other" },
  { id: "other" },
  { kind: "experience" as const },
  { version: entry.version - 1 },
  { version: Number.MAX_SAFE_INTEGER + 1 },
])("rejects a mismatched or stale entry during review (%o)", async (change) => {
  vi.mocked(api.memoryGet).mockResolvedValue({ ...entry, error: null, project: "p", ...change });
  const target = { action: "edit" as const, project, entry };
  await expect(readForReview(target, new AbortController().signal, ok)).resolves.toBeUndefined();
});

it("requires confirmation after auth refresh and never posts with a changed session", async () => {
  let current = true;
  const put = vi
    .spyOn(api, "memoryPutPreference")
    .mockRejectedValueOnce(new ApiError(401, ""))
    .mockResolvedValue(stamp);
  const pref = { error: null, body: "", version: 8, updatedAt: "", usedChars: 0, maxChars: 200 };
  vi.spyOn(api, "memoryGetPreference").mockResolvedValue(pref);
  const h = await renderHook(() => useMemoryEditor(problemOf, () => current, after));
  await act(async () => {
    await h.current.open({ action: "preference", preference: pref });
  });
  await act(async () => h.current.change("body", "new"));
  await act(async () => {
    await h.current.preview();
  });
  await act(async () => {
    await h.current.submit();
  });
  expect(h.current.state?.problem?.reason).toBe("auth_refresh");
  expect(put).toHaveBeenCalledTimes(1);
  current = false;
  await act(async () => {
    await h.current.submit();
  });
  expect(put).toHaveBeenCalledTimes(1);
});

it("cannot use an absent receipt to publish to a rebuilt project", async () => {
  const publish = vi.spyOn(api, "memoryPublish").mockRejectedValue(new TypeError("offline"));
  vi.spyOn(api, "memoryCreation").mockResolvedValue({ error: null, state: "absent" });
  const h = await setup();
  await act(async () => {
    await h.current.open({ action: "publish", project, kind: "task" });
  });
  await act(async () => {
    h.current.change("title", "t");
    h.current.change("description", "d");
    h.current.change("body", "a");
  });
  await act(async () => {
    await h.current.preview();
  });
  vi.mocked(api.memoryGetProject).mockResolvedValue({ ...project, error: null, version: 8 });
  await act(async () => {
    await h.current.submit();
  });
  await act(async () => {
    await h.current.submit();
  });
  expect(publish).toHaveBeenCalledTimes(1);
  expect(h.current.canSubmit).toBe(false);
});

it("never follows a stale project check with an entry lookup under another account", async () => {
  let current = true;
  const h = await renderHook(() => useMemoryEditor(problemOf, () => current, after));
  const lookup = vi.mocked(api.memoryGet);
  const projectRead = Promise.withResolvers<Awaited<ReturnType<typeof api.memoryGetProject>>>();
  vi.spyOn(api, "memoryUpdate").mockRejectedValue(new Error("timeout"));
  await act(async () => {
    await h.current.open({ action: "status", project, entry });
  });
  vi.mocked(api.memoryGetProject).mockReturnValueOnce(projectRead.promise);
  await act(async () => {
    void h.current.submit();
  });
  current = false;
  await act(async () => projectRead.resolve({ ...project, error: null }));
  expect(lookup).not.toHaveBeenCalled();
  expect(after).not.toHaveBeenCalled();
});

it("keeps a 200 business conflict beside the name and holds the original text", async () => {
  vi.spyOn(api, "memoryCreateProject").mockRejectedValue(
    new ApiError(200, '{"error":{"code":10004},"diagnostic":{"reason":"project_name_conflict"}}'),
  );
  const h = await setup();
  await act(async () => {
    await h.current.open({ action: "newProject" });
  });
  await act(async () => {
    h.current.change("name", "p");
    h.current.change("description", "d");
  });
  await act(async () => {
    await h.current.preview();
  });
  await act(async () => {
    await h.current.submit();
  });
  expect(h.current.state?.draft.name).toBe("p");
  expect(h.current.state?.problem?.field).toBe("name");
  expect(h.current.state?.preview).toBeUndefined();
});
