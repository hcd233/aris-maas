"use client";

import { useLayoutEffect, useRef, useState } from "react";
import { ChevronLeft, ChevronRight, Folder } from "lucide-react";
import { LoadingButton } from "@/components/shared/loading";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import { TruncatedText } from "@/components/truncated-text";
import { useT } from "@/lib/i18n";
import type { MemoryProject } from "@/lib/types";
import { cn } from "@/lib/utils";

interface StripProps {
  projects: MemoryProject[];
  selection: string | null;
  onSelect: (name: string | null) => void;
  loading: boolean;
  hasMore: boolean;
  onMore: () => void;
  disabled: boolean;
}

function reveal(track: HTMLDivElement, tab: HTMLElement) {
  const { left, right } = track.getBoundingClientRect();
  const box = tab.getBoundingClientRect();
  if (box.left < left) track.scrollLeft += box.left - left;
  else if (box.right > right) track.scrollLeft += box.right - right;
}

export function ProjectStrip({
  projects,
  selection,
  onSelect,
  loading,
  hasMore,
  onMore,
  disabled,
}: StripProps) {
  const t = useT();
  const track = useRef<HTMLDivElement>(null);
  const arrows = useRef<HTMLDivElement>(null);
  const shown = useRef<string | null>(null);
  const drag = useRef<{ x: number; left: number; moved: boolean } | null>(null);
  const [edges, setEdges] = useState({ left: false, right: false });
  const overflow = edges.left || edges.right;
  useLayoutEffect(() => {
    const el = track.current!;
    const measure = () => {
      // 收起箭头能放下全部标签时，不让箭头自己制造溢出。
      const needed = el.scrollWidth > el.clientWidth + (arrows.current?.offsetWidth ?? 0) + 1;
      const left = needed && el.scrollLeft > 1;
      const right = needed && el.scrollLeft + el.clientWidth < el.scrollWidth - 1;
      setEdges((old) => (old.left === left && old.right === right ? old : { left, right }));
    };
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    for (const tab of el.children) observer.observe(tab);
    el.addEventListener("scroll", measure);
    measure();
    return () => {
      observer.disconnect();
      el.removeEventListener("scroll", measure);
    };
  }, [projects, hasMore]);
  useLayoutEffect(() => {
    if (!selection) {
      shown.current = null;
      return;
    }
    const el = track.current!;
    const tab = el.querySelector<HTMLElement>("[aria-selected=true]");
    if (!tab) {
      shown.current = null;
      return;
    }
    if (shown.current !== selection) {
      reveal(el, tab);
      shown.current = selection;
    }
  }, [selection, projects]);
  const tabClass =
    "flex h-11 shrink-0 items-center justify-center gap-1.5 border-b-2 border-transparent px-2 text-sm font-medium text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring aria-selected:border-primary aria-selected:text-foreground sm:px-3";
  const tabStop = projects.some((project) => project.name === selection) ? selection : null;
  function tab(name: string | null) {
    return {
      role: "tab",
      type: "button" as const,
      "aria-selected": selection === name,
      "aria-controls": "memory-panel",
      disabled,
      tabIndex: tabStop === name ? 0 : -1,
      onClick: () => {
        if (selection !== name) onSelect(name);
      },
    };
  }
  return (
    <div
      role="tablist"
      aria-label={t("memory.scopes")}
      aria-orientation="horizontal"
      className="flex min-w-0 items-center border-b select-none"
      onKeyDown={(event) => {
        if (event.key !== "ArrowRight" && event.key !== "ArrowLeft") return;
        const tabs = Array.from(
          event.currentTarget.querySelectorAll<HTMLButtonElement>("[role=tab]"),
        );
        const index = tabs.indexOf(event.target as HTMLButtonElement);
        if (index < 0) return;
        event.preventDefault();
        const next =
          tabs[(index + (event.key === "ArrowRight" ? 1 : -1) + tabs.length) % tabs.length];
        next.focus({ preventScroll: true });
        if (track.current?.contains(next)) reveal(track.current, next);
      }}
    >
      <button {...tab(null)} className={cn(tabClass, "max-sm:px-1")}>
        {t("memory.preferences")}
      </button>
      <Separator
        orientation="vertical"
        className="mx-1 data-vertical:h-5 data-vertical:self-center sm:mx-2"
      />
      <div className="@container flex min-w-0 flex-1 items-center">
        <div
          ref={track}
          data-slot="memory-projects"
          className={cn(
            "no-scrollbar flex min-w-0 flex-1 items-center overflow-x-auto overscroll-x-contain",
            overflow && "cursor-grab active:cursor-grabbing",
            // 只淡化仍有内容的一端，宽度不超过标签的内边距。
            edges.left && edges.right
              ? "[mask-image:linear-gradient(to_right,transparent,black_0.5rem,black_calc(100%_-_0.5rem),transparent)]"
              : edges.left
                ? "[mask-image:linear-gradient(to_right,transparent,black_0.5rem)]"
                : edges.right && "[mask-image:linear-gradient(to_left,transparent,black_0.5rem)]",
          )}
          onPointerDown={(event) => {
            if (event.button !== 0) return;
            drag.current = { x: event.clientX, left: event.currentTarget.scrollLeft, moved: false };
            if (event.pointerType === "mouse")
              (
                (event.target as Element).closest("button") ?? event.currentTarget
              ).setPointerCapture(event.pointerId);
          }}
          onPointerMove={(event) => {
            const start = drag.current;
            if (!start || !event.buttons) return;
            const delta = event.clientX - start.x;
            if (Math.abs(delta) > 5) start.moved = true;
            if (start.moved && event.pointerType === "mouse")
              event.currentTarget.scrollLeft = start.left - delta;
          }}
          onPointerCancel={() => {
            drag.current = null;
          }}
          onClickCapture={(event) => {
            if (event.detail && drag.current?.moved) {
              event.preventDefault();
              event.stopPropagation();
            }
            drag.current = null;
          }}
        >
          {projects.map((p) => (
            <button
              {...tab(p.name)}
              key={p.name}
              className={cn(tabClass, "min-w-0 max-w-[min(14rem,calc(100cqw-3.75rem))]")}
            >
              <Folder className="hidden size-4 shrink-0 sm:block" aria-hidden />
              <TruncatedText className="min-w-0">{p.name}</TruncatedText>
            </button>
          ))}
          {hasMore && (
            <LoadingButton
              variant="ghost"
              size="sm"
              disabled={disabled}
              loading={loading}
              onClick={onMore}
            >
              {t("memory.more")}
            </LoadingButton>
          )}
        </div>
        {overflow && (
          <div ref={arrows} className="flex shrink-0 pl-1">
            {(["left", "right"] as const).map((side) => {
              const Icon = side === "left" ? ChevronLeft : ChevronRight;
              return (
                <Button
                  key={side}
                  size="icon-xs"
                  variant="ghost"
                  aria-label={t(`memory.${side}`)}
                  disabled={!edges[side] || disabled}
                  onClick={() => {
                    const el = track.current!;
                    el.scrollLeft += (side === "left" ? -1 : 1) * el.clientWidth * 0.85;
                  }}
                >
                  <Icon />
                </Button>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
