package api

import (
	"log"
	"net/http"
	"strconv"
	"time"

	"data-analysis-platform/internal/database"
	"data-analysis-platform/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 审计行为状态
const (
	AuditStatusSuccess = "success"
	AuditStatusError   = "error"
)

// RegisterAuditLogRoutes 注册审计日志路由
func RegisterAuditLogRoutes(rg *gin.RouterGroup) {
	rg.GET("/audit-logs", ListAuditLogs)
}

// recordAudit 异步写入一条审计日志，失败只记日志、不影响主流程。
// 身份沿用请求头解析出的用户（X-User-Id / X-User-Name），不改变现有身份机制。
func recordAudit(c *gin.Context, action, resourceType, resourceID, resourceName, status, detail string) {
	if c == nil || database.DB == nil {
		return
	}
	entry := models.AuditLog{
		WorkspaceID:  GetWorkspaceID(c),
		UserID:       GetCurrentUserID(c),
		UserName:     GetCurrentUserName(c),
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		ResourceName: resourceName,
		Status:       status,
		Detail:       detail,
		ClientIP:     c.ClientIP(),
	}
	go func() {
		if err := database.DB.Create(&entry).Error; err != nil {
			log.Printf("[audit] failed to write audit log (action=%s resource=%s/%s): %v",
				entry.Action, entry.ResourceType, entry.ResourceID, err)
		}
	}()
}

// auditStatusFromHTTP 将响应状态码归一为审计状态
func auditStatusFromHTTP(statusCode int) string {
	if statusCode >= 200 && statusCode < 400 {
		return AuditStatusSuccess
	}
	return AuditStatusError
}

// parseAuditTime 解析审计查询的时间参数，兼容 RFC3339 与 YYYY-MM-DD
func parseAuditTime(raw string) (*time.Time, bool) {
	if raw == "" {
		return nil, false
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return &t, true
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return &t, true
	}
	return nil, false
}

// ListAuditLogs 最小可用的审计日志查询接口，支持按行为/资源/用户/状态/时间段过滤与分页。
func ListAuditLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}

	// 每次构造独立查询，避免 Count 与 Find 复用同一条链
	baseQuery := func() *gorm.DB {
		q := database.DB.Model(&models.AuditLog{})
		if ws := GetWorkspaceID(c); ws != "" {
			q = q.Where("workspace_id = ?", ws)
		}
		if v := c.Query("action"); v != "" {
			q = q.Where("action = ?", v)
		}
		if v := c.Query("resourceType"); v != "" {
			q = q.Where("resource_type = ?", v)
		}
		if v := c.Query("resourceId"); v != "" {
			q = q.Where("resource_id = ?", v)
		}
		if v := c.Query("userId"); v != "" {
			q = q.Where("user_id = ?", v)
		}
		if v := c.Query("status"); v != "" {
			q = q.Where("status = ?", v)
		}
		if t, ok := parseAuditTime(c.Query("startTime")); ok {
			q = q.Where("created_at >= ?", *t)
		}
		if t, ok := parseAuditTime(c.Query("endTime")); ok {
			// 只给日期时按当天结束处理
			end := *t
			if len(c.Query("endTime")) == len("2006-01-02") {
				end = end.Add(24*time.Hour - time.Nanosecond)
			}
			q = q.Where("created_at <= ?", end)
		}
		return q
	}

	var total int64
	if err := baseQuery().Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	items := make([]models.AuditLog, 0)
	if err := baseQuery().Order("created_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"items":    items,
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
	})
}
