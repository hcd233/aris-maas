import { renderToStaticMarkup } from "react-dom/server";
import { expect, it, vi } from "vitest";
import { TooltipProvider } from "@/components/ui/tooltip";
import { I18nProvider } from "@/lib/i18n";
import { ThemeProvider } from "@/lib/theme";
import type { AgentMachine } from "@/lib/types";
import { DestinationBar } from "./destination-bar";
import { createAgentSession } from "./use-agent-session";

vi.mock("@/components/provider-icon", () => ({ ProviderIcon: () => null }));
vi.mock("@/components/ui/popover", async (original) => ({
  ...(await original<typeof import("@/components/ui/popover")>()),
  PopoverContent: ({ children }: { children: React.ReactNode }) => children,
}));

it("同名设备分别显示系统与 Agent 版本，工具只显示所选设备的版本", () => {
  const machines: AgentMachine[] = ["linux", "darwin", "windows", "linux"].map((os, i) => ({
    os,
    distro: i === 0 ? "ubuntu" : "",
    machineId: `id${i}`,
    name: "work",
    arch: "arm64",
    version: `v0.4.${i}`,
    online: true,
    lastSeenAt: "",
    protocolVersion: 2,
    activeTasks: [],
    harnesses: [
      {
        harness: "codex",
        version: `0.180.${i}-alpha.5.1`,
        status: "ready",
        sessionCount: 0,
        workspaceCount: 0,
        catalogId: "",
        parts: 0,
        capabilities: [],
      },
    ],
  }));
  const base = createAgentSession(1).getSnapshot();
  const view = { ...base, machines, selection: { ...base.selection, machineId: "id0" } };
  const html = renderToStaticMarkup(
    <I18nProvider>
      <ThemeProvider>
        <TooltipProvider>
          <DestinationBar view={view} />
        </TooltipProvider>
      </ThemeProvider>
    </I18nProvider>,
  );
  for (const system of ["Ubuntu", "macOS", "Windows", "Linux"]) {
    const badges = html.match(new RegExp(`aria-label="${system}"[^>]*><svg\\b`, "g"));
    // 选中设备的角标同时出现在触发器和列表中。
    expect(badges ?? [], system).toHaveLength(system === "Ubuntu" ? 2 : 1);
  }
  for (const text of ["Aris Agent", "v0.4.0", "v0.4.1", "0.180.0-alpha.5.1"])
    expect(html).toContain(text);
  expect(html).not.toContain("0.180.1-alpha.5.1");
});
