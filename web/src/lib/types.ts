// HTTP DTO 从 Web OpenAPI 生成；此处仅保留原导出名和 UI 特有的类型约束。
import type * as Wire from "./api/generated/types.gen";

// ─── Common ────────────────────────────────────────────────────────────────────

export type ApiError = Wire.Error;

// 旧的业务视图和测试仍以 null 表示成功；Huma 在成功时省略 error。
export type CommonRsp = { error?: Wire.CommonRsp["error"] | null };

export type PageInfo = Wire.PageInfo;

// ─── Permission ─────────────────────────────────────────────────────────────────

export type Permission = NonNullable<Wire.ListUsersData["query"]["permission"]>;

// ─── Demo Account ──────────────────────────────────────────────────────────────

export type DemoModule =
  "dashboard" | "sessions" | "audit" | "upstream" | "trigger" | "monitor" | "cron" | "cron_audit";

export type DemoStatusRsp = Wire.DemoStatusRsp;

export type DemoLoginRsp = Wire.DemoLoginRsp;

export type DemoSession = Wire.DemoSession;

export type ListDemoSessionsRsp = Wire.ListDemoSessionsRsp;

// Huma 默认把切片标成可空，但添加 Demo 会话要求提供 ID 列表。
export interface AddDemoSessionsReqBody extends Wire.AddDemoSessionsReqBody {
  sessionIds: NonNullable<Wire.AddDemoSessionsReqBody["sessionIds"]>;
}

export interface DemoConfig extends Wire.DemoConfig {
  modules: DemoModule[];
}

export interface GetDemoConfigRsp extends Wire.GetDemoConfigRsp {
  config?: DemoConfig;
}

export interface UpdateDemoConfigReqBody extends Wire.UpdateDemoConfigReqBody {
  config: Wire.DemoConfigBody & { modules?: DemoModule[] };
}

// ─── Auth / OAuth2 ─────────────────────────────────────────────────────────────

export type OAuth2Provider = Wire.CallbackReqBody["platform"];

export type LoginRsp = Wire.LoginResp;

export type CallbackReqBody = Wire.CallbackReqBody;

export type CallbackRsp = Wire.CallbackRsp;

export type RefreshTokenReqBody = Wire.RefreshTokenReqBody;

export type RefreshTokenRsp = Wire.RefreshTokenRsp;

// ─── User ──────────────────────────────────────────────────────────────────────

export type User = Wire.User;

export type DetailedUser = Wire.DetailedUser & { permission?: Permission };

export interface GetCurUserRsp extends Wire.GetCurUserRsp {
  user?: DetailedUser;
}

// ─── User Management ────────────────────────────────────────────────────────────

export type UserItem = Wire.UserItem & { permission: Permission };

export interface ListUsersRsp extends Wire.ListUsersRsp {
  items?: UserItem[] | null;
}

export type UpdateUserReqBody = Wire.UpdateUserReqBody;

// ─── Session ───────────────────────────────────────────────────────────────────

export interface SessionSummary {
  /** 来源 Agent Harness（后端由 UA 现算；未识别为 "Other"） */
  agentHarness?: string;
  id: number;
  createdAt: string;
  updatedAt: string;
  summary: string;
  score?: number;
  messageCount: number;
  toolCount: number;
  metadata?: Record<string, string>;
  modelIds?: string[];
  shareID?: string;
}

export type UnifiedToolCall = Wire.UnifiedToolCall;

export interface UnifiedMessage extends Wire.UnifiedMessage {
  tool_calls?: UnifiedToolCall[];
  raw_content?: string;
}

export interface MessageItem extends Wire.MessageItem {
  message: UnifiedMessage;
  agentParts?: AgentDisplayPart[];
}

export type SessionQuestionItem = Wire.SessionQuestionItem;

export type ListSessionQuestionsRsp = Wire.ListSessionQuestionsRsp;

export type UnifiedTool = Wire.UnifiedTool;

export type ToolItem = Wire.ToolItem;

export interface ListSessionsRsp extends CommonRsp {
  sessions?: SessionSummary[];
  pageInfo?: PageInfo;
}

// ─── Session Detail Perf (新增：metadata + 分页接口) ────────────────────────────

