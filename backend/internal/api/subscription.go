package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"data-analysis-platform/internal/database"
	"data-analysis-platform/internal/models"

	"github.com/gin-gonic/gin"
)

// 看板订阅首版：按 frequency/scheduleTime 定时把「看板深链 + 关键指标摘要」
// 通过飞书私信推给接收人；不做图片/PDF。

const (
	maxSubscriptionReceivers = 50
	maxSubscriptionMetrics   = 20
)

var subscriptionTimeRegex = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// subscriptionReceiver 订阅接收人（飞书 open_id）
type subscriptionReceiver struct {
	OpenID string `json:"openId"`
	Name   string `json:"name"`
}

// subscriptionMetric 指标摘要条目：推送时汇总该图表结果集的第一个数值列
type subscriptionMetric struct {
	ChartID string `json:"chartId"`
	Label   string `json:"label"`
}

type subscriptionRequest struct {
	Name          string                 `json:"name"`
	Enabled       *bool                  `json:"enabled"`
	Frequency     string                 `json:"frequency"`
	ScheduleTime  string                 `json:"scheduleTime"`
	Weekday       *int                   `json:"weekday"`
	Day           *int                   `json:"day"`
	Receivers     []subscriptionReceiver `json:"receivers"`
	MetricSummary []subscriptionMetric   `json:"metricSummary"`
}

type normalizedSubscription struct {
	Name          string
	Enabled       bool
	Frequency     string
	ScheduleTime  string
	Weekday       *int
	Day           *int
	Receivers     string
	MetricSummary string
}

// dashboardChartIDSet 提取看板布局中的图表 ID 集合，用于校验指标摘要的归属
func dashboardChartIDSet(layout string) map[string]bool {
	ids := make(map[string]bool)
	var items []struct {
		ChartID string `json:"chartId"`
	}
	if err := json.Unmarshal([]byte(layout), &items); err != nil {
		return ids
	}
	for _, item := range items {
		if item.ChartID != "" {
			ids[item.ChartID] = true
		}
	}
	return ids
}

// normalizeSubscription 校验并归一化订阅配置
func normalizeSubscription(req subscriptionRequest, dashboard models.Dashboard, defaultEnabled bool) (*normalizedSubscription, error) {
	out := &normalizedSubscription{}

	out.Name = strings.TrimSpace(req.Name)
	if out.Name == "" {
		out.Name = dashboard.Name + " 订阅"
	}

	out.Enabled = defaultEnabled
	if req.Enabled != nil {
		out.Enabled = *req.Enabled
	}

	out.Frequency = strings.ToLower(strings.TrimSpace(req.Frequency))
	switch out.Frequency {
	case "daily", "weekly", "monthly":
	default:
		return nil, fmt.Errorf("不支持的推送频率: %s（仅支持 daily/weekly/monthly）", req.Frequency)
	}

	out.ScheduleTime = strings.TrimSpace(req.ScheduleTime)
	if out.ScheduleTime == "" {
		return nil, fmt.Errorf("请设置推送时间（HH:mm）")
	}
	if !subscriptionTimeRegex.MatchString(out.ScheduleTime) {
		return nil, fmt.Errorf("推送时间格式错误，应为 HH:mm")
	}

	switch out.Frequency {
	case "weekly":
		if req.Weekday == nil || *req.Weekday < 0 || *req.Weekday > 6 {
			return nil, fmt.Errorf("weekly 订阅需要 weekday（0-6）")
		}
		out.Weekday = req.Weekday
	case "monthly":
		if req.Day == nil || *req.Day < 1 || *req.Day > 31 {
			return nil, fmt.Errorf("monthly 订阅需要 day（1-31）")
		}
		out.Day = req.Day
	}

	// 接收人：去重、去空，至少一个
	receivers := make([]subscriptionReceiver, 0, len(req.Receivers))
	seenReceiver := make(map[string]bool)
	for _, r := range req.Receivers {
		openID := strings.TrimSpace(r.OpenID)
		if openID == "" || seenReceiver[openID] {
			continue
		}
		seenReceiver[openID] = true
		receivers = append(receivers, subscriptionReceiver{
			OpenID: openID,
			Name:   strings.TrimSpace(r.Name),
		})
	}
	if len(receivers) == 0 {
		return nil, fmt.Errorf("请至少配置一个接收人")
	}
	if len(receivers) > maxSubscriptionReceivers {
		return nil, fmt.Errorf("接收人数量不能超过 %d", maxSubscriptionReceivers)
	}
	receiversJSON, err := json.Marshal(receivers)
	if err != nil {
		return nil, fmt.Errorf("接收人序列化失败: %w", err)
	}
	out.Receivers = string(receiversJSON)

	// 指标摘要：图表必须属于该看板，按 chartId 去重
	allowedCharts := dashboardChartIDSet(dashboard.Layout)
	metrics := make([]subscriptionMetric, 0, len(req.MetricSummary))
	seenChart := make(map[string]bool)
	for _, m := range req.MetricSummary {
		chartID := strings.TrimSpace(m.ChartID)
		if chartID == "" || seenChart[chartID] {
			continue
		}
		if !allowedCharts[chartID] {
			return nil, fmt.Errorf("图表 %s 不属于该看板，无法加入指标摘要", chartID)
		}
		seenChart[chartID] = true
		label := strings.TrimSpace(m.Label)
		if len([]rune(label)) > 64 {
			return nil, fmt.Errorf("指标名称过长: %s", label)
		}
		metrics = append(metrics, subscriptionMetric{ChartID: chartID, Label: label})
	}
	if len(metrics) > maxSubscriptionMetrics {
		return nil, fmt.Errorf("指标摘要数量不能超过 %d", maxSubscriptionMetrics)
	}
	metricsJSON, err := json.Marshal(metrics)
	if err != nil {
		return nil, fmt.Errorf("指标摘要序列化失败: %w", err)
	}
	out.MetricSummary = string(metricsJSON)
	return out, nil
}

