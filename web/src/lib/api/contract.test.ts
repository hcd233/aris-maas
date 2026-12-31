import { expect, expectTypeOf, it, vi } from "vitest";
import { request } from "./core";
import { demoApi } from "./demo";
import type * as Web from "./generated/types.gen";
import { harnessApi } from "./harness";

vi.mock("./core", () => ({ API_PREFIX: "/api/web/v1", request: vi.fn() }));

it("添加 Demo 会话不允许传 null ID 列表", async () => {
  expectTypeOf(demoApi.addDemoSessions).parameter(0).toMatchTypeOf<{ sessionIds: number[] }>();
  await demoApi.addDemoSessions({ sessionIds: [42] });
  expect(request).toHaveBeenCalledWith("/api/web/v1/demo/sessions", {
    method: "POST",
    body: JSON.stringify({ sessionIds: [42] }),
  });
});

it("规则接口使用独立的创建和修改契约，更新时 id 只进 query", async () => {
  const {
    listHarnessRules,
    createHarnessRule,
    updateHarnessRule,
    deleteHarnessRule,
    previewHarnessRule,
  } = harnessApi;
  expectTypeOf(listHarnessRules).returns.resolves.toEqualTypeOf<Web.ListHarnessRulesResponse>();
  expectTypeOf(createHarnessRule).returns.resolves.toEqualTypeOf<Web.CreateHarnessRuleResponse>();
  expectTypeOf(updateHarnessRule).returns.resolves.toEqualTypeOf<Web.UpdateHarnessRuleResponse>();
  expectTypeOf(deleteHarnessRule).returns.resolves.toEqualTypeOf<Web.DeleteHarnessRuleResponse>();
  expectTypeOf(previewHarnessRule).returns.resolves.toEqualTypeOf<Web.PreviewHarnessRuleResponse>();

  const rule = { pattern: "agent/", name: "Agent" };
  await updateHarnessRule(42, rule);
  expect(request).toHaveBeenCalledWith("/api/web/v1/harness/rule?id=42", {
    method: "PATCH",
    body: JSON.stringify(rule),
  });
});
