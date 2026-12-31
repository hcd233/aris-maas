"use client";

import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import Link from "next/link";
import { useAuth } from "@/lib/auth-context";
import { useI18n, useT, type Locale } from "@/lib/i18n";
import { useTheme, type ThemePreference } from "@/lib/theme";
import { useSidebarNav } from "@/hooks/use-sidebar-nav";
import type { ResolvedNavItem } from "@/lib/nav";
import { PermissionGuard } from "@/components/permission-guard";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { useMoonshotGlass } from "@/components/glass/use-moonshot-glass";
import { Separator } from "@/components/ui/separator";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuAction,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  useSidebar,
} from "@/components/ui/sidebar";
import {
  TooltipProvider,
  TooltipRoot,
  TooltipTrigger,
  TooltipContent,
} from "@/components/ui/tooltip";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { CapsuleSwitch, type CapsuleOption } from "@/components/capsule-switch";
import { LOCALE_LIST } from "@/components/language-switcher";
import { NavIndicator } from "@/components/motion/nav-indicator";
import { useIsMobile } from "@/hooks/use-mobile";
import { NavCommandPalette, useShortcutLabel } from "@/components/nav-command-palette";
import {
  ChevronDown,
  Pin,
  User,
  ChevronsUpDown,
  Lock,
  LogOut,
  Menu,
  Monitor,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  Sun,
} from "lucide-react";
import { TruncatedText } from "@/components/truncated-text";
import { cn } from "@/lib/utils";

function NavSearchButton({ onSearch }: { onSearch: () => void }) {
  const { state, isMobile, setOpenMobile } = useSidebar();
  const collapsed = state === "collapsed" && !isMobile;
  const t = useT();
  const label = t("nav.search.trigger");
  const shortcut = useShortcutLabel();
  const glass = useMoonshotGlass(!collapsed);
  return (
    <div className="shrink-0 px-2 pt-3">
      <TooltipProvider>
        <SidebarMenuButton
          type="button"
          aria-label={label}
          aria-haspopup="dialog"
          tooltip={`${label} · ${shortcut}`}
          onClick={() => {
            if (isMobile) setOpenMobile(false);
            onSearch();
          }}
          data-glass-host={glass ? "" : undefined}
          className={cn(
            "relative cursor-pointer text-sidebar-foreground/75 hover:text-sidebar-foreground",
            !collapsed &&
              "h-9 gap-2.5 overflow-visible rounded-xl border border-sidebar-border bg-sidebar-accent/40 px-2.5 any-pointer-coarse:h-11 data-glass-host:rounded-full",
          )}
        >
          {glass && <glass.GlassLayer material="tinted" swell={false} />}
          <Search aria-hidden="true" className="relative" />
          {!collapsed && <span className="relative min-w-0 flex-1 text-left">{label}</span>}
          {!collapsed && !isMobile && (
            <kbd className="relative rounded border border-sidebar-border px-1.5 font-mono text-[11px] leading-5">
              {shortcut}
            </kbd>
          )}
        </SidebarMenuButton>
      </TooltipProvider>
    </div>
  );
}

