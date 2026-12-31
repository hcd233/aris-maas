"use client";

import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import {
  ChevronLeft,
  ChevronRight,
  CircleDot,
  Maximize,
  Minimize,
  Pause,
  Play,
  RotateCcw,
} from "lucide-react";
import { api } from "@/lib/api-client";
import { BusinessErrorCode, parseError } from "@/lib/api-errors";
import { useT } from "@/lib/i18n";
import { useMotionTier } from "@/lib/motion/tier-store";
import { cn, formatDecimal, formatDurationMs, formatInteger } from "@/lib/utils";
import {
  HISTORY_MS,
  activityCounts,
  activityPage,
  durationsAt,
  traceRecording,
  visibleLanes,
  waiting,
  type ActivityTape,
  type VisibleLane,
} from "@/lib/runtime-activity";
import { PAGE_TITLE_CLASS } from "@/components/page-header";
import { RequestTrace } from "@/components/request-trace";
import { SegmentedChoice } from "@/components/segmented-choice";
import { TruncatedText } from "@/components/truncated-text";
import { StateSwap } from "@/components/motion/state-swap";
import { LocaleStableText } from "@/components/locale-stable-text";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { TooltipProvider } from "@/components/ui/tooltip";
import { ActivityTimeline, PAGE_ROWS } from "./activity-timeline";
import { demoActivity } from "./activity-demo";
import { usePageVisible, useRuntimeActivity } from "./use-runtime-activity";

const EMPTY: ActivityTape = {
  pod: "",
  bootId: "",
  atMs: 0,
  sampleRate: 0,
  dropped: 0,
  seq: 0,
  lanes: new Map(),
};
const captureError: Record<number, string> = {
  [BusinessErrorCode.NotFound]: "mismatch",
  [BusinessErrorCode.AlreadyExists]: "duplicate",
  [BusinessErrorCode.ResourceLocked]: "busy",
  [BusinessErrorCode.RateLimitExceeded]: "cooldown",
  [BusinessErrorCode.PermissionDenied]: "denied",
};

export function RuntimeActivityPanel({ tabs, demo }: { tabs: ReactNode; demo: boolean }) {
  const t = useT();
  const [scene, setScene] = useState("normal");
  const example = useMemo(() => (demo ? demoActivity(scene) : null), [demo, scene]);
  const [recording, setRecording] = useState<ActivityTape>();
  const visible = usePageVisible();
  if (example)
    return (
      <Player
        key={scene}
        tape={example}
        visible={visible}
        tabs={tabs}
        status="demo"
        action={
          <SegmentedChoice
            label={t("activity.scene")}
            size="compact"
            value={scene}
            onValueChange={setScene}
            options={["normal", "slow", "backlog"].map((value) => ({
              value,
              label: t("activity." + value),
            }))}
          />
        }
      />
    );
  if (recording)
    return (
      <Player
        key={recording.bootId + ":" + recording.captureId}
        tape={recording}
        visible={visible}
        tabs={tabs}
        status="replay"
        action={
          <Button variant="outline" size="sm" onClick={() => setRecording(undefined)}>
            {t("activity.return")}
          </Button>
        }
      />
    );
  return <LivePanel tabs={tabs} visible={visible} onCapture={setRecording} />;
}