// subscriptionResponse 构建订阅响应（接收人/指标摘要以数组返回，方便前端直接使用）
func subscriptionResponse(sub models.DashboardSubscription) gin.H {
	receivers := make([]subscriptionReceiver, 0)
	if err := json.Unmarshal([]byte(sub.Receivers), &receivers); err != nil {
		receivers = make([]subscriptionReceiver, 0)
	}
	metrics := make([]subscriptionMetric, 0)
	if err := json.Unmarshal([]byte(sub.MetricSummary), &metrics); err != nil {
		metrics = make([]subscriptionMetric, 0)
	}
	return gin.H{
		"id":            sub.ID,
		"workspaceId":   sub.WorkspaceID,
		"dashboardId":   sub.DashboardID,
		"name":          sub.Name,
		"enabled":       sub.Enabled,
		"frequency":     sub.Frequency,
		"scheduleTime":  sub.ScheduleTime,
		"weekday":       sub.Weekday,
		"day":           sub.Day,
		"receivers":     receivers,
		"metricSummary": metrics,
		"lastSentAt":    sub.LastSentAt,
		"lastStatus":    sub.LastStatus,
		"lastError":     sub.LastError,
		"createdBy":     sub.CreatedBy,
		"createdByName": sub.CreatedByName,
		"updatedBy":     sub.UpdatedBy,
		"updatedByName": sub.UpdatedByName,
		"createdAt":     sub.CreatedAt,
		"updatedAt":     sub.UpdatedAt,
	}
}

// loadDashboardForSubscription 加载看板并做权限校验（订阅管理沿用看板创建人权限）
func loadDashboardForSubscription(c *gin.Context, dashboardID string) (*models.Dashboard, bool) {
	dashboardID = strings.TrimSpace(dashboardID)
	if _, err := parseUUID(dashboardID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "非法的看板 ID"})
		return nil, false
	}
	var dashboard models.Dashboard
	if err := database.DB.First(&dashboard, "id = ?", dashboardID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Dashboard not found"})
		return nil, false
	}
	return &dashboard, true
}