function SidebarNav({ nav }: { nav: ReturnType<typeof useSidebarNav> }) {
  const { state, isMobile, setOpenMobile, openMobile } = useSidebar();
  const collapsed = state === "collapsed" && !isMobile;
  const t = useT();
  const [expanded, setExpanded] = useState(false);
  const moreId = useId();
  const { fixed, shortcuts, active, pinned, groups, onPin } = nav;
  const remaining = groups
    .flatMap((group) => group.items)
    .filter((item) => !item.fixed && !item.locked && !shortcuts.includes(item));
  const inMore = !expanded && active && remaining.includes(active);
  const more = expanded
    ? t("collapsible.show_less")
    : inMore
      ? `${t("nav.more")} · ${t(active.labelKey)}`
      : t("nav.more");
  const layoutKey = [active?.href, collapsed, expanded, ...shortcuts.map((item) => item.href)].join(
    ":",
  );
  const navRef = useRef<HTMLElement>(null);
  const remainingRef = useRef<HTMLUListElement>(null);
  const keyboardPin = useRef<string | null>(null);

  // 固定可能让页面移到另一组，原按钮会卸载；键盘焦点跟随新按钮或回到「更多」。
  useLayoutEffect(() => {
    const href = keyboardPin.current;
    if (!href) return;
    keyboardPin.current = null;
    const nav = navRef.current;
    const target =
      nav?.querySelector<HTMLElement>(`[data-pin-href="${href}"]`) ??
      nav?.querySelector<HTMLElement>("[data-nav-item][aria-expanded]");
    target?.focus();
  }, [pinned]);

  useEffect(() => {
    navRef.current
      ?.querySelector<HTMLElement>("[data-nav-item][data-active]")
      ?.scrollIntoView({ block: "nearest" });
  }, [active?.href, collapsed, openMobile]);

  // 矮屏上「更多」可能正好在底边。展开时露出第一项，不把用户拉回顶部的当前页。
  useEffect(() => {
    if (expanded) remainingRef.current?.firstElementChild?.scrollIntoView({ block: "nearest" });
  }, [expanded]);

  const rowClass =
    "h-9 gap-2.5 rounded-md px-2.5 text-sidebar-foreground/80 hover:text-sidebar-foreground data-active:font-medium data-active:text-sidebar-foreground any-pointer-coarse:h-11";
  function renderItem(item: ResolvedNavItem) {
    const label = t(item.labelKey);
    const Icon = item.icon;
    const current = item === active;
    const isPinned = pinned.includes(item.href);
    const pinLabel = t(isPinned ? "nav.unpin" : "nav.pin");
    const title = item.locked ? `${label} · ${t("nav.demo_locked")}` : label;
    return (
      <SidebarMenuItem key={item.href}>
        <SidebarMenuButton
          variant="nav"
          isActive={current}
          aria-label={title}
          data-nav-item=""
          render={
            item.locked ? (
              <button type="button" aria-disabled="true" />
            ) : (
              <Link
                href={item.href}
                aria-current={current ? "page" : undefined}
                onNavigate={() => {
                  if (isMobile) setOpenMobile(false);
                }}
              />
            )
          }
          tooltip={{ children: title, hidden: !collapsed && !item.locked }}
          className={cn(
            rowClass,
            item.locked &&
              "aria-disabled:pointer-events-auto aria-disabled:cursor-not-allowed aria-disabled:text-sidebar-foreground/65 aria-disabled:opacity-100",
          )}
        >
          <Icon
            aria-hidden="true"
            className={
              current
                ? "text-sidebar-primary"
                : "text-sidebar-foreground/60 group-hover/menu-button:text-sidebar-foreground"
            }
          />
          {!collapsed && (
            <>
              <TruncatedText className="min-w-0 flex-1" side="right">
                {label}
              </TruncatedText>
              {item.locked && <Lock aria-hidden="true" />}
            </>
          )}
        </SidebarMenuButton>
        {!collapsed && onPin && !item.fixed && !item.locked && (
          <TooltipRoot>
            <SidebarMenuAction
              render={<TooltipTrigger />}
              type="button"
              showOnHover={!isPinned}
              aria-label={`${pinLabel} · ${label}`}
              data-pin-href={item.href}
              onClick={(event) => {
                if (event.detail === 0) keyboardPin.current = item.href;
                onPin(item.href);
              }}
              className="top-1! size-7 cursor-pointer text-sidebar-foreground/65 after:-inset-1 any-pointer-coarse:size-9 any-pointer-coarse:opacity-100"
            >
              <Pin
                aria-hidden="true"
                className={isPinned ? "fill-current text-sidebar-primary" : undefined}
              />
            </SidebarMenuAction>
            <TooltipContent side="right">{pinLabel}</TooltipContent>
          </TooltipRoot>
        )}
      </SidebarMenuItem>
    );
  }

  return (
    <TooltipProvider>
      <nav ref={navRef} className="relative flex flex-col px-2">
        <NavIndicator layoutKey={layoutKey} />
        <SidebarMenu className="nav-items gap-1">{fixed.map(renderItem)}</SidebarMenu>
        <Separator className="my-3 bg-sidebar-border/70" />
        <SidebarMenu className="nav-items gap-1">
          {shortcuts.map(renderItem)}
          {remaining.length > 0 && (
            <SidebarMenuItem>
              <SidebarMenuButton
                variant="nav"
                type="button"
                data-nav-item=""
                isActive={!!inMore}
                aria-label={more}
                aria-expanded={expanded}
                aria-controls={expanded ? moreId : undefined}
                tooltip={more}
                className={rowClass}
                onClick={() => setExpanded(!expanded)}
              >
                <ChevronDown
                  aria-hidden="true"
                  className={cn(
                    "transition-transform motion-reduce:transition-none",
                    expanded && "rotate-180",
                    inMore ? "text-sidebar-primary" : "text-sidebar-foreground/60",
                  )}
                />
                {!collapsed && (
                  <TruncatedText className="min-w-0 flex-1" side="right">
                    {more}
                  </TruncatedText>
                )}
              </SidebarMenuButton>
            </SidebarMenuItem>
          )}
        </SidebarMenu>
        {expanded && remaining.length > 0 && (
          <SidebarMenu ref={remainingRef} id={moreId} className="nav-items mt-1 gap-1">
            {remaining.map(renderItem)}
          </SidebarMenu>
        )}
      </nav>
    </TooltipProvider>
  );
}