function LivePanel({
  tabs,
  visible,
  onCapture,
}: {
  tabs: ReactNode;
  visible: boolean;
  onCapture: (tape: ActivityTape) => void;
}) {
  const t = useT();
  const live = useRuntimeActivity(visible);
  const stream = live.tape;
  const pending = useRef<AbortController | null>(null);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<{ key: string; traceId?: string }>();
  useEffect(() => () => pending.current?.abort(), [visible, stream?.bootId]);

  async function capture() {
    if (!stream || busy || pending.current || live.status !== "live") return;
    const ctrl = new AbortController();
    pending.current = ctrl;
    setBusy(true);
    setFailure(undefined);
    try {
      const expectedBootId = stream.bootId;
      const trace = await api.captureRuntimeTrace(
        { durationMs: 3000, expectedBootId, requestId: crypto.randomUUID() },
        AbortSignal.any([ctrl.signal, AbortSignal.timeout(15000)]),
      );
      if (ctrl.signal.aborted) return;
      if (trace.bootId !== expectedBootId || trace.pod !== stream.pod) {
        setFailure({ key: "mismatch" });
        return;
      }
      onCapture(traceRecording(trace));
    } catch (error) {
      const { code, traceId } = parseError(error);
      if (!ctrl.signal.aborted) setFailure({ key: captureError[code] ?? "failed", traceId });
    } finally {
      pending.current = null;
      setBusy(false);
    }
  }

  return (
    <Player
      key={stream?.bootId}
      tabs={tabs}
      visible={visible}
      tape={stream ?? EMPTY}
      status={live.status}
      message={
        <>
          {live.notice && <span>{t("activity." + live.notice)}</span>}
          <span>{t("activity.routing")}</span>
          {failure && (
            <span role="alert" className="text-negative">
              {t("activity." + failure.key)}
              <RequestTrace traceId={failure.traceId} />
            </span>
          )}
          <RequestTrace traceId={live.traceId} />
        </>
      }
      action={
        <Button
          variant="outline"
          size="sm"
          onClick={capture}
          disabled={!visible || busy || live.status !== "live"}
          title={t("activity.routing")}
        >
          <CircleDot aria-hidden className="text-negative" />
          <StateSwap
            active={busy}
            off={<LocaleStableText text={t("activity.record")} />}
            on={<LocaleStableText text={t("activity.recording")} />}
          />
        </Button>
      }
    />
  );
}

interface PlayerProps {
  tape: ActivityTape;
  visible: boolean;
  tabs: ReactNode;
  action: ReactNode;
  message?: ReactNode;
  status: string;
}