export interface SessionMetadata {
  id: number;
  apiKeyName: string;
  /** 来源 Agent Harness（后端由 UA 现算；未识别为 "Other"） */
  agentHarness?: string;
  /** 会话创建时的原始 User-Agent（仅详情返回） */
  clientUA?: string;
  createdAt: string;
  updatedAt: string;
  metadata?: Record<string, string>;
  score?: number;
  scoredAt?: string;
  messageCount: number;
  toolCount: number;
  shareID?: string;
}

export interface GetSessionMetadataRsp extends CommonRsp {
  session?: SessionMetadata;
}

export interface ListSessionMessagesRsp extends CommonRsp {
  messages?: MessageItem[];
  pageInfo?: PageInfo;
}

/** 会话图片读取方式：已上传给 url（短期有效），未上传给 dataUrl */
export type SessionImage = Wire.SessionImage;

export type GetSessionImageRsp = Wire.GetSessionImageRsp;

export type ListSessionToolsRsp = Wire.ListSessionToolsRsp;

// ─── Session Score ───────────────────────────────────────────────────────────

export type ScoreSessionReqBody = Wire.ScoreSessionReqBody;

export type ScoreSessionRsp = Wire.ScoreSessionRsp;

// ─── Session Share ────────────────────────────────────────────────────────────

export type CreateShareReqBody = Wire.CreateShareReqBody;

export type CreateShareRsp = Wire.CreateShareRsp;

// ─── Session Delete ─────────────────────────────────────────────────────────

export type DeleteSessionFailed = Wire.DeleteFailed;

export type DeleteSessionRsp = Wire.DeleteSessionRsp;

// ─── Session Batch Delete ─────────────────────────────────────────────────────

// ─── Share 分页接口（公开，与 session detail 优化模式对齐） ───────────────────

export type ShareSessionMetadata = Wire.ShareSessionMetadata;

export type GetShareMetadataRsp = Wire.GetShareMetadataRsp;

export interface ListShareMessagesRsp extends CommonRsp {
  messages?: MessageItem[];
  pageInfo?: PageInfo;
}

export type ListShareToolsRsp = Wire.ListShareToolsRsp;

export type ShareItem = Wire.ShareItem;

export type ListSharesRsp = Wire.ListSharesRsp;

// ─── API Key ───────────────────────────────────────────────────────────────────

export type APIKeyUser = Wire.ApiKeyUser;

export type APIKeyItem = Wire.ApiKeyItem;

export type APIKeyDetail = Wire.ApiKeyDetail;

export type CreateAPIKeyReqBody = Wire.CreateApiKeyReqBody;

export type CreateAPIKeyRsp = Wire.CreateApiKeyRsp;

export type ListAPIKeysRsp = Wire.ListApiKeysRsp;

// ─── Endpoint ──────────────────────────────────────────────────────────────────

/** 端点认证类型：API Key 直连 / Claude 订阅 OAuth / Codex 订阅 OAuth */
export type EndpointAuthType = "api_key" | "oauth_anthropic" | "oauth_openai";

/** 端点可见性：私有（默认，仅归属者与 admin）/ 公开（全体登录用户只读可见、可调用） */
export type EndpointVisibility = NonNullable<Wire.CreateEndpointReqBody["visibility"]>;

/** 订阅账号提供方（发起授权时选择） */
export type OAuthProviderChoice = Wire.AuthorizeOAuthReqBody["provider"];

export type OAuthQuotaWindowDTO = Wire.OAuthQuotaWindow;

export type OAuthQuotaSnapshotDTO = Wire.OAuthQuotaSnapshot;

/** 订阅端点凭据投影（仅展示字段；token 永不下发） */
export type UpstreamOAuthView = Wire.UpstreamOAuthItem;

export type AuthorizeOAuthReqBody = Wire.AuthorizeOAuthReqBody;

export type AuthorizeOAuthRspBody = Wire.AuthorizeOAuthRspBody;

export type ExchangeOAuthReqBody = Wire.ExchangeOAuthReqBody;

export type ExchangeOAuthRspBody = Wire.ExchangeOAuthRspBody;

export type ReauthOAuthReqBody = Wire.ReauthOAuthReqBody;

export type OAuthQuotaRspBody = Wire.GetOAuthQuotaRspBody;

