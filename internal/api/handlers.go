package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"gmail-forwarder-backend/internal/models"
	"gmail-forwarder-backend/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Handlers API处理器
type Handlers struct {
	services *services.Services
}

// NewHandlers 创建API处理器
func NewHandlers(services *services.Services) *Handlers {
	return &Handlers{
		services: services,
	}
}

// HealthCheck 健康检查
// @Summary 健康检查
// @Description 检查服务器状态
// @Tags 系统
// @Accept json
// @Produce json
// @Success 200 {object} map[string]interface{} "健康状态"
// @Router /health [get]
func (h *Handlers) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
		"message": "Gmail Forwarder API is running",
	})
}

// Login 用户登录
// @Summary 用户登录
// @Description 生成OAuth2认证URL
// @Tags 认证
// @Accept json
// @Produce json
// @Success 200 {object} map[string]interface{} "OAuth2认证URL"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /auth/login [post]
func (h *Handlers) Login(c *gin.Context) {
	// 生成OAuth2状态参数
	state, err := h.services.Auth.GenerateState()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to generate state",
		})
		return
	}

	// 获取Google OAuth2认证URL
	authURL := h.services.Auth.GetGoogleAuthURL(state)

	// 在实际应用中，应该将state存储在session或缓存中
	// 这里简化处理，直接返回
	c.JSON(http.StatusOK, gin.H{
		"auth_url": authURL,
		"state":    state,
	})
}

// LoginCallback OAuth2回调处理
func (h *Handlers) LoginCallback(c *gin.Context) {
	code := c.Query("code")
	state := c.Query("state")

	if code == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Authorization code is required",
		})
		return
	}

	// 在实际应用中，应该验证state参数
	// 这里简化处理
	_ = state

	// 处理OAuth2回调
	user, err := h.services.Auth.HandleGoogleCallback(c.Request.Context(), code)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to handle OAuth callback",
			"details": err.Error(),
		})
		return
	}

	// 生成JWT令牌
	token, err := h.services.Auth.GenerateToken(user.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to generate token",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token": token,
		"user": gin.H{
			"id":    user.ID,
			"email": user.Email,
			"name":  user.Name,
		},
	})
}

// Logout 用户登出
func (h *Handlers) Logout(c *gin.Context) {
	// JWT是无状态的，登出主要是客户端删除令牌
	// 服务端可以维护黑名单，但这里简化处理
	c.JSON(http.StatusOK, gin.H{
		"message": "Logged out successfully",
	})
}

// RefreshToken 刷新令牌
func (h *Handlers) RefreshToken(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request body",
			"details": err.Error(),
		})
		return
	}

	// 刷新令牌
	newToken, err := h.services.Auth.RefreshToken(req.RefreshToken)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Failed to refresh token",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token": newToken,
	})
}

// GetProfile 获取用户资料
func (h *Handlers) GetProfile(c *gin.Context) {
	userID := getUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	user, err := h.services.User.GetUser(userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "User not found",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user": gin.H{
			"id":         user.ID,
			"email":      user.Email,
			"name":       user.Name,
			"is_active":  user.IsActive,
			"created_at": user.CreatedAt,
			"updated_at": user.UpdatedAt,
		},
	})
}