function Player({ tape, tabs, visible, action, message, status }: PlayerProps) {
  const t = useT();
  const tier = useMotionTier();
  const demo = status === "demo",
    replay = status === "replay",
    live = !demo && !replay;
  const [hold, setHold] = useState<ActivityTape>();
  const [playing, setPlaying] = useState(demo && tier !== "still");
  const [speed, setSpeed] = useState("1");
  const [position, setPosition] = useState(demo ? 7200 : (tape.focusMs ?? tape.atMs));
  const playhead = useRef(position);
  const [picked, setPicked] = useState("");
  const [hover, setHover] = useState("");
  const [page, setPage] = useState(0);
  const [windowSize, setWindowSize] = useState("10");
  const root = useRef<HTMLDivElement>(null);
  const [full, setFull] = useState(false);
  const source = hold ?? tape;
  const limit = replay ? Math.max(0, Math.round(source.atMs * 1000) - 1) / 1000 : source.atMs;
  const running = live ? !hold && status === "live" : playing;
  const rate = running && visible ? Number(speed) : 0;
  const cursor =
    live && !hold
      ? tier === "still" || !running
        ? limit
        : Math.min(limit, Math.max(limit - 100, position))
      : position;
  const windowMs = replay ? Math.max(1, limit) : Number(windowSize) * 1000;
  const seek = useCallback((at: number) => {
    playhead.current = at;
    setPosition(at);
  }, []);
  // React 按批刷新列表。画布在两次刷新间插值，永远不越过已确认的边界。
  useEffect(() => {
    if (!rate || (live && tier === "still")) return;
    const from = live ? Math.max(limit - 100, playhead.current) : playhead.current;
    if (from >= limit) return;
    const epoch = performance.now();
    let timer: number;
    const tick = () => {
      const now = Math.min(limit, from + (performance.now() - epoch) * rate);
      seek(now);
      if (now < limit) timer = window.setTimeout(tick, tier === "still" ? 200 : 80);
      else if (!live) setPlaying(false);
    };
    timer = window.setTimeout(tick, Math.min(80, (limit - from) / rate));
    return () => window.clearTimeout(timer);
  }, [live, rate, limit, seek, tier]);

  useEffect(() => {
    const change = () => setFull(document.fullscreenElement === root.current);
    document.addEventListener("fullscreenchange", change);
    return () => document.removeEventListener("fullscreenchange", change);
  }, []);

  function pauseAt(at: number, id = picked) {
    if (live) setHold(source);
    seek(at);
    setPlaying(false);
    setPicked(id);
  }
  function toggle() {
    if (running) pauseAt(cursor);
    else if (live) {
      setPicked("");
      setPage(0);
      setHold(undefined);
      seek(tape.atMs);
    } else {
      if (cursor >= limit) seek(0);
      setPlaying(true);
    }
  }

  const lanes = visibleLanes(source, cursor, windowMs);
  const totalPages = Math.max(1, Math.ceil(lanes.length / PAGE_ROWS));
  const current = Math.min(page, totalPages - 1);
  const { rows, selected, group } = activityPage(lanes, picked, current, PAGE_ROWS, replay);
  const { activeCount, waitingCount } = activityCounts(lanes, replay);
  const canPlay = !!limit && (!live || status === "live");
  const toggleLabel = running
    ? t("activity.pause")
    : live
      ? t("activity.return")
      : t("activity.play");

  return (
    <TooltipProvider>
      <div
        ref={root}
        className="flex min-w-0 flex-col gap-3 fullscreen:overflow-y-auto fullscreen:bg-background fullscreen:p-4"
      >
        <header className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
            <h1 className={PAGE_TITLE_CLASS}>{t("monitor.title")}</h1>
            {tabs}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {action}
            <SegmentedChoice
              label={t(live ? "activity.window" : "activity.speed")}
              size="compact"
              value={live ? windowSize : speed}
              onValueChange={live ? setWindowSize : setSpeed}
              options={(live ? ["2", "5", "10"] : ["0.25", "0.5", "1", "2"]).map((value) => ({
                value,
                label: value + (live ? "s" : "×"),
              }))}
            />
            {!live && (
              <Button
                size="icon-sm"
                variant="outline"
                aria-label={t("activity.restart")}
                title={t("activity.restart")}
                disabled={!limit}
                onClick={() => {
                  seek(0);
                  setPlaying(true);
                }}
              >
                <RotateCcw />
              </Button>
            )}
            <Button
              size="icon-sm"
              aria-label={toggleLabel}
              title={toggleLabel}
              disabled={!canPlay}
              onClick={toggle}
            >
              <StateSwap active={running} off={<Play />} on={<Pause />} />
            </Button>
            {typeof document !== "undefined" && document.fullscreenEnabled && (
              <Button
                className="hidden lg:inline-flex"
                size="icon-sm"
                variant="outline"
                aria-label={t("activity.expand")}
                title={t("activity.expand")}
                onClick={() =>
                  void (
                    full ? document.exitFullscreen() : root.current?.requestFullscreen()
                  )?.catch(() => {})
                }
              >
                <StateSwap active={full} off={<Maximize />} on={<Minimize />} />
              </Button>
            )}
          </div>
        </header>

        <Card className="@container shrink-0 gap-0 py-0">
          <div className="flex min-h-12 flex-wrap items-center justify-between gap-x-5 gap-y-2 border-b border-border/70 px-4 py-2 text-xs">
            <div className="flex flex-wrap items-center gap-2 text-muted-foreground">
              <span
                className={cn(
                  "flex items-center gap-2 font-semibold",
                  running ? "text-positive" : "text-warning",
                )}
              >
                <span className="size-1.5 rounded-full bg-current" />
                {t("activity." + status)}
              </span>
              {!running && canPlay && <span>{t("activity.paused")}</span>}
              {!demo && <span className="break-all">{source.pod}</span>}
              {replay && (
                <span>
                  <TruncatedText
                    className="inline-block max-w-22 align-bottom"
                    tooltip={source.captureId}
                  >
                    {source.captureId?.slice(0, 8)}
                  </TruncatedText>{" "}
                  · {formatDurationMs(source.atMs)}
                </span>
              )}
            </div>
            <div className="flex flex-wrap gap-x-4 gap-y-1 text-muted-foreground">
              {[
                [replay ? "running" : "processing", activeCount],
                ["waiting", waitingCount],
                ["shown", rows.length + "/" + lanes.length],
              ].map(([label, count]) => (
                <span key={label}>
                  {t("activity." + label)}{" "}
                  <strong className="text-sm font-medium text-foreground">{count}</strong>
                </span>
              ))}
            </div>
          </div>

          {rows.length > 0 ? (
            <div className="grid grid-cols-[minmax(0,1fr)_44%] @min-[43rem]:grid-cols-[minmax(0,1fr)_clamp(21rem,30%,26rem)]">
              <ActivityTimeline
                rows={rows}
                selected={group}
                hover={hover}
                onHover={setHover}
                onPick={(id, at) => pauseAt(replay ? at : cursor, id)}
                cursor={cursor}
                limit={limit}
                speed={rate}
                windowMs={windowMs}
                visible={visible}
              />
              <ActivityList
                rows={rows}
                group={group}
                hover={hover}
                onHover={setHover}
                onPick={(id) => {
                  const row = rows.find((lane) => lane.id === id);
                  const at = row?.lastTask?.end;
                  pauseAt(
                    replay && at && at <= cursor
                      ? Math.max(0, Math.round(at * 1000) - 1) / 1000
                      : cursor,
                    id,
                  );
                }}
                replay={replay}
              />
            </div>
          ) : (
            <div
              className="grid min-h-60 place-items-center p-6 text-center text-muted-foreground"
              role="status"
            >
              {t(
                "activity." +
                  (status === "connecting" || status === "denied" || status === "gap"
                    ? status
                    : live
                      ? "idle"
                      : "empty"),
              )}
            </div>
          )}

          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border/70 px-4 py-3 text-xs text-muted-foreground">
            <div className="flex flex-wrap gap-x-5 gap-y-2">
              {[
                [
                  replay ? "running" : "processing",
                  "h-2 rounded-xs bg-chart-4 moonshot:bg-chart-2",
                ],
                ["waiting", "h-px bg-muted-foreground"],
                [
                  replay ? "syscall" : "streaming",
                  replay
                    ? "h-2 bg-positive"
                    : "h-2.5 bg-[repeating-linear-gradient(90deg,var(--positive)_0_3px,transparent_3px_6px)]",
                ],
                [
                  replay ? "runnable" : "queued",
                  "h-2 bg-[repeating-linear-gradient(120deg,var(--warning)_0_1px,transparent_1px_3px)]",
                ],
                ...(!replay ? [["handoff", "border-t border-dashed border-muted-foreground"]] : []),
                ["selected", "h-2 rounded-xs bg-primary"],
              ].map(([label, style]) => (
                <span key={label} className="flex items-center gap-1.5">
                  <i className={cn("w-4", style)} />
                  {t("activity." + label)}
                </span>
              ))}
            </div>
            {totalPages > 1 ? (
              <div className="flex items-center gap-2">
                <Button
                  variant="outline"
                  size="icon-xs"
                  aria-label={t("activity.prev")}
                  disabled={!current}
                  onClick={() => {
                    pauseAt(cursor, "");
                    setPage(current - 1);
                  }}
                >
                  <ChevronLeft />
                </Button>
                {current + 1}/{totalPages}
                <Button
                  variant="outline"
                  size="icon-xs"
                  aria-label={t("activity.next")}
                  disabled={current === totalPages - 1}
                  onClick={() => {
                    pauseAt(cursor, "");
                    setPage(current + 1);
                  }}
                >
                  <ChevronRight />
                </Button>
              </div>
            ) : (
              <span>{t("activity.hint")}</span>
            )}
          </div>
        </Card>
        {(!live || hold) && (
          <div className="flex items-center gap-3 text-xs text-muted-foreground">
            <input
              type="range"
              aria-label={t("activity.cursor")}
              className="h-7 min-w-0 flex-1 accent-primary pointer-coarse:text-base"
              min={live ? Math.max(0, limit - HISTORY_MS) : 0}
              max={limit}
              step={replay ? 0.001 : 1}
              value={cursor}
              onChange={(e) => pauseAt(Number(e.target.value))}
            />
            <span>
              {live
                ? "−" + formatDurationMs(limit - cursor)
                : formatDurationMs(cursor) + " / " + formatDurationMs(limit)}
            </span>
            {hold && (
              <Button variant="outline" size="sm" onClick={toggle} disabled={!canPlay}>
                {t("activity.return")}
              </Button>
            )}
          </div>
        )}
        {selected && (
          <ActivityInspector
            lane={selected}
            replay={replay}
            cursor={cursor}
            related={lanes.filter((row) => group.has(row.id) && row !== selected)}
            onPick={(id) => {
              setPage(0);
              pauseAt(cursor, id);
            }}
          />
        )}
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
          {source.truncated && (
            <span role="alert" className="text-warning">
              {t("activity.truncated")}
            </span>
          )}
          {live && source.bootId && (
            <span>
              {t("activity.sample")} {formatDecimal(source.sampleRate * 100)}% ·{" "}
              {t("activity.dropped")} {formatInteger(source.dropped)}
            </span>
          )}
          {message}
        </div>
      </div>
    </TooltipProvider>
  );
}