function UserBar({ collapsed = false }: { collapsed?: boolean }) {
  const { user, logout, isDemo } = useAuth();
  const { isMobile, setOpenMobile } = useSidebar();
  const [accountOpen, setAccountOpen] = useState(false);
  const t = useT();
  const { locale, setLocale } = useI18n();
  const { theme, preference, setPreference } = useTheme();

  if (!user) return null;

  const initials = (user.name ?? user.email ?? "U")
    .split(" ")
    .map((n) => n[0])
    .join("")
    .toUpperCase()
    .slice(0, 2);

  const name = user.name ?? user.email ?? t("layout.user");
  const role = t(`permission.${user.permission}`);
  const avatar = (
    <Avatar size="sm" className="shrink-0">
      {user.avatar && <AvatarImage src={user.avatar} alt={user.name ?? ""} />}
      <AvatarFallback className="bg-sidebar-primary/15 text-xs font-medium text-sidebar-foreground">
        {initials}
      </AvatarFallback>
    </Avatar>
  );

  const dayLabel = t("theme.day");
  const nightLabel = t("theme.night");
  const themeOptions: CapsuleOption<ThemePreference>[] = [
    { value: "anthropic", label: dayLabel, content: <Sun /> },
    { value: "moonshot", label: nightLabel, content: <Moon /> },
    {
      value: "system",
      // 跟随系统时注明当前实际生效的是哪个
      label:
        preference === "system"
          ? t("theme.system_current").replace(
              "{theme}",
              theme === "moonshot" ? nightLabel : dayLabel,
            )
          : t("theme.system"),
      content: <Monitor />,
    },
  ];
  const localeOptions: CapsuleOption<Locale>[] = LOCALE_LIST.map(([code, lang]) => ({
    value: code,
    label: lang.native,
    content: lang.short,
  }));

  // 底部只留一行身份；语言、主题、登出收进与侧栏同款的弹层。窄栏只剩头像，点开是同一个弹层。
  // 用 Popover 而非 Menu：胶囊是单选组，点选后弹层保持打开，Tab 能在控件间正常移动。
  return (
    <Popover glass="stretch" open={accountOpen} onOpenChange={setAccountOpen}>
      <PopoverTrigger
        data-glass-skip=""
        aria-label={t("layout.account_menu")}
        className={cn(
          "flex items-center rounded-lg text-left text-sidebar-foreground outline-hidden transition-colors hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring data-popup-open:bg-sidebar-accent",
          collapsed ? "mx-auto size-8 justify-center" : "w-full gap-2.5 px-2 py-1.5",
        )}
      >
        {avatar}
        {!collapsed && (
          <>
            <span className="min-w-0 flex-1">
              <TruncatedText
                render={<span className="block" />}
                className="text-sm leading-tight font-medium"
                side="right"
              >
                {name}
              </TruncatedText>
              <span className="mt-0.5 block text-xs leading-tight text-sidebar-foreground/70">
                {role}
              </span>
            </span>
            <ChevronsUpDown className="size-4 shrink-0 text-sidebar-foreground/50" />
          </>
        )}
      </PopoverTrigger>
      <PopoverContent
        positionMethod="fixed"
        side={collapsed ? "right" : "top"}
        align={collapsed ? "end" : "start"}
        sideOffset={12}
        className={cn(
          "gap-0 rounded-[1rem] bg-sidebar p-1 text-sidebar-foreground shadow-lg ring-sidebar-border backdrop-blur-xl",
          collapsed ? "w-60" : "w-(--anchor-width)",
        )}
      >
        <TooltipProvider>
          <div className="flex items-center gap-2.5 px-2 pt-1.5 pb-2">
            {avatar}
            <div className="min-w-0 flex-1">
              <TruncatedText
                render={<p />}
                className="text-sm leading-tight font-medium"
                side="top"
              >
                {name}
              </TruncatedText>
              {user.email && user.email !== name ? (
                <TruncatedText
                  render={<p />}
                  className="mt-0.5 text-xs leading-tight text-sidebar-foreground/70"
                  side="top"
                >
                  {user.email}
                </TruncatedText>
              ) : (
                <p className="mt-0.5 text-xs leading-tight text-sidebar-foreground/70">{role}</p>
              )}
            </div>
          </div>
          <Separator className="-mx-1 my-1 w-auto bg-sidebar-border/70" />
          <div className="flex h-9 items-center gap-2 pr-1 pl-2.5">
            <span className="flex-1 text-sm text-sidebar-foreground/80">
              {t("layout.language")}
            </span>
            <CapsuleSwitch
              label={t("layout.language")}
              value={locale}
              options={localeOptions}
              onChange={(next, origin) => setLocale(next, origin)}
            />
          </div>
          <div className="flex h-9 items-center gap-2 pr-1 pl-2.5">
            <span className="flex-1 text-sm text-sidebar-foreground/80">{t("layout.theme")}</span>
            <CapsuleSwitch
              label={t("layout.theme")}
              value={preference}
              options={themeOptions}
              onChange={(next, origin) => setPreference(next, origin)}
            />
          </div>
          <Separator className="-mx-1 my-1 w-auto bg-sidebar-border/70" />
          {!isDemo() && (
            <Link
              href="/profile/"
              onNavigate={() => {
                setAccountOpen(false);
                if (isMobile) setOpenMobile(false);
              }}
              className="flex h-8 w-full items-center gap-2.5 rounded-md px-2.5 text-sm text-sidebar-foreground/80 outline-hidden transition-colors hover:bg-sidebar-accent/60 hover:text-sidebar-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring [&_svg]:size-4 [&_svg]:text-sidebar-foreground/60"
            >
              <User aria-hidden="true" />
              {t("nav.profile")}
            </Link>
          )}
          <button
            type="button"
            onClick={logout}
            className="flex h-8 w-full items-center gap-2.5 rounded-md px-2.5 text-sm text-sidebar-foreground/80 outline-hidden transition-colors hover:bg-sidebar-accent/60 hover:text-sidebar-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring [&_svg]:size-4 [&_svg]:text-sidebar-foreground/60"
          >
            <LogOut />
            {t("nav.logout")}
          </button>
        </TooltipProvider>
      </PopoverContent>
    </Popover>
  );
}