// subscriptionIDParam 校验路径中的订阅 ID
func subscriptionIDParam(c *gin.Context) (string, bool) {
	id := strings.TrimSpace(c.Param("subId"))
	if _, err := parseUUID(id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "非法的订阅 ID"})
		return "", false
	}
	return id, true
}

// ListDashboardSubscriptions 获取看板的订阅列表
func ListDashboardSubscriptions(c *gin.Context) {
	dashboard, ok := loadDashboardForSubscription(c, c.Param("id"))
	if !ok {
		return
	}
	if !canAccessDashboard(dashboard, GetCurrentUserID(c), GetCurrentUserName(c)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权限访问此看板"})
		return
	}

	subs := make([]models.DashboardSubscription, 0)
	if err := database.DB.Where("dashboard_id = ?", dashboard.ID).
		Order("created_at ASC").Find(&subs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	items := make([]gin.H, 0, len(subs))
	for _, sub := range subs {
		items = append(items, subscriptionResponse(sub))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

// CreateDashboardSubscription 创建看板订阅
func CreateDashboardSubscription(c *gin.Context) {
	dashboard, ok := loadDashboardForSubscription(c, c.Param("id"))
	if !ok {
		return
	}
	if !canModify(dashboard.CreatedBy, c) {
		abortForbidden(c, "只有看板创建人才能创建订阅")
		return
	}

	var req subscriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	normalized, err := normalizeSubscription(req, *dashboard, true)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	sub := models.DashboardSubscription{
		WorkspaceID:   dashboard.WorkspaceID,
		DashboardID:   dashboard.ID.String(),
		Name:          normalized.Name,
		Enabled:       normalized.Enabled,
		Frequency:     normalized.Frequency,
		ScheduleTime:  normalized.ScheduleTime,
		Weekday:       normalized.Weekday,
		Day:           normalized.Day,
		Receivers:     normalized.Receivers,
		MetricSummary: normalized.MetricSummary,
	}
	setCreator(c, &sub.AuditFields)

	if err := database.DB.Create(&sub).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, subscriptionResponse(sub))
}

// UpdateDashboardSubscription 更新看板订阅
func UpdateDashboardSubscription(c *gin.Context) {
	dashboard, ok := loadDashboardForSubscription(c, c.Param("id"))
	if !ok {
		return
	}
	if !canModify(dashboard.CreatedBy, c) {
		abortForbidden(c, "只有看板创建人才能修改订阅")
		return
	}

	var sub models.DashboardSubscription
	subID, ok := subscriptionIDParam(c)
	if !ok {
		return
	}
	if err := database.DB.First(&sub, "id = ? AND dashboard_id = ?", subID, dashboard.ID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "订阅不存在"})
		return
	}

	var req subscriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	normalized, err := normalizeSubscription(req, *dashboard, sub.Enabled)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	sub.Name = normalized.Name
	sub.Enabled = normalized.Enabled
	sub.Frequency = normalized.Frequency
	sub.ScheduleTime = normalized.ScheduleTime
	sub.Weekday = normalized.Weekday
	sub.Day = normalized.Day
	sub.Receivers = normalized.Receivers
	sub.MetricSummary = normalized.MetricSummary
	setUpdater(c, &sub.AuditFields)

	if err := database.DB.Save(&sub).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, subscriptionResponse(sub))
}

// DeleteDashboardSubscription 删除看板订阅
func DeleteDashboardSubscription(c *gin.Context) {
	dashboard, ok := loadDashboardForSubscription(c, c.Param("id"))
	if !ok {
		return
	}
	if !canModify(dashboard.CreatedBy, c) {
		abortForbidden(c, "只有看板创建人才能删除订阅")
		return
	}
	subID, ok := subscriptionIDParam(c)
	if !ok {
		return
	}
	if err := database.DB.Delete(&models.DashboardSubscription{},
		"id = ? AND dashboard_id = ?", subID, dashboard.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// TriggerDashboardSubscription 立即发送一次订阅，用于配置后验证
func TriggerDashboardSubscription(c *gin.Context) {
	dashboard, ok := loadDashboardForSubscription(c, c.Param("id"))
	if !ok {
		return
	}
	if !canModify(dashboard.CreatedBy, c) {
		abortForbidden(c, "只有看板创建人才能触发订阅")
		return
	}

	subID, ok := subscriptionIDParam(c)
	if !ok {
		return
	}
	var sub models.DashboardSubscription
	if err := database.DB.First(&sub, "id = ? AND dashboard_id = ?", subID, dashboard.ID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "订阅不存在"})
		return
	}

	result := deliverDashboardSubscription(sub)
	c.JSON(http.StatusOK, gin.H{
		"success":      len(result.NotifyErrors) == 0,
		"title":        result.Title,
		"lines":        result.Lines,
		"notifyErrors": result.NotifyErrors,
	})
}

