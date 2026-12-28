import { Check, ChevronDown, ChevronRight, Pencil, Trash2, Undo2 } from "lucide-react";
import { LoadingStatus } from "@/components/shared/loading";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { TruncatedText } from "@/components/truncated-text";
import { useT } from "@/lib/i18n";
import type { MemoryEntry, MemoryEntryMeta } from "@/lib/types";
import { formatDateTime } from "@/lib/utils";
import type { Problem } from "./memory-state";
import { MemoryBody, MemoryProblem, Metadata } from "./memory-display";

interface EntryProps {
  rows: MemoryEntryMeta[];
  expanded: MemoryEntryMeta | null;
  detail?: MemoryEntry;
  error?: Problem;
  onToggle: (meta: MemoryEntryMeta) => void;
  onRetry: () => void;
  onEdit: (action: "edit" | "status" | "remove", entry: MemoryEntry) => void;
}
export function EntryList({
  rows,
  expanded,
  detail,
  error,
  onToggle,
  onRetry,
  onEdit,
}: EntryProps) {
  const t = useT();
  return (
    <ul className="min-w-0 divide-y overflow-hidden rounded-xl border bg-card">
      {rows.map((meta) => {
        const open = expanded?.id === meta.id;
        const Chevron = open ? ChevronDown : ChevronRight;
        const active = meta.status === "active";
        const StatusIcon = active ? Check : Undo2;
        return (
          <li key={meta.id}>
            <button
              type="button"
              aria-expanded={open}
              className="grid w-full grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 px-4 py-3 text-left outline-none hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring sm:grid-cols-[minmax(0,1fr)_auto_auto]"
              onClick={() => onToggle(meta)}
            >
              <span className="flex min-w-0 flex-col gap-1">
                <span className="flex min-w-0 items-center gap-2">
                  <TruncatedText className="min-w-0 text-sm font-medium">
                    {meta.title}
                  </TruncatedText>
                  {meta.kind === "task" && meta.status && (
                    <Badge variant={active ? "secondary" : "outline"}>
                      {t(`memory.${meta.status}`)}
                    </Badge>
                  )}
                </span>
                <TruncatedText className="text-sm text-muted-foreground">
                  {meta.description}
                </TruncatedText>
              </span>
              <time
                className="text-xs text-muted-foreground tabular-nums"
                dateTime={meta.updatedAt}
              >
                {formatDateTime(meta.updatedAt)}
              </time>
              <Chevron
                className="col-start-2 row-span-2 row-start-1 size-4 text-muted-foreground sm:col-start-3 sm:row-span-1"
                aria-hidden
              />
            </button>
            {open && (
              <div className="flex min-w-0 flex-col gap-4 border-t bg-muted/30 p-4 sm:px-6">
                {error ? (
                  <MemoryProblem problem={error} retry={onRetry} />
                ) : detail ? (
                  <>
                    <Metadata version={detail.version} updatedAt={detail.updatedAt} />
                    <MemoryBody text={detail.body} />
                    <div className="flex flex-wrap items-center justify-end gap-2">
                      <Button
                        variant="destructive-ghost"
                        size="sm"
                        className="mr-auto"
                        onClick={() => onEdit("remove", detail)}
                      >
                        <Trash2 data-icon="inline-start" />
                        {t("common.delete")}
                      </Button>
                      {detail.kind === "task" && (
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => onEdit("status", detail)}
                        >
                          <StatusIcon data-icon="inline-start" />
                          {t(active ? "memory.complete" : "memory.reopen")}
                        </Button>
                      )}
                      <Button variant="outline" size="sm" onClick={() => onEdit("edit", detail)}>
                        <Pencil data-icon="inline-start" />
                        {t("common.edit")}
                      </Button>
                    </div>
                  </>
                ) : (
                  <LoadingStatus className="placeholder-defer h-8" />
                )}
              </div>
            )}
          </li>
        );
      })}
    </ul>
  );
}