/** 移动端顶栏（SidebarTrigger 需要 SidebarProvider context，故独立组件）。 */
function MobileTopBar({ onSearch }: { onSearch: () => void }) {
  const { toggleSidebar } = useSidebar();
  const t = useT();

  return (
    <header className="flex h-14 items-center gap-3 border-b border-border/70 bg-background/80 px-4 backdrop-blur-md md:hidden">
      <Button
        variant="ghost"
        size="icon-sm"
        onClick={toggleSidebar}
        aria-label={t("layout.sidebar_toggle")}
        className="text-foreground/60 hover:text-foreground hover:bg-secondary"
      >
        <Menu className="size-5" />
      </Button>
      <span className="flex items-center gap-2.5">
        <span className="flex size-6 items-center justify-center rounded-md bg-primary font-display text-xs font-semibold text-primary-foreground shadow-2xs">
          A
        </span>
        <span className="font-display text-lg font-semibold tracking-tight">
          {t("layout.aris_maas")}
        </span>
      </span>
      <Button
        variant="ghost"
        size="icon-sm"
        onClick={onSearch}
        aria-label={t("nav.search.trigger")}
        className="ml-auto text-foreground/60 hover:bg-secondary hover:text-foreground"
      >
        <Search className="size-5" />
      </Button>
    </header>
  );
}

export default function DashboardLayout({ children }: { children: ReactNode }) {
  return (
    <PermissionGuard allowDemo>
      <DashboardShell>{children}</DashboardShell>
    </PermissionGuard>
  );
}

