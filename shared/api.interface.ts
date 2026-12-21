/* 前后端共享的类型写在这里 */

// ==================== 基础类型 ====================

/** 分页请求参数 */
export interface PaginationParams {
  page?: number;
  pageSize?: number;
}

/** 分页响应 */
export interface PaginationResult<T> {
  items: T[];
  total: number;
  page: number;
  pageSize: number;
}

// ==================== 项目空间模块 ====================

/** 项目空间 */
export interface Workspace {
  id: string;
  name: string;
  description?: string;
  /** 创建人ID（用于权限校验） */
  createdBy?: string;
  /** 创建人姓名（用于展示） */
  createdByName?: string;
  /** 修改人ID */
  updatedBy?: string;
  /** 修改人姓名（用于展示） */
  updatedByName?: string;
  createdAt: string;
  updatedAt: string;
}

/** 创建项目空间请求 */
export interface CreateWorkspaceRequest {
  name: string;
  description?: string;
}

/** 更新项目空间请求 */
export interface UpdateWorkspaceRequest {
  name: string;
  description?: string;
}

/** 项目空间列表响应 */
export interface WorkspaceListResponse {
  items: Workspace[];
}

// ==================== 数据集模块 ====================

/** 数据集类型：直连 / 抽取 */
export type DatasetType = "direct" | "extract";

/** 抽取调度频率 */
export type ExtractFrequency = "hourly" | "daily" | "weekly";

/** 抽取调度配置 */
export interface ExtractSchedule {
  frequency: ExtractFrequency;
  /** 每天/每周执行时间，格式 "HH:mm"，hourly 时忽略 */
  time?: string;
  /** 每周几执行，0=周日 … 6=周六，仅 weekly 生效 */
  weekday?: number;
}

/** 数据类型 */
export type DataType = "date" | "number" | "text" | "boolean";

/** 字段配置 */
export interface FieldConfig {
  originalName: string;
  displayName: string;
  type: "dimension" | "measure";
  dataType: DataType;
  expression?: string;
  isCalculated?: boolean;
}

/** 抽取状态 */
export type ExtractStatus = "idle" | "running" | "success" | "failed";

/** 数据集 */
export interface Dataset {
  id: string;
  name: string;
  sql: string;
  fieldsConfig: FieldConfig[];
  dataSourceId: string;
  description?: string;
  type: DatasetType;
  extractSchedule?: ExtractSchedule;
  extractStatus?: ExtractStatus;
  lastExtractAt?: string;
  extractError?: string;
  chartCount: number;
  createdBy: string;
  createdByName?: string;
  updatedBy: string;
  updatedByName?: string;
  createdAt: string;
  updatedAt: string;
  /** 分享设置，JSON 字符串，条目为 ShareEntry */
  sharedWith?: string;
  /** 当前用户对该数据集的角色 */
  role?: DatasetRole;
  /** 当前用户是否可管理（所有者或 manage 分享成员） */
  canManage?: boolean;
}

/** 数据集分享角色 */
export type ShareRole = "manage" | "view";

/** 当前用户对数据集的角色（空字符串表示无权限） */
export type DatasetRole = "owner" | "manage" | "view" | "";

/** 数据集分享条目 */
export interface ShareEntry {
  openId: string;
  name: string;
  avatar?: string;
  role: ShareRole;
}

/** 更新数据集分享设置请求 */
export interface ShareDatasetRequest {
  sharedWith: string;
}

/** 创建数据集请求 */
export interface CreateDatasetRequest {
  name: string;
  sql: string;
  fieldsConfig: FieldConfig[];
  dataSourceId: string;
  description?: string;
  type: DatasetType;
  extractSchedule?: ExtractSchedule;
}

/** 更新数据集请求 */
export interface UpdateDatasetRequest {
  name: string;
  sql: string;
  fieldsConfig: FieldConfig[];
  dataSourceId: string;
  description?: string;
  type: DatasetType;
  extractSchedule?: ExtractSchedule;
}

/** 数据集列表响应 */
export type DatasetListResponse = PaginationResult<Dataset>;

