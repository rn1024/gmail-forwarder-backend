package middleware

import (
	"time"

	"gmail-forwarder-backend/internal/services"

	"github.com/gin-gonic/gin"
)

// MetricsMiddleware 监控指标中间件
func MetricsMiddleware(metricsService services.MetricsService) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		
		// 处理请求
		c.Next()
		
		// 记录指标
		duration := time.Since(start)
		statusCode := c.Writer.Status()
		method := c.Request.Method
		endpoint := c.FullPath()
		
		// 如果endpoint为空，使用URL路径
		if endpoint == "" {
			endpoint = c.Request.URL.Path
		}
		
		// 记录API请求指标
		metricsService.RecordAPIRequest(endpoint, method, statusCode, duration)
	}
}

// PrometheusMetricsMiddleware 为特定路由添加Prometheus指标记录
func PrometheusMetricsMiddleware(metricsService services.MetricsService) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 跳过metrics端点本身，避免循环记录
		if c.Request.URL.Path == "/metrics" {
			c.Next()
			return
		}
		
		start := time.Now()
		
		// 处理请求
		c.Next()
		
		// 记录指标
		duration := time.Since(start)
		statusCode := c.Writer.Status()
		method := c.Request.Method
		endpoint := c.FullPath()
		
		// 如果endpoint为空，使用URL路径
		if endpoint == "" {
			endpoint = c.Request.URL.Path
		}
		
		// 记录API请求指标
		metricsService.RecordAPIRequest(endpoint, method, statusCode, duration)
	}
}