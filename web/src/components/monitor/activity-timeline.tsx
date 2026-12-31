"use client";

import { useLayoutEffect, useRef } from "react";
import { useTheme } from "@/lib/theme";
import { useT } from "@/lib/i18n";
import { formatDurationMs } from "@/lib/utils";
import { useMotionTier } from "@/lib/motion/tier-store";
import { waiting, type VisibleLane } from "@/lib/runtime-activity";

export const PAGE_ROWS = 12;

function palette(moon: boolean) {
  const css = getComputedStyle(document.documentElement);
  const color = (name: string) => css.getPropertyValue("--" + name).trim();
  return {
    moon,
    rail: color(moon ? "chart-2" : "chart-4"),
    ink: color("muted-foreground"),
    focus: color("primary"),
    flow: color("positive"),
    wait: color("warning"),
    grid: color("border"),
    paper: color("background"),
    pen: color("foreground"),
  };
}
interface TimelineProps {
  rows: VisibleLane[];
  selected: Set<string>;
  hover: string;
  onHover: (id: string) => void;
  onPick: (id: string, at: number) => void;
  cursor: number;
  windowMs: number;
  limit: number;
  speed: number;
  visible: boolean;
}

function paint(
  ctx: CanvasRenderingContext2D,
  width: number,
  height: number,
  colors: ReturnType<typeof palette>,
  props: TimelineProps,
  time: number,
  glow: boolean,
) {
  const { rows, selected, hover, windowMs } = props;
  const { grid, moon, focus, rail, ink, wait, flow } = colors;
  const right = width - 16,
    scale = (right - 16) / windowMs;
  const x = (at: number) => right + (at - time) * scale;
  const dy = height / PAGE_ROWS,
    y = (i: number) => (i + 0.5) * dy;
  const h = Math.min(dy * 0.25, 11);

  function line(a: number, b: number, c: number, d: number, color: string, stroke = 1) {
    ctx.strokeStyle = color;
    ctx.lineWidth = stroke;
    ctx.beginPath();
    ctx.moveTo(a, b);
    ctx.lineTo(c, d);
    ctx.stroke();
  }
  function dot(cx: number, cy: number, r: number, color: string) {
    ctx.fillStyle = color;
    ctx.beginPath();
    ctx.arc(cx, cy, r, 0, Math.PI * 2);
    ctx.fill();
  }

  ctx.clearRect(0, 0, width, height);
  if (scale <= 0) return;
  ctx.setLineDash([3, 3]);
  for (let i = 0; i < PAGE_ROWS; i++) {
    const rowY = Math.round(i * dy) + 0.5;
    line(0, rowY, width, rowY, grid, 0.85);
  }
  ctx.setLineDash([]);
  for (let i = 0; i <= 5; i++) {
    const tick = 16 + (i * (right - 16)) / 5;
    line(tick, 0, tick, 5, grid);
  }
  ctx.save();
  ctx.globalAlpha = 0.5;
  if (!moon) ctx.setLineDash([2, 3]);
  if (glow) {
    ctx.shadowColor = focus;
    ctx.shadowBlur = 4;
  }
  line(right, 0, right, height, colors.pen, moon ? 1 : 0.75);
  ctx.restore();

  for (const [index, row] of rows.entries()) {
    const cy = y(index),
      active = selected.has(row.id);
    const tone = active ? focus : rail;
    ctx.save();
    if (row.id === hover) {
      ctx.globalAlpha = 0.06;
      ctx.fillStyle = focus;
      ctx.fillRect(0, index * dy, width, dy);
    }
    ctx.globalAlpha = active || row.id === hover ? 1 : 0.78;
    const parent = row.step.parentTaskId;
    if (parent && row.start !== undefined && x(row.start) >= 0) {
      const source = rows.findIndex((candidate) => candidate.id === parent);
      if (source >= 0) {
        const left = x(row.start);
        const color = active ? focus : ink;
        ctx.setLineDash([2, 3]);
        line(left, y(source), left, cy, color);
        ctx.setLineDash([]);
        dot(left, y(source), 2, color);
        dot(left, cy, 2, color);
      }
    }
    let lastPixel = -1;
    for (const step of row.steps) {
      if (step.start > time) break;
      const end = Math.min(step.end ?? time, time);
      if (end < time - windowMs) continue;
      const a = Math.max(0, x(step.start));
      const b = Math.max(a + 1, x(end));
      if (b - a <= 1 && Math.floor(a) === lastPixel) continue;
      lastPixel = Math.floor(a);
      const color = step.taskId === row.step.taskId ? tone : rail;
      if (step.state === "queued" || step.state === "runnable") {
        ctx.save();
        ctx.beginPath();
        ctx.rect(a, cy - h / 2, b - a, h);
        ctx.clip();
        for (let j = a - h; j < b; j += 4) line(j, cy + h / 2, j + 5, cy - h / 2, wait, 1.4);
        ctx.restore();
      } else if (waiting(step.state)) {
        const slow = end - step.start > 2000;
        line(a, cy, b, cy, slow ? wait : active ? color : ink, 1.35);
        if (slow) line(a, cy + 3, b, cy + 3, wait, 0.8);
      } else if (step.state === "streaming" || step.state === "unknown") {
        line(a, cy, b, cy, step.state === "unknown" ? ink : flow, 0.9);
      } else {
        const bar = step.state === "syscall" ? flow : color;
        ctx.fillStyle = bar;
        ctx.beginPath();
        ctx.roundRect(a, cy - h / 2, b - a, h, 2);
        ctx.fill();
      }
    }
    ctx.fillStyle = flow;
    for (const pulse of row.pulses) {
      if (pulse <= time && pulse >= time - windowMs)
        ctx.fillRect(x(pulse) - 1.5, cy - h * 0.65, 3, h * 1.3);
    }
    if (row.step.end === undefined || row.step.end > time) {
      const open = waiting(row.state);
      const color = open ? wait : active ? focus : flow;
      if (glow) {
        ctx.shadowColor = color;
        ctx.shadowBlur = active ? 6 : 3;
      }
      dot(right, cy, 3, color);
      if (open) {
        ctx.shadowBlur = 0;
        dot(right, cy, 1.6, colors.paper);
      }
    }
    ctx.restore();
  }
}

