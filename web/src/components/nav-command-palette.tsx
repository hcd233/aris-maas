"use client";

import { useMemo, useState, useSyncExternalStore } from "react";
import { useRouter } from "next/navigation";
import { Autocomplete } from "@base-ui/react/autocomplete";
import { Pin, Search, type LucideIcon } from "lucide-react";
import type { useSidebarNav } from "@/hooks/use-sidebar-nav";
import { useSidebar } from "@/components/ui/sidebar";
import { useI18n } from "@/lib/i18n";
import { matchesNavQuery } from "@/lib/nav";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";

interface PaletteItem {
  value: string;
  label: string;
  href: string;
  group: string;
  icon: LucideIcon;
}

interface PaletteGroup {
  value: string;
  items: PaletteItem[];
}

const subscribeNothing = () => () => {};
const detectMac = () => /mac|iphone|ipad/i.test(navigator.userAgent);

/** 快捷键提示用 ⌘ 还是 Ctrl；服务端渲染按非 Mac，水合后修正（useSyncExternalStore 无闪烁）。 */
export function useShortcutLabel(): string {
  const isMac = useSyncExternalStore(subscribeNothing, detectMac, () => false);
  return isMac ? "⌘K" : "Ctrl K";
}

/** 「更多」和快捷键共享同一个目录。固定模式与跳转模式分开，选项内不嵌套按钮。 */
export function NavCommandPalette({
  nav,
  open,
  onOpenChange,
}: {
  nav: ReturnType<typeof useSidebarNav>;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const router = useRouter();
  const { isMobile, setOpenMobile } = useSidebar();
  function go(href: string) {
    onOpenChange(false);
    if (isMobile) setOpenMobile(false);
    router.push(href);
  }
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        showCloseButton={false}
        className="top-[12%] max-h-[min(32rem,76dvh)] -translate-y-0 grid-cols-1 grid-rows-[auto_minmax(0,1fr)] gap-0 overflow-hidden p-0 sm:max-w-lg"
      >
        <DialogTitle className="sr-only">{t("nav.search.trigger")}</DialogTitle>
        <PaletteBody nav={nav} go={go} />
      </DialogContent>
    </Dialog>
  );
}

// 随 DialogContent 卸载：下次打开始终是全目录跳转。
function PaletteBody({
  nav,
  go,
}: {
  nav: ReturnType<typeof useSidebarNav>;
  go: (href: string) => void;
}) {
  const { t, locale } = useI18n();
  const [editing, setEditing] = useState(false);
  const { groups, pinned, onPin, shortcuts } = nav;
  const full = pinned.length >= shortcuts.length;
  const options = useMemo<PaletteGroup[]>(
    () =>
      groups.flatMap((group) => {
        const items = group.items
          .filter((item) => !item.locked && !(editing && item.fixed))
          .map((item) => ({
            value: item.href,
            label: t(item.labelKey),
            href: item.href,
            group: t(group.labelKey),
            icon: item.icon,
          }));
        return items.length ? [{ value: t(group.labelKey), items }] : [];
      }),
    // locale 驱动翻译文本刷新（t 引用稳定，见 lib/i18n.tsx）
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [groups, editing, locale, t],
  );
  return (
    <Autocomplete.Root
      open
      inline
      items={options}
      autoHighlight="always"
      keepHighlight
      filter={(item: PaletteItem, query: string) =>
        matchesNavQuery(query, [item.label, item.href, item.group])
      }
      itemToStringValue={(item: PaletteItem) => item.label}
    >
      <div className="min-w-0 border-b border-border">
        <div className="flex items-center gap-2 px-3">
          <Search className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          <Autocomplete.Input
            aria-label={t("nav.search.trigger")}
            placeholder={t(editing ? "nav.search.trigger" : "nav.search.placeholder")}
            className="h-12 min-w-0 flex-1 text-sm outline-none placeholder:text-muted-foreground any-pointer-coarse:text-base"
          />
          {onPin && (
            <Button
              type="button"
              variant={editing ? "secondary" : "ghost"}
              size="sm"
              aria-pressed={editing}
              onClick={() => setEditing(!editing)}
            >
              <Pin aria-hidden="true" />
              {t(editing ? "nav.manage_done" : "nav.manage")}
            </Button>
          )}
        </div>
        {editing && (
          <p role="status" className="px-3 pb-2 text-xs text-muted-foreground">
            {t(full ? "nav.pin_full" : "nav.pin_hint")} · {pinned.length}/{shortcuts.length}
          </p>
        )}
      </div>
      <div className="min-h-0 min-w-0 overflow-y-auto overscroll-contain py-1.5">
        <Autocomplete.Empty>
          <p className="px-4 py-8 text-center text-sm text-muted-foreground">
            {t("nav.search.empty")}
          </p>
        </Autocomplete.Empty>
        <Autocomplete.List>
          {(group: PaletteGroup) => (
            <Autocomplete.Group key={group.value} items={group.items} className="px-1.5">
              <Autocomplete.GroupLabel className="px-2.5 pt-2 pb-1 text-xs text-muted-foreground select-none">
                {group.value}
              </Autocomplete.GroupLabel>
              <Autocomplete.Collection>
                {(item: PaletteItem) => {
                  const Icon = item.icon;
                  const isPinned = pinned.includes(item.href);
                  return (
                    <Autocomplete.Item
                      key={item.href}
                      value={item}
                      disabled={editing && full && !isPinned}
                      onClick={() => (editing ? onPin?.(item.href) : go(item.href))}
                      className="flex min-h-10 cursor-pointer items-center gap-3 rounded-lg px-2.5 text-sm outline-none select-none data-disabled:cursor-not-allowed data-disabled:text-muted-foreground data-highlighted:bg-accent data-highlighted:text-accent-foreground any-pointer-coarse:min-h-11"
                    >
                      <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                      <span className="min-w-0 flex-1">{item.label}</span>
                      {editing && (isPinned || !full) && (
                        <span className="flex shrink-0 items-center gap-1 text-xs">
                          {isPinned && <Pin className="size-3.5" aria-hidden="true" />}
                          {t(isPinned ? "nav.pinned" : "nav.pin")}
                        </span>
                      )}
                    </Autocomplete.Item>
                  );
                }}
              </Autocomplete.Collection>
            </Autocomplete.Group>
          )}
        </Autocomplete.List>
      </div>
    </Autocomplete.Root>
  );
}
