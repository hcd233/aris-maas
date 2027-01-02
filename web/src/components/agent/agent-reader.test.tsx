import type { ComponentProps } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { I18nProvider } from "@/lib/i18n";
import { ThemeProvider } from "@/lib/theme";
import type { AgentEvent, AgentPart } from "@/lib/types";
import { AgentReader } from "./agent-reader";
import { applyLiveWindow } from "./live";
import { applyEvent, createTranscript } from "./transcript";
import { createAgentSession } from "./use-agent-session";

vi.mock("@/components/provider-icon", () => ({ ProviderIcon: () => null }));
// SSR 不操作键盘，保留折叠面板的 DOM 以检查真实输入输出和转义。
vi.mock("@/components/ui/collapsible", async (original) => {
  const ui = await original<typeof import("@/components/ui/collapsible")>();
  return {
    ...ui,
    CollapsibleContent: (props: ComponentProps<typeof ui.CollapsibleContent>) => (
      <ui.CollapsibleContent {...props} keepMounted />
    ),
  };
});

const selection = {
  machineId: "m",
  harness: "pi",
  workspaceId: "w",
  sessionId: "s",
  taskId: "r",
} as const;
const tool = { type: "tool", id: "p", callId: "c", name: "read_file", phase: "finished" } as const;
function reader(parts: AgentPart[], done = true, following = !done) {
  const { taskId, sessionId } = selection;
  const initial = createTranscript({ ...selection, action: "send", modelKey: "B", text: "Q" });
  const events: AgentEvent[] = [
    { taskId, seq: 1, type: "user", messageId: "u", text: "Q", createdAt: "2026-12-24T00:00:00Z" },
    ...parts.map(
      (part, i) => ({ taskId, seq: i + 2, type: "part", op: "put", part, messageId: "a" }) as const,
    ),
  ];
  if (done)
    events.push({
      taskId,
      seq: events.length + 1,
      type: "done",
      sessionId,
      routedModel: "Actual C",
    });
  const view = {
    ...createAgentSession(1).getSnapshot(),
    selection,
    status: following ? ("following" as const) : ("idle" as const),
    catalog: {
      catalogId: "v",
      workspaces: [],
      sessions: [],
      models: [{ key: "B", name: "Requested B", efforts: [] }],
    },
    transcript: events.reduce(applyEvent, initial),
  };
  return renderToStaticMarkup(
    <I18nProvider>
      <ThemeProvider>
        <AgentReader view={view} />
      </ThemeProvider>
    </I18nProvider>,
  );
}

it("只给当前失败的请求或目录展示编号，不关联原生任务失败", () => {
  const a = "11111111-1111-4111-8111-111111111111";
  const b = "22222222-2222-4222-9222-222222222222";
  const view = {
    ...createAgentSession(1).getSnapshot(),
    selection,
    requestTraceId: a,
    catalogTraceId: b,
  };
  const html = (props: Partial<typeof view>) =>
    renderToStaticMarkup(
      <I18nProvider>
        <ThemeProvider>
          <AgentReader view={{ ...view, ...props }} />
        </ThemeProvider>
      </I18nProvider>,
    );
  expect(html({ status: "error" })).toContain(a);
  expect(html({ status: "idle", catalogStatus: "error" })).toContain(b);
  const native = html({ status: "idle", reason: "native_error" });
  expect(native).not.toContain(a);
  expect(native).not.toContain(b);
});