export type CreateEndpointReqBody = Wire.CreateEndpointReqBody;

export type UpdateEndpointReqBody = Wire.UpdateEndpointReqBody;

// ─── Upstream (endpoint 分组视图) ─────────────────────────────────────────────

export type UpstreamUser = Wire.UpstreamUserItem;

export interface UpstreamEndpointItem extends Wire.UpstreamEndpointItem {
  authType: EndpointAuthType;
  visibility: EndpointVisibility;
}

export interface UpstreamModelItem extends Omit<Wire.UpstreamModelItem, "reasoningEfforts"> {
  capabilities: ModelCapability[];
  reasoningEfforts?: ReasoningEffort[];
  configMissing?: ConfigMissing[];
}

export interface UpstreamGroupItem {
  endpoint: UpstreamEndpointItem;
  models: UpstreamModelItem[];
  modelCount: number;
  /** 截断前口径；未截断时等于 modelCount */
  totalModelCount?: number;
  truncated?: boolean;
}

export interface ListUpstreamRsp extends CommonRsp {
  groups?: UpstreamGroupItem[];
  pageInfo?: PageInfo;
  modelTotal?: number;
}

// ─── Model ─────────────────────────────────────────────────────────────────────

export type ModelCapability = "text" | "image" | "pdf" | "video" | "audio";

/** 推理强度档位（enum.ReasoningEffort，由弱到强） */
export type ReasoningEffort = "none" | "minimal" | "low" | "medium" | "high" | "xhigh" | "max";

/** 模型配置缺失项（enum.ConfigMissing）：pricing=未计价，spec=未填规格 */
export type ConfigMissing = "pricing" | "spec";

// ─── Pricing（模型定价，wire 展示单位：货币单位/1M tokens） ──────────────────

export type PricingCurrency = NonNullable<Wire.PricingDto["currency"]>;

/** 时段窗口：[start,end) 半开区间，end<start 表示跨午夜；days 空=每天（1=周一…7=周日） */
export type TimeWindowDTO = Wire.TimeWindowDto;

/** 定价规则（数组顺序=匹配优先级；须恰好一条无条件默认规则） */
export type PricingRuleDTO = Wire.PricingRuleDto;

export type PricingDTO = Wire.PricingDto;

/** 模型规格导入响应（found=false 表示未命中/上游不可达，其余字段零值）。
 * 仅用于填充表单，永不自动改价；pricing 为完整定价（含上下文区间规则），币种恒 USD。 */
export interface ModelSpecPrefillRsp extends CommonRsp {
  sourceProvider?: string;
  lookupIssue?: "unavailable";
  specIssues?: ("contextLength" | "maxOutputTokens" | "capabilities" | "reasoningEfforts")[];
  pricingIssue?:
    | "missing_price"
    | "unsupported_unit"
    | "unsupported_condition"
    | "unsupported_cache"
    | "invalid_price"
    | "invalid_tiers";
  found: boolean;
  contextLength?: number;
  maxOutputTokens?: number;
  capabilities?: ModelCapability[];
  reasoningEfforts?: ReasoningEffort[];
  pricing?: PricingDTO;
}

export interface CreateModelReqBody extends Wire.CreateModelReqBody {
  capabilities?: ModelCapability[];
  reasoningEfforts?: ReasoningEffort[];
}

export interface UpdateModelReqBody extends Wire.UpdateModelReqBody {
  capabilities?: ModelCapability[];
  /** 缺省不修改，空数组清空。 */
  reasoningEfforts?: ReasoningEffort[];
}

/** 更新模型响应：历史同步的各表影响行数（未同步时全 0） */
export type ModelUpdateRsp = Wire.ModelUpdateRsp;

// ─── Model flat list（平铺视图，GET /api/web/v1/model/list） ───────────────────

/** 平铺列表中的所属端点（仅展示所需最小字段，不含 baseURL / apiKey） */
export interface ModelListEndpoint extends Wire.ModelListEndpointItem {
  visibility: EndpointVisibility;
}

export interface ModelListItem extends UpstreamModelItem {
  endpoint?: ModelListEndpoint;
}

export interface ListModelsPageRsp extends CommonRsp {
  items?: ModelListItem[];
  pageInfo?: PageInfo;
}

