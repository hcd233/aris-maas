import type * as Wire from "./generated/types.gen";
import { API_PREFIX, request } from "./core";

export const harnessApi = {
  listHarnessRules() {
    return request<Wire.ListHarnessRulesResponse>(`${API_PREFIX}/harness/rule/list`);
  },

  createHarnessRule(body: Wire.CreateHarnessRuleReqBody) {
    return request<Wire.CreateHarnessRuleResponse>(`${API_PREFIX}/harness/rule`, {
      method: "POST",
      body: JSON.stringify(body),
    });
  },

  updateHarnessRule(
    id: Wire.UpdateHarnessRuleData["query"]["id"],
    body: Wire.UpdateHarnessRuleReqBody,
  ) {
    return request<Wire.UpdateHarnessRuleResponse>(`${API_PREFIX}/harness/rule?id=${id}`, {
      method: "PATCH",
      body: JSON.stringify(body),
    });
  },

  deleteHarnessRule(id: Wire.DeleteHarnessRuleData["query"]["id"]) {
    return request<Wire.DeleteHarnessRuleResponse>(`${API_PREFIX}/harness/rule?id=${id}`, {
      method: "DELETE",
    });
  },

  previewHarnessRule(ua: string) {
    return request<Wire.PreviewHarnessRuleResponse>(`${API_PREFIX}/harness/rule/preview`, {
      method: "POST",
      body: JSON.stringify({ ua } satisfies Wire.PreviewHarnessReqBody),
    });
  },
};