// subscriptionSendResult 单次推送结果
type subscriptionSendResult struct {
	Title        string   `json:"title"`
	Lines        []string `json:"lines"`
	NotifyErrors []string `json:"notifyErrors"`
}

// updateSubscriptionSendState 回写最近一次推送状态
func updateSubscriptionSendState(id string, notifyErrors []string) {
	status := "success"
	errText := ""
	if len(notifyErrors) > 0 {
		status = "failed"
		errText = strings.Join(notifyErrors, "; ")
	}
	if err := database.DB.Model(&models.DashboardSubscription{}).Where("id = ?", id).
		Updates(map[string]interface{}{
			"last_sent_at": time.Now(),
			"last_status":  status,
			"last_error":   errText,
		}).Error; err != nil {
		log.Printf("[dashboard-subscription] failed to update send state for %s: %v", id, err)
	}
}

// dashboardDeepLink 生成看板深链，基地址取 INSIGHT_PUBLIC_BASE_URL
func dashboardDeepLink(dashboardID string) string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("INSIGHT_PUBLIC_BASE_URL")), "/")
	if base == "" {
		base = "http://localhost:3000"
	}
	return base + "/dashboards/" + dashboardID
}

// toFloatValue 将驱动返回的数值转换为 float64
func toFloatValue(v interface{}) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case float32:
		return float64(val), true
	case int64:
		return float64(val), true
	case int32:
		return float64(val), true
	case int:
		return float64(val), true
	case []byte:
		f, err := strconv.ParseFloat(string(val), 64)
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(val, 64)
		return f, err == nil
	}
	return 0, false
}

