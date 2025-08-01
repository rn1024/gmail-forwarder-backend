package api

import (
	"gmail-forwarder-backend/internal/middleware"
	"gmail-forwarder-backend/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

// Router API路由器
type Router struct {
	services   *services.Services
	handlers   *Handlers
	middleware *AuthMiddleware
}

// NewRouter 创建新的路由器
func NewRouter(services *services.Services) *Router {
	return &Router{
		services:   services,
		handlers:   NewHandlers(services),
		middleware: NewAuthMiddleware(services.Auth),
	}
}

// SetupRoutes 设置路由
func (r *Router) SetupRoutes(engine *gin.Engine) {
	// 添加中间件
	engine.Use(CORSMiddleware())
	engine.Use(RequestLogger())
	engine.Use(ErrorHandler())
	engine.Use(middleware.PrometheusMetricsMiddleware(r.services.Metrics))

	// 健康检查
	engine.GET("/health", r.handlers.HealthCheck)

	// API v1 路由组
	v1 := engine.Group("/api/v1")
	{
		// 认证相关（无需认证）
		auth := v1.Group("/auth")
		{
			auth.POST("/login", r.handlers.Login)
			auth.GET("/callback", r.handlers.LoginCallback)
			auth.POST("/logout", r.handlers.Logout)
			auth.POST("/refresh", r.handlers.RefreshToken)
		}

		// 需要认证的路由 (测试阶段暂时注释掉认证中间件)
		protected := v1.Group("")
		// protected.Use(r.middleware.RequireAuth())
		{
			// 用户相关
			users := protected.Group("/users")
			{
				users.GET("/profile", r.handlers.GetProfile)
				users.PUT("/profile", r.handlers.UpdateProfile)
			}

			// 转发目标管理
			targets := protected.Group("/targets")
			{
				targets.GET("", r.handlers.GetForwardTargets)
				targets.POST("", r.handlers.CreateForwardTarget)
				targets.GET("/:id", r.handlers.GetForwardTarget)
				targets.PUT("/:id", r.handlers.UpdateForwardTarget)
				targets.DELETE("/:id", r.handlers.DeleteForwardTarget)
			}

			// 邮件日志
			logs := protected.Group("/logs")
			{
				logs.GET("/emails", r.handlers.GetEmailLogs)
				logs.GET("/stats", r.handlers.GetEmailStats)
			}

			// 邮件处理
			emails := protected.Group("/emails")
			{
				emails.POST("/process", r.handlers.ProcessEmails)
			}

			// 系统配置
			config := protected.Group("/config")
			{
				config.GET("", r.handlers.GetSystemConfigs)
				config.PUT("/:key", r.handlers.UpdateSystemConfig)
			}

			// 解析器功能
			parser := protected.Group("/parser")
			{
				parser.POST("/subject", r.handlers.ParseSubject)
			}

			// 路由功能
			router := protected.Group("/router")
			{
				router.POST("/email", r.handlers.RouteEmail)
				router.GET("/stats", r.handlers.GetRouterStats)
				router.DELETE("/cache", r.handlers.InvalidateRouterCache)
			}
		}

		// 系统状态和监控（无需认证）
	v1.GET("/status", r.handlers.GetSystemStatus)
	v1.GET("/metrics", r.handlers.GetMetrics)
	}

	// Swagger 文档
	engine.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
}