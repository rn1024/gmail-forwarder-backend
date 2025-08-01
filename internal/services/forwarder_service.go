package services

import (
	"context"
	"encoding/base64"
	"fmt"
	"gmail-forwarder-backend/internal/config"
	"gmail-forwarder-backend/internal/models"
	"net/smtp"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
	"gorm.io/gorm"
)

// ForwardMethod 转发方式
type ForwardMethod string

const (
	ForwardMethodGmailAPI ForwardMethod = "gmail_api"
	ForwardMethodSMTP     ForwardMethod = "smtp"
	ForwardMethodAuto     ForwardMethod = "auto"
)

// ForwardRequest 转发请求
type ForwardRequest struct {
	EmailLog      *models.EmailLog      `json:"email_log"`
	ForwardTarget *models.ForwardTarget `json:"forward_target"`
	Method        ForwardMethod         `json:"method"`
	OriginalEmail *OriginalEmail        `json:"original_email"`
}

// OriginalEmail 原始邮件信息
type OriginalEmail struct {
	Subject     string            `json:"subject"`
	From        string            `json:"from"`
	To          string            `json:"to"`
	Body        string            `json:"body"`
	Headers     map[string]string `json:"headers"`
	Attachments []Attachment      `json:"attachments"`
}

// Attachment 附件信息
type Attachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Data        []byte `json:"data"`
	Size        int64  `json:"size"`
}

// ForwardResult 转发结果
type ForwardResult struct {
	Success     bool          `json:"success"`
	Method      ForwardMethod `json:"method"`
	MessageID   string        `json:"message_id"`
	Error       string        `json:"error,omitempty"`
	ProcessTime time.Duration `json:"process_time"`
	Retryable   bool          `json:"retryable"`
}

// ForwarderService 转发服务接口
type ForwarderService interface {
	ForwardEmail(ctx context.Context, request *ForwardRequest) (*ForwardResult, error)
	ForwardWithGmailAPI(ctx context.Context, request *ForwardRequest) (*ForwardResult, error)
	ForwardWithSMTP(ctx context.Context, request *ForwardRequest) (*ForwardResult, error)
	ValidateForwardRequest(request *ForwardRequest) error
	GetOptimalMethod(ctx context.Context, userID uint) ForwardMethod
	TestConnection(ctx context.Context, method ForwardMethod, userID uint) error
}

// ForwarderServiceImpl 转发服务实现
type ForwarderServiceImpl struct {
	db     *gorm.DB
	config *config.Config
}

// NewForwarderService 创建转发服务实例
func NewForwarderService(db *gorm.DB, cfg *config.Config) ForwarderService {
	return &ForwarderServiceImpl{
		db:     db,
		config: cfg,
	}
}

// ForwardEmail 转发邮件（自动选择最佳方式）
func (f *ForwarderServiceImpl) ForwardEmail(ctx context.Context, request *ForwardRequest) (*ForwardResult, error) {
	start := time.Now()
	
	// 验证请求
	if err := f.ValidateForwardRequest(request); err != nil {
		return &ForwardResult{
			Success:     false,
			Error:       fmt.Sprintf("invalid request: %v", err),
			ProcessTime: time.Since(start),
			Retryable:   false,
		}, nil
	}
	
	// 确定转发方式
	method := request.Method
	if method == ForwardMethodAuto {
		method = f.GetOptimalMethod(ctx, request.EmailLog.UserID)
	}
	
	// 执行转发
	var result *ForwardResult
	var err error
	
	switch method {
	case ForwardMethodGmailAPI:
		result, err = f.ForwardWithGmailAPI(ctx, request)
	case ForwardMethodSMTP:
		result, err = f.ForwardWithSMTP(ctx, request)
	default:
		return &ForwardResult{
			Success:     false,
			Error:       fmt.Sprintf("unsupported forward method: %s", method),
			ProcessTime: time.Since(start),
			Retryable:   false,
		}, nil
	}
	
	if err != nil {
		return &ForwardResult{
			Success:     false,
			Method:      method,
			Error:       err.Error(),
			ProcessTime: time.Since(start),
			Retryable:   f.isRetryableError(err),
		}, nil
	}
	
	result.ProcessTime = time.Since(start)
	return result, nil
}

