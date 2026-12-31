import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { I18nProvider } from "@/lib/i18n";
import type { Step, VisibleLane } from "@/lib/runtime-activity";
import { ActivityInspector, ActivityList } from "./activity-lanes-view";

function makeLane(op: string, route?: string): VisibleLane {
  const step: Step = { start: 10, state: "processing", taskId: "T9", op };
  return {
    id: "T9",
    start: 10,
    steps: [step],
    pulses: [],
    state: "processing",
    step,
    lastTask: step,
    ...(route === undefined ? {} : { route }),
  };
}

function renderList(lane: VisibleLane) {
  return renderToStaticMarkup(
    <I18nProvider>
      <ActivityList
        rows={[lane]}
        group={new Set()}
        hover=""
        onHover={() => {}}
        onPick={() => {}}
        replay={false}
      />
    </I18nProvider>,
  );
}

describe("ActivityList 与 ActivityInspector 的接口标签", () => {
  it("HTTP 任务优先展示具体路由而不是 Web API，详情同步展示完整路由", () => {
    const lane = makeLane("web_api", "GET /api/web/v1/session/list");
    const list = renderList(lane);
    expect(list).toContain("GET /api/web/v1/session/list");
    expect(list).not.toContain(">Web API<");

    const detail = renderToStaticMarkup(
      <I18nProvider>
        <ActivityInspector lane={lane} related={[]} cursor={50} onPick={() => {}} replay={false} />
      </I18nProvider>,
    );
    expect(detail).toContain("GET /api/web/v1/session/list");
  });

  it("未携带路由的后台任务继续显示操作类别", () => {
    expect(renderList(makeLane("sse"))).toContain("SSE");
  });
});
