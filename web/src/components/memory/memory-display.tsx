import { MarkdownLite } from "@/components/chat/markdown-lite";
import { RequestTrace } from "@/components/request-trace";
import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import { useT } from "@/lib/i18n";
import type { MemoryPartition } from "@/lib/types";
import { formatInteger, formatDateTime } from "@/lib/utils";
import type { Problem } from "./memory-state";

export function MemoryProblem({ problem, retry }: { problem: Problem; retry?: () => void }) {
  const t = useT();
  return (
    <div
      role="alert"
      className="flex min-w-0 flex-wrap items-center gap-2 text-sm text-destructive"
    >
      <span>
        {t(`memory.error.${problem.reason}`)}{" "}
        {problem.dimension && t(`memory.${problem.dimension}`)}{" "}
        {problem.limit !== undefined && (
          <>
            {t("memory.limit")} {formatInteger(problem.limit)}
          </>
        )}{" "}
        {problem.overBy !== undefined && (
          <>
            {t("memory.excess")} {formatInteger(problem.overBy)}
          </>
        )}
      </span>
      <RequestTrace traceId={problem.traceId} />
      {retry && (
        <Button size="sm" variant="outline" onClick={retry}>
          {t(problem.reason === "invalid_cursor" ? "memory.restart" : "common.retry")}
        </Button>
      )}
    </div>
  );
}

export function Metadata({ version, updatedAt }: { version: number; updatedAt?: string }) {
  const t = useT();
  return (
    <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
      <span>
        {t("memory.version")} {version}
      </span>
      {updatedAt && (
        <time dateTime={updatedAt}>
          {t("memory.updated")} {formatDateTime(updatedAt)}
        </time>
      )}
    </div>
  );
}

export function QuotaMeter({ part }: { part: MemoryPartition }) {
  const t = useT();
  const { limit, used } = part;
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground tabular-nums">
      <span>
        {formatInteger(used.count)} / {formatInteger(limit.count)} {t("memory.count")}
      </span>
      <Progress
        value={used.count}
        max={limit.count}
        className="hidden w-20 sm:flex [&_[data-slot=progress-indicator]]:rounded-full"
        aria-label={t("memory.count")}
      />
    </div>
  );
}

export function MemoryBody({ text }: { text: string }) {
  return (
    <MarkdownLite
      source="document"
      text={text}
      className="memory-body max-w-prose text-sm leading-7 wrap-anywhere"
    />
  );
}