// UpdateProfile 更新用户资料
func (h *Handlers) UpdateProfile(c *gin.Context) {
	userID := getUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	var req struct {
		Name string `json:"name"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request body",
			"details": err.Error(),
		})
		return
	}

	updates := make(map[string]interface{})
	if req.Name != "" {
		updates["name"] = req.Name
	}

	if len(updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "No valid fields to update",
		})
		return
	}

	err := h.services.User.UpdateUser(userID, updates)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to update profile",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Profile updated successfully",
	})
}

// CreateForwardTarget 创建转发目标
// @Summary 创建转发目标
// @Description 为用户创建新的邮件转发目标
// @Tags 转发目标
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param target body models.ForwardTarget true "转发目标信息"
// @Success 201 {object} models.ForwardTarget "创建成功"
// @Failure 400 {object} map[string]interface{} "请求参数错误"
// @Failure 401 {object} map[string]interface{} "未授权"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /targets [post]
func (h *Handlers) CreateForwardTarget(c *gin.Context) {
	userID := getUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	var req struct {
		Keyword     string `json:"keyword" binding:"required"`
		TargetEmail string `json:"target_email" binding:"required,email"`
		Description string `json:"description"`
		Priority    int    `json:"priority"`
		IsActive    *bool  `json:"is_active"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request body",
			"details": err.Error(),
		})
		return
	}

	// 设置默认值
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	target := &models.ForwardTarget{
		UserID:      userID,
		Keyword:     req.Keyword,
		TargetEmail: req.TargetEmail,
		Description: req.Description,
		Priority:    req.Priority,
		IsActive:    isActive,
	}

	err := h.services.User.CreateForwardTarget(userID, target)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to create forward target",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Forward target created successfully",
		"target":  target,
	})
}

// GetForwardTargets 获取转发目标列表
func (h *Handlers) GetForwardTargets(c *gin.Context) {
	userID := getUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	// 解析查询参数
	activeOnly := c.Query("active_only") == "true"

	targets, err := h.services.User.GetForwardTargets(userID, activeOnly)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get forward targets",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"targets": targets,
		"count":   len(targets),
	})
}

// GetForwardTarget 获取单个转发目标
func (h *Handlers) GetForwardTarget(c *gin.Context) {
	userID := getUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	targetID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid target ID",
		})
		return
	}

	target, err := h.services.User.GetForwardTarget(userID, uint(targetID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Forward target not found",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"target": target,
	})
}

// UpdateForwardTarget 更新转发目标
func (h *Handlers) UpdateForwardTarget(c *gin.Context) {
	userID := getUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	targetID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid target ID",
		})
		return
	}

	var req struct {
		Keyword     *string `json:"keyword"`
		TargetEmail *string `json:"target_email"`
		Description *string `json:"description"`
		Priority    *int    `json:"priority"`
		IsActive    *bool   `json:"is_active"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request body",
			"details": err.Error(),
		})
		return
	}

	updates := make(map[string]interface{})
	if req.Keyword != nil {
		updates["keyword"] = *req.Keyword
	}
	if req.TargetEmail != nil {
		updates["target_email"] = *req.TargetEmail
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Priority != nil {
		updates["priority"] = *req.Priority
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}

	if len(updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "No valid fields to update",
		})
		return
	}

	err = h.services.User.UpdateForwardTarget(userID, uint(targetID), updates)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to update forward target",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Forward target updated successfully",
	})
}

// DeleteForwardTarget 删除转发目标
func (h *Handlers) DeleteForwardTarget(c *gin.Context) {
	userID := getUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	targetID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid target ID",
		})
		return
	}

	err = h.services.User.DeleteForwardTarget(userID, uint(targetID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to delete forward target",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Forward target deleted successfully",
	})
}

// GetEmailLogs 获取邮件日志
func (h *Handlers) GetEmailLogs(c *gin.Context) {
	userID := getUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	// 解析查询参数
	limit := 20
	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}

	offset := 0
	if o := c.Query("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	status := c.Query("status")

	logs, total, err := h.services.User.GetEmailLogs(userID, limit, offset, status)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get email logs",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"logs":   logs,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// GetEmailStats 获取邮件统计
func (h *Handlers) GetEmailStats(c *gin.Context) {
	userID := getUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	stats, err := h.services.User.GetEmailLogStats(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get email stats",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"stats": stats,
	})
}

// ProcessEmails 手动触发邮件处理
func (h *Handlers) ProcessEmails(c *gin.Context) {
	userID := getUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	// 异步处理邮件
	go func() {
		if err := h.services.Email.ProcessEmails(c.Request.Context(), userID); err != nil {
			// 记录错误日志
			// TODO: 使用结构化日志
		}
	}()

	c.JSON(http.StatusAccepted, gin.H{
		"message": "Email processing started",
	})
}

// GetSystemConfigs 获取系统配置
func (h *Handlers) GetSystemConfigs(c *gin.Context) {
	// 这里可以添加管理员权限检查
	configs, err := h.services.SystemConfig.GetAllConfigs()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to get system configs",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"configs": configs,
	})
}

// UpdateSystemConfig 更新系统配置
func (h *Handlers) UpdateSystemConfig(c *gin.Context) {
	// 这里可以添加管理员权限检查
	key := c.Param("key")
	if key == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Config key is required",
		})
		return
	}

	var req struct {
		Value       string `json:"value" binding:"required"`
		Description string `json:"description"`
		DataType    string `json:"data_type"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request body",
			"details": err.Error(),
		})
		return
	}

	// 设置默认数据类型
	if req.DataType == "" {
		req.DataType = "string"
	}

	err := h.services.SystemConfig.SetConfig(key, req.Value, req.Description, req.DataType)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to update system config",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "System config updated successfully",
	})
}

