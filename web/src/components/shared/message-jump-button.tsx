"use client";

import type { ComponentProps } from "react";
import { ArrowDown } from "lucide-react";
import { useGlassButton } from "@/components/glass/use-glass-button";
import { Button } from "@/components/ui/button";
import { MessageScrollerButton } from "@/components/ui/message-scroller";

function JumpSurface({
  active,
  children,
  ...props
}: ComponentProps<typeof Button> & {
  active: boolean;
}) {
  const { glass, ref } = useGlassButton<HTMLButtonElement>(active, props.ref);
  return (
    <Button
      {...props}
      ref={ref}
      variant="secondary"
      size="icon-sm"
      data-glass-host={glass ? "" : undefined}
    >
      {glass && <glass.GlassLayer material="clear" tint={0.75} blur={6} pull={false} />}
      {children}
    </Button>
  );
}

/** 可见性、焦点和滚动行为完全由 MessageScroller 控制。 */
export function MessageJumpButton({
  direction = "end",
  behavior,
  label,
  notice,
}: Pick<ComponentProps<typeof MessageScrollerButton>, "direction" | "behavior"> & {
  label: string;
  notice?: string;
}) {
  return (
    <MessageScrollerButton
      direction={direction}
      behavior={behavior}
      data-notice={notice ? "" : undefined}
      className="data-notice:w-auto data-notice:gap-1.5 data-notice:rounded-full data-notice:border-border data-notice:bg-card data-notice:px-3 data-notice:text-xs data-notice:text-primary-ink data-notice:shadow-sm data-glass-host:rounded-full data-glass-host:focus-visible:outline-2 data-glass-host:focus-visible:outline-offset-2 data-glass-host:focus-visible:outline-foreground"
      render={(props, { active }) => <JumpSurface {...props} active={active} />}
    >
      <ArrowDown />
      {notice && (
        <span className="agent-update" role="status">
          {notice}
        </span>
      )}
      <span className="sr-only">{label}</span>
    </MessageScrollerButton>
  );
}