// ForwardWithGmailAPI 使用Gmail API转发邮件
func (f *ForwarderServiceImpl) ForwardWithGmailAPI(ctx context.Context, request *ForwardRequest) (*ForwardResult, error) {
	// 获取用户信息
	var user models.User
	err := f.db.WithContext(ctx).First(&user, request.EmailLog.UserID).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	
	// 创建OAuth2配置
	oauth2Config := &oauth2.Config{
		ClientID:     f.config.Gmail.ClientID,
		ClientSecret: f.config.Gmail.ClientSecret,
		Scopes:       []string{gmail.GmailSendScope},
		Endpoint: oauth2.Endpoint{
			AuthURL:  "https://accounts.google.com/o/oauth2/auth",
			TokenURL: "https://oauth2.googleapis.com/token",
		},
	}
	
	// 创建token
	token := &oauth2.Token{
		AccessToken:  user.AccessToken,
		RefreshToken: user.RefreshToken,
		Expiry:       *user.TokenExpiry,
	}
	
	// 创建HTTP客户端
	client := oauth2Config.Client(ctx, token)
	
	// 创建Gmail服务
	gmailService, err := gmail.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("failed to create gmail service: %w", err)
	}
	
	// 构建转发邮件
	message, err := f.buildGmailMessage(request)
	if err != nil {
		return nil, fmt.Errorf("failed to build message: %w", err)
	}
	
	// 发送邮件
	sentMessage, err := gmailService.Users.Messages.Send("me", message).Do()
	if err != nil {
		return nil, fmt.Errorf("failed to send message: %w", err)
	}
	
	return &ForwardResult{
		Success:   true,
		Method:    ForwardMethodGmailAPI,
		MessageID: sentMessage.Id,
		Retryable: false,
	}, nil
}

// ForwardWithSMTP 使用SMTP转发邮件
func (f *ForwarderServiceImpl) ForwardWithSMTP(ctx context.Context, request *ForwardRequest) (*ForwardResult, error) {
	// 获取用户信息
	var user models.User
	err := f.db.WithContext(ctx).First(&user, request.EmailLog.UserID).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	
	// 构建SMTP消息
	message, err := f.buildSMTPMessage(request)
	if err != nil {
		return nil, fmt.Errorf("failed to build SMTP message: %w", err)
	}
	
	// SMTP配置
	smtpHost := "smtp.gmail.com"
	smtpPort := "587"
	smtpAddr := fmt.Sprintf("%s:%s", smtpHost, smtpPort)
	
	// 创建认证
	auth := smtp.PlainAuth("", user.Email, user.AccessToken, smtpHost)
	
	// 发送邮件
	err = smtp.SendMail(smtpAddr, auth, user.Email, []string{request.ForwardTarget.TargetEmail}, message)
	if err != nil {
		return nil, fmt.Errorf("failed to send SMTP message: %w", err)
	}
	
	return &ForwardResult{
		Success:   true,
		Method:    ForwardMethodSMTP,
		MessageID: fmt.Sprintf("smtp-%d", time.Now().Unix()),
		Retryable: false,
	}, nil
}

// buildGmailMessage 构建Gmail API消息
func (f *ForwarderServiceImpl) buildGmailMessage(request *ForwardRequest) (*gmail.Message, error) {
	// 构建邮件头
	headers := []string{
		fmt.Sprintf("To: %s", request.ForwardTarget.TargetEmail),
		fmt.Sprintf("Subject: [转发] %s", request.OriginalEmail.Subject),
		"MIME-Version: 1.0",
		"Content-Type: text/html; charset=utf-8",
	}
	
	// 构建邮件正文
	body := f.buildForwardBody(request)
	
	// 组合完整消息
	messageContent := strings.Join(headers, "\r\n") + "\r\n\r\n" + body
	
	// Base64编码
	encodedMessage := base64.URLEncoding.EncodeToString([]byte(messageContent))
	
	return &gmail.Message{
		Raw: encodedMessage,
	}, nil
}

// buildSMTPMessage 构建SMTP消息
func (f *ForwarderServiceImpl) buildSMTPMessage(request *ForwardRequest) ([]byte, error) {
	// 构建邮件头
	headers := []string{
		fmt.Sprintf("To: %s", request.ForwardTarget.TargetEmail),
		fmt.Sprintf("Subject: [转发] %s", request.OriginalEmail.Subject),
		"MIME-Version: 1.0",
		"Content-Type: text/html; charset=utf-8",
	}
	
	// 构建邮件正文
	body := f.buildForwardBody(request)
	
	// 组合完整消息
	messageContent := strings.Join(headers, "\r\n") + "\r\n\r\n" + body
	
	return []byte(messageContent), nil
}

