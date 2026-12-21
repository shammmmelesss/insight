# Insight vs Quick BI 竞品差距分析与完善方案

> 分析对象：本仓库 `insight`（Go/Gin + Vite/React）当前代码（commit 状态见仓库 HEAD）。
> 标注约定：**[代码]** = 已在仓库代码/配置中验证的事实；**[推断]** = 基于行业公开资料或工程经验的判断，需产品/业务确认。
> Quick BI 侧信息来自阿里云官方文档与产品页（见文末 Sources），具体能力以对方当前版本为准；本文只用于能力域对照，不逐条比对版本差异。
> 本轮只做分析与方案，不改代码。

---

## 0. 结论摘要

1. **Insight 的真实定位是「SQL 驱动的内部轻量 BI」**：数据源直连 + SQL 数据集 + 6 种图表 + 栅格看板 + 阈值告警。核心链路（数据源→数据集→图表→看板→抽取/告警）是通的，且工程细节（staging 原子切换、BigQuery Storage API、压缩静态资源、CSV 溯源水印）比一般内部工具扎实。
2. **最大差距不在「图表多不多」，而在「权限边界」与「交付闭环」**：后端没有统一鉴权中间件，读接口普遍不校验归属，身份与空间都来自客户端请求头；同时没有订阅推送、没有图片/PDF 产物，看板只能"人来打开"。
3. **看板查看态与编辑态不一致**：编辑用 12 列 RGL，查看态退化成正文字流中的两列网格，用户精心排的布局在查看时会变样——低成本、高感知。
4. **与 Quick BI 的差距是"广度 + 治理"两层**：Quick BI 有 50+ 数据源、50+ 图表、多表关系模型、行列级权限、ticket 嵌入、订阅任务、AI 对话分析；Insight 这些基本为「无」。但内部平台不应按商业 SaaS 的广度对标，应按"业务日常是否够用 + 数据是否安全"对标。
5. **建议版本主线**：P0 先补权限模型与订阅/产物、修正布局保真；P1 补图表表达力与联动、查询可靠性与审计；P2 再做多表建模、OpenAPI/ticket、智能分析。

---

## 1. Insight 当前能力清单（附代码证据）

### 1.1 数据源接入