/** 数据集下拉选项 */
export interface DatasetOption {
  id: string;
  name: string;
}

/** 数据集下拉选项响应 */
export interface DatasetSelectListResponse {
  items: DatasetOption[];
}

/** 数据集字段响应 */
export interface DatasetFieldsResponse {
  id: string;
  name: string;
  fields: FieldConfig[];
}

/** 预览数据集请求 */
export interface PreviewDatasetRequest {
  dataSourceId: string;
  sql: string;
}

/** 预览数据集响应 */
export interface PreviewDatasetResponse {
  columns: Array<{ name: string; type: string }>;
  data: Array<Record<string, any>>;
}

// ==================== 数据源模块 ====================

/** 数据源 */
export interface DataSource {
  id: string;
  name: string;
  type: string;
  host: string;
  port: number;
  database: string;
  username: string;
  password: string;
  credentials: string;
  isActive: boolean;
  createdAt: string;
  updatedAt: string;
}

/** 创建数据源请求 */
export interface CreateDataSourceRequest {
  name: string;
  type?: string;
  host?: string;
  port?: number;
  database: string;
  username?: string;
  password?: string;
  credentials?: string;
  isActive?: boolean;
}

/** 更新数据源请求 */
export interface UpdateDataSourceRequest {
  name: string;
  type?: string;
  host?: string;
  port?: number;
  database: string;
  username?: string;
  password?: string;
  credentials?: string;
  isActive?: boolean;
}

/** 数据源列表响应 */
export type DataSourceListResponse = PaginationResult<DataSource>;

/** 数据源下拉选项 */
export interface DataSourceOption {
  id: string;
  name: string;
}

/** 数据源下拉选项响应 */
export interface DataSourceSelectListResponse {
  items: DataSourceOption[];
}

/** 数据源连接测试响应 */
export interface DataSourceTestResponse {
  success: boolean;
  message: string;
}

/** 数据表 */
export interface DataTable {
  name: string;
  columns: DataTableColumn[];
}

/** 数据表列 */
export interface DataTableColumn {
  name: string;
  type: string;
  comment?: string;
}

/** 数据表列表响应 */
export interface DataTableListResponse {
  items: DataTable[];
}

// ==================== 图表模块 ====================

/** 图表类型 */
export type ChartType = "crossTable" | "bar" | "line" | "pie" | "indicator" | "dualAxis";

/** 图表配置 */
export interface ChartConfig {
  dimensions?: string[];
  measures?: string[];
  filters?: Record<string, any>;
  aggregation?: Record<string, string>;
}

/** 图表 */
export interface Chart {
  id: string;
  name: string;
  datasetId: string;
  datasetName?: string;
  type: ChartType;
  config: ChartConfig;
  dashboardCount: number;
  createdBy: string;
  createdByName?: string;
  updatedBy: string;
  updatedByName?: string;
  createdAt: string;
  updatedAt: string;
}

/** 创建图表请求 */
export interface CreateChartRequest {
  name: string;
  datasetId: string;
  type: ChartType;
  config: ChartConfig;
}

/** 更新图表请求 */
export interface UpdateChartRequest {
  name: string;
  datasetId: string;
  type: ChartType;
  config: ChartConfig;
}

/** 图表列表响应 */
export type ChartListResponse = PaginationResult<Chart>;

/** 图表下拉选项 */
export interface ChartOption {
  id: string;
  name: string;
  type: ChartType;
  datasetId?: string;
}

/** 图表下拉选项响应 */
export interface ChartSelectListResponse {
  items: ChartOption[];
}

/** 图表详情响应 */
export interface ChartDetailResponse {
  id: string;
  name: string;
  datasetId: string;
  type: ChartType;
  config: ChartConfig;
}

/** 预览图表请求 */
export interface PreviewChartRequest {
  datasetId: string;
  config: ChartConfig;
}

/** 预览图表响应 */
export interface PreviewChartResponse {
  columns: Array<{ name: string; type: string }>;
  data: Array<Record<string, any>>;
}

/** 图表数据响应 */
export interface ChartDataResponse {
  chart: ChartDetailResponse;
  data: Array<Record<string, any>>;
}

