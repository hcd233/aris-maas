"use client";

import { useT } from "@/lib/i18n";
import { DASHBOARD_REFRESH_INTERVALS } from "@/lib/refresh-interval";
import { PAGE_TITLE_CLASS } from "@/components/page-header";
import { PermissionGuard } from "@/components/permission-guard";
import { AutoRefreshButton } from "@/components/shared/auto-refresh-button";
import { TimeRangePicker } from "@/components/ui/time-range-picker";
import { TooltipProvider } from "@/components/ui/tooltip";
import { ActivityPanel } from "@/components/dashboard/activity-panel";
import { EndpointHealthPanel } from "@/components/dashboard/endpoint-health-panel";
import { KpiRow } from "@/components/dashboard/kpi-row";
import { LatencyPanel } from "@/components/dashboard/latency-panel";
import { OverviewProvider, useOverview } from "@/components/dashboard/overview-context";
import { ReliabilityPanel } from "@/components/dashboard/reliability-panel";
import { TopRankingPanel } from "@/components/dashboard/top-ranking-panel";
import { UsageTrendPanel } from "@/components/dashboard/usage-trend-panel";
import { useDashboardRange, type DashboardRange } from "@/components/dashboard/use-dashboard-range";

/** 刷新按钮：拉取中的状态取共享 overview（KPI 与多数面板都依赖它） */
function RefreshControl({ range }: { range: DashboardRange }) {
  const { loading } = useOverview();
  return (
    <AutoRefreshButton
      intervalMs={range.refreshIntervalMs}
      options={DASHBOARD_REFRESH_INTERVALS}
      onIntervalChange={range.setRefreshIntervalMs}
      cycle={range.refreshCycle}
      onRefresh={range.refresh}
      fetching={loading}
    />
  );
}

/**
 * 一屏指挥台（spec docs/superpowers/specs/2026-10-28-dashboard-redesign-design.md §3）：
 * 页头 → 6 KPI → 用量/可靠性/延迟（5:3:3）→ Endpoint/Top/活跃时段（4:4:3）。
 * xl 起抵消外层 lg:p-10 的纵向留白，按视口高度重新分配上下间距；窄屏保留堆叠布局。
 */
export default function DashboardPage() {
  const t = useT();
  const range = useDashboardRange();

  return (
    <PermissionGuard module="dashboard">
      <TooltipProvider>
        <OverviewProvider range={range}>
          <div className="flex flex-col gap-3 xl:@container-size/dashboard xl:[@media(height<44rem)]:gap-2 xl:-my-10 xl:h-dvh xl:py-[clamp(0.5rem,20dvh-8rem,2.5rem)]">
            <header className="@container/filters grid grid-cols-[1fr_auto] items-center gap-x-4 gap-y-3 sm:flex sm:flex-wrap sm:justify-between">
              <div className="min-w-0">
                <h1 className={PAGE_TITLE_CLASS}>{t("dashboard.title")}</h1>
              </div>
              <div className="contents sm:flex sm:max-w-full sm:flex-wrap sm:items-center sm:justify-end sm:gap-2">
                <TimeRangePicker
                  className="max-sm:col-span-full max-sm:row-start-2"
                  value={range.key}
                  customStart={range.customStart}
                  customEnd={range.customEnd}
                  onChange={range.setRange}
                />
                <RefreshControl range={range} />
              </div>
            </header>

            <KpiRow range={range} />

            {/* 六块面板连续排布。每格独立查询高度，矮屏下按所在行切换紧凑样式。 */}
            <div className="stagger-rise grid min-h-0 flex-1 auto-rows-[16rem] grid-cols-1 grid-rows-[repeat(3,18rem)] gap-3 lg:grid-cols-2 lg:grid-rows-[18rem_18rem] xl:grid-cols-11 xl:grid-rows-[minmax(0,1fr)_minmax(14rem,1fr)] short-dashboard:gap-y-2">
              <div className="@container-size/dashboard-row *:h-full xl:col-span-5">
                <UsageTrendPanel range={range} />
              </div>
              <div className="@container-size/dashboard-row *:h-full xl:col-span-3">
                <ReliabilityPanel range={range} />
              </div>
              <div className="@container-size/dashboard-row *:h-full xl:col-span-3">
                <LatencyPanel range={range} />
              </div>
              <div className="@container-size/dashboard-row *:h-full xl:col-span-4">
                <EndpointHealthPanel range={range} />
              </div>
              <div className="@container-size/dashboard-row *:h-full xl:col-span-4">
                <TopRankingPanel range={range} />
              </div>
              <div className="@container-size/dashboard-row *:h-full xl:col-span-3">
                <ActivityPanel range={range} />
              </div>
            </div>
          </div>
        </OverviewProvider>
      </TooltipProvider>
    </PermissionGuard>
  );
}