| 能力 | 现状 | 证据 |
|---|---|---|
| 支持类型 | MySQL / PostgreSQL / SQL Server / Oracle / BigQuery，共 5 类 | [datasource.go:288-317](file:///workspace/insight-dwf9sh4m/backend/internal/api/datasource.go#L288-L317)；前端选项 [DataSourcesPage.tsx:279-285](file:///workspace/insight-dwf9sh4m/frontend/src/pages/DataSourcesPage/DataSourcesPage.tsx#L279-L285) |
| 连接方式 | 主机/端口/库/账号密码；BigQuery 用 Service Account JSON | [models.go:38-50](file:///workspace/insight-dwf9sh4m/backend/internal/models/models.go#L38-L50) |
| 连接测试 | 有（POST /:id/test） | [datasource.go:257-281](file:///workspace/insight-dwf9sh4m/backend/internal/api/datasource.go#L257-L281) |
| 凭据保护 | 响应脱敏（`******`），但**库内明文存储** | [datasource.go:35-58](file:///workspace/insight-dwf9sh4m/backend/internal/api/datasource.go#L35-L58)；更新时靠字符串比对避免覆盖 [datasource.go:207-226](file:///workspace/insight-dwf9sh4m/backend/internal/api/datasource.go#L207-L226) |
| 文件/API 数据源 | **无**（无 Excel/CSV 上传、无 HTTP API 数据源） | 路由表仅 CRUD+test [datasource.go:22-32](file:///workspace/insight-dwf9sh4m/backend/internal/api/datasource.go#L22-L32) |
| 表/字段元数据浏览 | **无**。前端手写 SQL；`DataTable` 类型在 shared 中定义但后端无接口 | 类型 [api.interface.ts:254-270](file:///workspace/insight-dwf9sh4m/shared/api.interface.ts#L254-L270)；路由无 tables 端点 [routes.go:7-33](file:///workspace/insight-dwf9sh4m/backend/internal/api/routes.go#L7-L33) |
| 连接高级配置 | **无**（SSL 固定 `sslmode=disable`、无连接池/超时/代理/Schema 选择） | [datasource.go:293-296](file:///workspace/insight-dwf9sh4m/backend/internal/api/datasource.go#L293-L296) |
| ClickHouse 作为数据源 | **无**（仅作为抽取目标库） | [main.go:39-46](file:///workspace/insight-dwf9sh4m/backend/cmd/main.go#L39-L46) |

### 1.2 数据集与数据建模

| 能力 | 现状 | 证据 |
|---|---|---|
| 数据集定义 | 单条自定义 SQL + 数据源 + 字段配置（JSONB） | [models.go:76-93](file:///workspace/insight-dwf9sh4m/backend/internal/models/models.go#L76-L93) |
| 直连 / 抽取 | 两种模式；抽取写入 ClickHouse，`staging` 表 + `EXCHANGE TABLES` 原子切换 | [dataset.go:1041-1079](file:///workspace/insight-dwf9sh4m/backend/internal/api/dataset.go#L1041-L1079)、[dataset.go:1119-1143](file:///workspace/insight-dwf9sh4m/backend/internal/api/dataset.go#L1119-L1143) |
| 抽取调度 | 每日/每周/每月，分钟级轮询 | [dataset.go:1437-1548](file:///workspace/insight-dwf9sh4m/backend/internal/api/dataset.go#L1437-L1548)、分支 [dataset.go:1495-1509](file:///workspace/insight-dwf9sh4m/backend/internal/api/dataset.go#L1495-L1509) |
| BigQuery 抽取性能 | 走 Storage Read API（Arrow），失败回退 REST | [extract_bigquery.go:34-57](file:///workspace/insight-dwf9sh4m/backend/internal/api/extract_bigquery.go#L34-L57) |
| 计算字段 | 有；表达式白名单仅允许算术与比较字符 | [DatasetsPage.tsx:217-226](file:///workspace/insight-dwf9sh4m/frontend/src/pages/DatasetsPage/DatasetsPage.tsx#L217-L226)；校验 [utils.go:26-42](file:///workspace/insight-dwf9sh4m/backend/internal/api/utils.go#L26-L42) |
| 多表关联 / 关系模型 | **无**（创建只接受单条 `sql`） | [dataset.go:202-259](file:///workspace/insight-dwf9sh4m/backend/internal/api/dataset.go#L202-L259) |
| 增量抽取 / 水位 | **无**（全量覆盖：DROP + 重建 + 重命名） | [dataset.go:1217-1239](file:///workspace/insight-dwf9sh4m/backend/internal/api/dataset.go#L1217-L1239) |
| 维度层次 / 日期层级 / 同环比定义 | **无** | 字段配置仅 `type/dataType/expression/isCalculated` [api.interface.ts:76-83](file:///workspace/insight-dwf9sh4m/shared/api.interface.ts#L76-L83) |
| 行级/列级数据权限 | **无** | 无相关模型/路由 [models.go:76-93](file:///workspace/insight-dwf9sh4m/backend/internal/models/models.go#L76-L93) |
| 字段重命名/描述 | 有 `displayName` | [api.interface.ts:76-83](file:///workspace/insight-dwf9sh4m/shared/api.interface.ts#L76-L83) |
| 抽取计划契约 | shared 声明 `hourly|daily|weekly`，后端实现 `daily|weekly|monthly`，**不一致** | [api.interface.ts:61-70](file:///workspace/insight-dwf9sh4m/shared/api.interface.ts#L61-L70) vs [dataset.go:1495-1509](file:///workspace/insight-dwf9sh4m/backend/internal/api/dataset.go#L1495-L1509) |

### 1.3 图表与可视化

| 能力 | 现状 | 证据 |
|---|---|---|
| 图表类型 | 6 种：交叉表、柱状、折线、饼图、指标卡、双 Y 轴 | [models.go:98-105](file:///workspace/insight-dwf9sh4m/backend/internal/models/models.go#L98-L105)、[chart.go:1205-1212](file:///workspace/insight-dwf9sh4m/backend/internal/api/chart.go#L1205-L1212)、前端 [ChartConfigPanel.tsx:533-538](file:///workspace/insight-dwf9sh4m/frontend/src/components/ChartConfigPanel/ChartConfigPanel.tsx#L533-L538) |
| 聚合方式 | 求和/平均/最大/最小/计数/去重计数 | [chart.go:1115-1153](file:///workspace/insight-dwf9sh4m/backend/internal/api/chart.go#L1115-L1153) |
| 数据格式 | 原始值/整数/1位小数/2位小数/百分比 | [AreaSettingsModal.tsx:78-86](file:///workspace/insight-dwf9sh4m/frontend/src/pages/ChartConfigPage/AreaSettingsModal.tsx#L78-L86) |
| 排序 | 字段级升/降序 | [chart.go:875-880](file:///workspace/insight-dwf9sh4m/backend/internal/api/chart.go#L875-L880) |
| 样式配置 | **无**（颜色/数据标签/坐标轴标题/图例位置/堆叠/平滑 均不可配） | 渲染写死 [barChart.ts:100-135](file:///workspace/insight-dwf9sh4m/frontend/src/components/ChartRenderer/barChart.ts#L100-L135) |
| 交叉表 | AntV S2，支持表头排序 | [crossTable.ts](file:///workspace/insight-dwf9sh4m/frontend/src/components/ChartRenderer/crossTable.ts#L44-L123) |
| 图表级筛选 | 有（多选/单选/日期区间，可设默认值与排除） | [chart.go:767-864](file:///workspace/insight-dwf9sh4m/backend/internal/api/chart.go#L767-L864) |
| 地图/漏斗/散点/雷达/桑基/词云/仪表盘/水球/K线等 | **无**（`@antv/g6` 已装但未使用） | 依赖 [package.json:13-29](file:///workspace/insight-dwf9sh4m/frontend/package.json#L13-L29)；源码无 g6 引用 |
| 数据导出 | 图表数据可导 CSV（含确认弹窗+溯源尾巴） | [ChartRenderer.tsx:225-260](file:///workspace/insight-dwf9sh4m/frontend/src/components/ChartRenderer.tsx#L225-L260)、[csvDownload.ts:69-84](file:///workspace/insight-dwf9sh4m/frontend/src/utils/csvDownload.ts#L69-L84) |
| 图表共享 | **无**；仅创建人可改，同空间成员均可读 | [chart.go:232-235](file:///workspace/insight-dwf9sh4m/backend/internal/api/chart.go#L232-L235)、[chart.go:261-264](file:///workspace/insight-dwf9sh4m/backend/internal/api/chart.go#L261-L264)、列表按空间过滤 [chart.go:70-94](file:///workspace/insight-dwf9sh4m/backend/internal/api/chart.go#L70-L94) |

### 1.4 看板与筛选器

| 能力 | 现状 | 证据 |
|---|---|---|
| 布局 | 编辑态 12 列 `react-grid-layout`；查看态**两列 CSS Grid 近似还原** | 编辑 [DashboardEditPage.tsx:117-126](file:///workspace/insight-dwf9sh4m/frontend/src/pages/DashboardEditPage/DashboardEditPage.tsx#L117-L126)、[DashboardEditPage.tsx:754-756](file:///workspace/insight-dwf9sh4m/frontend/src/pages/DashboardEditPage/DashboardEditPage.tsx#L754-L756)；查看 [DashboardsPage.tsx:1087](file:///workspace/insight-dwf9sh4m/frontend/src/pages/DashboardsPage/DashboardsPage.tsx#L1087)、宽度判定 [DashboardsPage.tsx:33-34](file:///workspace/insight-dwf9sh4m/frontend/src/pages/DashboardsPage/DashboardsPage.tsx#L33-L34) |
| 筛选器 | 单选/多选/日期区间（动态 N 天/静态），最多 10 个，按图表绑定 | [api.interface.ts:450-461](file:///workspace/insight-dwf9sh4m/shared/api.interface.ts#L450-L461)、[FilterConfigModal.tsx:132-146](file:///workspace/insight-dwf9sh4m/frontend/src/components/FilterConfigModal/FilterConfigModal.tsx#L132-L146) |
| 筛选下发 | 走查询参数 `filters` / `chartFilters` / `groupFields` | [chart.go:329-359](file:///workspace/insight-dwf9sh4m/backend/internal/api/chart.go#L329-L359) |
| 文本/富文本组件 | 有，可置顶 | [api.interface.ts:370-376](file:///workspace/insight-dwf9sh4m/shared/api.interface.ts#L370-L376) |
| 分享 | 指定用户列表（无角色、无公开链接、无密码、无有效期） | [dashboard.go:212-248](file:///workspace/insight-dwf9sh4m/backend/internal/api/dashboard.go#L212-L248)、[ShareDashboardModal.tsx:110-147](file:///workspace/insight-dwf9sh4m/frontend/src/components/ShareDashboardModal/ShareDashboardModal.tsx#L110-L147) |
| 嵌入 | `?embed=1` 隐藏导航，靠 Cookie 鉴权 | [embed.ts:6-21](file:///workspace/insight-dwf9sh4m/frontend/src/utils/embed.ts#L6-L21) |
| 自动刷新 / 全屏演示 / 定时间隔 | **无** | 全仓无刷新定时器相关实现 |
| 导出 PDF / 图片 / 整板 | **无**（`html2canvas` 已装但未使用） | [package.json:23](file:///workspace/insight-dwf9sh4m/frontend/package.json#L23) |
| 水印 | 全局固定水印（名字+邮箱前缀），无开关 | [GlobalWatermark.tsx:15-36](file:///workspace/insight-dwf9sh4m/frontend/src/components/GlobalWatermark.tsx#L15-L36) |
| 大屏 / 移动端适配 | **无**（固定桌面栅格） | [DashboardsPage.tsx:1087](file:///workspace/insight-dwf9sh4m/frontend/src/pages/DashboardsPage/DashboardsPage.tsx#L1087) |

### 1.5 权限与共享

| 能力 | 现状 | 证据 |
|---|---|---|
| 登录/身份 | 无后端会话；前端从 SSO 接口拿用户后写 sessionStorage，请求带 `X-User-Id/X-User-Name` | [AuthContext.tsx:37-48](file:///workspace/insight-dwf9sh4m/frontend/src/contexts/AuthContext.tsx#L37-L48)、[client.ts:14-33](file:///workspace/insight-dwf9sh4m/frontend/src/api/client.ts#L14-L33) |
| 鉴权中间件 | **无**（路由组未挂任何中间件，后端直接信任请求头） | [routes.go:7-33](file:///workspace/insight-dwf9sh4m/backend/internal/api/routes.go#L7-L33)、[dashboard.go:27-43](file:///workspace/insight-dwf9sh4m/backend/internal/api/dashboard.go#L27-L43) |
| 工作空间成员/角色 | **无成员表**；所有人可见全部空间，空间靠请求头 `X-Workspace-Id` 选择 | [workspace.go:24-35](file:///workspace/insight-dwf9sh4m/backend/internal/api/workspace.go#L24-L35)、[workspace.go:165-168](file:///workspace/insight-dwf9sh4m/backend/internal/api/workspace.go#L165-L168) |
| 数据集分享 | 有 `manage/view` 两角色，但仅约束**写**操作；读接口不过滤 | [dataset.go:86-111](file:///workspace/insight-dwf9sh4m/backend/internal/api/dataset.go#L86-L111)、读列表 [dataset.go:175-199](file:///workspace/insight-dwf9sh4m/backend/internal/api/dataset.go#L175-L199) |
| 看板权限 | 创建人 + 分享用户可读；仅创建人可改 | [dashboard.go:47-70](file:///workspace/insight-dwf9sh4m/backend/internal/api/dashboard.go#L47-L70)、[dashboard.go:188-191](file:///workspace/insight-dwf9sh4m/backend/internal/api/dashboard.go#L188-L191) |
| 图表/监控权限 | 仅创建人可改；读无限制 | [chart.go:232-235](file:///workspace/insight-dwf9sh4m/backend/internal/api/chart.go#L232-L235)、[monitor.go:110-122](file:///workspace/insight-dwf9sh4m/backend/internal/api/monitor.go#L110-L122) |
| 组织/用户组/角色体系 | **无** | 全仓无对应模型 |
| 操作审计日志 | **无独立审计表**，仅记录创建人/修改人 4 个字段 | [models.go:17-24](file:///workspace/insight-dwf9sh4m/backend/internal/models/models.go#L17-L24) |

### 1.6 订阅与告警

| 能力 | 现状 | 证据 |
|---|---|---|
| 阈值监控（告警） | 有：数据集 + 指标 + 聚合 + 运算符 + 阈值 + 维度分组 | [models.go:139-158](file:///workspace/insight-dwf9sh4m/backend/internal/models/models.go#L139-L158) |
| 调度 | 每日/每周/每月，分钟轮询 | [monitor.go:445-495](file:///workspace/insight-dwf9sh4m/backend/internal/api/monitor.go#L445-L495) |
| 通知渠道 | 飞书群 Webhook（签名）、飞书机器人私信 | [lark.go:117-157](file:///workspace/insight-dwf9sh4m/backend/internal/api/lark.go#L117-L157)、[lark.go:165-213](file:///workspace/insight-dwf9sh4m/backend/internal/api/lark.go#L165-L213) |
| 发送失败重试 | 有（每次调度扫未成功的记录，最多 50 条） | [monitor.go:750-786](file:///workspace/insight-dwf9sh4m/backend/internal/api/monitor.go#L750-L786) |
| 看板订阅 / 日报 / 定时报告 | **无** | 无订阅任务模型与路由 |
| 邮件 / 企微 / 钉钉 | **无**（仅飞书） | [lark.go](file:///workspace/insight-dwf9sh4m/backend/internal/api/lark.go#L23-L29) |
| 告警配置里的自定义 WHERE | 直接字符串拼接进 SQL，**未做白名单转义** | [monitor.go:284-287](file:///workspace/insight-dwf9sh4m/backend/internal/api/monitor.go#L284-L287)、[monitor.go:551-554](file:///workspace/insight-dwf9sh4m/backend/internal/api/monitor.go#L551-L554) |

### 1.7 审计与监控（平台自身）

| 能力 | 现状 | 证据 |
|---|---|---|
| 健康检查 | 有 `/health` | [main.go:70-73](file:///workspace/insight-dwf9sh4m/backend/cmd/main.go#L70-L73) |
| 查询历史 | 有，但仅记录 SQL 查询页手动执行，按空间保留 100 条 | [query_history.go:11-34](file:///workspace/insight-dwf9sh4m/backend/internal/api/query_history.go#L11-L34) |
| 图表/看板查询审计 | **无**（不记录谁在何时看了哪个看板） | [chart.go:302-466](file:///workspace/insight-dwf9sh4m/backend/internal/api/chart.go#L302-L466) |
| 指标暴露（Prometheus）/ 链路追踪 | **无** | 全仓无相关依赖 |
| 调度多实例安全 | **无**（任务锁在进程内存 `sync.Map`） | [dataset.go:34](file:///workspace/insight-dwf9sh4m/backend/internal/api/dataset.go#L34) |
| 慢查询保护 | 数据集预览/字段有 120s 超时；**图表取数无超时** | [dataset.go:25-27](file:///workspace/insight-dwf9sh4m/backend/internal/api/dataset.go#L25-L27) vs [chart.go:401-407](file:///workspace/insight-dwf9sh4m/backend/internal/api/chart.go#L401-L407) |
| 服务端缓存 | **无**（仅前端内存缓存） | [dashboardCache.ts](file:///workspace/insight-dwf9sh4m/frontend/src/utils/dashboardCache.ts) |

### 1.8 开放 API / SDK

| 能力 | 现状 | 证据 |
|---|---|---|
| OpenAPI / AppKey / 签名 | **无** | [routes.go:7-33](file:///workspace/insight-dwf9sh4m/backend/internal/api/routes.go#L7-L33) |
| SDK / CLI | **无** | 无相关包 |
| 无登录嵌入（ticket） | **无**（仅 iframe + 宿主 Cookie） | [embed.ts:6-21](file:///workspace/insight-dwf9sh4m/frontend/src/utils/embed.ts#L6-L21) |
| 自动化测试 / CI | **无**（仅一个依赖外部凭证的手工测试） | [extract_bigquery_manual_test.go](file:///workspace/insight-dwf9sh4m/backend/internal/api/extract_bigquery_manual_test.go) |

---

## 2. 与 Quick BI 的差异对比

图例：✅ 具备 ｜ 🟡 部分/受限 ｜ ❌ 无。

### 2.1 数据接入与建模

| 能力 | Insight | Quick BI [推断/官方] | 差距性质 |
|---|---|---|---|
| 数据源广度 | 🟡 5 类关系型 + BigQuery | ✅ 官方称 50+ 引擎，含 MaxCompute/Hive/Hologres/Doris/Presto 等 | 广度差距；内部平台可接受，但缺 ClickHouse 反查自己抽取结果的能力 |
| 本地文件/API 数据源 | ❌ | ✅ 本地文件上传到探索空间、API 数据源 | 影响"临时分析"场景 |
| 元数据浏览/选表 | ❌ 只写 SQL | ✅ 可视化选表、字段搜索 | 使用门槛差距（业务人员无法自助） |
| 多表关联建模 | ❌ 单 SQL | ✅ v6.1 起有"关系模型"多表关联分析 | 建模能力代差 |
| 计算字段 | 🟡 仅算术表达式 | ✅ 更丰富函数、日期计算、同环比等 | 表达力差距 |
| 抽取/加速 | 🟡 全量覆盖到 ClickHouse | ✅ 加速引擎、增量/抽取策略 | 大表成本与时效差距 |
| 行级/列级权限 | ❌ | ✅ 数据集行列权限、白名单、复杂规则 | 治理能力代差 |
| 占位符/动态参数 | ❌ | ✅ 数据集占位符、全局参数 | 影响多租户/多场景复用 |

### 2.2 可视化与图表

| 能力 | Insight | Quick BI | 差距性质 |
|---|---|---|---|
| 图表种类 | 🟡 6 种 | ✅ 官方 50+（含地图、漏斗、气泡、树图等） | 场景覆盖差距 |
| 图表样式配置 | ❌ 基本写死 | ✅ 颜色、标签、坐标轴、图例、辅助线、条件格式 | 交付观感差距 |
| 表计算（同环比/占比/累计） | ❌ | ✅ | 分析深度差距 |
| 交互分析（钻取/联动/跳转） | ❌ | ✅ 图表间数据联动、钻取、跳转 | 自助分析核心差距 |
| 数据导出 | 🟡 单图 CSV | ✅ Excel/PDF/图片、自助取数 | 产物交付差距 |

### 2.3 看板与大屏

| 能力 | Insight | Quick BI | 差距性质 |
|---|---|---|---|
| 自由布局 | 🟡 编辑 12 列，查看态退化为两列 | ✅ 栅格/自由布局，多端一致 | **实现缺陷**，非能力缺失 |
| 大屏 | ❌ | ✅ 数据大屏 | 场景差异（内部平台优先级低） |
| 筛选器 | 🟡 3 类、最多 10 个、按图表绑定 | ✅ 查询条件、全局参数、级联、跨数据集 | 灵活度差距 |
| 基础控件 | 🟡 文本/富文本 | ✅ 查询条件、TAB、IFRAME、图片、文本框 | 布局表达差距 |
| 订阅推送 | ❌（只有阈值告警） | ✅ 订阅任务，钉钉/飞书/企微/邮件 | **最高价值缺口之一** |
| 水印/安全分享 | 🟡 全局固定水印；分享仅用户列表 | ✅ 水印可配、公开链接+密码+有效期、ticket 嵌入 | 治理与外部协作差距 |
| 移动端 | ❌ | ✅ | 场景差异 |

### 2.4 分析与智能

| 能力 | Insight | Quick BI | 差距性质 |
|---|---|---|---|
| 阈值告警 | ✅ 飞书 Webhook/私信 + 重试 | ✅ 监控告警 + 多通道 | Insight 在这一项不算落后 |
| 订阅/定时报告 | ❌ | ✅ | 高价值缺口 |
| 自然语言问数 | ❌ | ✅ 小Q/AIPro 对话分析 | 代差，短期不建议追 |
| 智能洞察/异常检测/预测 | ❌ | ✅ | 代差 |
| 即席分析/自助取数 | 🟡 SQL 页（无导出） | ✅ 工作簿式即席分析 + 自助取数配额 | 分析体验差距 |

### 2.5 权限与协作

| 能力 | Insight | Quick BI | 差距性质 |
|---|---|---|---|
| 组织/空间/角色 | ❌ 无成员模型 | ✅ 组织-工作空间两级 + 角色体系 | **结构性缺口** |
| 接口级鉴权 | ❌ 信任客户端头 | ✅ 登录态 + 服务端鉴权 | **安全风险** |
| 资源级权限 | 🟡 看板/数据集部分；图表/监控仅创建人 | ✅ 资源授权、转让、审批 | 治理差距 |
| 数据权限 | ❌ | ✅ 行列级 | 治理差距 |
| 审计日志 | ❌ | ✅ 操作日志/审计 | 合规差距 |
| 协作（评论/收藏/订阅我的） | ❌（仅门户侧栏有收藏入口，非本系统） | ✅ | 协作差距 |

### 2.6 运维与开放

| 能力 | Insight | Quick BI | 差距性质 |
|---|---|---|---|
| OpenAPI / SDK | ❌ | ✅ 开放平台 API、CLI、JS SDK | 集成差距 |
| ticket 嵌入 | ❌ | ✅ 按用户传参、防共享链接泄露 | 外部集成安全差距 |
| 多环境/版本/迁移 | ❌ | ✅ | 工程治理差距 |
| 可观测性 | ❌ 仅 /health + 文本日志 | ✅ 用量分析、性能诊断 | 运维差距 |
| 单实例假设 | ❌ 调度锁在内存 | ✅ 多租户云服务 | 扩展性差距 |
| 部署形态 | ✅ Docker Compose / systemd | ✅ SaaS/专有云 | Insight 更轻，非劣势 |

---

## 3. 不足与风险（按"用户价值影响 × 实现成本"排序）

评分：价值 5 高 / 成本 1 低。排序优先「价值高、成本低/中」。

| # | 短板 | 用户价值 | 实现成本 | 依据（事实） | 风险 |
|---|---|---|---|---|---|
| 1 | **权限边界形同虚设** | 5 | 3 | 无鉴权中间件；读接口不校验；身份/空间均来自请求头；数据源密码明文 | 任意登录用户可改 `X-User-Id`/`X-Workspace-Id` 读其它空间数据；内部敏感数据合规风险高 |
| 2 | **没有订阅与产物交付** | 5 | 3 | 只有阈值告警；无订阅任务；无 PDF/图片导出 | 业务方必须主动打开系统，BI 使用率与"数据驱动"价值受限；领导要日报只能人工截图 |
| 3 | **查看态布局失真** | 4 | 1 | 编辑 12 列 RGL，查看两列网格 | 用户排版成本被浪费，直接可见的体验缺陷，修复性价比最高 |
| 4 | **图表表达力与交互分析弱** | 5 | 4 | 6 种图表、无样式配置、无联动/钻取/同环比 | 复杂业务问题表达不出来，用户会退回 Excel |
| 5 | **数据建模能力薄** | 5 | 5 | 单 SQL、无关联、全量覆盖抽取、无行列权限 | 复用差、口径散落在 SQL 里；大表抽取成本高、时效差 |
| 6 | **查询可靠性/审计缺失** | 3 | 2 | 图表查询无超时、无缓存、无审计、调度单实例 | 一个慢查询拖住页面；无法回答"谁看了什么数据" |

**最关键的 5 个短板（建议本期聚焦）**：1 权限 → 2 订阅/产物 → 3 布局保真 → 4 图表表达力 → 6 可靠性；第 5 项（建模）作为下一版本主线，不建议与上面挤在同一版本。

> 补充风险（不单列）：[chart.go:720-722](file:///workspace/insight-dwf9sh4m/backend/internal/api/chart.go#L720-L722) 配置解析失败时直接返回原始数据集结果，可能触发超大结果集；[monitor.go:284-287](file:///workspace/insight-dwf9sh4m/backend/internal/api/monitor.go#L284-L287) 自定义 WHERE 直接拼接存在注入面；shared 类型与后端已有多处漂移（抽取频率、图表 config、PreviewChartRequest）。

---

## 4. 完善方案（P0 / P1 / P2）

原则：
- 优先"骨架补齐"而非"广度对标"。**不做**：50+ 数据源、地图/3D 大屏、NL2SQL。
- 每项都要求 `shared/api.interface.ts` 同步，避免继续漂移。
- 涉及动态 SQL 的改动必须补 Go 表驱动单测（仓库当前无自动化测试，这是 P0 的前置工程债）。

### P0（本版本必须完成，1 个版本内可交付）

#### P0-1 服务端鉴权 + 工作空间成员模型
- **目标**：所有 `/api/*` 请求由后端确定身份与可见范围；越权读返回 403；不存在"改请求头即换人/换空间"。
- **改动范围**
  - `backend/internal/models`：新增 `WorkspaceMember{WorkspaceID, UserID, UserName, Role}`（owner/admin/viewer）。
  - `backend/internal/api`：新增 `auth.go` 中间件（从 SSO/网关注入的可信头或签名 Cookie 解析用户，写入 context），`routes.go` 统一 `api.Use(...)`；`dashboard.go` / `dataset.go` / `chart.go` / `monitor.go` / `datasource.go` 的读接口加"资源所属空间 ∈ 当前用户成员空间"校验。
  - `backend/internal/database/migrate.go`：AutoMigrate 新表；启动时把现有 `created_by` 回填为 owner，历史空值归入默认空间 owner 组。
  - `shared/api.interface.ts`：新增 `WorkspaceMember`、`WorkspaceRole`；`Workspace` 增加 `role`。
  - `frontend/src/contexts/WorkspaceContext.tsx`：只展示当前用户所属空间；顶部空间切换器按成员关系过滤。
- **验收标准**
  1. 用 A 用户 token 手动把 `X-Workspace-Id` 改成 B 空间，`GET /api/datasets`、`GET /api/dashboards` 返回 403 或不含 B 空间数据。
  2. 伪造/缺失身份头的请求返回 401，且 `/health` 不受影响。
  3. 非成员访问 `GET /api/datasets/:id`、`/api/charts/:id/data` 返回 403。
  4. 迁移后历史数据不丢失，老用户仍能打开原有看板。
- **低风险落地**：先以"观察模式"上线（只记录越权日志不拒绝）跑一周，确认无正常业务被误伤，再切拦截模式。中间件是单点改动，不触碰 SQL 生成逻辑。

#### P0-2 看板订阅推送（第一版：链接 + 指标摘要）
- **目标**：看板可按日/周/月定时推送至飞书群/个人，消息含看板链接、图表标题、核心指标摘要。
- **改动范围**
  - `backend/internal/models`：新增 `Subscription{DashboardID, Schedule, Channels, Receivers, Enabled, LastRunAt, LastError}`。
  - `backend/internal/api`：新增 `subscription.go`（CRUD + 立即发送）；调度复用 `StartMonitorScheduler` 的分钟轮询模式，渲染逻辑复用 `buildChartSQL` 取数，发送复用 `lark.go`。
  - `frontend/src/pages/DashboardsPage`：看板标题栏新增"订阅"入口与表单（频率/时间/渠道/收件人/包含哪些图表）。
  - `shared/api.interface.ts`：新增 `Subscription`、`SubscriptionRequest`，复用 `MonitorSchedule`。
- **验收标准**
  1. 配置"每日 09:00 → 飞书群"，到点收到消息，含看板名称、可点击链接、每个图表的最新值。
  2. 发送失败在订阅列表可见错误原因，并按现有重试机制重试。
  3. 非看板创建人不能修改订阅配置；跨空间订阅不可见。
  4. 关闭订阅后不再发送。
- **低风险落地**：不引入渲染服务。图片/PDF 版本放 P1（需要 headless 浏览器，属于新增基础设施）。消息里用"深链 + 摘要"已经能解决 80% 的日报诉求。

#### P0-3 查看态布局保真
- **目标**：编辑态拖成什么样，查看态就长什么样。
- **改动范围**：`frontend/src/pages/DashboardsPage/DashboardsPage.tsx` 改为只读 RGL（`isDraggable=false, isResizable=false`）或按 `x/y/width/height` 绝对定位渲染；`resolveH`/`isWide` 与编辑页共用同一份布局工具函数（建议抽到 `frontend/src/utils/dashboardLayout.ts`）。
- **验收标准**
  1. 12 列任意拖拽保存后，查看态每个卡片的 x/y/w/h 与编辑态一致（像素误差 ≤ 2px）。
  2. 历史两列布局数据自动映射，不错位、不重叠。
  3. 1366/1920 两种宽度下不出现横向溢出。
- **低风险落地**：纯前端、无接口变更，可独立发版；建议与 P0-2 并行。

#### P0-4 查询可靠性最小闭环
- **目标**：慢查询不再拖死页面；关键操作可追溯。
- **改动范围**
  - `backend/internal/api/chart.go`：`GetChartData`/`PreviewChartData` 改用 `context.WithTimeout`（建议 60s），超时返回 504。
  - `backend/internal/models` + `api`：新增 `AuditLog{UserID, Action, ResourceType, ResourceID, WorkspaceID, ElapsedMS, RowCount, CreatedAt}`，在图表取数、下载、分享、抽取、删除处写入。
  - `backend/internal/api/monitor.go`：`WhereClause` 改为"字段 + 运算符 + 值"的结构化条件并复用 `buildFilteredSQL` 的白名单校验（消除注入面）。
- **验收标准**
  1. 构造 90s 的慢查询，接口在约 60s 返回 504 且连接被释放。
  2. 审计表能查到"某用户某时刻查看了某看板/图表、耗时、行数"。
  3. 告警 WhereClause 传 `1=1; DROP ...` 被拒绝并返回 400。
- **低风险落地**：超时与审计是横切小改动；WhereClause 结构化需兼容旧数据（旧值解析失败时置空并提示重配）。

### P1（下一版本，按优先级排序）

#### P1-1 图表表达力第一档
- **目标**：图表 6 → 9 种（新增面积图、散点图、堆叠柱），并补齐最常用的样式项。
- **改动范围**
  - `backend/internal/models/models.go` + `api/chart.go`：新增 `area`/`scatter` 类型与 SQL 分支；`fieldConfig` 增加 `stack`/`label`/`topN`；`models.ChartType` 与 shared 同步。
  - `frontend/src/components/ChartRenderer`：新增 `areaChart.ts`/`scatterChart.ts`，`barChart.ts` 支持 stack 开关。
  - `frontend/src/components/ChartConfigPanel`：新增"样式"页签（颜色、数据标签、堆叠、TopN）。
- **验收标准**：新类型可配置、可保存、看板还原；TopN=10 体现在生成 SQL 的 `ORDER BY ... LIMIT`；关闭堆叠时多 Y 轴不再强制堆叠（当前是强制 `stackY`，见 [barChart.ts:207](file:///workspace/insight-dwf9sh4m/frontend/src/components/ChartRenderer/barChart.ts#L207)）。
- **风险**：SQL 生成改动须补表驱动单测，字段名/表达式校验必须沿用现有白名单。

#### P1-2 看板联动与筛选器增强
- **目标**：点击图表维度值可联动同板其它图表；筛选器支持数值区间/包含等条件，并可跨数据集同名字段生效。
- **改动范围**：`shared` 扩 `FilterField.type`（增加 `range`/`like`）与联动事件结构；`chart.go` 的 `buildFilteredSQL` 增加运算符分支；`DashboardsPage` 增加图表点击事件与联动状态。
- **验收标准**：点击柱状图某分类，同板绑定图表按该值过滤且可清除；数值区间筛选生效；筛选器在 2 个数据集同名字段上同时生效。
- **风险**：需谨慎设计"联动 vs 筛选器"叠加顺序，避免双重过滤；建议新增字段向后兼容旧看板。

#### P1-3 服务端缓存与限流
- **目标**：同一看板重复打开命中缓存；单用户并发取数受限。
- **改动范围**：`backend/internal/api/chart.go` 增加进程内 TTL 缓存（key = chartId + filters hash，数据集 `updatedAt`/`lastExtractAt` 变化即失效）；`main.go` 增加简单令牌桶限流中间件。
- **验收标准**：连续 3 次打开同一看板，第 2/3 次取数耗时显著下降；单用户超过阈值返回 429；修改数据集后缓存立即失效。
- **低风险**：不改变 SQL 与返回结构；多实例部署时缓存各自独立，可接受。

#### P1-4 图片/PDF 产物（订阅升级）
- **目标**：订阅消息附带看板图片或 PDF。
- **改动范围**：新增无头浏览器渲染服务（独立容器）或前端"导出图片"用已安装的 `html2canvas`；后端订阅任务调用渲染服务。
- **验收标准**：订阅消息含看板截图，图表完整、水印可见；导出图片与页面视觉一致。
- **风险**：新增基础设施与运维成本，故排在 P1 末位。

### P2（后续版本，需单独立项）

| 项 | 目标 | 改动范围 | 验收要点 |
|---|---|---|---|
| P2-1 多表关系建模 | 数据集支持 2+ 表关联，形成可复用语义层 | `models` 新增 `DatasetRelation`；`api/dataset.go` 生成 JOIN SQL；`frontend/DatasetsPage` 增加关联配置 | 两表 join 后图表可直接使用；关联字段类型不匹配时明确报错；SQL 注入校验覆盖表名 |
| P2-2 增量抽取 | 大表按水位增量写入 | `api/dataset.go` 改 ReplacingMergeTree + 水位字段；抽取计划增加"增量/全量" | 二次抽取只写增量；重复执行结果幂等；失败不破坏旧数据 |
| P2-3 OpenAPI + ticket 嵌入 | 外部系统按用户/参数嵌入看板 | `backend/internal/api/open.go`（AppKey/Secret + HMAC 签名）、`/api/open/v1/*`；ticket 签发与校验；`shared` 类型 | 无 Cookie 带 ticket 可访问指定看板；ticket 过期/越权返回 403；密钥不入库明文 |
| P2-4 行列级数据权限 | 按用户/用户组限制数据行与列 | `models` 新增权限规则；`chart.go` 在 `buildFilteredSQL` 前注入行过滤；字段配置增加列可见性 | 同一看板不同用户看到不同行数；被隐藏列不出现在接口响应与导出的 CSV |
| P2-5 表计算与轻量智能 | 同环比/占比/累计；简单异常提示 | `chart.go` 增加计算列；`shared` 配置项 | 同比/环比数值与手工核对一致；除零返回空而非 NaN |

### 建议的版本节奏

| 版本 | 范围 | 判定标准 |
|---|---|---|
| V1（P0） | 鉴权与成员、订阅（链接+摘要）、布局保真、超时+审计 | 安全可审计、日报可自动送达、看板所见即所得 |
| V2（P1） | 图表表达力、联动与筛选、缓存限流、图片产物 | 业务能自助回答"为什么"类问题 |
| V3（P2） | 多表建模、增量抽取、OpenAPI/ticket、行列权限 | 平台化与外部集成 |

---

## 5. 待确认项（需产品/业务拍板）

1. **身份可信来源**：生产是否有统一网关可注入签名头？若无，P0-1 需要先落地 SSO 校验方式（Cookie 验签 / OAuth 回调），否则只能做到"弱隔离"。
2. **空间模型**：是"按部门建空间"还是"按项目建空间"？是否需要跨空间共享资源（Quick BI 的"资源迁移"场景）？
3. **订阅首选渠道**：内部以飞书为主（代码已有），是否需要邮件/企微？邮件需要 SMTP 配置。
4. **数据敏感等级**：当前水印+下载确认说明有合规要求，需明确是否要求"下载审批/行列权限/操作审计留存周期"。
5. **抽取时效**：业务能接受 T+1 全量吗？若不能，P2-2 增量抽取需提前到 P1。
6. **图表优先级**：面积/散点/堆叠 vs 地图，哪个更贴近真实业务？地图成本高，建议先确认场景。

---

## 6. 事实与推断的边界

- **已验证事实**：第 1 节所有条目均有代码路径与行号；第 2 节 Insight 列、第 3 节依据列均可回溯到代码。
- **行业推断**：第 2 节 Quick BI 列来自官方文档/产品页的公开描述，未做逐功能实测；其版本迭代快，具体以官方当前版本为准。
- **未验证**：生产环境实际部署形态（多实例数量、网关鉴权方式）、真实数据量级与查询耗时分布，会影响 P0-4 的超时阈值与 P1-3 的缓存收益，需上线前压测确认。

---

## Sources

- [Quick BI 核心概念与产品架构（50+ 图表、5 类基础控件、图表间联动）](https://www.alibabacloud.com/help/en/quick-bi/product-overview/basic-concepts)
- [Quick BI 产品介绍（AIPro 对话分析、自动任务推送）](https://help.aliyun.com/zh/quick-bi/product-overview/introduction-to-quick-bi-1)
- [Quick BI 产品页（50+ 数据引擎）](https://www.alibabacloud.com/product/quickbi)
- [Quick BI 产品简介（本地文件上传到探索空间）](http://docs-aliyun.cn-hangzhou.oss.aliyun-inc.com/pdf/QuickBI-product_introduction-cn-zh-2017-11-20.pdf)
- [Quick BI 产品简介（组织-工作空间两级权限、计算字段）](http://docs-aliyun.cn-hangzhou.oss.aliyun-inc.com/pdf/QuickBI-product_introduction-cn-zh-2018-02-13.pdf)
- [Quick BI v6.1 发布说明（关系模型/多表关联）](https://help.aliyun.com/en/quick-bi/product-overview/quick-bi-v6-1-release-notes)
- [Quick BI API 概览（行列权限配置接口）](https://help.aliyun.com/zh/quick-bi/api-overview-414903)
- [Quick BI 订阅任务（推送至钉钉/飞书/企微/邮件）](https://help.aliyun.com/zh/quick-bi/user-guide/my-subscriptions)
- [Quick BI ticket 嵌入与按用户传参](https://www.alibabacloud.com/help/en/quick-bi/user-guide/security-enhancement-solution-for-permissions-on-reports-and-parameter-passing-of-report-embedding)
