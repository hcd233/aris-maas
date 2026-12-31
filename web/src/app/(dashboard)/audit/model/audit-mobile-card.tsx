"use client";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Item } from "@/components/ui/item";
import { ProviderIcon } from "@/components/provider-icon";
import { TruncatedText } from "@/components/truncated-text";
import {
  TooltipProvider,
  TooltipRoot,
  TooltipTrigger,
  TooltipContent,
} from "@/components/ui/tooltip";
import { formatCost } from "@/lib/money";
import { cn, formatDateTime, formatDurationMs, formatInteger } from "@/lib/utils";
import { useI18n } from "@/lib/i18n";
import type { AuditLogItem } from "@/lib/types";
import { AuditDetails } from "./audit-details";
import { formatCacheTokens, formatProtocol, formatTokenPair } from "./audit-format";

export interface AuditMobileCardProps {
  log: AuditLogItem;
  isExpanded: boolean;
  onToggle: () => void;
  onCopyTrace: (traceId: string) => void;
}

export function AuditMobileCard({ log, isExpanded, onToggle, onCopyTrace }: AuditMobileCardProps) {
  const { t } = useI18n();
  const ok = log.upstreamStatusCode === 200;
  const hasError = log.isError;
  const cacheInfo = formatCacheTokens(log.cacheCreationInputTokens, log.cacheReadInputTokens);

  return (
    <Item
      variant="outline"
      role="listitem"
      className={cn("flex-col flex-nowrap items-stretch gap-0 p-0", !ok && "bg-destructive/5")}
    >
      <div className="cursor-pointer p-4" onClick={onToggle}>
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0 flex-1">
            <TooltipProvider>
              <TruncatedText
                render={<p />}
                className="text-sm font-medium"
                tooltip={log.modelId || "—"}
              >
                <span className="inline-flex items-center gap-1.5">
                  <ProviderIcon protocol={log.modelId} size={14} />
                  {log.modelId || "—"}
                </span>
              </TruncatedText>
            </TooltipProvider>
            <TooltipProvider>
              <TruncatedText render={<p />} className="mt-0.5 text-xs text-muted-foreground">
                {log.userName || "—"} · {log.apiKeyName || "—"}
              </TruncatedText>
            </TooltipProvider>
          </div>
          <div className="shrink-0 text-right">
            <Badge variant={ok ? "secondary" : "destructive"} className="text-xs">
              {log.upstreamStatusCode}
            </Badge>
            {log.errorMessage && (
              <TooltipProvider>
                <TruncatedText
                  render={<p />}
                  className={cn(
                    "mt-1 max-w-[200px] text-xs",
                    hasError ? "text-destructive" : "text-muted-foreground",
                  )}
                >
                  {log.errorMessage}
                </TruncatedText>
              </TooltipProvider>
            )}
          </div>
        </div>
        <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
          <span>{formatTokenPair(log.inputTokens, log.outputTokens)}</span>
          <span>I: {formatDurationMs(log.firstTokenLatencyMs)}</span>
          {log.streamDurationMs > 0 && <span>O: {formatDurationMs(log.streamDurationMs)}</span>}
          {cacheInfo && <span>{cacheInfo}</span>}
          <span>{formatCost(log.cost, log.pricingCurrency)}</span>
          <TooltipProvider>
            <TooltipRoot>
              <TooltipTrigger
                render={
                  <span
                    className="cursor-pointer font-mono underline-offset-2 hover:underline"
                    onClick={(e) => {
                      e.stopPropagation();
                      onCopyTrace(log.traceId);
                    }}
                  >
                    {log.traceId.slice(-6) || "—"}
                  </span>
                }
              />
              <TooltipContent side="top">{t("audit.copy_traceid_title")}</TooltipContent>
            </TooltipRoot>
          </TooltipProvider>
        </div>
        <div className="mt-2 flex items-center justify-between text-xs text-muted-foreground/70">
          <span>{formatDateTime(log.createdAt)}</span>
          <span
            className="inline-block transition-transform duration-200 motion-reduce:transition-none"
            style={{ transform: isExpanded ? "rotate(180deg)" : "rotate(0deg)" }}
          >
            ▾
          </span>
        </div>
      </div>

      <div
        className="grid overflow-hidden transition-all duration-[250ms] ease-out motion-reduce:transition-none"
        style={{ gridTemplateRows: isExpanded ? "1fr" : "0fr" }}
      >
        <div className="min-h-0">
          <div className="border-t border-border px-4 pb-4 pt-3">
            {hasError && (
              <Alert variant="destructive" className="mb-3">
                <AlertTitle>{t("audit.error_label")}</AlertTitle>
                <AlertDescription className="break-words">{log.errorMessage}</AlertDescription>
              </Alert>
            )}
            {!hasError && log.errorMessage && (
              <p className="mb-3 break-words text-xs text-muted-foreground">{log.errorMessage}</p>
            )}

            <div className="grid grid-cols-2 gap-x-4 gap-y-2 text-xs">
              <div>
                <span className="text-muted-foreground">{t("audit.input_tokens_label")}</span>
                <p>{formatInteger(log.inputTokens)}</p>
              </div>
              <div>
                <span className="text-muted-foreground">{t("audit.output_tokens_label")}</span>
                <p>{formatInteger(log.outputTokens)}</p>
              </div>
              <div>
                <span className="text-muted-foreground">{t("audit.cache_read_colon")}</span>
                <p>{formatInteger(log.cacheReadInputTokens)}</p>
              </div>
              <div>
                <span className="text-muted-foreground">{t("audit.cache_creation")}</span>
                <p>{formatInteger(log.cacheCreationInputTokens)}</p>
              </div>
              <div>
                <span className="text-muted-foreground">{t("audit.first_token_label")}</span>
                <p>{formatDurationMs(log.firstTokenLatencyMs)}</p>
              </div>
              <div>
                <span className="text-muted-foreground">{t("audit.stream_label")}</span>
                <p>{log.streamDurationMs > 0 ? formatDurationMs(log.streamDurationMs) : "—"}</p>
              </div>
              <div>
                <span className="text-muted-foreground">{t("audit.cost.column")}</span>
                <p>{formatCost(log.cost, log.pricingCurrency)}</p>
              </div>
              <div>
                <span className="text-muted-foreground">{t("audit.upstream")}</span>
                <p className="flex items-center gap-1.5">
                  <ProviderIcon protocol={log.upstreamProtocol} size={14} />
                  {formatProtocol(log.upstreamProtocol)}
                </p>
              </div>
              <div>
                <span className="text-muted-foreground">{t("audit.endpoint_name")}</span>
                <p>{log.endpoint || "—"}</p>
              </div>
              <div>
                <span className="text-muted-foreground">{t("audit.user_name")}</span>
                <p>{log.userName || "—"}</p>
              </div>
              <div>
                <span className="text-muted-foreground">{t("audit.api_protocol")}</span>
                <p className="flex items-center gap-1.5">
                  <ProviderIcon protocol={log.apiProtocol} size={14} />
                  {formatProtocol(log.apiProtocol)}
                </p>
              </div>
            </div>

            {isExpanded && (
              <div className="mt-3 empty:hidden">
                <AuditDetails log={log} />
              </div>
            )}
            <div className="mt-3 border-t border-border pt-2 text-xs">
              <span className="text-muted-foreground">{t("audit.ua_label")}</span>
              <span className="break-all">{log.userAgent || "—"}</span>
            </div>

            <div className="mt-2 flex items-center justify-between border-t border-border pt-2 text-xs">
              <span className="text-muted-foreground">{formatDateTime(log.createdAt)}</span>
              <span
                className="cursor-pointer font-mono text-muted-foreground underline-offset-2 hover:underline"
                onClick={() => onCopyTrace(log.traceId)}
              >
                {t("audit.copy_traceid")}
              </span>
            </div>
          </div>
        </div>
      </div>
    </Item>
  );
}