// ==================== 看板模块 ====================

/** 看板布局项 */
export interface DashboardLayoutItem {
  chartId: string;
  x: number;
  y: number;
  width: number;
  height: number;
  /** 组件类型，缺省表示普通图表；'text' 为文本组件（内容存于 text 字段，不请求后端数据） */
  type?: 'text';
  /** 文本组件的内容 */
  text?: string;
  /** 文本组件的位置，'top' 表示置于筛选器上方（不参与网格布局），缺省表示在网格内 */
  position?: 'top';
}

/** 看板 */
export interface Dashboard {
  id: string;
  name: string;
  layout: DashboardLayoutItem[];
  filters: FilterField[];
  sharedWith: string;
  createdBy?: string;
  createdByName?: string;
  updatedBy?: string;
  updatedByName?: string;
  createdAt: string;
  updatedAt: string;
}

/** 创建看板请求 */
export interface CreateDashboardRequest {
  name: string;
}

/** 更新看板请求 */
export interface UpdateDashboardRequest {
  name: string;
  layout: DashboardLayoutItem[];
  filters: FilterField[];
}

/** 看板列表响应 */
export type DashboardListResponse = PaginationResult<Dashboard>;

/** 看板详情响应 */
export interface DashboardDetailResponse {
  id: string;
  name: string;
  layout: DashboardLayoutItem[];
}

/** 看板订阅推送频率 */
export type SubscriptionFrequency = 'daily' | 'weekly' | 'monthly';

/** 看板订阅接收人（飞书 open_id） */
export interface SubscriptionReceiver {
  openId: string;
  name: string;
}

/** 看板订阅指标摘要条目：推送时汇总该图表结果集的第一个数值列 */
export interface SubscriptionMetric {
  chartId: string;
  /** 展示名，为空时使用图表名 */
  label?: string;
}

/** 看板订阅 */
export interface DashboardSubscription {
  id: string;
  workspaceId: string;
  dashboardId: string;
  name: string;
  enabled: boolean;
  frequency: SubscriptionFrequency;
  /** 推送时间 "HH:mm"（Asia/Shanghai） */
  scheduleTime: string;
  /** 0=周日…6=周六，仅 weekly 生效 */
  weekday?: number | null;
  /** 1-31，仅 monthly 生效 */
  day?: number | null;
  receivers: SubscriptionReceiver[];
  metricSummary: SubscriptionMetric[];
  /** 最近一次推送时间 */
  lastSentAt?: string | null;
  /** 最近一次推送状态：success / failed */
  lastStatus?: string;
  lastError?: string;
  createdBy?: string;
  createdByName?: string;
  updatedBy?: string;
  updatedByName?: string;
  createdAt: string;
  updatedAt: string;
}

/** 创建/更新看板订阅请求 */
export interface DashboardSubscriptionRequest {
  name?: string;
  enabled?: boolean;
  frequency: SubscriptionFrequency;
  scheduleTime: string;
  weekday?: number;
  day?: number;
  receivers: SubscriptionReceiver[];
  metricSummary?: SubscriptionMetric[];
}

/** 看板订阅列表响应 */
export interface DashboardSubscriptionListResponse {
  items: DashboardSubscription[];
  total: number;
}

/** 看板订阅立即推送响应 */
export interface DashboardSubscriptionTriggerResponse {
  success: boolean;
  title: string;
  lines: string[];
  notifyErrors: string[];
}

// ==================== 首页模块 ====================

/** 最近更新的数据集 */
export interface RecentDataset {
  id: string;
  name: string;
  updatedAt: string;
}

/** 最近更新的图表 */
export interface RecentChart {
  id: string;
  name: string;
  updatedAt: string;
}

/** 最近更新的看板 */
export interface RecentDashboard {
  id: string;
  name: string;
  updatedAt: string;
}

/** 最近更新响应 */
export interface RecentUpdatesResponse {
  recentDatasets: RecentDataset[];
  recentCharts: RecentChart[];
  recentDashboards: RecentDashboard[];
  datasetCount?: number;
  chartCount?: number;
  dashboardCount?: number;
}

