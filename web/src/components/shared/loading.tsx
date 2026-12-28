"use client";

import type { ComponentProps } from "react";
import { LocaleStableText } from "@/components/locale-stable-text";
import { StateSwap } from "@/components/motion/state-swap";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/ui/spinner";
import { useT } from "@/lib/i18n";
import { cn } from "@/lib/utils";

export function LoadingStatus({ label, className }: { label?: string; className?: string }) {
  const t = useT();
  return (
    <span
      role="status"
      className={cn(
        "flex items-center justify-center gap-2 text-sm text-muted-foreground",
        className,
      )}
    >
      <Spinner aria-hidden className="shrink-0 text-primary" />
      {label ?? <span className="sr-only motion-reduce:not-sr-only">{t("common.loading")}</span>}
    </span>
  );
}

type LoadingButtonProps = Omit<ComponentProps<typeof Button>, "children" | "className"> & {
  children: string;
  loading: boolean;
  loadingLabel?: string;
  className?: string;
};

/** 让原操作文案保持占位，切换时按钮宽度和焦点位置不变。 */
export function LoadingButton({
  children,
  loading,
  loadingLabel,
  disabled,
  className,
  ...props
}: LoadingButtonProps) {
  const t = useT();
  return (
    <Button
      {...props}
      className={cn("aria-busy:disabled:opacity-100", className)}
      disabled={loading || disabled}
      aria-busy={loading}
      aria-label={loading ? (loadingLabel ?? t("common.loading")) : props["aria-label"]}
    >
      <StateSwap
        active={loading}
        off={<LocaleStableText text={children} />}
        on={<Spinner aria-hidden />}
      />
    </Button>
  );
}