/**
 * 后端排序白名单（constant.ModelListSortFields）。
 * 前端不得传白名单外的值——后端对非法值静默回退默认列（不报错），
 * 传错不会失败但排序结果会出乎意料。
 */
export type ModelListSortField =
  "alias" | "context_length" | "max_output_tokens" | "created_at" | "endpoint_id" | "enabled";

// ─── Audit ─────────────────────────────────────────────────────────────────────

export interface AuditRoutingEvent {
  endpoint?: string;
  endpointSeq?: number;
  nextEndpoint?: string;
  nextEndpointSeq?: number;
  action: "retry" | "fallback";
  reason:
    | "http_error"
    | "connection_error"
    | "circuit_open"
    | "endpoint_busy"
    | "oauth_credential"
    | "other";
  statusCode?: number;
  durationMs: number;
  backoffMs?: number;
}

export interface AuditLogItem {
  id: number;
  createdAt: string;
  modelId: string;
  upstreamProtocol: string;
  apiProtocol: string;
  endpoint: string;
  inputTokens: number;
  outputTokens: number;
  cacheCreationInputTokens: number;
  cacheCreation12hInputTokens?: number;
  cacheReadInputTokens: number;
  firstTokenLatencyMs: number;
  streamDurationMs: number;
  userAgent: string;
  upstreamStatusCode: number;
  errorMessage: string;
  /** 是否失败调用；触发词命中的标注不算失败 */
  isError: boolean;
  traceId: string;
  apiKeyName: string;
  userName: string;
  userEmail: string;
  /** 估算费用（展示单位，null/缺省=未计价） */
  cost?: number | null;
  /** 输入 / 输出 / 缓存读写费用拆分（展示单位） */
  inputCost?: number | null;
  outputCost?: number | null;
  cacheCreationCost?: number | null;
  cacheReadCost?: number | null;
  /** 无缓存输入基准（仅可比样本有值） */
  uncachedInputCost?: number | null;
  /** 长档缓存写入费用（1h 或 12h） */
  cacheWriteLongCost?: number | null;
  /** 缓存费用可信度；空=旧数据 */
  cacheCostStatus?: "comparable" | "reference" | "incomplete";
  pricingCurrency?: PricingCurrency;
  routing?: { events: AuditRoutingEvent[]; omitted?: number };
}

export interface ListAuditLogsRsp extends CommonRsp {
  logs?: AuditLogItem[];
  pageInfo?: PageInfo;
}

// ─── Dashboard Stats ──────────────────────────────────────────

export type Granularity =
  "minute" | "5minute" | "10minute" | "30minute" | "hour" | "4hour" | "day" | "week";

export type HarnessRuleItem = Wire.HarnessRuleItem;

export type ListHarnessRulesRsp = Wire.ListHarnessRulesRsp;

export type PreviewHarnessRsp = Wire.PreviewHarnessRsp;

// ─── Audit Option List ───────────────────────────────────────────────────────

export type AuditOptionListReq = Wire.ListAuditOptionsData["query"];

export type AuditOptionListRsp = Wire.AuditOptionListRsp;

// ─── Session Option List ─────────────────────────────────────────────────────

export type SessionOptionListReq = Wire.ListSessionOptionsData["query"];

export type SessionOptionListRsp = Wire.SessionOptionListRsp;

// ─── Cron ──────────────────────────────────────────────────────────────────────

export interface CronJobItem extends Wire.CronJobItem {
  type: "functional" | "core";
}

export interface ListCronJobsRsp extends CommonRsp {
  jobs?: CronJobItem[];
  pageInfo?: PageInfo;
}

// 表单同时收集查询参数 name 和 PATCH 正文，提交时由 cronApi 分开。
export type UpdateCronJobInput = Wire.UpdateCronJobData["query"] & Wire.UpdateCronJobData["body"];

// ─── Cron Call Audit ───────────────────────────────────────────────────────────

export interface CronCallAuditItem {
  id: number;
  cronName: string;
  traceId: string;
  startedAt: string;
  endedAt: string;
  durationMs: number;
  status: string;
  triggerSource?: "scheduled" | "manual";
  message: string;
  metadata: Record<string, number>;
  createdAt: string;
}

export interface ListCronCallAuditsRsp extends CommonRsp {
  logs?: CronCallAuditItem[];
  pageInfo?: PageInfo;
}