// ==================== 筛选器模块 ====================

/** 筛选字段配置 */
export interface FilterField {
  id: string;
  name: string;
  dataset: string;
  field: string;
  type: 'multiple' | 'single' | 'dateRange';
  /** 排除模式：true 时使用 NOT IN 而非 IN（仅单选/多选有效） */
  exclude?: boolean;
  defaultValue: any;
  charts: string[];
}

// ==================== 监控模块 ====================

/** 监控触发运算符 */
export type MonitorOperator = '>' | '>=' | '<' | '<=' | '=' | '!=';

export type MonitorScheduleFrequency = 'daily' | 'weekly' | 'monthly';

/** 触发时间配置 */
export interface MonitorSchedule {
  frequency: MonitorScheduleFrequency;
  time: string;       // "HH:mm"
  weekday?: number;   // 0=周日…6=周六，仅 weekly 生效
  day?: number;       // 1-31，仅 monthly 生效
}

export type MonitorNotifyChannel = 'webhook' | 'lark_user';

export interface LarkUser {
  openId: string;
  name: string;
  avatar?: string;
}

/** 监控 */
export interface Monitor {
  id: string;
  name: string;
  workspaceId: string;
  datasetId: string;
  dimensionField: string;
  whereClause: string;
  triggerAggFunc: string;
  triggerMetric: string;
  triggerOperator: MonitorOperator;
  triggerThreshold: string;
  triggerSchedule: MonitorSchedule | string;
  notifyChannels: MonitorNotifyChannel[] | string;
  notifyLarkUsers: LarkUser[] | string;
  webhookUrl: string;
  webhookSecret: string;
  createdBy: string;
  createdByName?: string;
  updatedBy: string;
  updatedByName?: string;
  createdAt: string;
  updatedAt: string;
}

/** 创建/更新监控请求 */
export interface MonitorRequest {
  name: string;
  datasetId?: string;
  dimensionField?: string;
  triggerMetric?: string;
  triggerOperator?: MonitorOperator;
  triggerThreshold?: string;
  triggerSchedule?: string;
  notifyChannels?: string;
  createdBy?: string;
  updatedBy?: string;
}

/** 监控列表响应 */
export type MonitorListResponse = PaginationResult<Monitor>;

/** 告警执行记录 */
export interface MonitorRecord {
  id: string;
  monitorId: string;
  currentValue: number;
  threshold: number;
  operator: string;
  aggFunc: string;
  metric: string;
  triggered: boolean;
  notifySuccess: boolean;
  notifyErrors: string[] | string;
  sql: string;
  resultRows: string;
  createdAt: string;
  updatedAt: string;
}

// ==================== 审计日志模块 ====================

/** 审计行为状态 */
export type AuditStatus = 'success' | 'error';

/** 审计日志条目 */
export interface AuditLog {
  id: string;
  workspaceId: string;
  userId: string;
  userName: string;
  /** 行为标识，如 dataset.query / chart.query / dashboard.view / datasource.update */
  action: string;
  /** 资源类型：dataset / chart / dashboard / data-source */
  resourceType: string;
  resourceId: string;
  resourceName: string;
  status: AuditStatus;
  detail: string;
  clientIp: string;
  createdAt: string;
  updatedAt: string;
}

/** 审计日志查询参数 */
export interface AuditLogQueryParams extends PaginationParams {
  action?: string;
  resourceType?: string;
  resourceId?: string;
  userId?: string;
  status?: AuditStatus;
  /** 起始时间，RFC3339 或 YYYY-MM-DD */
  startTime?: string;
  /** 结束时间，RFC3339 或 YYYY-MM-DD */
  endTime?: string;
}

/** 审计日志列表响应 */
export type AuditLogListResponse = PaginationResult<AuditLog>;

// ==================== 通用响应 ====================

/** 通用成功响应 */
export interface SuccessResponse {
  success: boolean;
  message?: string;
}

/** 删除数据集响应 */
export interface DeleteDatasetResponse {
  success: boolean;
  message?: string;
}