// buildForwardBody 构建转发邮件正文
func (f *ForwarderServiceImpl) buildForwardBody(request *ForwardRequest) string {
	original := request.OriginalEmail
	
	body := fmt.Sprintf(`
<html>
<head>
    <meta charset="utf-8">
    <title>转发邮件</title>
</head>
<body>
    <div style="font-family: Arial, sans-serif; max-width: 800px; margin: 0 auto;">
        <div style="background-color: #f5f5f5; padding: 15px; border-radius: 5px; margin-bottom: 20px;">
            <h3 style="margin: 0 0 10px 0; color: #333;">📧 邮件转发通知</h3>
            <p style="margin: 5px 0; color: #666;">此邮件由系统自动转发，匹配关键字: <strong>%s</strong></p>
            <p style="margin: 5px 0; color: #666;">转发时间: %s</p>
        </div>
        
        <div style="border-left: 4px solid #007cba; padding-left: 15px; margin-bottom: 20px;">
            <h4 style="margin: 0 0 10px 0; color: #333;">原始邮件信息</h4>
            <table style="width: 100%%; border-collapse: collapse;">
                <tr>
                    <td style="padding: 5px 10px; background-color: #f9f9f9; font-weight: bold; width: 80px;">发件人:</td>
                    <td style="padding: 5px 10px;">%s</td>
                </tr>
                <tr>
                    <td style="padding: 5px 10px; background-color: #f9f9f9; font-weight: bold;">收件人:</td>
                    <td style="padding: 5px 10px;">%s</td>
                </tr>
                <tr>
                    <td style="padding: 5px 10px; background-color: #f9f9f9; font-weight: bold;">主题:</td>
                    <td style="padding: 5px 10px;">%s</td>
                </tr>
            </table>
        </div>
        
        <div style="border: 1px solid #ddd; border-radius: 5px; padding: 15px;">
            <h4 style="margin: 0 0 15px 0; color: #333;">邮件内容</h4>
            <div style="line-height: 1.6; color: #333;">
                %s
            </div>
        </div>
        
        <div style="margin-top: 20px; padding: 10px; background-color: #f0f8ff; border-radius: 5px; font-size: 12px; color: #666;">
            <p style="margin: 0;">💡 此邮件由智能邮件转发系统自动处理</p>
            <p style="margin: 5px 0 0 0;">如有问题，请联系系统管理员</p>
        </div>
    </div>
</body>
</html>
`,
		f.getMatchedKeyword(request),
		time.Now().Format("2006-01-02 15:04:05"),
		original.From,
		original.To,
		original.Subject,
		f.formatEmailBody(original.Body),
	)
	
	return body
}

// getMatchedKeyword 获取匹配的关键字
func (f *ForwarderServiceImpl) getMatchedKeyword(request *ForwardRequest) string {
	if request.EmailLog.MatchedKeyword != nil {
		return *request.EmailLog.MatchedKeyword
	}
	return request.ForwardTarget.Keyword
}

// formatEmailBody 格式化邮件正文
func (f *ForwarderServiceImpl) formatEmailBody(body string) string {
	// 如果已经是HTML格式，直接返回
	if strings.Contains(strings.ToLower(body), "<html>") || strings.Contains(strings.ToLower(body), "<body>") {
		return body
	}
	
	// 纯文本转HTML
	body = strings.ReplaceAll(body, "\n", "<br>")
	body = strings.ReplaceAll(body, "\t", "&nbsp;&nbsp;&nbsp;&nbsp;")
	body = strings.ReplaceAll(body, "  ", "&nbsp;&nbsp;")
	
	return body
}

// ValidateForwardRequest 验证转发请求
func (f *ForwarderServiceImpl) ValidateForwardRequest(request *ForwardRequest) error {
	if request == nil {
		return fmt.Errorf("request is nil")
	}
	
	if request.EmailLog == nil {
		return fmt.Errorf("email log is nil")
	}
	
	if request.ForwardTarget == nil {
		return fmt.Errorf("forward target is nil")
	}
	
	if request.OriginalEmail == nil {
		return fmt.Errorf("original email is nil")
	}
	
	if request.ForwardTarget.TargetEmail == "" {
		return fmt.Errorf("target email is empty")
	}
	
	if request.OriginalEmail.Subject == "" {
		return fmt.Errorf("original email subject is empty")
	}
	
	return nil
}

// GetOptimalMethod 获取最佳转发方式
func (f *ForwarderServiceImpl) GetOptimalMethod(ctx context.Context, userID uint) ForwardMethod {
	// 默认使用Gmail API
	// 可以根据用户配置、历史成功率等因素动态选择
	return ForwardMethodGmailAPI
}

// TestConnection 测试连接
func (f *ForwarderServiceImpl) TestConnection(ctx context.Context, method ForwardMethod, userID uint) error {
	switch method {
	case ForwardMethodGmailAPI:
		return f.testGmailAPIConnection(ctx, userID)
	case ForwardMethodSMTP:
		return f.testSMTPConnection(ctx, userID)
	default:
		return fmt.Errorf("unsupported method: %s", method)
	}
}

