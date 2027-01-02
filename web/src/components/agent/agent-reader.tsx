"use client";

import { useCallback, useLayoutEffect, useMemo, useRef, useState, type ReactElement } from "react";
import { PAGE_TITLE_CLASS } from "@/components/page-header";
import { QuestionMenu, QuestionRail } from "@/components/session-detail/session-questions";
import { SessionTranscript } from "@/components/session-detail/session-transcript";
import { LoadingStatus } from "@/components/shared/loading";
import { ReadingLayout } from "@/components/shared/reading-layout";
import { TruncatedText } from "@/components/truncated-text";
import { Button } from "@/components/ui/button";
import { TooltipProvider } from "@/components/ui/tooltip";
import { useIsMobile } from "@/hooks/use-mobile";
import { useT } from "@/lib/i18n";
import type { AgentSelection, SessionQuestionItem } from "@/lib/types";
import { cn } from "@/lib/utils";
import { buildTask } from "./actions";
import { canSubmit } from "./catalog";
import { AgentComposer } from "./composer";
import { ConnectEmpty } from "./connect-help";
import { useSessionTitle } from "./destination-bar";
import { LiveDisconnected, LiveReading } from "./live-detail";
import { hasNewHistory, messagePrefix, toMessages } from "./messages";
import { isTaskQueued } from "./recovery";
import { targetKey } from "./selection";
import type { AgentSessionView } from "./use-agent-session";

function emptyLabel({ selection, status, catalogStatus, machines, transcript }: AgentSessionView) {
  if (status === "error" || catalogStatus === "error")
    return machines.length ? "session_detail.load_failed" : "agent.devices_error";
  if (status === "offline") return "agent.offline_empty";
  if (status === "readonly") return "agent.no_saved";
  if (transcript?.reason) return "agent.reason_" + transcript.reason;
  if (selection.sessionId) return "session_detail.no_messages";
  if (selection.workspaceId) return "agent.first_message";
  return selection.harness ? "agent.choose_session" : "agent.choose_device";
}

function useEndText(
  { status, transcript, reason, selection, catalog }: AgentSessionView,
  messages: ReturnType<typeof toMessages>,
) {
  const t = useT();
  const live = status !== "offline" && transcript?.live;
  if (live && live.disconnected) return t("agent.reconnecting");
  if ((live && live.state === "running") || (status === "following" && !transcript?.terminal)) {
    // 投影后的历史工具已按 activeMessageIds 排除旧回合，兼容旧版独立 tool 事件。
    let name: string | undefined;
    for (let i = messages.length - 1; i >= 0; i--) {
      const tool = messages[i].agentParts?.findLast(
        (part) => part.type === "tool" && part.phase === "started",
      );
      if (tool?.type === "tool") {
        name = tool.name;
        break;
      }
    }
    name ??= Array.from(transcript?.tools.values() ?? []).findLast(
      (tool) => tool.phase === "started",
    )?.name;
    return (
      <span
        role="status"
        className="inline-flex max-w-full items-center gap-2 align-middle text-primary-ink"
      >
        <span aria-hidden className="agent-wave flex h-3.5 shrink-0 items-center gap-0.5">
          <i />
          <i />
          <i />
        </span>
        <span className="min-w-0 wrap-anywhere">
          {name ? t("agent.using_tool").replace("{name}", () => name) : t("agent.running")}
        </span>
      </span>
    );
  }
  if (live) {
    if (live.state === "unknown") return t("agent.saved");
    if (live.state === "failed") return t("agent.reason_native_error");
    if (live.state === "interrupted") return t("agent.reason_interrupted");
  }
  const route = transcript?.route;
  if (route && selection.taskId === route.taskId) {
    const requested = catalog?.models?.find((model) => model.key === route.modelKey)?.name;
    return t(requested ? "agent.routed_model" : "agent.actual_model").replace(
      /\{(requested|actual)\}/g,
      (_, key) => (key === "requested" ? requested! : route.routedModel),
    );
  }
  if (status === "history") return <LoadingStatus className="text-xs" />;
  return t(status === "idle" && !reason ? "agent.latest" : "agent.saved");
}

type ReadingAnchor = { index: number; offset: number };

function firstVisible(root: HTMLElement): ReadingAnchor | null {
  const top = root.getBoundingClientRect().top;
  const items = root.querySelectorAll<HTMLElement>("[data-message-index]");
  // 长会话滚动时只测量二分定位所需的条目。
  let start = 0;
  let end = items.length;
  while (start < end) {
    const mid = Math.floor((start + end) / 2);
    // 刚插入的上一条可能只露出底边，估高变化时仍以正在读的消息定位。
    if (items[mid].getBoundingClientRect().bottom <= top + 8) start = mid + 1;
    else end = mid;
  }
  const item = items[start];
  return item
    ? { index: Number(item.dataset.messageIndex), offset: item.getBoundingClientRect().top - top }
    : null;
}