export type CronCallAuditOptionListReq = Wire.ListCronCallAuditOptionsData["query"];

export type CronCallAuditOptionListRsp = Wire.CronCallAuditOptionListRsp;

// ─── Trigger Words ──────────────────────────────────────────────────────────

export type TriggerAction = NonNullable<Wire.CreateTriggerReqBody["action"]>;

export type CreateTriggerReqBody = Wire.CreateTriggerReqBody;

export interface UpdateTriggerReqBody extends Wire.UpdateTriggerReqBody {
  action: TriggerAction;
}

export interface TriggerItem extends Wire.TriggerItem {
  action: TriggerAction;
}

export interface ListTriggerRsp extends CommonRsp {
  trigger?: TriggerItem[];
  pageInfo?: PageInfo;
}

export type DeleteTriggerRsp = Wire.DeleteTriggerRsp;

// ─── Metrics ───────────────────────────────────────────────────────────────────

export type RuntimePoint = Wire.RuntimePoint;

export interface RuntimeSeries {
  qps?: RuntimePoint[];
  p95Ms?: RuntimePoint[];
  sseActive?: Record<string, RuntimePoint[]>;
  tokenInput?: RuntimePoint[]; // 输入 token 速率 /s
  tokenOutput?: RuntimePoint[]; // 输出 token 速率 /s
  statusCodes?: Record<string, RuntimePoint[]>; // 状态码 → 该状态码请求数时序（跨 pod 求和）
  netRx?: RuntimePoint[]; // 网络下行（接收）bytes/s（跨 pod 求和）
  netTx?: RuntimePoint[]; // 网络上行（发送）bytes/s（跨 pod 求和）
  instances?: Record<string, RuntimeInstanceSeries>; // pod 名 → 该 pod 曲线
}

export interface RuntimeInstanceSeries {
  goroutines?: RuntimePoint[];
  heapMB?: RuntimePoint[];
  cpuPercent?: RuntimePoint[];
  threads?: RuntimePoint[];
}

export interface RuntimeMetricsRsp extends CommonRsp {
  series: RuntimeSeries;
  latestTime: number;
}

// ─── Dataset ───────────────────────────────────────────────────────────────────

/** 汇总字段应用全部筛选；scoreHistogram 不应用 minScore、modelFacets 不应用 modelIds（分面语义） */
export type DatasetPreviewRsp = Wire.DatasetPreviewRsp;

export type DatasetFormatPreviewRsp = Wire.DatasetFormatPreviewRsp;

export interface DatasetRecipe {
  minScore?: number;
  modelIds?: string[];
  startTime?: string;
  endTime?: string;
}

/** SSE 响应流和服务端声明的会话总数。 */
export interface DatasetExportResult {
  traceId?: string;
  body: ReadableStream<Uint8Array>;
  total: number;
}

// ─── Demo Access Audit ────────────────────────────────────────────────────────

export type DemoAccessAuditItem = Wire.DemoAccessAuditItem;

export type ListDemoAccessAuditsRsp = Wire.ListDemoAccessAuditsRsp;

export type DemoAccessAuditOptionListReq = Wire.ListDemoAccessAuditOptionsData["query"];

export type DemoAccessAuditOptionListRsp = Wire.DemoAccessAuditOptionListRsp;

// ─── Dashboard（/audit/stats/dashboard/*，字段与 internal/dto/dashboard.go 逐字对齐） ───

export type DashboardDimension = "model" | "user" | "apikey" | "harness";

/** 某个上游状态码的失败请求数；列表按 count 降序，合计 = requests − success */
export type DashboardFailure = Wire.DashboardFailureItem;

export type DashboardTokens = Wire.DashboardTokens;

/** 首 token 延迟分位数（ms）；无成功样本时字段省略 */
export type DashboardLatency = Wire.DashboardLatency;

export interface DashboardStats extends Wire.DashboardStatsItem {
  failures: DashboardFailure[];
}

export interface DashboardStatsPoint extends DashboardStats {
  time: string;
}

/** 可用性状态条的一段：后端按请求桶数定长切好的时间桶（无请求的桶为零值） */
export interface DashboardUptimeBucket extends Wire.DashboardUptimeBucketItem {
  failures: DashboardFailure[];
}

