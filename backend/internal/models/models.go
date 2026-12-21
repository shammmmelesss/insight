package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BaseModel 基础模型
type BaseModel struct {
	ID        uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// AuditFields 审计字段：记录创建人与修改人
// CreatedBy/UpdatedBy 存储用户ID（用于权限判定），CreatedByName/UpdatedByName 存储用户名（用于展示）
type AuditFields struct {
	CreatedBy     string `json:"createdBy" gorm:"column:created_by"`
	CreatedByName string `json:"createdByName" gorm:"column:created_by_name"`
	UpdatedBy     string `json:"updatedBy" gorm:"column:updated_by"`
	UpdatedByName string `json:"updatedByName" gorm:"column:updated_by_name"`
}

// Workspace 项目空间模型
type Workspace struct {
	BaseModel
	Name          string `json:"name"`
	Description   string `json:"description"`
	CreatedBy     string `json:"createdBy"`     // 创建人ID（用于权限校验）
	CreatedByName string `json:"createdByName"` // 创建人姓名（用于展示）
	UpdatedBy     string `json:"updatedBy"`     // 修改人ID
	UpdatedByName string `json:"updatedByName"` // 修改人姓名（用于展示）
}

// DataSource 数据源模型
type DataSource struct {
	BaseModel
	WorkspaceID string `json:"workspaceId" gorm:"column:workspace_id;type:uuid;index"`
	Name        string `json:"name"`
	Type        string `json:"type" gorm:"default:'mysql'"`
	Host        string `json:"host"`
	Port        int    `json:"port" gorm:"default:3306"`
	Database    string `json:"database"`
	Username    string `json:"username"`
	Password    string `json:"-"`                  // 不在JSON响应中暴露密码
	Credentials string `json:"-" gorm:"type:text"` // BigQuery Service Account JSON 凭证
	IsActive    bool   `json:"isActive" gorm:"default:true"`
}

// GetPassword 仅在内部使用，包含密码字段
func (ds DataSource) GetPassword() string {
	return ds.Password
}

// DatasetType 数据集类型
type DatasetType string

const (
	DatasetTypeDirect  DatasetType = "direct"  // 直连：图表直接查询原始SQL
	DatasetTypeExtract DatasetType = "extract" // 抽取：数据抽取到ClickHouse，图表查询ClickHouse
)

// ExtractStatus 抽取状态
type ExtractStatus string

const (
	ExtractStatusIdle    ExtractStatus = "idle"
	ExtractStatusRunning ExtractStatus = "running"
	ExtractStatusSuccess ExtractStatus = "success"
	ExtractStatusFailed  ExtractStatus = "failed"
)

// Dataset 数据集模型
type Dataset struct {
	BaseModel
	WorkspaceID     string        `json:"workspaceId" gorm:"column:workspace_id;type:uuid;index"`
	Name            string        `json:"name"`
	SQL             string        `json:"sql"`
	Description     string        `json:"description"`
	FieldsConfig    string        `json:"fieldsConfig" gorm:"type:jsonb;default:'[]'"`
	DataSourceID    string        `json:"dataSourceId" gorm:"column:data_source_id;type:uuid"`
	Type            DatasetType   `json:"type" gorm:"default:'direct'"`
	ExtractSchedule string        `json:"extractSchedule" gorm:"type:jsonb;default:'{}'"`
	ExtractStatus   ExtractStatus `json:"extractStatus" gorm:"default:'idle'"`
	LastExtractAt   *time.Time    `json:"lastExtractAt"`
	ExtractError    string        `json:"extractError"`
	// SharedWith 分享设置，JSON 数组，条目形如 {openId,name,avatar,role}，role ∈ {manage, view}
	SharedWith string `json:"sharedWith" gorm:"type:jsonb;default:'[]'"`
	AuditFields
	Charts []Chart `json:"-" gorm:"foreignKey:DatasetID"`
}

// ChartType 图表类型
type ChartType string

const (
	ChartTypeCrossTable ChartType = "crossTable"
	ChartTypeBar        ChartType = "bar"
	ChartTypeLine       ChartType = "line"
	ChartTypePie        ChartType = "pie"
	ChartTypeIndicator  ChartType = "indicator"
	ChartTypeDualAxis   ChartType = "dualAxis"
)

// Chart 图表模型
type Chart struct {
	BaseModel
	WorkspaceID string    `json:"workspaceId" gorm:"column:workspace_id;type:uuid;index"`
	Name        string    `json:"name"`
	DatasetID   uuid.UUID `json:"datasetId"`
	Type        ChartType `json:"type"`
	Config      string    `json:"config" gorm:"type:jsonb;default:'{}'"`
	AuditFields
	Dataset Dataset `json:"-" gorm:"foreignKey:DatasetID"`
}

// DashboardLayoutItem 看板布局项
type DashboardLayoutItem struct {
	ChartID string `json:"chartId"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}

// Dashboard 看板模型
type Dashboard struct {
	BaseModel
	WorkspaceID string `json:"workspaceId" gorm:"column:workspace_id;type:uuid;index"`
	Name        string `json:"name"`
	Layout      string `json:"layout" gorm:"type:jsonb;default:'[]'"`
	Filters     string `json:"filters" gorm:"type:jsonb;default:'[]'"`
	SharedWith  string `json:"sharedWith" gorm:"type:jsonb;default:'[]'"`
	AuditFields
}

// Monitor 监控模型
type Monitor struct {
	BaseModel
	WorkspaceID      string `json:"workspaceId" gorm:"column:workspace_id;type:uuid;index"`
	Name             string `json:"name"`
	DatasetID        string `json:"datasetId" gorm:"column:dataset_id;type:uuid"`
	DimensionField   string `json:"dimensionField"`
	WhereClause      string `json:"whereClause"`
	TriggerAggFunc   string `json:"triggerAggFunc"`
	TriggerMetric    string `json:"triggerMetric"`
	TriggerOperator  string `json:"triggerOperator"`
	TriggerThreshold string `json:"triggerThreshold"`
	// 触发时间：JSON，如 {"frequency":"daily","time":"09:00","weekday":1,"day":1}
	TriggerSchedule string `json:"triggerSchedule" gorm:"type:jsonb;default:'{}'"`
	NotifyChannels  string `json:"notifyChannels" gorm:"type:jsonb;default:'[]'"`
	NotifyLarkUsers string `json:"notifyLarkUsers" gorm:"type:jsonb;default:'[]'"`
	WebhookURL      string `json:"webhookUrl"`
	WebhookSecret   string `json:"webhookSecret"`
	AuditFields
}

// MonitorRecord 监控执行记录
type MonitorRecord struct {
	BaseModel
	MonitorID     string  `json:"monitorId" gorm:"column:monitor_id;type:uuid;index"`
	CurrentValue  float64 `json:"currentValue"`
	Threshold     float64 `json:"threshold"`
	Operator      string  `json:"operator"`
	AggFunc       string  `json:"aggFunc"`
	Metric        string  `json:"metric"`
	Triggered     bool    `json:"triggered"`
	NotifySuccess bool    `json:"notifySuccess" gorm:"default:false"`
	NotifyErrors  string  `json:"notifyErrors" gorm:"type:jsonb;default:'[]'"`
	SQL           string  `json:"sql" gorm:"type:text"`
	ResultRows    string  `json:"resultRows" gorm:"type:text;default:'[]'"`
}

// QueryHistory SQL查询历史记录
type QueryHistory struct {
	BaseModel
	WorkspaceID    string `json:"workspaceId" gorm:"column:workspace_id;type:uuid;index"`
	DataSourceID   string `json:"dataSourceId" gorm:"column:data_source_id;type:uuid"`
	DataSourceName string `json:"dataSourceName" gorm:"column:data_source_name"`
	SQL            string `json:"sql" gorm:"type:text"`
	Status         string `json:"status"` // success | error
	Elapsed        *int64 `json:"elapsed"`
	RowCount       *int   `json:"rowCount"`
	ErrorMsg       string `json:"errorMsg" gorm:"type:text"`
}

// AuditLog 审计日志：记录关键读写行为（数据集查询、图表取数、看板查看、数据源变更等）。
// 身份沿用请求头解析出的用户，不引入新的身份机制。
type AuditLog struct {
	BaseModel
	WorkspaceID  string `json:"workspaceId" gorm:"column:workspace_id;type:uuid;index"`
	UserID       string `json:"userId" gorm:"column:user_id;index"`
	UserName     string `json:"userName" gorm:"column:user_name"`
	Action       string `json:"action" gorm:"index"`                            // 如 dataset.query / chart.query / dashboard.view / datasource.update
	ResourceType string `json:"resourceType" gorm:"column:resource_type;index"` // dataset / chart / dashboard / data-source
	ResourceID   string `json:"resourceId" gorm:"column:resource_id;index"`
	ResourceName string `json:"resourceName" gorm:"column:resource_name"`
	Status       string `json:"status"` // success | error
	Detail       string `json:"detail" gorm:"type:text"`
	ClientIP     string `json:"clientIp" gorm:"column:client_ip;size:64"`
}

// DashboardSubscription 看板订阅配置（首版：深链 + 关键指标摘要，走飞书通道推送）
type DashboardSubscription struct {
	BaseModel
	WorkspaceID string `json:"workspaceId" gorm:"column:workspace_id;type:uuid;index"`
	DashboardID string `json:"dashboardId" gorm:"column:dashboard_id;type:uuid;index"`
	Name        string `json:"name"`
	Enabled     bool   `json:"enabled" gorm:"not null"`
	// 推送频率：daily | weekly | monthly；触发时间为 Asia/Shanghai 时区的 "HH:mm"
	Frequency    string `json:"frequency"`
	ScheduleTime string `json:"scheduleTime" gorm:"column:schedule_time"`
	Weekday      *int   `json:"weekday"` // 0=周日…6=周六，仅 weekly 生效
	Day          *int   `json:"day"`     // 1-31，仅 monthly 生效
	// 接收人：JSON 数组，条目形如 {openId,name}，通过飞书私信推送
	Receivers string `json:"receivers" gorm:"type:jsonb;default:'[]'"`
	// 指标摘要：JSON 数组，条目形如 {chartId,label}，推送时汇总对应图表的首个数值列
	MetricSummary string     `json:"metricSummary" gorm:"column:metric_summary;type:jsonb;default:'[]'"`
	LastSentAt    *time.Time `json:"lastSentAt" gorm:"column:last_sent_at"`
	LastStatus    string     `json:"lastStatus" gorm:"column:last_status"`
	LastError     string     `json:"lastError" gorm:"column:last_error;type:text"`
	AuditFields
}

// BeforeCreate 创建前钩子，生成UUID
func (m *BaseModel) BeforeCreate(tx *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	return nil
}
