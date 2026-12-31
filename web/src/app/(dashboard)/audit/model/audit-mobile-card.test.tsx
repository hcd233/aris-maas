import { renderToStaticMarkup } from "react-dom/server";
import { expect, it, vi } from "vitest";
import { I18nProvider } from "@/lib/i18n";
import type { AuditLogItem } from "@/lib/types";
import { AuditMobileCard } from "./audit-mobile-card";
import { formatProtocol } from "./audit-format";

vi.mock("@/components/provider-icon", () => ({ ProviderIcon: () => null }));

const log: AuditLogItem = {
  id: 7,
  createdAt: "2026-12-12T00:00:00Z",
  modelId: "claude-test",
  upstreamProtocol: "anthropic-message",
  apiProtocol: "anthropic-message",
  endpoint: "/v1/messages",
  inputTokens: 100,
  outputTokens: 20,
  cacheCreationInputTokens: 0,
  cacheReadInputTokens: 0,
  firstTokenLatencyMs: 80,
  streamDurationMs: 200,
  userAgent: "agent/1.0",
  upstreamStatusCode: 200,
  errorMessage: "",
  isError: false,
  traceId: "trace-abc-123456",
  apiKeyName: "key",
  userName: "user",
  userEmail: "u@example.com",
  pricingCurrency: "USD",
};

function render(isExpanded: boolean) {
  return renderToStaticMarkup(
    <I18nProvider>
      <AuditMobileCard
        log={log}
        isExpanded={isExpanded}
        onToggle={() => {}}
        onCopyTrace={() => {}}
      />
    </I18nProvider>,
  );
}

it("AuditMobileCard 由外部 expanded 状态驱动展开内容与箭头旋转，样式 class 保持不变", () => {
  const collapsed = render(false);
  const expanded = render(true);
  expect(collapsed).toContain("claude-test");
  expect(collapsed).toContain("rotate(0deg)");
  expect(expanded).toContain("rotate(180deg)");
  expect(collapsed).not.toEqual(expanded);
});

it("formatProtocol 四种协议标签与回退、空值保持原映射", () => {
  expect(formatProtocol("openai-chat-completion")).toBe("Chat Completions");
  expect(formatProtocol("openai-response")).toBe("Response");
  expect(formatProtocol("anthropic-message")).toBe("Messages");
  expect(formatProtocol("openai-decision")).toBe("Decision");
  expect(formatProtocol("custom-proto")).toBe("custom-proto");
  expect(formatProtocol("")).toBe("—");
});