const rowGrid =
  "grid w-full grid-cols-[42%_minmax(0,1fr)] items-center gap-x-1 px-1.5 text-left @min-[43rem]:grid-cols-[4rem_7rem_minmax(0,1fr)] @min-[43rem]:px-3";
const rowSize = "h-11 @min-[43rem]:h-[clamp(34px,calc((100svh-24rem)/12),58px)]";

function ActivityList({
  rows,
  group,
  hover,
  onHover,
  onPick,
  replay,
}: {
  rows: VisibleLane[];
  group: Set<string>;
  hover: string;
  onHover: (id: string) => void;
  onPick: (id: string) => void;
  replay: boolean;
}) {
  const t = useT();
  return (
    <div className="min-w-0 border-l border-border/70">
      <div className={cn(rowGrid, "h-9 text-[11px] text-muted-foreground")}>
        <span>{replay ? "G" : "T"}</span>
        <span>{t("activity.state")}</span>
        <span className="hidden @min-[43rem]:block">{t("activity.op")}</span>
      </div>
      {Array.from({ length: PAGE_ROWS }, (_, i) => {
        const row = rows[i];
        if (!row) return <div key={i} className={cn(rowSize, "border-t border-border/70")} />;
        const { step, state, id } = row;
        const active = group.has(id);
        const previous = replay && state === "unknown" && step.state !== "unknown";
        const label =
          (previous ? t("activity.last") + " " : "") +
          t("activity." + (previous ? step.state : state), t("activity.unknown"));
        const operation = row.lastTask?.op ?? step.op;
        const op = operation ? t("activity.op." + operation, t("activity.unknown")) : "—";
        const summary = op.startsWith("POST /v1/") ? op.slice(9) : op;
        return (
          <button
            key={id}
            type="button"
            aria-pressed={active}
            aria-label={id + " · " + label + " · " + op}
            onClick={() => onPick(id)}
            onPointerEnter={(e) => {
              if (e.pointerType === "mouse") onHover(id);
            }}
            onPointerLeave={() => onHover("")}
            className={cn(
              rowGrid,
              rowSize,
              "cursor-pointer content-center border-t border-border/70 text-xs hover:bg-muted focus-visible:bg-muted focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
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
              tooltip={op}
              className={cn(
                "col-span-full @min-[43rem]:col-auto",
                active && "font-medium text-primary-ink moonshot:text-foreground",
              )}
            >
              {summary}
            </TruncatedText>
          </button>
        );
      })}
    </div>
  );
}

function ActivityInspector({
  lane,
  related,
  cursor,
  onPick,
  replay,
}: {
  lane: VisibleLane;
  related: VisibleLane[];
  cursor: number;
  onPick: (id: string) => void;
  replay: boolean;
}) {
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
          {step.op ? t("activity.op." + step.op, t("activity.unknown")) : t("activity.unmarked")} ·{" "}
          {t("activity." + lane.state, t("activity.unknown"))}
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
