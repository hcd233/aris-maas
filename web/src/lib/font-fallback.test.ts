import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const layout = readFileSync(new URL("../app/layout.tsx", import.meta.url), "utf8");
const globals = readFileSync(new URL("../app/globals.css", import.meta.url), "utf8");
const fallback = readFileSync(new URL("../styles/font-fallback.css", import.meta.url), "utf8");

const FALLBACK_FAMILIES = [
  "Maple Mono Fallback Menlo",
  "Maple Mono Fallback Liberation",
  "Maple Mono Fallback Consolas",
];

const stack = (name: string) => {
  const m = globals.match(new RegExp(`${name}:\\s*([^;]+);`));
  if (!m) throw new Error(`${name} not found in globals.css`);
  return m[1].split(",").map((s) => s.trim().replace(/^"|"$/g, ""));
};

const faces = [...fallback.matchAll(/@font-face\s*\{([^}]*)\}/g)].map((m) => m[1]);
const descriptor = (face: string, name: string) => {
  const m = face.match(new RegExp(`${name}:\\s*([\\d.]+)%`));
  if (!m) throw new Error(`${name} missing in @font-face`);
  return Number(m[1]);
};

describe("Maple Mono metric-matched fallback", () => {
  it("keeps Maple limited to the variable Latin subset", () => {
    expect(layout).toContain("maple-mono-latin-wght-normal.woff2");
    expect(layout).toContain('variable: "--font-maple"');
    expect(layout).not.toContain("static.lvlvko.top");
    expect(globals).toContain('@import "../styles/font-fallback.css";');
    expect(fallback).not.toContain("size-adjust: 120%");
  });

  it.each(["--font-sans", "--font-mono"])("%s puts the fallbacks right after Maple", (name) => {
    const families = stack(name);
    expect(families).toEqual(["var(--font-maple)", ...FALLBACK_FAMILIES, "var(--font-cjk)"]);
  });

  it("uses MiSans for Chinese UI text only, with system CJK fallback", () => {
    expect(layout).toContain("misans/lib/Normal/MiSans-Regular.min.css");
    expect(layout).toContain("misans/lib/Normal/MiSans-Medium.min.css");
    expect(layout).toContain("misans/lib/Normal/MiSans-Demibold.min.css");
    expect(stack("--system-cjk")).toEqual([
      "PingFang SC",
      "Microsoft YaHei",
      "Noto Sans CJK SC",
      "sans-serif",
    ]);
    expect(stack("--font-cjk")).toEqual(["var(--system-cjk)"]);
    expect(globals).toMatch(
      /:root:lang\(zh\)\s*\{\s*--font-cjk:\s*"MiSans",\s*var\(--system-cjk\);/,
    );
  });

  it.each(["--font-heading", "--font-display"])("%s keeps the original serif stack", (name) => {
    expect(stack(name)).toEqual([
      "var(--font-source-serif)",
      "Georgia",
      "Noto Serif SC",
      "Noto Serif JP",
      "serif",
    ]);
  });

  it("declares every fallback family at 400 and 700", () => {
    for (const family of FALLBACK_FAMILIES) {
      const weights = faces
        .filter((f) => f.includes(`font-family: "${family}";`))
        .map((f) => f.match(/font-weight:\s*(\d+)/)?.[1]);
      expect(weights.sort(), family).toEqual(["400", "700"]);
    }
  });

  it("pins vertical metrics to Maple after size-adjust", () => {
    expect(faces).toHaveLength(FALLBACK_FAMILIES.length * 2);
    for (const face of faces) {
      const sa = descriptor(face, "size-adjust") / 100;
      expect(descriptor(face, "ascent-override")).toBeCloseTo(102 / sa, 1);
      expect(descriptor(face, "descent-override")).toBeCloseTo(30 / sa, 1);
      expect(descriptor(face, "line-gap-override")).toBe(0);
    }
  });
});
