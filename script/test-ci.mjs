// 在 web 的 npm ci 后复用已有 YAML 解析器；只执行本地判定，不运行发布命令。
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';

const { parse } = createRequire(new URL('../web/package.json', import.meta.url))('yaml');
const workflow = name => parse(readFileSync(new URL(`../.github/workflows/${name}.yml`, import.meta.url), 'utf8'));
const lint = workflow('lint');
const release = workflow('build-and-publish');

test('master 同一提交只走一个入口；混合改动、删除和纯文档按实际差异分流', t => {
  const master = workflow('master');
  assert.equal(lint.on.push, undefined);
  // 发布必须由 push 直接入队，不能让异步分流作业改变并发队列顺序。
  assert.deepEqual(release.on.push.branches, ['master']);
  assert.deepEqual(master.on.push.branches, ['master']);
  assert.deepEqual(master.on.push['paths-ignore'], release.on.push.paths);
  assert.equal(master.jobs.lint.uses, './.github/workflows/lint.yml');
  assert.equal(master.jobs.lint.if, "needs.scope.outputs.lint == 'true'");
  const cwd = mkdtempSync(join(tmpdir(), 'ci-scope-'));
  t.after(() => rmSync(cwd, { recursive: true, force: true }));
  const git = (...args) => execFileSync('git', args, { cwd, encoding: 'utf8' }).trim();
  git('init', '-q');
  const snapshot = path => {
    mkdirSync(join(cwd, path, '..'), { recursive: true });
    writeFileSync(join(cwd, path), 'change');
    git('add', '--', path);
    return git('write-tree');
  };
  const base = snapshot('README.md');
  const docs = snapshot('docs/notes.md');
  const app = snapshot('web/src/page.tsx');
  const script = master.jobs.scope.steps.find(s => s.id === 'scope').run;
  const output = join(cwd, 'output');
  const cases = [[base, docs, true], [base, app, false], [app, docs, false], ['0'.repeat(40), app, true]];
  // 相对 base 已有一份文档和一份应用代码；超出 GitHub 的过滤窗口后必须补检。
  for (let i = 0; i < 298; i++) writeFileSync(join(cwd, `docs/${i}.md`), 'title');
  git('add', '--', 'docs');
  cases.push([base, git('write-tree'), false], [base, snapshot('docs/extra.md'), true]);
  for (const pattern of release.on.push.paths) {
    git('read-tree', docs);
    const mixed = snapshot(pattern.replace('/**', '/file'));
    cases.push([base, mixed, false]);
  }
  for (const [before, sha, expected] of cases) {
    writeFileSync(output, '');
    execFileSync('bash', ['-euo', 'pipefail', '-c', script], {
      cwd, env: { ...process.env, BEFORE: before, GITHUB_SHA: sha, GITHUB_OUTPUT: output },
    });
    assert.equal(readFileSync(output, 'utf8').trim(), `lint=${expected}`);
  }
});

test('任一 Go 或基础设施作业失败、取消或跳过均阻断 required check', () => {
  const gate = lint.jobs['go-lint'];
  assert.equal(gate.if, 'always()');
  const checks = Object.keys(lint.jobs).filter(id => !['go-lint', 'web-lint'].includes(id));
  assert.ok(checks.length > 1);
  assert.deepEqual(new Set(gate.needs), new Set(checks));
  const run = results => spawnSync('bash', ['-ec', gate.steps[0].run], {
    env: { ...process.env, RESULTS: JSON.stringify(results) },
  }).status;
  assert.equal(run(checks.map(() => 'success')), 0);
  for (const result of ['failure', 'cancelled', 'skipped']) assert.notEqual(run(['success', result]), 0);
});

test('golangci-lint 按工作区绝对路径隔离缓存，避免仓库改名后沿用旧路径', () => {
  const step = lint.jobs['go-static'].steps.find(s => s.uses?.startsWith('golangci/golangci-lint-action@'));
  assert.equal(step.with['working-directory'], '${{ github.workspace }}');
});

test('Memory 门禁必须实跑跨设备交接，不能出现跳过或测试进程失败', () => {
  const step = lint.jobs['go-integration'].steps.find(s => s.run?.includes('ARIS_MEMORY_TEST_DSN'));
  const pass = '--- PASS: TestMemoryCrossDeviceHandoff (0.01s)';
  const run = (output, status = 0) => spawnSync('bash', ['-eo', 'pipefail', '-c',
    `go() { test -n "$ARIS_MEMORY_TEST_DSN"; echo "$OUTPUT"; return "$STATUS"; }\n${step.run}`], {
    env: { ...process.env, ARIS_TEST_POSTGRES_PORT: '5432', OUTPUT: output, STATUS: String(status) },
  }).status;
  assert.equal(run(pass), 0);
  assert.notEqual(run('PASS'), 0);
  assert.notEqual(run(pass + '\n    --- SKIP: TestOther/subtest'), 0);
  assert.notEqual(run(pass, 1), 0);
});

test('任一 Web 检查失败都不能被最后一个成功的进程掩盖', () => {
  const script = lint.jobs['web-lint'].steps.at(-1).run;
  for (const failed of ['', 'lint', 'format:check', 'typecheck', 'test']) {
    const result = spawnSync('bash', ['-eo', 'pipefail', '-c', `npm() { [[ "$2" != "$FAILED" ]]; }\n${script}`], {
      env: { ...process.env, FAILED: failed },
    });
    assert.equal(result.status, failed ? 1 : 0, failed || 'all checks passed');
  }
});

test('预构建可并行，但写镜像必须同时依赖本轮产物与门禁', () => {
  const { lint, prepare, build, publish } = release.jobs;
  assert.equal(lint.uses, './.github/workflows/lint.yml');
  assert.equal(prepare.needs, undefined);
  assert.deepEqual(prepare.permissions ?? release.permissions, { contents: 'read' });
  assert.deepEqual(new Set(build.needs), new Set(['lint', 'prepare']));
  assert.equal(build.if, undefined);
  assert.equal(build.permissions.packages, 'write');
  const upload = prepare.steps.find(s => s.id === 'upload');
  assert.ok(upload.with['retention-days'] >= 30);
  assert.deepEqual([publish.needs].flat(), ['build']);
});
