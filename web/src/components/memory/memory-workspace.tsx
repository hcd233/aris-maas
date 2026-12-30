"use client";

import { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  BookOpen,
  FolderOpen,
  FolderPlus,
  ListChecks,
  NotebookPen,
  Plus,
  RefreshCw,
  SlidersHorizontal,
} from "lucide-react";
import { LoadingButton, LoadingStatus } from "@/components/shared/loading";
import { PageHeader } from "@/components/page-header";
import { ListEmptyState } from "@/components/list-empty-state";
import { Button } from "@/components/ui/button";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { useAuth } from "@/lib/auth-context";
import { getSessionVersion } from "@/lib/token-store";
import { useT } from "@/lib/i18n";
import { formatInteger } from "@/lib/utils";
import { EntryList } from "./entry-list";
import { MemoryProblem, QuotaMeter } from "./memory-display";
import { MemoryEditor } from "./memory-editor";
import { kinds, partitionFor, problemOf, projectsForStrip, type Problem } from "./memory-state";
import { PreferencePane } from "./preference-pane";
import { ProjectStrip } from "./project-strip";
import { useMemoryEditor, type Editor } from "./use-memory-editor";
import { useMemoryView } from "./use-memory-view";

const icons = { knowledge: BookOpen, task: ListChecks, experience: NotebookPen };
const statuses = ["all", "active", "done"] as const;

function ProjectPane({
  page,
  open,
}: {
  page: ReturnType<typeof useMemoryView>;
  open: Editor["open"];
}) {
  const t = useT();
  const { view, entries, quota, quotaError, filter, refresh } = page;
  if (!view) return null;
  const { project, kind, status } = view;
  const part = partitionFor(quota, kind);
  const add = () => open({ action: "publish", project, kind });
  const filtered = kind === "task" && status !== "all";
  return (
    <section className="flex min-w-0 flex-col gap-5">
      <div className="flex flex-col gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="mr-auto font-display text-xl font-semibold wrap-anywhere">
            {project.name}
          </h2>
          <Button
            variant="outline"
            size="sm"
            onClick={() => open({ action: "editProject", project })}
          >
            <SlidersHorizontal data-icon="inline-start" />
            {t("memory.editProject")}
          </Button>
          <Button variant="ghost" size="icon-sm" aria-label={t("common.refresh")} onClick={refresh}>
            <RefreshCw />
          </Button>
        </div>
        <p className="max-w-prose text-sm leading-relaxed wrap-anywhere whitespace-pre-wrap text-muted-foreground">
          {project.description}
        </p>
      </div>
      <ToggleGroup
        value={[kind]}
        className="grid w-full max-w-xl grid-cols-3 gap-1 sm:gap-2"
        aria-label={t("memory.kinds")}
        onValueChange={(values) => {
          const next = kinds.find((item) => item === values[0]);
          if (next && next !== kind) void filter(next);
        }}
      >
        {kinds.map((key) => {
          const Icon = icons[key];
          const usage = partitionFor(quota, key);
          return (
            <ToggleGroupItem
              value={key}
              key={key}
              className="h-auto min-h-10 min-w-0 flex-wrap gap-x-1.5 gap-y-0.5 px-1 py-2 text-xs whitespace-normal text-muted-foreground aria-pressed:bg-secondary aria-pressed:text-foreground sm:text-sm"
            >
              <Icon className="hidden sm:block" aria-hidden />
              <span>{t(`memory.${key}`)}</span>
              {usage && (
                <span className="text-xs tabular-nums">{formatInteger(usage.used.count)}</span>
              )}
            </ToggleGroupItem>
          );
        })}
      </ToggleGroup>
      <div className="flex flex-wrap items-center justify-between gap-3">
        {part ? (
          <QuotaMeter part={part} />
        ) : quotaError || quota ? (
          <MemoryProblem problem={quotaError ?? { reason: "quota_unavailable" }} retry={refresh} />
        ) : (
          <LoadingStatus className="h-5" />
        )}
        <Button onClick={add}>
          <Plus data-icon="inline-start" />
          {t("memory.publish")}
        </Button>
      </div>
      {kind === "task" && (
        <ToggleGroup
          value={[status]}
          variant="segmented"
          spacing={0}
          className="grid w-full max-w-xs grid-cols-3"
          aria-label={t("memory.status")}
          onValueChange={(values) => {
            const next = statuses.find((item) => item === values[0]);
            if (next && next !== status) void filter(kind, next);
          }}
        >
          {statuses.map((key) => (
            <ToggleGroupItem key={key} value={key} className="min-w-0 px-1">
              {t(`memory.${key}`)}
            </ToggleGroupItem>
          ))}
        </ToggleGroup>
      )}
      {entries.items.length > 0 ? (
        <EntryList
          rows={entries.items}
          expanded={page.expanded}
          detail={page.detail}
          error={page.detailError}
          onToggle={page.toggle}
          onRetry={page.retryDetail}
          onEdit={(action, entry) => open({ action, project, entry })}
        />
      ) : (
        entries.ready &&
        !entries.error && (
          <ListEmptyState
            icon={icons[kind]}
            message={t(filtered ? "memory.noMatch" : "memory.noEntries")}
            action={
              <Button variant="outline" size="sm" onClick={filtered ? () => filter("task") : add}>
                {t(filtered ? "memory.viewAll" : "memory.publish")}
              </Button>
            }
          />
        )
      )}
      {entries.loading && !entries.cursor ? (
        <LoadingStatus className="placeholder-defer min-h-32" />
      ) : entries.error ? (
        <MemoryProblem
          problem={entries.error}
          retry={
            entries.cursor && entries.error.reason !== "invalid_cursor"
              ? page.moreEntries
              : () => filter(kind, status)
          }
        />
      ) : (
        entries.cursor && (
          <LoadingButton
            variant="outline"
            className="self-center"
            loading={entries.loading}
            onClick={page.moreEntries}
          >
            {t("memory.more")}
          </LoadingButton>
        )
      )}
      {kind === "task" && (
        <p className="text-xs leading-relaxed text-muted-foreground">{t("memory.doneHint")}</p>
      )}
    </section>
  );
}

