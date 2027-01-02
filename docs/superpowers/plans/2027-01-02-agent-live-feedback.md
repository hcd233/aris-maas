# 智能体连接实时反馈实施计划

> 使用 executing-plans 分步实施，按下列清单验证。

**目标**　让新增会话、执行中事件和各工具版本在连接页清楚可见。

**架构**　复用已有目录、实时窗口与阅读器。只在本页保存新增标记与跟随状态，复用现有跳转按钮与动效档位。

**技术栈**　React 19、TypeScript、Tailwind v4、Vitest 和 Playwright。

**设计**　[智能体连接的实时反馈](../specs/2027-01-02-agent-live-feedback-design.md)

## 全局约束

只使用当前设备和工具的完整目录，只展示已选会话的公开事件。保留权限、账号隔离和原生只读边界。支持中英日、两套主题和减少动态效果，不新增依赖。

## 重点审查

- 目录订阅自然结束后及时重连，快速失败仍然退避。
- 本地新建项绑定、切换工具和同名跨目录会话不误报。
- 后台换版时草稿和焦点保留，旧目录不可用于提交。
- 历史前插或重复窗口不会亮起新内容提醒，断线不显示运行中。
- 缺失版本与长预发布版本不会串到别的设备或挤压名称。

## Task 1　订阅与目录

- [x] 在 `web/src/components/agent/live.test.ts` 与 `catalog.test.ts` 增加退避、目录增删及选择测试。用 `rtk proxy npm --prefix web test -- src/components/agent` 确认失败。
- [x] 在 `live.ts` 的 `connectLive` 区分稳定连接与快速失败。在 `catalog.ts` 按完整目标键对比目录，排除当前项，保留未打开的新增项。
- [x] 在 `destination-bar.tsx`、`session-row.tsx` 和 `composer.tsx` 渲染入口提示、行标记和版本。刷新时保留旧列表与草稿焦点，提交仍走 `canSubmit`。
- [x] 重跑聚焦用例，预期全通过。

## Task 2　事件和阅读位置

- [x] 在 `agent-reader.test.tsx` 检查运行中工具与断流优先级，先确认原实现失败。
- [x] 在 `agent-reader.tsx` 显示当前活动工具。以展示内容的变化判断新消息，滚到底部清除提示。在 `shared/reading-layout.tsx` 和 `shared/message-jump-button.tsx` 复用末尾跳转，其他页面保持原行为。
- [x] 在 `web/src/locales/{zh,en,ja}.json` 增加提示译文，在 `web/src/styles/motion-signature.css` 添加局部动效。复跑阅读器用例。

## Task 3　联合验证与交付

- [x] 在 `test/e2e/agent_connection/` 验证新增提醒、保留草稿和焦点、实时工具、回到底部和版本显示。更新 `web/CONTEXT.md`。
- [x] 执行 `rtk proxy env -u NEXT_PUBLIC_API_BASE_URL make web-lint` 和 `rtk proxy env -u NEXT_PUBLIC_API_BASE_URL npm --prefix web run build -- --webpack`，检查退出码。
- [x] 运行 `rtk proxy go test -v -count=1 -timeout=360s ./test/e2e/agent_connection` 及 `rtk proxy node --test test/e2e/agent_connection/web.cjs`，核实浏览器用例实跑。
- [x] 复核改动，覆盖目录先于绑定、前插与尾部更新同帧到达、断流与终态之间的状态切换。

## 交付

按用户要求提交后合入 `master` 并推送，核对远端提交及自动发布状态。
