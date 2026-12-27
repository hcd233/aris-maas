import { Pencil, RefreshCw, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useT } from "@/lib/i18n";
import type { MemoryGetPreferenceRsp } from "@/lib/types";
import { formatInteger } from "@/lib/utils";
import { MemoryBody, Metadata } from "./memory-display";

export function PreferencePane({
  preference,
  onEdit,
  onRefresh,
}: {
  preference: MemoryGetPreferenceRsp;
  onEdit: (action: "preference" | "clear") => void;
  onRefresh: () => void;
}) {
  const t = useT();
  return (
    <section className="flex min-w-0 flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="mr-auto font-display text-xl font-semibold">{t("memory.shared")}</h2>
        <Button variant="ghost" size="icon-sm" aria-label={t("common.refresh")} onClick={onRefresh}>
          <RefreshCw />
        </Button>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-2 text-sm text-muted-foreground">
        <Metadata
          version={preference.version}
          updatedAt={preference.body ? preference.updatedAt : undefined}
        />
        <span>
          {formatInteger(preference.usedChars)} / {formatInteger(preference.maxChars)}{" "}
          {t("memory.chars")}
        </span>
      </div>
      <div className="min-w-0 rounded-xl border bg-card p-4 sm:p-6">
        {preference.body ? (
          <MemoryBody text={preference.body} />
        ) : (
          <p className="text-sm text-muted-foreground">{t("memory.noPreference")}</p>
        )}
      </div>
      <div className="flex flex-wrap justify-end gap-2">
        {!!preference.body && (
          <Button variant="destructive-ghost" className="mr-auto" onClick={() => onEdit("clear")}>
            <Trash2 data-icon="inline-start" />
            {t("memory.clear")}
          </Button>
        )}
        <Button onClick={() => onEdit("preference")}>
          <Pencil data-icon="inline-start" />
          {t(preference.body ? "memory.preference" : "memory.setPreference")}
        </Button>
      </div>
    </section>
  );
}