export interface DashboardPeriod extends Wire.DashboardPeriodItem {
  summary: DashboardStats;
  series: DashboardStatsPoint[];
}

export interface DashboardOverview extends Wire.DashboardOverview {
  current: DashboardPeriod;
  previous: DashboardPeriod;
  uptime: DashboardUptimeBucket[];
}

export interface DashboardOverviewRsp extends CommonRsp {
  data?: DashboardOverview;
}

export type DashboardModelPoint = Wire.DashboardModelPointItem;

export type DashboardModelSeriesRsp = Wire.DashboardModelSeriesRsp;

export type DashboardErrorItem = Wire.DashboardErrorItem;

export type DashboardErrorListRsp = Wire.DashboardErrorListRsp;

export type DashboardEndpointItem = Wire.DashboardEndpointItem;

export type DashboardEndpointListRsp = Wire.DashboardEndpointListRsp;

/** Top 排行的排序指标 / 占比口径 */
export type DashboardTopSort = "cost" | "requests" | "tokens";

export type DashboardTopItem = Wire.DashboardTopItem;

export interface DashboardTop extends Wire.DashboardTop {
  items: DashboardTopItem[];
}

export interface DashboardTopListRsp extends CommonRsp {
  data?: DashboardTop;
}

/** weekday: 0=周一 … 6=周日 */
export type DashboardHeatmapCell = Wire.DashboardHeatmapCell;

export type DashboardHeatmapRsp = Wire.DashboardHeatmapRsp;

export type DashboardHarnessItem = Wire.DashboardHarnessItem;

export type DashboardHarnessRsp = Wire.DashboardHarnessRsp;

export type DashboardCacheGroup = "model" | "endpoint";

/** 缓存费用项：费用与比率仅基于可比样本；旧数据可能缺少 netSavings 之外的可选比率 */
export type DashboardCacheSavingsItem = Wire.DashboardCacheSavingsItem;

export interface DashboardCacheSavingsCurrency extends Wire.DashboardCacheSavingsCurrency {
  currency: PricingCurrency;
  groups: DashboardCacheSavingsItem[];
}

export interface DashboardCacheSavingsRsp extends CommonRsp {
  data?: DashboardCacheSavingsCurrency[];
}

// ─── Agent Connections ─────────────────────────────────────────────────────────

export const AGENT_HARNESS_NAMES = {
  codex: "Codex",
  pi: "Pi",
  dsh: "DSH Web",
  "minimax-code": "MiniMax Code",
  "qoder-cn": "Qoder CN",
} as const;
export type AgentHarness = keyof typeof AGENT_HARNESS_NAMES;
export type AgentHarnessStatus = "ready" | "missing" | "degraded";
export type AgentTaskState = "queued" | "running" | "succeeded" | "failed" | "interrupted";

export const AGENT_TASK_REASONS = [
  "queue_timeout",
  "interrupted",
  "target_changed",
  "busy",
  "unsupported",
  "approval_required",
  "native_error",
  "output_limit",
  "history_changed",
] as const;
export type AgentTaskReason = (typeof AGENT_TASK_REASONS)[number];

export interface AgentTarget {
  machineId: string;
  harness: AgentHarness;
  workspaceId: string;
  sessionId: string;
}

/** 目录已选但尚未绑定时，taskId 区分本地草稿和已提交的创建任务。 */
export interface AgentSelection {
  machineId: string | null;
  harness: AgentHarness | null;
  workspaceId: string | null;
  sessionId: string | null;
  taskId: string | null;
}

export interface AgentModelOption {
  key: string;
  name: string;
  provider?: string;
  efforts: string[];
  defaultEffort?: string;
  isDefault?: boolean;
}

export type AgentModelChoice =
  | { modelKey: string; effort?: string; followNative?: never }
  | { followNative: true; modelKey?: never; effort?: never };

type AgentModelSettings =
  AgentModelChoice | { modelKey?: never; effort?: never; followNative?: never };

export type AgentTaskInput = Omit<AgentTarget, "sessionId"> & { taskId: string } & (
    | { action: "history"; sessionId: string; before?: string }
    | ({ action: "create"; text: string; title?: string } & AgentModelSettings)
    | ({ action: "send"; sessionId: string; text: string } & AgentModelSettings)
    | { action: "rename"; sessionId: string; title: string }
    | { action: "archive"; sessionId: string }
  );