// getUserID 从上下文中获取用户ID (测试模式下提供默认值)
func getUserID(c *gin.Context) uint {
	if userID, exists := c.Get("user_id"); exists {
		if id, ok := userID.(uint); ok {
			return id
		}
	}
	// 测试模式：如果无法获取userID，返回默认值1
	return 1
}

// ParseSubject 解析邮件主题
func (h *Handlers) ParseSubject(c *gin.Context) {
	var req struct {
		Subject string `json:"subject" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request body",
			"details": err.Error(),
		})
		return
	}

	result := h.services.Parser.ParseSubject(req.Subject)

	c.JSON(http.StatusOK, gin.H{
		"result": result,
	})
}

// RouteEmail 路由邮件
func (h *Handlers) RouteEmail(c *gin.Context) {
	userID := getUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	var req struct {
		Keyword string `json:"keyword" binding:"required"`
		Target  string `json:"target"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request body",
			"details": err.Error(),
		})
		return
	}

	result, err := h.services.Router.RouteEmail(c.Request.Context(), userID, req.Keyword, req.Target)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to route email",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"result": result,
	})
}

// GetRouterStats 获取路由统计
func (h *Handlers) GetRouterStats(c *gin.Context) {
	stats := h.services.Router.GetCacheStats()

	c.JSON(http.StatusOK, gin.H{
		"stats": stats,
	})
}

// InvalidateRouterCache 清除路由缓存
func (h *Handlers) InvalidateRouterCache(c *gin.Context) {
	userID := getUserID(c)
	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User not authenticated",
		})
		return
	}

	err := h.services.Router.InvalidateUserCache(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to invalidate cache",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Cache invalidated successfully",
	})
}

// GetSystemStatus 获取系统状态
func (h *Handlers) GetSystemStatus(c *gin.Context) {
	// 获取路由缓存统计
	routerStats := h.services.Router.GetCacheStats()
	
	// 获取系统配置
	configs, _ := h.services.SystemConfig.GetAllConfigs()
	
	// 构建状态响应
	status := gin.H{
		"status": "healthy",
		"timestamp": time.Now().Unix(),
		"router": gin.H{
			"cache_stats": routerStats,
		},
		"configs": configs,
	}

	c.JSON(http.StatusOK, status)
}

// GetMetrics 获取Prometheus指标
// @Summary Get Prometheus metrics
// @Description Get system metrics in Prometheus format
// @Tags monitoring
// @Produce text/plain
// @Success 200 {string} string "Prometheus metrics"
// @Router /metrics [get]
func (h *Handlers) GetMetrics(c *gin.Context) {
	// 使用Prometheus HTTP处理器
	registry := h.services.Metrics.GetRegistry()
	handler := promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
	handler.ServeHTTP(c.Writer, c.Request)
}

// validateEmail 验证邮箱格式
func validateEmail(email string) bool {
	return strings.Contains(email, "@") && len(email) > 3
}