export function ActivityTimeline(props: TimelineProps) {
  const { theme } = useTheme();
  const tier = useMotionTier();
  const t = useT();
  const canvas = useRef<HTMLCanvasElement>(null);
  const colors = useRef<ReturnType<typeof palette>>(null);
  useLayoutEffect(() => {
    colors.current = palette(theme === "moonshot");
  }, [theme]);
  useLayoutEffect(() => {
    const node = canvas.current;
    const pen = colors.current;
    const ctx = node?.getContext("2d");
    if (!node || !ctx || !pen || !props.visible) return;
    const { cursor, speed, limit } = props;
    const start = performance.now();
    let width = 0,
      height = 0,
      frame = 0,
      last = start;
    const moving = tier !== "still" && speed > 0 && cursor < limit;
    const draw = (now: number) => {
      const time = moving ? Math.min(limit, cursor + Math.max(0, now - start) * speed) : cursor;
      paint(ctx, width, height, pen, props, time, tier === "immersive" && theme === "moonshot");
      return time;
    };
    const animate = (now: number) => {
      if (tier !== "lite" || now - last >= 32) {
        last = now;
        if (draw(now) >= limit) return;
      }
      frame = requestAnimationFrame(animate);
    };
    const resize = () => {
      const dpr = Math.min(2, window.devicePixelRatio || 1);
      width = node.clientWidth;
      height = node.clientHeight;
      if (node.width !== Math.round(width * dpr)) node.width = Math.round(width * dpr);
      if (node.height !== Math.round(height * dpr)) node.height = Math.round(height * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      draw(performance.now());
    };
    resize();
    const observer = new ResizeObserver(resize);
    observer.observe(node);
    if (moving) frame = requestAnimationFrame(animate);
    return () => {
      observer.disconnect();
      cancelAnimationFrame(frame);
    };
  }, [props, tier, theme]);

  const hit = (node: HTMLCanvasElement, y: number) => {
    const rect = node.getBoundingClientRect();
    return props.rows[Math.floor(((y - rect.top) * PAGE_ROWS) / rect.height)]?.id ?? "";
  };
  return (
    <div className="@container relative flex min-h-0 min-w-0 flex-col overflow-hidden">
      <div className="flex h-9 items-center justify-between px-4 text-[11px] text-muted-foreground">
        {[5, 4, 3, 2, 1].map((n) => (
          <span key={n} className={n === 5 ? "" : "hidden @min-[23rem]:inline"}>
            −{formatDurationMs((props.windowMs * n) / 5)}
          </span>
        ))}
        <span className="font-semibold text-primary-ink">{t("activity.cursor")}</span>
      </div>
      <div className="relative min-h-0 flex-1">
        <canvas
          ref={canvas}
          className="absolute inset-0 size-full cursor-crosshair"
          aria-label={t("activity.hint")}
          onPointerMove={(e) => {
            if (e.pointerType === "mouse") props.onHover(hit(e.currentTarget, e.clientY));
          }}
          onPointerLeave={() => props.onHover("")}
          onClick={(e) => {
            const id = hit(e.currentTarget, e.clientY);
            const row = props.rows.find((item) => item.id === id);
            if (!row) return;
            const rect = e.currentTarget.getBoundingClientRect();
            const target =
              props.cursor -
              ((rect.right - e.clientX - 16) * props.windowMs) / Math.max(1, rect.width - 32);
            const at = Math.min(
              props.cursor,
              Math.max(row.steps[0].start, Math.round(target * 1000) / 1000),
            );
            props.onPick(id, at);
          }}
        />
      </div>
    </div>
  );
}