export type AgentAction = AgentTaskInput["action"];

export interface AgentTaskSummary extends Omit<AgentTarget, "sessionId"> {
  taskId: string;
  action: AgentAction;
  sessionId?: string;
  state: AgentTaskState;
  lastSeq: number;
  createdAt: string;
  updatedAt: string;
  reason?: AgentTaskReason;
}

export interface AgentTaskRsp extends CommonRsp {
  task: AgentTaskSummary | null;
}

export interface AgentHarnessSummary {
  harness: AgentHarness;
  version: string;
  status: AgentHarnessStatus;
  capabilities: AgentAction[];
  catalogId: string;
  parts: number;
  workspaceCount: number;
  sessionCount: number;
}

export interface AgentMachine {
  machineId: string;
  name: string;
  os: string;
  distro?: string;
  arch: string;
  version: string;
  protocolVersion?: number;
  online: boolean;
  lastSeenAt: string;
  harnesses: AgentHarnessSummary[];
  activeTasks: AgentTaskSummary[];
}

export interface AgentMachineListRsp extends CommonRsp {
  machines: AgentMachine[];
}

export interface AgentCatalogQuery {
  machineId: string;
  harness: AgentHarness;
  catalogId: string;
  part: number;
}

export interface AgentWorkspace {
  workspaceId: string;
  path: string;
  available: boolean;
}

export type AgentSession = AgentModelSettings & {
  nativeEffort?: true;
  workspaceId: string;
  sessionId: string;
  title: string;
  updatedAt: string;
  busy: boolean;
  capabilities: AgentAction[];
};

export interface AgentCatalogPage {
  catalogId: string;
  part: number;
  parts: number;
  workspaces: AgentWorkspace[];
  sessions: AgentSession[];
  modelSelection?: boolean;
  models?: AgentModelOption[];
}

type AgentToolPhase = "started" | "finished" | "failed";

export type AgentPart =
  | { type: "text"; id: string; text: string }
  | { type: "reasoning"; id: string; text: string; summary?: boolean; truncated?: boolean }
  | {
      type: "tool";
      id: string;
      callId: string;
      name: string;
      phase: AgentToolPhase;
      input?: string;
      output?: string;
      truncated?: boolean;
      redacted?: boolean;
    };

export type AgentDisplayPart =
  | Exclude<AgentPart, { type: "tool" }>
  | (Omit<Extract<AgentPart, { type: "tool" }>, "phase"> & {
      phase: AgentToolPhase | "interrupted";
    });

export type AgentMessageBody =
  { text: string; parts?: never } | { parts: AgentPart[]; text?: never };

export type AgentMessage = AgentMessageBody & {
  messageId: string;
  role: "user" | "assistant";
  createdAt: string;
};

export interface AgentLiveWindow {
  historyRequired?: true;
  type: "window";
  target: AgentTarget;
  watchId: string;
  seq: number;
  state: "running" | "idle" | "failed" | "interrupted" | "unknown";
  before: string | null;
  messages: AgentMessage[];
  activeMessageIds: string[];
}
export type AgentLiveFrame = AgentLiveWindow | { type: "ready" | "catalog" | "unavailable" };

export type AgentEvent = { taskId: string; seq: number } & (
  | { type: "bound"; sessionId: string; title?: string }
  | { type: "history"; messages: AgentMessage[]; before: string | null }
  | { type: "user"; messageId: string; text: string; createdAt: string }
  | { type: "delta"; messageId: string; text: string }
  | { type: "part"; messageId: string; op: "append" | "put"; part: AgentPart }
  | { type: "tool"; toolId: string; name: string; phase: AgentToolPhase }
  | { type: "done"; sessionId: string; title?: string; routedModel?: string }
  | { type: "error"; reason: AgentTaskReason; routedModel?: string }
);

// ─── Project Memory ────────────────────────────────────────────────────────────

export type MemoryKind = "knowledge" | "task" | "experience";
export type MemoryTaskStatus = "active" | "done";

