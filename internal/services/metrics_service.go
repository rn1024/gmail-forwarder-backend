package services

import (
	"fmt"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// MetricsService 监控指标服务接口
type MetricsService interface {
	// 邮件转发指标
	RecordEmailForwarded(success bool, method string, duration time.Duration)
	RecordEmailParsed(success bool, keyword string)
	RecordEmailRouted(success bool, targetFound bool)
	
	// 系统指标
	RecordAPIRequest(endpoint string, method string, statusCode int, duration time.Duration)
	RecordCacheOperation(operation string, hit bool)
	
	// Gmail API配额指标
	RecordGmailAPIUsage(operation string, remaining int)
	RecordSMTPUsage(remaining int)
	
	// 获取注册器
	GetRegistry() *prometheus.Registry
}

// MetricsServiceImpl 监控指标服务实现
type MetricsServiceImpl struct {
	registry *prometheus.Registry
	
	// 邮件转发指标
	emailForwardedTotal *prometheus.CounterVec
	emailForwardDuration *prometheus.HistogramVec
	emailParsedTotal *prometheus.CounterVec
	emailRoutedTotal *prometheus.CounterVec
	
	// API请求指标
	apiRequestsTotal *prometheus.CounterVec
	apiRequestDuration *prometheus.HistogramVec
	
	// 缓存指标
	cacheOperationsTotal *prometheus.CounterVec
	
	// Gmail配额指标
	gmailAPIQuotaRemaining prometheus.Gauge
	smtpQuotaRemaining prometheus.Gauge
	gmailAPIUsageTotal *prometheus.CounterVec
}

// NewMetricsService 创建监控指标服务
func NewMetricsService() MetricsService {
	registry := prometheus.NewRegistry()
	
	// 邮件转发指标
	emailForwardedTotal := promauto.With(registry).NewCounterVec(
		prometheus.CounterOpts{
			Name: "email_forwarded_total",
			Help: "Total number of emails forwarded",
		},
		[]string{"success", "method"},
	)
	
	emailForwardDuration := promauto.With(registry).NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "email_forward_duration_seconds",
			Help: "Email forwarding duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method"},
	)
	
	emailParsedTotal := promauto.With(registry).NewCounterVec(
		prometheus.CounterOpts{
			Name: "email_parsed_total",
			Help: "Total number of emails parsed",
		},
		[]string{"success", "keyword_found"},
	)
	
	emailRoutedTotal := promauto.With(registry).NewCounterVec(
		prometheus.CounterOpts{
			Name: "email_routed_total",
			Help: "Total number of emails routed",
		},
		[]string{"success", "target_found"},
	)
	
	// API请求指标
	apiRequestsTotal := promauto.With(registry).NewCounterVec(
		prometheus.CounterOpts{
			Name: "api_requests_total",
			Help: "Total number of API requests",
		},
		[]string{"endpoint", "method", "status_code"},
	)
	
	apiRequestDuration := promauto.With(registry).NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "api_request_duration_seconds",
			Help: "API request duration in seconds",
			Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
		},
		[]string{"endpoint", "method"},
	)
	
	// 缓存指标
	cacheOperationsTotal := promauto.With(registry).NewCounterVec(
		prometheus.CounterOpts{
			Name: "cache_operations_total",
			Help: "Total number of cache operations",
		},
		[]string{"operation", "result"},
	)
	
	// Gmail配额指标
	gmailAPIQuotaRemaining := promauto.With(registry).NewGauge(
		prometheus.GaugeOpts{
			Name: "gmail_api_quota_remaining",
			Help: "Remaining Gmail API quota",
		},
	)
	
	smtpQuotaRemaining := promauto.With(registry).NewGauge(
		prometheus.GaugeOpts{
			Name: "smtp_quota_remaining",
			Help: "Remaining SMTP quota",
		},
	)
	
	gmailAPIUsageTotal := promauto.With(registry).NewCounterVec(
		prometheus.CounterOpts{
			Name: "gmail_api_usage_total",
			Help: "Total Gmail API usage",
		},
		[]string{"operation"},
	)
	
	return &MetricsServiceImpl{
		registry: registry,
		emailForwardedTotal: emailForwardedTotal,
		emailForwardDuration: emailForwardDuration,
		emailParsedTotal: emailParsedTotal,
		emailRoutedTotal: emailRoutedTotal,
		apiRequestsTotal: apiRequestsTotal,
		apiRequestDuration: apiRequestDuration,
		cacheOperationsTotal: cacheOperationsTotal,
		gmailAPIQuotaRemaining: gmailAPIQuotaRemaining,
		smtpQuotaRemaining: smtpQuotaRemaining,
		gmailAPIUsageTotal: gmailAPIUsageTotal,
	}
}

// RecordEmailForwarded 记录邮件转发指标
func (m *MetricsServiceImpl) RecordEmailForwarded(success bool, method string, duration time.Duration) {
	successStr := "false"
	if success {
		successStr = "true"
	}
	
	m.emailForwardedTotal.WithLabelValues(successStr, method).Inc()
	m.emailForwardDuration.WithLabelValues(method).Observe(duration.Seconds())
}

// RecordEmailParsed 记录邮件解析指标
func (m *MetricsServiceImpl) RecordEmailParsed(success bool, keyword string) {
	successStr := "false"
	keywordFound := "false"
	if success {
		successStr = "true"
	}
	if keyword != "" {
		keywordFound = "true"
	}
	
	m.emailParsedTotal.WithLabelValues(successStr, keywordFound).Inc()
}

// RecordEmailRouted 记录邮件路由指标
func (m *MetricsServiceImpl) RecordEmailRouted(success bool, targetFound bool) {
	successStr := "false"
	targetFoundStr := "false"
	if success {
		successStr = "true"
	}
	if targetFound {
		targetFoundStr = "true"
	}
	
	m.emailRoutedTotal.WithLabelValues(successStr, targetFoundStr).Inc()
}

// RecordAPIRequest 记录API请求指标
func (m *MetricsServiceImpl) RecordAPIRequest(endpoint string, method string, statusCode int, duration time.Duration) {
	statusCodeStr := fmt.Sprintf("%d", statusCode)
	m.apiRequestsTotal.WithLabelValues(endpoint, method, statusCodeStr).Inc()
	m.apiRequestDuration.WithLabelValues(endpoint, method).Observe(duration.Seconds())
}

// RecordCacheOperation 记录缓存操作指标
func (m *MetricsServiceImpl) RecordCacheOperation(operation string, hit bool) {
	result := "miss"
	if hit {
		result = "hit"
	}
	m.cacheOperationsTotal.WithLabelValues(operation, result).Inc()
}

// RecordGmailAPIUsage 记录Gmail API使用指标
func (m *MetricsServiceImpl) RecordGmailAPIUsage(operation string, remaining int) {
	m.gmailAPIUsageTotal.WithLabelValues(operation).Inc()
	m.gmailAPIQuotaRemaining.Set(float64(remaining))
}

// RecordSMTPUsage 记录SMTP使用指标
func (m *MetricsServiceImpl) RecordSMTPUsage(remaining int) {
	m.smtpQuotaRemaining.Set(float64(remaining))
}

// GetRegistry 获取Prometheus注册器
func (m *MetricsServiceImpl) GetRegistry() *prometheus.Registry {
	return m.registry
}