// formatMetricValue 指标数值格式化：整数不带小数，其余保留两位
func formatMetricValue(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "-"
	}
	if math.Abs(v-math.Round(v)) < 1e-9 {
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

// computeChartMetricSummary 执行图表查询并对结果集第一个数值列求和。
// 聚合类图表结果行数很少，这里取"合计"作为该图表的指标摘要值。
func computeChartMetricSummary(chart models.Chart) (string, string, error) {
	var dataset models.Dataset
	if err := database.DB.First(&dataset, "id = ?", chart.DatasetID).Error; err != nil {
		return "", "", fmt.Errorf("数据集不存在")
	}

	calcExprs := extractCalcFieldExprs(dataset.FieldsConfig)
	var baseSQL string
	var db *sql.DB
	if dataset.Type == models.DatasetTypeExtract {
		if database.ClickHouseDB == nil {
			return "", "", fmt.Errorf("ClickHouse 未连接")
		}
		if dataset.ExtractStatus != models.ExtractStatusSuccess {
			return "", "", fmt.Errorf("数据尚未抽取成功")
		}
		baseSQL = fmt.Sprintf("SELECT * FROM ds_%s", strings.ReplaceAll(dataset.ID.String(), "-", "_"))
		db = database.ClickHouseDB
	} else {
		var dataSource models.DataSource
		if err := database.DB.First(&dataSource, "id = ?", dataset.DataSourceID).Error; err != nil {
			return "", "", fmt.Errorf("数据源不存在")
		}
		conn, err := connectToDataSource(dataSource)
		if err != nil {
			return "", "", fmt.Errorf("连接数据源失败")
		}
		defer conn.Close()
		baseSQL = dataset.SQL
		db = conn
	}

	querySQL, err := buildChartSQL(chart.Config, string(chart.Type), baseSQL, nil, calcExprs, nil, nil)
	if err != nil {
		return "", "", fmt.Errorf("构建SQL失败")
	}

	ctx, cancel := context.WithTimeout(context.Background(), chartQueryTimeout)
	defer cancel()
	rows, err := queryWithTimeout(ctx, db, querySQL)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", "", fmt.Errorf("查询超时")
		}
		return "", "", fmt.Errorf("执行SQL失败")
	}
	defer rows.Close()

	colTypes, err := rows.ColumnTypes()
	if err != nil {
		return "", "", fmt.Errorf("获取列信息失败")
	}
	ptrs := make([]interface{}, len(colTypes))
	for i := range ptrs {
		ptrs[i] = new(interface{})
	}

	// 优先取图表配置里的度量列（按其别名匹配），避免误把数值型维度当成指标
	numericIdx := -1
	preferred := chartMeasureAliases(chart.Config, string(chart.Type))
	if len(preferred) > 0 {
		wanted := make(map[string]bool, len(preferred))
		for _, alias := range preferred {
			wanted[alias] = true
		}
		for i, ct := range colTypes {
			if wanted[ct.Name()] {
				numericIdx = i
				break
			}
		}
	}

	var sum float64
	count := 0
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return "", "", fmt.Errorf("解析查询结果失败")
		}
		if numericIdx < 0 {
			for i := range ptrs {
				if _, ok := toFloatValue(*(ptrs[i].(*interface{}))); ok {
					numericIdx = i
					break
				}
			}
		}
		if numericIdx < 0 {
			continue
		}
		if f, ok := toFloatValue(*(ptrs[numericIdx].(*interface{}))); ok {
			sum += f
			count++
		}
	}
	if err := rows.Err(); err != nil {
		return "", "", fmt.Errorf("读取查询结果失败")
	}
	if numericIdx < 0 || count == 0 {
		return "", "", fmt.Errorf("没有可汇总的数值列")
	}
	return colTypes[numericIdx].Name(), formatMetricValue(sum), nil
}

// deliverDashboardSubscription 组装并发送一次订阅（深链 + 指标摘要），返回推送明细
func deliverDashboardSubscription(sub models.DashboardSubscription) subscriptionSendResult {
	result := subscriptionSendResult{}

	var dashboard models.Dashboard
	if err := database.DB.First(&dashboard, "id = ?", sub.DashboardID).Error; err != nil {
		result.NotifyErrors = append(result.NotifyErrors, "看板不存在")
		updateSubscriptionSendState(sub.ID.String(), result.NotifyErrors)
		return result
	}

	result.Title = fmt.Sprintf("📊 看板订阅：%s", dashboard.Name)
	lines := make([]string, 0, 8)
	lines = append(lines, dashboard.Name)
	lines = append(lines, "查看看板："+dashboardDeepLink(dashboard.ID.String()))

	var metrics []subscriptionMetric
	if err := json.Unmarshal([]byte(sub.MetricSummary), &metrics); err != nil {
		metrics = nil
	}
	for _, m := range metrics {
		var chart models.Chart
		if err := database.DB.First(&chart, "id = ?", m.ChartID).Error; err != nil {
			lines = append(lines, fmt.Sprintf("%s：取数失败（图表不存在）", subscriptionMetricLabel(m)))
			continue
		}
		column, value, err := computeChartMetricSummary(chart)
		if err != nil {
			lines = append(lines, fmt.Sprintf("%s：取数失败（%s）", subscriptionMetricLabel(m), err.Error()))
			continue
		}
		lines = append(lines, fmt.Sprintf("%s · %s：%s", subscriptionMetricLabel(m), column, value))
	}
	if len(metrics) == 0 {
		lines = append(lines, "（未配置指标摘要，仅推送看板深链）")
	}
	result.Lines = lines

	var receivers []subscriptionReceiver
	if err := json.Unmarshal([]byte(sub.Receivers), &receivers); err != nil {
		receivers = nil
	}
	if len(receivers) == 0 {
		result.NotifyErrors = append(result.NotifyErrors, "未配置接收人")
	} else {
		content := strings.Join(lines, "\n")
		for _, r := range receivers {
			if err := SendLarkDirectMessage(r.OpenID, result.Title, content); err != nil {
				result.NotifyErrors = append(result.NotifyErrors,
					fmt.Sprintf("lark_user(%s): %s", r.Name, err.Error()))
			}
		}
	}

	updateSubscriptionSendState(sub.ID.String(), result.NotifyErrors)
	log.Printf("[dashboard-subscription] subscription %s sent to %d receiver(s), errors=%d",
		sub.ID, len(receivers), len(result.NotifyErrors))
	return result
}

