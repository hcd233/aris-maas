"use client";

import { useT } from "@/lib/i18n";
import { cn, formatDecimal, formatDurationMs, formatInteger } from "@/lib/utils";
import { durationsAt, waiting, type VisibleLane } from "@/lib/runtime-activity";
import { TruncatedText } from "@/components/truncated-text";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { PAGE_ROWS } from "./activity-timeline";

const rowGrid =
  "grid w-full grid-cols-[42%_minmax(0,1fr)] items-center gap-x-1 px-1.5 text-left xl:grid-cols-[3.25rem_5.75rem_minmax(0,1fr)] xl:px-3";

export interface ActivityListProps {
  rows: VisibleLane[];
  group: Set<string>;
  hover: string;
  onHover: (id: string) => void;
  onPick: (id: string) => void;
  replay: boolean;
}

export function ActivityList({ rows, group, hover, onHover, onPick, replay }: ActivityListProps) {
  const t = useT();
  return (
    <div className="flex min-h-0 min-w-0 flex-col overflow-hidden border-l border-border/70">
      <div className={cn(rowGrid, "h-9 shrink-0 text-[11px] text-muted-foreground")}>
        <span>{replay ? "G" : "T"}</span>
        <span>{t("activity.state")}</span>
        <span className="hidden xl:block">{t("activity.op")}</span>
      </div>
      <div className="grid min-h-0 flex-1 grid-rows-[repeat(12,minmax(2.75rem,1fr))] xl:grid-rows-[repeat(12,minmax(0,1fr))]">
        {Array.from({ length: PAGE_ROWS }, (_, i) => {
          const row = rows[i];
          if (!row) return <div key={i} className="border-t border-border/70" />;
          const { step, state, id } = row;
          const active = group.has(id);
          const previous = replay && state === "unknown" && step.state !== "unknown";
          const label =
            (previous ? t("activity.last") + " " : "") +
            t("activity." + (previous ? step.state : state), t("activity.unknown"));
          const operation = row.lastTask?.op ?? step.op;
          const op = operation ? t("activity.op." + operation, t("activity.unknown")) : "—";
          const route = row.route ?? row.lastTask?.route;
          const text = route ?? op;
          return (
            <button
              key={id}
              type="button"
              aria-pressed={active}
              aria-label={id + " · " + label + " · " + text}
              onClick={() => onPick(id)}
              onPointerEnter={(e) => {
                if (e.pointerType === "mouse") onHover(id);
              }}
              onPointerLeave={() => onHover("")}
              className={cn(
                rowGrid,
                "min-h-0 cursor-pointer content-center border-t border-border/70 text-xs hover:bg-muted focus-visible:bg-muted focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring pointer-coarse:h-8 pointer-coarse:self-center",
                active && "bg-primary/5 shadow-[inset_2px_0_0_var(--primary)]",
                hover === id && "bg-muted",
              )}
            >
              <TruncatedText
                className={active ? "font-semibold text-primary-ink" : "text-muted-foreground"}
              >
                {id}
              </TruncatedText>
              <TruncatedText
                className={
                  waiting(state)
                    ? "text-warning"
                    : state === "error" || state === "rejected"
                      ? "text-negative"
                      : state === step.state
                        ? "text-positive"
                        : "text-muted-foreground"
                }
              >
                {label}
              </TruncatedText>
              <TruncatedText
                tooltip={route ? route + " · " + op : text}
                className={cn(
                  "col-span-full xl:col-auto",
                  active && "font-medium text-primary-ink moonshot:text-foreground",
                )}
              >
                {text}
              </TruncatedText>
            </button>
          );
        })}
      </div>
    </div>
  );
}

export interface ActivityInspectorProps {
  lane: VisibleLane;
  related: VisibleLane[];
  cursor: number;
  onPick: (id: string) => void;
  replay: boolean;
}

export function ActivityInspector({
  lane,
  related,
  cursor,
  onPick,
  replay,
}: ActivityInspectorProps) {
  const t = useT();
  const { step, id } = lane;
  const durations = durationsAt(lane, cursor);
  const total = [...durations.values()].reduce((sum, value) => sum + value, 0);
  return (
    <Card className="shrink-0 flex-row flex-wrap items-center justify-between gap-x-6 gap-y-3 px-4 py-3">
      <div className="min-w-0 space-y-1 break-all">
        <div className="text-xs text-muted-foreground">
          {t(replay ? "activity.replay" : "activity.live")} · {id}
          {replay && step.taskId && " · " + step.taskId}
          {!replay && lane.start === undefined && " · " + t("activity.joined")}
          {!!step.attempt && " · " + t("activity.attempt") + " " + step.attempt}
          {step.reason && " · " + t("activity.reason." + step.reason, t("activity.unknown"))}
        </div>
        <strong className="text-sm font-semibold">
          {lane.route ??
            step.route ??
            (step.op
              ? t("activity.op." + step.op, t("activity.unknown"))
              : t("activity.unmarked"))}{" "}
          · {t("activity." + lane.state, t("activity.unknown"))}
        </strong>
        {related.length > 0 && (
          <div className="flex flex-wrap items-center gap-1 text-xs text-muted-foreground">
            {t("activity.related")}
            {related.map((row) => (
              <Button key={row.id} variant="outline" size="xs" onClick={() => onPick(row.id)}>
                {row.id}
              </Button>
            ))}
          </div>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2 text-xs">
        {[...durations].map(([state, duration]) => (
          <div key={state} className="space-y-1">
            <div
              className={cn(
                "flex items-center gap-1.5",
                state === lane.state && "font-semibold text-primary-ink",
              )}
            >
              <span
                className={cn(
                  "size-2 rounded-full bg-primary",
                  state === lane.state && "ring-4 ring-primary/15",
                )}
              />
              {t("activity." + state, t("activity.unknown"))}
            </div>
            <div className="pl-3.5 text-muted-foreground">
              {replay ? formatInteger(duration * 1000) + "µs" : formatDurationMs(duration)}
              {replay && total > 0 && " · " + formatDecimal((duration / total) * 100, 1) + "%"}
            </div>
          </div>
        ))}
      </div>
    </Card>
  );
}