function DashboardShell({ children }: { children: ReactNode }) {
  const nav = useSidebarNav();
  const [collapsed, setCollapsed] = useState(false);
  const isMobile = useIsMobile();

  const t = useT();

  // ⌘K / Ctrl+K 页面跳转面板：侧栏入口、移动端顶栏入口与快捷键共用同一个开关
  const [paletteOpen, setPaletteOpen] = useState(false);
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key.toLowerCase() !== "k" || event.shiftKey || event.altKey) return;
      if (!(event.metaKey || event.ctrlKey)) return;
      event.preventDefault();
      setPaletteOpen((open) => !open);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  /* eslint-disable react-hooks/set-state-in-effect -- persisted rail width after hydration */
  useEffect(() => {
    const saved = localStorage.getItem("sidebar-collapsed");
    if (saved !== null) setCollapsed(saved === "true");
  }, []);
  /* eslint-enable react-hooks/set-state-in-effect */

  // SidebarProvider 受控：桌面折叠态走 localStorage。
  const handleOpenChange = useCallback((open: boolean) => {
    setCollapsed(!open);
    localStorage.setItem("sidebar-collapsed", String(!open));
  }, []);

  const toggleCollapsed = useCallback(
    () => handleOpenChange(collapsed),
    [handleOpenChange, collapsed],
  );

  return (
    <SidebarProvider
      open={!collapsed}
      onOpenChange={handleOpenChange}
      className="page-surface h-dvh overflow-hidden bg-background text-foreground"
    >
      {/* 桌面固定侧栏；移动端自动降级为 Sheet 抽屉（宽度 w-72） */}
      <Sidebar collapsible="icon" className="border-sidebar-border">
        <SidebarHeader className="flex h-14 flex-row items-center justify-between border-b border-sidebar-border/60 px-3">
          {(!collapsed || isMobile) && (
            <span className="flex min-w-0 items-center gap-2.5">
              <span className="flex size-7 shrink-0 items-center justify-center rounded-lg bg-sidebar-primary font-display text-sm font-semibold text-sidebar-primary-foreground shadow-2xs">
                A
              </span>
              <span className="font-display text-lg font-semibold tracking-tight text-sidebar-foreground">
                {t("layout.aris_maas")}
              </span>
            </span>
          )}
          {/* 移动端抽屉点遮罩即可关闭，折叠开关只对桌面有意义 */}
          {!isMobile && (
            <TooltipProvider>
              <TooltipRoot>
                <TooltipTrigger
                  render={
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      onClick={toggleCollapsed}
                      aria-label={t("layout.sidebar_toggle")}
                      className={cn(
                        "text-sidebar-foreground/60 hover:bg-sidebar-accent hover:text-sidebar-foreground",
                        collapsed && "mx-auto",
                      )}
                    >
                      {collapsed ? (
                        <PanelLeftOpen className="size-4" />
                      ) : (
                        <PanelLeftClose className="size-4" />
                      )}
                    </Button>
                  }
                />
                <TooltipContent side={collapsed ? "right" : "bottom"}>
                  {t("layout.sidebar_toggle")}
                </TooltipContent>
              </TooltipRoot>
            </TooltipProvider>
          )}
        </SidebarHeader>
        <NavSearchButton onSearch={() => setPaletteOpen(true)} />
        <SidebarContent className="overflow-y-auto! py-3">
          <SidebarNav nav={nav} />
        </SidebarContent>
        <SidebarFooter className="border-t border-sidebar-border/60 p-2">
          <UserBar collapsed={collapsed && !isMobile} />
        </SidebarFooter>
      </Sidebar>

      {/* Main content */}
      <SidebarInset className="overflow-hidden">
        <MobileTopBar onSearch={() => setPaletteOpen(true)} />
        {/* 预留滚动条槽：页面随翻译变长/变短时滚动条出现与消失不改变主体宽度 */}
        <div className="flex-1 overflow-y-auto [scrollbar-gutter:stable] p-4 md:p-8 lg:p-10">
          {/* 所有控制台页面共用同一主体宽度，不要在页面里自行加宽或收窄 */}
          <div className="mx-auto max-w-[1600px]">{children}</div>
        </div>
      </SidebarInset>
      <NavCommandPalette nav={nav} open={paletteOpen} onOpenChange={setPaletteOpen} />
    </SidebarProvider>
  );
}