// chartMeasureAliases 按图表类型提取度量字段的结果列别名（与 buildChartSQL 的别名规则保持一致）
func chartMeasureAliases(configJSON, chartType string) []string {
	var config struct {
		MeasureFields   []fieldConfig `json:"measureFields"`
		YAxisFields     []fieldConfig `json:"yAxisFields"`
		Y2AxisFields    []fieldConfig `json:"y2AxisFields"`
		IndicatorFields []fieldConfig `json:"indicatorFields"`
	}
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
		return nil
	}

	var fields []fieldConfig
	switch chartType {
	case "crossTable", "pie":
		fields = config.MeasureFields
	case "bar", "line":
		fields = config.YAxisFields
	case "dualAxis":
		fields = append(append([]fieldConfig{}, config.YAxisFields...), config.Y2AxisFields...)
	case "indicator":
		fields = config.IndicatorFields
	}

	aliases := make([]string, 0, len(fields))
	for _, f := range fields {
		if f.IsCalculated && f.Expression != "" {
			aliases = append(aliases, sanitizeAlias(f.OriginalName))
			continue
		}
		aggLabel := "count"
		if f.Config != nil && f.Config.Aggregation != "" {
			aggLabel = chineseAggToAlias(f.Config.Aggregation)
		}
		if aggLabel == "count_distinct" {
			aliases = append(aliases, sanitizeAlias(f.OriginalName+"_count_distinct"))
			continue
		}
		aliases = append(aliases, sanitizeAlias(f.OriginalName+"_"+aggLabel))
	}
	return aliases
}

// subscriptionMetricLabel 指标展示名：优先订阅里配置的名称，其次图表名
func subscriptionMetricLabel(m subscriptionMetric) string {
	if strings.TrimSpace(m.Label) != "" {
		return strings.TrimSpace(m.Label)
	}
	var chart models.Chart
	if err := database.DB.First(&chart, "id = ?", m.ChartID).Error; err == nil && chart.Name != "" {
		return chart.Name
	}
	return "指标"
}

// StartDashboardSubscriptionScheduler 每分钟检查一次，触发到点的看板订阅推送
func StartDashboardSubscriptionScheduler() {
	go func() {
		for {
			now := time.Now()
			next := now.Truncate(time.Minute).Add(time.Minute)
			time.Sleep(time.Until(next))

			func() {
				defer func() {
					if r := recover(); r != nil {
						log.Printf("[dashboard-subscription] scheduler panic recovered: %v", r)
					}
				}()
				runScheduledDashboardSubscriptions()
			}()
		}
	}()
}

func runScheduledDashboardSubscriptions() {
	var subs []models.DashboardSubscription
	if err := database.DB.Where("enabled = ?", true).Find(&subs).Error; err != nil {
		log.Printf("[dashboard-subscription] failed to query subscriptions: %v", err)
		return
	}
	if len(subs) == 0 {
		return
	}

	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	currentTime := fmt.Sprintf("%02d:%02d", now.Hour(), now.Minute())
	currentWeekday := int(now.Weekday())
	currentDay := now.Day()

	for _, s := range subs {
		if s.ScheduleTime != currentTime {
			continue
		}
		switch s.Frequency {
		case "daily":
			// 每天到点推送
		case "weekly":
			if s.Weekday == nil || *s.Weekday != currentWeekday {
				continue
			}
		case "monthly":
			if s.Day == nil || *s.Day != currentDay {
				continue
			}
		default:
			continue
		}

		sub := s
		go func() {
			deliverDashboardSubscription(sub)
		}()
	}
}