// testGmailAPIConnection 测试Gmail API连接
func (f *ForwarderServiceImpl) testGmailAPIConnection(ctx context.Context, userID uint) error {
	// 获取用户信息
	var user models.User
	err := f.db.WithContext(ctx).First(&user, userID).Error
	if err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}
	
	// 创建OAuth2配置
	oauth2Config := &oauth2.Config{
		ClientID:     f.config.Gmail.ClientID,
		ClientSecret: f.config.Gmail.ClientSecret,
		Scopes:       []string{gmail.GmailReadonlyScope},
		Endpoint: oauth2.Endpoint{
			AuthURL:  "https://accounts.google.com/o/oauth2/auth",
			TokenURL: "https://oauth2.googleapis.com/token",
		},
	}
	
	// 创建token
	token := &oauth2.Token{
		AccessToken:  user.AccessToken,
		RefreshToken: user.RefreshToken,
		Expiry:       *user.TokenExpiry,
	}
	
	// 创建HTTP客户端
	client := oauth2Config.Client(ctx, token)
	
	// 创建Gmail服务
	gmailService, err := gmail.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("failed to create gmail service: %w", err)
	}
	
	// 测试API调用
	_, err = gmailService.Users.GetProfile("me").Do()
	if err != nil {
		return fmt.Errorf("failed to get profile: %w", err)
	}
	
	return nil
}

// testSMTPConnection 测试SMTP连接
func (f *ForwarderServiceImpl) testSMTPConnection(ctx context.Context, userID uint) error {
	// 获取用户信息
	var user models.User
	err := f.db.WithContext(ctx).First(&user, userID).Error
	if err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}
	
	// SMTP配置
	smtpHost := "smtp.gmail.com"
	smtpPort := "587"
	smtpAddr := fmt.Sprintf("%s:%s", smtpHost, smtpPort)
	
	// 创建认证
	auth := smtp.PlainAuth("", user.Email, user.AccessToken, smtpHost)
	
	// 测试连接
	client, err := smtp.Dial(smtpAddr)
	if err != nil {
		return fmt.Errorf("failed to dial SMTP: %w", err)
	}
	defer client.Close()
	
	// 测试认证
	err = client.Auth(auth)
	if err != nil {
		return fmt.Errorf("failed to authenticate: %w", err)
	}
	
	return nil
}

// isRetryableError 判断错误是否可重试
func (f *ForwarderServiceImpl) isRetryableError(err error) bool {
	errorStr := strings.ToLower(err.Error())
	
	// 网络相关错误通常可重试
	retryableErrors := []string{
		"timeout",
		"connection reset",
		"connection refused",
		"temporary failure",
		"rate limit",
		"quota exceeded",
		"service unavailable",
		"internal server error",
	}
	
	for _, retryableError := range retryableErrors {
		if strings.Contains(errorStr, retryableError) {
			return true
		}
	}
	
	return false
}

// GetForwardStats 获取转发统计
func (f *ForwarderServiceImpl) GetForwardStats(ctx context.Context, userID uint, days int) (map[string]interface{}, error) {
	startTime := time.Now().AddDate(0, 0, -days)
	
	var stats struct {
		Total     int64 `json:"total"`
		Success   int64 `json:"success"`
		Failed    int64 `json:"failed"`
		Pending   int64 `json:"pending"`
		Skipped   int64 `json:"skipped"`
	}
	
	// 总数
	err := f.db.WithContext(ctx).Model(&models.EmailLog{}).
		Where("user_id = ? AND created_at >= ?", userID, startTime).
		Count(&stats.Total).Error
	if err != nil {
		return nil, err
	}
	
	// 成功数
	err = f.db.WithContext(ctx).Model(&models.EmailLog{}).
		Where("user_id = ? AND status = ? AND created_at >= ?", userID, models.EmailStatusForwarded, startTime).
		Count(&stats.Success).Error
	if err != nil {
		return nil, err
	}
	
	// 失败数
	err = f.db.WithContext(ctx).Model(&models.EmailLog{}).
		Where("user_id = ? AND status = ? AND created_at >= ?", userID, models.EmailStatusFailed, startTime).
		Count(&stats.Failed).Error
	if err != nil {
		return nil, err
	}
	
	// 待处理数
	err = f.db.WithContext(ctx).Model(&models.EmailLog{}).
		Where("user_id = ? AND status = ? AND created_at >= ?", userID, models.EmailStatusPending, startTime).
		Count(&stats.Pending).Error
	if err != nil {
		return nil, err
	}
	
	// 跳过数
	err = f.db.WithContext(ctx).Model(&models.EmailLog{}).
		Where("user_id = ? AND status = ? AND created_at >= ?", userID, models.EmailStatusSkipped, startTime).
		Count(&stats.Skipped).Error
	if err != nil {
		return nil, err
	}
	
	// 计算成功率
	successRate := float64(0)
	if stats.Total > 0 {
		successRate = float64(stats.Success) / float64(stats.Total) * 100
	}
	
	return map[string]interface{}{
		"total":        stats.Total,
		"success":      stats.Success,
		"failed":       stats.Failed,
		"pending":      stats.Pending,
		"skipped":      stats.Skipped,
		"success_rate": successRate,
		"period_days":  days,
	}, nil
}