export const MEMORY_DIAGNOSTIC_REASONS = [
  "request_failed",
  "permission_denied",
  "invalid_input",
  "project_required",
  "project_not_found",
  "project_name_conflict",
  "memory_not_found",
  "invalid_cursor",
  "version_conflict",
  "quota_exceeded",
] as const;

export interface MemoryDiagnostic {
  reason: (typeof MEMORY_DIAGNOSTIC_REASONS)[number];
  kind?: MemoryKind;
  dimension?: "itemChars" | "count";
  used?: number;
  delta?: number;
  limit?: number;
  remaining?: number;
  overBy?: number;
}

interface MemoryResult extends CommonRsp {
  diagnostic?: MemoryDiagnostic;
}

interface MemoryWriteStamp {
  version: number;
  updatedAt: string;
}

export type MemoryProject = Wire.Project;

export interface MemoryText {
  title: string;
  description: string;
  body: string;
}

export interface MemoryEntryMeta extends MemoryWriteStamp, Omit<MemoryText, "body"> {
  id: string;
  kind: MemoryKind;
  status?: MemoryTaskStatus;
}

export type MemoryEntry = MemoryEntryMeta & MemoryText;

interface MemoryUsage {
  count: number;
}

export interface MemoryPartition {
  limit: MemoryUsage & { kind: MemoryKind; perItem: number };
  used: MemoryUsage;
  remaining: MemoryUsage;
}

export interface MemoryListProjectsReq {
  limit?: number;
  cursor?: string | null;
}
export interface MemoryListProjectsRsp extends MemoryResult {
  items: MemoryProject[];
  nextCursor: string | null;
}

export interface MemoryGetProjectReq {
  name: string;
}
export type MemoryGetProjectRsp = MemoryResult & MemoryProject;

export type MemoryCreateProjectReq = Wire.MemoryCreateProjectReqBody;
export interface MemoryCreateProjectRsp extends MemoryResult, MemoryWriteStamp {
  name: string;
}

export interface MemoryUpdateProjectReq {
  name: string;
  expectedVersion: number;
  newName?: string;
  description?: string;
}
export type MemoryUpdateProjectRsp = MemoryCreateProjectRsp;

export interface MemoryDeleteProjectReq {
  name: string;
  expectedVersion: number;
}
export type MemoryDeleteProjectRsp = MemoryResult;

export interface MemoryQuotaReq {
  project: string;
}
export interface MemoryQuotaRsp extends MemoryResult {
  projectVersion: number;
  partitions: MemoryPartition[];
}

export interface MemoryListReq extends MemoryListProjectsReq {
  project: string;
  kind: MemoryKind;
  status?: MemoryTaskStatus | "all";
}
export interface MemoryListRsp extends MemoryResult {
  project: string;
  items: MemoryEntryMeta[];
  nextCursor: string | null;
}

export interface MemoryGetReq {
  project: string;
  id: string;
  expectedVersion: number;
}
export interface MemoryGetRsp extends MemoryResult, MemoryEntry {
  project: string;
}

export interface MemoryPublishReq extends MemoryText {
  project: string;
  requestId: string;
  expectedProjectVersion: number;
  kind: MemoryKind;
}
export interface MemoryPublishRsp extends MemoryResult, MemoryWriteStamp {
  project: string;
  id: string;
}

export interface MemoryUpdateReq extends MemoryGetReq, Partial<MemoryText> {
  status?: MemoryTaskStatus;
}
export type MemoryUpdateRsp = MemoryPublishRsp;
export type MemoryDeleteReq = MemoryGetReq;
export type MemoryDeleteRsp = MemoryResult;

export type MemoryGetPreferenceReq = Record<string, never>;
export interface MemoryGetPreferenceRsp extends MemoryResult, MemoryWriteStamp {
  body: string;
  usedChars: number;
  maxChars: number;
}

export type MemoryPutPreferenceReq = Wire.MemoryPutPreferenceReqBody;
export type MemoryPutPreferenceRsp = MemoryResult & MemoryWriteStamp;
export interface MemoryClearPreferenceReq {
  expectedVersion: number;
}
export type MemoryClearPreferenceRsp = MemoryPutPreferenceRsp;

export interface MemoryCreationReq {
  type: "project" | "memory";
  project: string;
  requestId: string;
}
export interface MemoryCreationRsp extends MemoryResult {
  state: string;
  id?: string;
  version?: number;
}