describe("agent reader", () => {
  it.each(["create", "send"] as const)("Codex %s 以本轮 user 回显确认接收，支持重放", (action) => {
    const target = { ...selection, harness: "codex" } as const;
    const { taskId, sessionId } = target;
    const createdAt = "2027-01-02T00:00:00Z";
    const task = {
      ...target,
      action,
      state: "running",
      lastSeq: 1,
      createdAt,
      updatedAt: createdAt,
    } as const;
    const initial = createTranscript(action === "create" ? task : { ...target, action, text: "Q" });
    const waiting = applyEvent(
      initial,
      action === "create"
        ? { taskId, seq: 1, type: "bound", sessionId }
        : { taskId, seq: 1, type: "history", messages: [], before: null },
    );
    const render = (transcript: typeof initial) =>
      renderToStaticMarkup(
        <I18nProvider>
          <ThemeProvider>
            <AgentReader
              view={{
                ...createAgentSession(1).getSnapshot(),
                task,
                selection: target,
                status: "following",
                transcript,
              }}
            />
          </ThemeProvider>
        </I18nProvider>,
      );
    expect(render(waiting)).toContain("Waiting for Codex");
    expect(render(waiting)).not.toContain("Replying");
    const started = applyEvent(waiting, {
      taskId,
      seq: 2,
      type: "user",
      messageId: "u",
      text: "Q",
      createdAt,
    });
    expect(render(started)).toContain("Replying");
    expect(render(started)).not.toContain("Waiting for Codex");
    const failed = applyEvent(waiting, { taskId, seq: 2, type: "error", reason: "interrupted" });
    expect(render(failed)).not.toContain("Waiting for Codex");
  });

  it("旁观时只提示本回合正在使用的工具，断流后停止律动", () => {
    const { taskId, ...target } = selection;
    const transcript = applyLiveWindow(null, {
      type: "window",
      target,
      watchId: taskId,
      seq: 1,
      state: "running",
      before: null,
      activeMessageIds: ["active"],
      messages: ["active", "other"].map((id) => ({
        messageId: id,
        role: "assistant",
        createdAt: "2026-12-24T00:00:00Z",
        parts: [
          { ...tool, callId: id, name: id === "active" ? "read" : "shell", phase: "started" },
        ],
      })),
    });
    const render = (disconnected: boolean) =>
      renderToStaticMarkup(
        <I18nProvider>
          <ThemeProvider>
            <AgentReader
              view={{
                ...createAgentSession(1).getSnapshot(),
                selection,
                status: "idle",
                transcript: { ...transcript, live: { ...transcript.live!, disconnected } },
              }}
            />
          </ThemeProvider>
        </I18nProvider>,
      );
    expect(render(false)).toContain("Using read");
    const lost = render(true);
    expect(lost).toContain("Connection lost");
    expect(lost).not.toContain("Using read");
    expect(lost).not.toContain("Running");
    expect(lost).toContain("Reconnecting");
    expect(render(false)).toContain("Running");
  });

  it("Web 已收到终态，等待目录复核期间停止律动", () => {
    expect(reader([], true, true)).not.toContain("agent-wave");
  });

  it("本机目录尚未返回时，阅读标题和选择按钮均展示本地化占位及短 ID", () => {
    const html = reader([]);
    expect(html).toMatch(/<h2[^>]*>Untitled session · s<\/h2>/);
    expect(html).toMatch(/aria-label="[^"]*Untitled session · s"/);
  });

  it("原序渲染 Markdown、默认折叠的思考摘要和工具，不执行工具 HTML", () => {
    const html = reader([
      { type: "text", id: "1", text: "**intro**" },
      { ...tool, input: "<script>alert(1)</script>", output: "<img src=x onerror=alert(1)>" },
      { type: "reasoning", id: "2", text: "why", summary: true, truncated: true },
      { ...tool, id: "3", callId: "other", phase: "failed", input: '{"a":1}', output: "" },
      { type: "text", id: "4", text: "**tail**" },
    ]);
    expect(html).toMatch(
      /<strong[^>]*>intro<\/strong>.*read_file.*Completed.*Reasoning summary.*Truncated.*read_file.*Failed.*<strong[^>]*>tail<\/strong>/s,
    );
    expect(html.match(/aria-expanded="false"/g)?.length).toBeGreaterThanOrEqual(3);
    expect(html).toContain("&lt;script&gt;alert(1)&lt;/script&gt;");
    expect(html).toContain("&lt;img src=x onerror=alert(1)&gt;");
    expect(html).not.toMatch(/<script>|<img src=x/);
    expect(html).toContain("&quot;a&quot;: 1");
    expect(html).toContain("Empty output");
    expect(html).toContain("Requested B");
    expect(html).toContain("Actual C");
  });

  it("长工具文本保留换行和末尾，展开时不会为每行创建节点", () => {
    const output = "token=visible\n" + "带换行的工具输出\n".repeat(25_000) + "末尾";
    const html = reader([{ ...tool, output }]);
    expect(html.includes(output)).toBe(true);
  });

  it("工具输入输出保留超范围数值、重复键和原始转义", () => {
    const html = reader([
      {
        ...tool,
        input: '{"id":9007199254740993}',
        output: '{"n":1e400,"k":-0,"k":"\\u0041"}',
      },
    ]);
    expect(html).toContain("9007199254740993");
    expect(html).toContain("1e400");
    expect(html).toContain("-0,");
    expect(html).toContain("\\u0041");
  });

  it("纯工具区分未返回、未提供、空、已省略和截断，不伪造工具结果", () => {
    const active = reader([{ ...tool, phase: "started", input: "" }], false);
    expect(active).toContain("Running");
    expect(active).toContain("Empty input");
    expect(active).toContain("Awaiting output");
    const stopped = reader([{ ...tool, phase: "started" }]);
    expect(stopped).toContain("Interrupted");
    expect(stopped).toContain("Not provided");
    expect(stopped).not.toContain("Awaiting output");
    const hidden = reader([{ ...tool, input: "kept", redacted: true, truncated: true }]);
    expect(hidden).toContain("Redacted");
    expect(hidden).toContain("Truncated");
    expect(hidden).toContain("Omitted");
    expect(hidden).not.toContain("Empty output");
  });

  it("有更早历史时无需按钮，读取中的提示位于首条消息上方", () => {
    const taskId = "page";
    const initial = createTranscript({ ...selection, taskId, action: "history" });
    const page = applyEvent(initial, {
      taskId,
      seq: 1,
      type: "history",
      before: "earlier",
      messages: [
        {
          messageId: "first",
          role: "user",
          text: "First message",
          createdAt: "2026-12-24T00:00:00Z",
        },
      ],
    });
    const view = {
      ...createAgentSession(1).getSnapshot(),
      selection,
      transcript: applyEvent(page, { taskId, seq: 2, type: "done", sessionId: "s" }),
    };
    const render = (status: "idle" | "history") =>
      renderToStaticMarkup(
        <I18nProvider>
          <ThemeProvider>
            <AgentReader view={{ ...view, status, busy: status === "history" }} />
          </ThemeProvider>
        </I18nProvider>,
      );
    expect(render("idle")).not.toContain("Load earlier messages");
    expect(render("history")).toMatch(/role="status".*First message/s);
  });
});
