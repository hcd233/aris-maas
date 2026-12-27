import { describe, it, expect } from "vitest";
import { ApiError } from "@/lib/api-client";
import {
  mergeDirectory,
  canRestore,
  problemOf,
  partitionFor,
  projectsForStrip,
} from "./memory-state";
import { validateDraft, initialDraft, type Target } from "./memory-command";

const project = { name: "p", description: "desc", version: 5, updatedAt: "" };
const fields = { name: "", title: "", description: "", body: "" };

describe("memory scope", () => {
  it("keeps the first occurrence and server order across and within pages", () => {
    const a = { id: "m1" },
      b = { id: "m2" },
      c = { id: "m3" };
    const prior = [a, b];
    expect(mergeDirectory(prior, [b, c, c], (x) => x.id).map((x) => x.id)).toEqual([
      "m1",
      "m2",
      "m3",
    ]);
    expect(prior).toEqual([a, b]);
  });
  it("keeps a temporary selected project out of the cursor history", () => {
    const rows = [{ ...project, name: "P20" }];
    const pinned = { ...project, name: "P30" };
    expect(projectsForStrip(rows, pinned)).toEqual([...rows, pinned]);
    expect(rows).toHaveLength(1);
    const next = mergeDirectory(rows, [{ ...project, name: "P21" }, pinned], (p) => p.name);
    expect(projectsForStrip(next, pinned).map((p) => p.name)).toEqual(["P20", "P21", "P30"]);
  });
  it("does not restore a renamed or recreated project", () => {
    expect(canRestore(project, { ...project })).toBe(true);
    expect(canRestore(project, { ...project, version: 6 })).toBe(false);
    expect(canRestore(project, { ...project, name: "other" })).toBe(false);
  });
  it("matches a quota by kind, not index, and never invents a missing partition", () => {
    const part = {
      limit: { kind: "task" as const, count: 10, chars: 400, perItem: 100 },
      used: { count: 3, chars: 40 },
      remaining: { count: 7, chars: 360 },
    };
    const quota = { error: null, projectVersion: 5, partitions: [part] };
    expect(partitionFor(quota, "task")).toBe(part);
    expect(partitionFor(quota, "knowledge")).toBeUndefined();
  });
  it("does not expose errors, unknown diagnostics or untrusted traces", () => {
    expect(problemOf(new Error("sensitive"))).toEqual({ reason: "request_failed" });
    const err = new ApiError(200, JSON.stringify({ error: { code: 10002, message: "raw text" } }));
    expect(problemOf(err).reason).toBe("permission_denied");
    expect(
      JSON.stringify(
        problemOf(new ApiError(200, '{"diagnostic":{"reason":"raw text"}}', "raw text")),
      ),
    ).not.toContain("raw text");
  });
});

describe("draft validation", () => {
  const target: Target = { action: "newProject" };
  it.each(["", " \n ", "a\rb", "a\0b", "a\ud800", "💫".repeat(65)])(
    "rejects invalid project names (%#)",
    (name) => {
      expect(validateDraft(target, { ...fields, name, description: "d" }).problem?.field).toBe(
        "name",
      );
    },
  );
  it("normalizes CRLF and counts code points, not code units", () => {
    const name = "💫".repeat(64);
    expect(
      validateDraft(target, { ...fields, name: ` ${name} `, description: " a\r\nb  " }).values,
    ).toEqual({ ...fields, name, description: "a\nb" });
  });
  it("does not allow an unchanged normalized patch", () => {
    const edit: Target = { action: "editProject", project };
    expect(
      validateDraft(edit, { ...initialDraft(edit), description: "  desc " }).problem?.reason,
    ).toBe("unchanged");
  });
  it.each([
    ["title", 81],
    ["description", 121],
    ["body", 0],
  ] as const)("checks %s before preview", (key, length) => {
    expect(
      validateDraft(
        { action: "publish", project, kind: "experience" },
        { ...fields, title: "x", description: "y", body: "z", [key]: "x".repeat(length) },
      ).problem?.field,
    ).toBe(key);
  });
});