type LeaveAction = "close" | "newProject" | "removeProject" | { select: string | null };

interface SessionProps {
  account: string;
  userId: number;
  version: number | null;
}
function Workspace({
  account,
  userId,
  version,
  deny,
}: SessionProps & { deny: (problem: Problem) => void }) {
  const t = useT();
  const mounted = useRef(false);
  useLayoutEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const current = () => mounted.current && version === getSessionVersion();
  const report = (error: unknown) => {
    const problem = problemOf(error);
    if (problem.reason === "permission_denied" && current()) deny(problem);
    return problem;
  };
  const page = useMemoryView(report, current, userId);
  const { root, projects, selection, preference, notice } = page;
  const editor = useMemoryEditor(report, current, page.afterSave);
  // 仅保存离开意图；确认时使用当前已复核的会话，而不是弹窗打开时的闭包。
  const [discard, setDiscard] = useState<LeaveAction | null>(null);
  function proceed(action: LeaveAction) {
    if (editor.busy || !current()) return;
    const target = editor.state?.target;
    setDiscard(null);
    editor.close();
    if (typeof action === "object") void page.select(action.select);
    else if (action === "newProject") void editor.open({ action });
    else if (action === "removeProject" && target?.action === "editProject")
      void editor.open({ action, project: target.project });
  }
  function leave(action: LeaveAction = "close") {
    if (editor.busy || discard || !current()) return;
    if (editor.dirty) setDiscard(action);
    else proceed(action);
  }
  const inline = !!editor.state && "preference" in editor.state.target;
  useEffect(() => {
    if (!inline || discard) return;
    function escape(event: KeyboardEvent) {
      if (event.key === "Escape" && !event.defaultPrevented && !event.isComposing) {
        event.preventDefault();
        leave();
      }
    }
    document.addEventListener("keydown", escape);
    return () => document.removeEventListener("keydown", escape);
  });
  if (version === null || version !== getSessionVersion()) return null;
  const create = () => leave("newProject");
  const dialog = (
    <MemoryEditor
      editor={editor}
      account={account}
      onCancel={() => leave()}
      onDeleteProject={() => leave("removeProject")}
    />
  );
  return (
    <div ref={root} className="flex min-w-0 flex-col gap-5">
      <div className="[&>div]:gap-x-2 [&>div>div:first-child]:basis-auto [&>div>div:last-child]:w-auto">
        <PageHeader
          title={t("nav.memory")}
          actions={
            <Button size="sm" variant="outline" onClick={create} disabled={editor.busy}>
              <FolderPlus data-icon="inline-start" />
              {t("memory.newProject")}
            </Button>
          }
        />
      </div>
      <ProjectStrip
        projects={projectsForStrip(projects.items, page.view?.project)}
        selection={selection}
        onSelect={(name) => leave({ select: name })}
        loading={projects.loading}
        hasMore={!!projects.cursor && !projects.error}
        onMore={() => void projects.more({})}
        disabled={editor.busy}
      />
      {projects.error && (
        <MemoryProblem
          problem={projects.error}
          retry={
            projects.cursor && projects.error.reason !== "invalid_cursor"
              ? () => projects.more({})
              : selection === null
                ? () => projects.read({})
                : page.refresh
          }
        />
      )}
      <div
        id="memory-panel"
        role="tabpanel"
        aria-label={selection === null ? t("memory.preferences") : selection || t("nav.memory")}
        tabIndex={0}
        className="flex min-w-0 flex-col gap-4 outline-none focus-visible:ring-2 focus-visible:ring-ring"
        inert={editor.busy && !inline}
      >
        {notice && !inline && (
          <div role="status" className="flex flex-wrap items-center gap-2 text-sm">
            {notice === "saved" ? t("common.saved") : t(`memory.${notice}`)}
            {notice === "refresh_failed" && (
              <Button variant="outline" size="sm" onClick={page.retryRefresh}>
                {t("common.retry")}
              </Button>
            )}
          </div>
        )}
        {inline ? (
          dialog
        ) : page.checking ? (
          <LoadingStatus className="placeholder-defer min-h-32" />
        ) : page.issue ? (
          <MemoryProblem
            problem={page.issue}
            retry={notice === "refresh_failed" ? undefined : page.refresh}
          />
        ) : selection === null ? (
          preference && (
            <PreferencePane
              preference={preference}
              onEdit={(action) => editor.open({ action, preference })}
              onRefresh={() => void page.select(null)}
            />
          )
        ) : page.view && selection === page.view.project.name ? (
          <ProjectPane page={page} open={editor.open} />
        ) : (
          projects.ready &&
          !projects.items.length && (
            <ListEmptyState
              icon={FolderOpen}
              message={t("memory.noProjects")}
              hint={t("memory.emptyHint")}
              action={
                <div className="flex flex-wrap items-center justify-center gap-2">
                  <Button onClick={create}>{t("memory.newProject")}</Button>
                  <Button variant="outline" onClick={page.refresh}>
                    {t("common.refresh")}
                  </Button>
                </div>
              }
            />
          )
        )}
      </div>
      {!inline && dialog}
      <AlertDialog
        open={!!discard}
        onOpenChange={(open) => {
          if (!open) setDiscard(null);
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("memory.discardTitle")}</AlertDialogTitle>
            <AlertDialogDescription>{t("memory.discardHint")}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("memory.continue")}</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={() => {
                if (discard) proceed(discard);
              }}
            >
              {t("memory.discard")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}

function Session(props: SessionProps) {
  const [denied, setDenied] = useState<Problem>();
  return denied ? <MemoryProblem problem={denied} /> : <Workspace {...props} deny={setDenied} />;
}

export function MemoryWorkspace(): React.JSX.Element {
  const { user, sessionVersion, isLoading, isUser } = useAuth();
  if (!user || !isUser()) return <></>;
  // 同身份复核只暂停视图。请求绑定凭据代次，草稿只绑定账号和权限。
  return (
    <Session
      key={`${user.id}:${user.permission}`}
      userId={user.id}
      version={isLoading ? null : sessionVersion}
      account={`${user.email || user.name || ""} (#${user.id})`}
    />
  );
}
