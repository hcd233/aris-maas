// make api-check 使用同一份离线规范验证路由完整性和 Huma 的线上 JSON 形状。
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

const { paths, components } = JSON.parse(readFileSync('build/web-api/openapi.json', 'utf8'));
const prefix = '/api/web/v1/';

test('只注册 Web 路由，包括公开入口、管理员路由和可选 handler', () => {
  const groups = new Set();
  const ids = new Set();
  for (const [path, methods] of Object.entries(paths)) {
    assert.ok(path.startsWith(prefix), path);
    groups.add(path.slice(prefix.length).split('/')[0]);
    for (const operation of Object.values(methods)) {
      const id = operation.operationId;
      assert.ok(id && !ids.has(id), `缺失或重复的 operationId：${path} ${id}`);
      ids.add(id);
    }
  }
  for (const group of [
    'oauth2', 'token', 'demo', 'user', 'apikey', 'session', 'endpoint', 'model', 'upstream',
    'playground', 'audit', 'cron', 'harness', 'trigger', 'metrics', 'dataset', 'agent', 'memory',
  ]) {
    assert.ok(groups.has(group), `未注册 Web 路由组：${group}`);
  }
});

test('Web 订阅与数据集导出声明 SSE 成功流和 JSON 错误', () => {
  for (const route of ['agent/task/stream', 'agent/live/stream', 'metrics/runtime/activity/stream', 'dataset/export']) {
    const { responses } = paths[prefix + route].get;
    assert.deepEqual(Object.keys(responses[200].content), ['text/event-stream'], route);
    assert.ok(responses.default.content['application/json'], route);
  }
});

test('更新规则的 id 在 query 中，body 与成功响应均不额外包一层', () => {
  const patch = paths[`${prefix}harness/rule`]?.patch;
  assert.ok(patch);
  assert.ok(patch.parameters.some(p => p.in === 'query' && p.name === 'id' && p.required));
  const body = patch.requestBody.content['application/json'].schema;
  assert.equal(body.$ref, '#/components/schemas/UpdateHarnessRuleReqBody');
  const response = patch.responses[200].content['application/json'].schema;
  assert.equal(response.$ref, '#/components/schemas/UpdateHarnessRuleRsp');
  assert.ok(components.schemas.UpdateHarnessRuleRsp.properties.rule);
  assert.ok(!components.schemas.PreviewHarnessRsp.required.includes('rule'));
});

test('保留必选但可为 null 的列表、枚举与时间格式', () => {
  const { ListHarnessRulesRsp, CallbackReqBody, DemoSession } = components.schemas;
  assert.ok(ListHarnessRulesRsp.required.includes('rules'));
  assert.deepEqual(new Set(ListHarnessRulesRsp.properties.rules.type), new Set(['array', 'null']));
  assert.deepEqual(new Set(CallbackReqBody.properties.platform.enum), new Set(['github', 'google']));
  assert.equal(DemoSession.properties.createdAt.format, 'date-time');
});