function restorePosition(root: HTMLElement, anchor: ReadingAnchor | null) {
  if (!anchor) {
    root.scrollTop = root.scrollHeight;
    return;
  }
  const node = root.querySelector<HTMLElement>(`[data-message-index="${anchor.index}"]`);
  if (!node) return;
  const rect = node.getBoundingClientRect();
  const offset = Math.max(anchor.offset, 1 - rect.height);
  const delta = rect.top - root.getBoundingClientRect().top - offset;
  // scrollTop 可能只支持整数，避免半像素偏差在多次排版时累积。
  if (Math.abs(delta) > 0.5) root.scrollTop += delta;
  return node;
}

function Conversation({ view }: { view: AgentSessionView }) {
  const { transcript, selection, status, submit } = view;
  const t = useT();
  const title = useSessionTitle(view);
  const [updateScope, setUpdateScope] = useState<string>();
  const previous = useRef(view.transcript);
  const mobile = useIsMobile();
  const rootRef = useRef<HTMLDivElement>(null);
  // null 表示跟随底部。用消息 ID 和相对偏移跨越移动布局重建，避免保留旧 DOM。
  const anchor = useRef<ReadingAnchor | null>(null);
  const followedTop = useRef(0);
  const alignReader = useCallback((root: HTMLElement) => {
    restorePosition(root, anchor.current);
    if (!anchor.current) followedTop.current = root.scrollTop;
  }, []);
  const requested = useRef<string | null>(null);
  const [retry, setRetry] = useState<AgentSelection>();
  const scope = targetKey(selection);
  if (updateScope && updateScope !== scope) setUpdateScope(undefined);
  const [selected, setSelected] = useState<{ selection: AgentSelection; messageIndex: number }>();
  const jump = selected?.selection === selection ? selected : undefined;
  const { ids, history, user, live } = transcript ?? {};
  const prefix = useMemo(
    () => (ids && history ? messagePrefix({ ids, history, user: user ?? null, live }) : []),
    [ids, history, user, live],
  );
  const messages = useMemo(
    () => (transcript ? toMessages(transcript, prefix) : []),
    [transcript, prefix],
  );
  const waiting =
    status === "following" && view.task?.harness === "codex" && isTaskQueued(view.task, transcript)
      ? t("agent.queued").replace("{name}", "Codex")
      : undefined;
  const endText = useEndText(view, messages);
  const questions = useMemo(
    () =>
      prefix.flatMap(({ id, message }) =>
        message.role === "user"
          ? [{ messageId: id, messageIndex: id, preview: String(message.content).slice(0, 120) }]
          : [],
      ),
    [prefix],
  );
  const questionControls = {
    questions,
    selectedIndex: jump?.messageIndex,
    pendingIndex: null,
    onSelect: ({ messageIndex }: SessionQuestionItem) => setSelected({ selection, messageIndex }),
  };

  // 保留页标题与选择栏，只有切换目标才重置阅读位置。
  useLayoutEffect(() => {
    anchor.current = null;
    requested.current = null;
  }, [scope]);

  const before = transcript?.before;
  const earlier = before && transcript.terminal && transcript.taskId !== selection.taskId;
  const canLoad = earlier && canSubmit(view, { ...selection, action: "history", before });
  const loadEarlier = useCallback(() => {
    const root = rootRef.current;
    if (!root) return;
    // 每次触顶只请求同一游标一次。失败后离开顶部再回来可重试。
    if (root.scrollTop > 1) {
      requested.current = null;
      return;
    }
    if (!canLoad || requested.current === before) return;
    requested.current = before;
    const input = buildTask(selection, { action: "history", before }, crypto.randomUUID());
    setRetry(undefined);
    void submit(input).catch(() => {
      // 短页无法滚离顶部再触发，只有这种情况才额外提供重试。
      if (root.scrollHeight - root.clientHeight <= 1) setRetry(selection);
    });
  }, [before, canLoad, selection, submit]);

  // 只跟随本页的消息区。正文换行、图片和输入框增高都可能改变可滚动距离。
  useLayoutEffect(() => {
    const root = rootRef.current;
    if (!root) return;
    alignReader(root);
    const onScroll = () => {
      // 前插后原位置可能仍距底部只有几像素，宽容差会把校准滚动误判为回到底部。
      const atEnd = root.scrollHeight - root.clientHeight - root.scrollTop <= 1;
      // 工具展开时高度连续变化。上帧自动跟随产生的 scroll 到达时，底部可能已移远。
      if (!atEnd && !anchor.current && root.scrollTop === followedTop.current) return;
      anchor.current = atEnd ? null : firstVisible(root);
      if (atEnd) setUpdateScope(undefined);
      loadEarlier();
    };
    // 排版后按真实高度校准。历史不足一屏时没有滚动事件，直接补到能滚动为止。
    const observer = new ResizeObserver(() => {
      alignReader(root);
      loadEarlier();
    });
    observer.observe(root);
    if (root.firstElementChild) observer.observe(root.firstElementChild);
    root.addEventListener("scroll", onScroll, { passive: true });
    return () => {
      root.removeEventListener("scroll", onScroll);
      observer.disconnect();
    };
  }, [mobile, loadEarlier, alignReader]);

  useLayoutEffect(() => {
    const root = rootRef.current;
    const prior = previous.current;
    previous.current = transcript;
    if (!root || !messages.length) return;
    if (!anchor.current || transcript?.prepend) alignReader(root);
    if (!anchor.current) return;
    // 历史前插、连接状态和重复窗口不属于新内容。
    if (
      prior &&
      transcript &&
      (hasNewHistory(prior, transcript) ||
        (status === "following" && prior.assistants !== transcript.assistants))
    ) {
      setUpdateScope(scope);
    }
  }, [messages, transcript, status, scope, alignReader]);

  useLayoutEffect(() => {
    const root = rootRef.current;
    if (!jump || !root) return;
    anchor.current = { index: jump.messageIndex, offset: 24 };
    restorePosition(root, anchor.current)?.focus({ preventScroll: true });
  }, [jump]);

  const loading = !messages.length && view.busy && !waiting;
  const header = (
    <div className="flex w-full min-w-0 items-center gap-3 md:gap-4">
      <h1 className={cn(PAGE_TITLE_CLASS, "shrink-0")}>{t("nav.agent_connections")}</h1>
      {title && (
        <>
          <span aria-hidden className="h-4 w-px shrink-0 bg-border md:h-5" />
          <TruncatedText
            render={<h2 />}
            className="min-w-0 flex-1 text-sm font-medium text-foreground/75 md:text-[15px]"
          >
            {title}
          </TruncatedText>
        </>
      )}
      {questions.length > 0 && <QuestionMenu {...questionControls} />}
    </div>
  );

  return (
    <div className="min-h-0 min-w-0 flex-1 [&_[data-slot=marker-content]]:max-w-[90%] [&_[data-slot=marker-content]]:wrap-anywhere [&>.page-surface]:h-full [&_header>div]:max-w-none [&_header>div]:px-4 [&_header>div]:pt-4 md:[&_header>div]:px-8 md:[&_header>div]:pt-8 lg:[&_header>div]:px-10 lg:[&_header>div]:pt-10 sm:[&_[data-slot=message-scroller-content]]:px-6">
      <ReadingLayout
        standalone
        header={header}
        headerCompact={false}
        toolsOpen={false}
        toolsCount={0}
        onToolsOpenChange={() => {}}
        toolsPanel={null}
        messagesScrollRootRef={rootRef}
        endNotice={updateScope === scope ? t("agent.new_content") : undefined}
        transcriptAside={
          questions.length ? (
            <QuestionRail {...questionControls} />
          ) : (
            <div aria-hidden className="hidden w-10 shrink-0 md:pointer-fine:block" />
          )
        }
      >
        {!view.machines.length && (status === "idle" || status === "offline") && !transcript ? (
          <ConnectEmpty />
        ) : (
          <SessionTranscript
            key={scope}
            messages={messages}
            assistantHarness={selection.harness ?? undefined}
            hasMore={loading}
            loading={loading}
            failed={false}
            lastPageEmpty={false}
            onLoadMore={loadEarlier}
            beforeMessages={
              earlier && status === "history" ? (
                <LoadingStatus className="pointer-events-none absolute inset-x-0 top-1 text-xs" />
              ) : (
                canLoad &&
                retry === selection &&
                status === "error" && (
                  <Button
                    variant="ghost"
                    size="xs"
                    className="absolute top-0 left-1/2 -translate-x-1/2"
                    onClick={() => {
                      requested.current = null;
                      loadEarlier();
                    }}
                  >
                    {t("common.retry")}
                  </Button>
                )
              )
            }
            targetIndex={jump?.messageIndex}
            emptyText={waiting ?? t(emptyLabel(view))}
            endText={waiting ?? endText}
          />
        )}
      </ReadingLayout>
    </div>
  );
}

export function AgentReader({ view }: { view: AgentSessionView }): ReactElement {
  return (
    <TooltipProvider>
      <div className="page-surface -mx-4 -my-4 flex h-[calc(100dvh-3.5rem)] min-w-0 flex-col overflow-hidden bg-background md:-mx-8 md:-my-8 md:h-dvh lg:-mx-10 lg:-my-10">
        <LiveReading value={view.holdLiveMessage}>
          <LiveDisconnected
            value={!!view.transcript?.live?.disconnected || view.status === "reconnecting"}
          >
            <Conversation view={view} />
          </LiveDisconnected>
        </LiveReading>
        <footer className="w-full min-w-0 shrink-0 bg-background pt-2 pb-[max(1rem,env(safe-area-inset-bottom))] sm:pb-6 md:pointer-fine:pr-10">
          <div className="mx-auto w-full max-w-[768px] min-w-0 px-4 sm:px-6">
            <AgentComposer view={view} />
          </div>
        </footer>
      </div>
    </TooltipProvider>
  );
}
