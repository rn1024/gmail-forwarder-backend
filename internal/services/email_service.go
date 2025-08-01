package services

import (
	"context"
	"encoding/base64"
	"fmt"
	"gmail-forwarder-backend/internal/config"
	"gmail-forwarder-backend/internal/models"
	"log"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
	"gorm.io/gorm"
)

// EmailServiceImpl 邮件服务实现
type EmailServiceImpl struct {
	db        *gorm.DB
	config    *config.Config
	logger    *log.Logger
	parser    ParserService
	router    RouterService
	forwarder ForwarderService
}

// NewEmailService 创建邮件服务实例
func NewEmailService(db *gorm.DB, cfg *config.Config, logger *log.Logger) EmailService {
	return &EmailServiceImpl{
		db:     db,
		config: cfg,
		logger: logger,
	}
}

// SetDependencies 设置依赖服务
func (s *EmailServiceImpl) SetDependencies(parser ParserService, router RouterService, forwarder ForwarderService) {
	s.parser = parser
	s.router = router
	s.forwarder = forwarder
}

// ProcessEmails 处理用户邮件
func (s *EmailServiceImpl) ProcessEmails(ctx context.Context, userID uint) error {
	// 获取用户信息
	var user models.User
	if err := s.db.Preload("ForwardTargets", "is_active = ?", true).First(&user, userID).Error; err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}

	// 检查用户是否激活
	if !user.IsActive {
		return fmt.Errorf("user %d is not active", userID)
	}

	// 检查OAuth令牌
	if user.AccessToken == "" {
		return fmt.Errorf("user %d has no access token", userID)
	}

	// 创建Gmail服务
	gmailService, err := s.createGmailService(ctx, &user)
	if err != nil {
		return fmt.Errorf("failed to create gmail service: %w", err)
	}

	// 获取未处理的邮件
	messages, err := s.fetchUnprocessedEmails(ctx, gmailService, &user)
	if err != nil {
		return fmt.Errorf("failed to fetch emails: %w", err)
	}

	s.logger.Printf("Found %d unprocessed emails for user %d", len(messages), userID)

	// 处理每封邮件
	for _, message := range messages {
		if err := s.processEmail(ctx, gmailService, &user, message); err != nil {
			s.logger.Printf("Failed to process email %s: %v", message.Id, err)
			continue
		}
	}

	// 更新用户最后同步时间
	now := time.Now()
	user.LastSyncAt = &now
	s.db.Save(&user)

	return nil
}

// ForwardEmail 转发邮件
func (s *EmailServiceImpl) ForwardEmail(ctx context.Context, emailLog *models.EmailLog, targetEmail string) error {
	// 获取用户信息
	var user models.User
	if err := s.db.First(&user, emailLog.UserID).Error; err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}

	// 创建Gmail服务
	gmailService, err := s.createGmailService(ctx, &user)
	if err != nil {
		return fmt.Errorf("failed to create gmail service: %w", err)
	}

	// 获取原始邮件
	originalMessage, err := gmailService.Users.Messages.Get("me", emailLog.GmailMessageID).Do()
	if err != nil {
		return fmt.Errorf("failed to get original message: %w", err)
	}

	// 构建转发邮件
	forwardMessage, err := s.buildForwardMessage(originalMessage, targetEmail, emailLog)
	if err != nil {
		return fmt.Errorf("failed to build forward message: %w", err)
	}

	// 发送邮件
	_, err = gmailService.Users.Messages.Send("me", forwardMessage).Do()
	if err != nil {
		return fmt.Errorf("failed to send forward message: %w", err)
	}

	s.logger.Printf("Successfully forwarded email %s to %s", emailLog.GmailMessageID, targetEmail)
	return nil
}

// createGmailService 创建Gmail服务
func (s *EmailServiceImpl) createGmailService(ctx context.Context, user *models.User) (*gmail.Service, error) {
	// 配置OAuth2
	oauth2Config := &oauth2.Config{
		ClientID:     s.config.Gmail.ClientID,
		ClientSecret: s.config.Gmail.ClientSecret,
		Endpoint:     google.Endpoint,
		Scopes:       []string{gmail.GmailReadonlyScope, gmail.GmailSendScope},
	}

	// 创建令牌
	token := &oauth2.Token{
		AccessToken:  user.AccessToken,
		RefreshToken: user.RefreshToken,
		Expiry:       *user.TokenExpiry,
	}

	// 检查令牌是否需要刷新
	if token.Expiry.Before(time.Now()) {
		tokenSource := oauth2Config.TokenSource(ctx, token)
		newToken, err := tokenSource.Token()
		if err != nil {
			return nil, fmt.Errorf("failed to refresh token: %w", err)
		}

		// 更新用户令牌
		user.AccessToken = newToken.AccessToken
		if newToken.RefreshToken != "" {
			user.RefreshToken = newToken.RefreshToken
		}
		user.TokenExpiry = &newToken.Expiry
		s.db.Save(user)

		token = newToken
	}

	// 创建HTTP客户端
	client := oauth2Config.Client(ctx, token)

	// 创建Gmail服务
	service, err := gmail.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("failed to create gmail service: %w", err)
	}

	return service, nil
}

// fetchUnprocessedEmails 获取未处理的邮件
func (s *EmailServiceImpl) fetchUnprocessedEmails(ctx context.Context, service *gmail.Service, user *models.User) ([]*gmail.Message, error) {
	// 构建查询条件
	query := "in:inbox is:unread"
	if user.LastSyncAt != nil {
		// 只获取上次同步后的邮件
		query += fmt.Sprintf(" after:%d", user.LastSyncAt.Unix())
	}

	// 获取邮件列表
	listCall := service.Users.Messages.List("me").Q(query).MaxResults(int64(s.config.Gmail.BatchSize))
	response, err := listCall.Do()
	if err != nil {
		return nil, fmt.Errorf("failed to list messages: %w", err)
	}

	if len(response.Messages) == 0 {
		return []*gmail.Message{}, nil
	}

	// 获取邮件详情
	var messages []*gmail.Message
	for _, msg := range response.Messages {
		// 检查是否已处理
		var count int64
		s.db.Model(&models.EmailLog{}).Where("gmail_message_id = ? AND user_id = ?", msg.Id, user.ID).Count(&count)
		if count > 0 {
			continue // 已处理，跳过
		}

		// 获取邮件详情
		fullMessage, err := service.Users.Messages.Get("me", msg.Id).Do()
		if err != nil {
			s.logger.Printf("Failed to get message %s: %v", msg.Id, err)
			continue
		}

		messages = append(messages, fullMessage)
	}

	return messages, nil
}

// processEmail 处理单封邮件
func (s *EmailServiceImpl) processEmail(ctx context.Context, service *gmail.Service, user *models.User, message *gmail.Message) error {
	// 解析邮件头
	subject, sender, recipient := s.parseEmailHeaders(message)

	// 创建邮件日志
	emailLog := &models.EmailLog{
		UserID:         user.ID,
		GmailMessageID: message.Id,
		Subject:        subject,
		Sender:         sender,
		Recipient:      recipient,
		Status:         models.EmailStatusPending,
		EmailSize:      message.SizeEstimate,
	}

	// 保存邮件日志
	if err := s.db.Create(emailLog).Error; err != nil {
		return fmt.Errorf("failed to create email log: %w", err)
	}

	// 使用Parser解析邮件主题
	var parseResult *ParseResult
	if s.parser != nil {
		parseResult = s.parser.ParseSubject(subject)
	}

	// 使用Router查找匹配的转发目标
	var target *models.ForwardTarget
	if s.router != nil {
		// 构建关键词（优先使用解析结果）
		keyword := subject
		if parseResult != nil && parseResult.IsValid {
			keyword = parseResult.Keyword
		}
		
		routeResult, err := s.router.RouteEmail(ctx, user.ID, keyword, "")
		if err == nil && routeResult != nil && routeResult.Matched && len(routeResult.Targets) > 0 {
			target = &routeResult.Targets[0] // 取优先级最高的目标
		}
	} else {
		// 回退到原有逻辑
		target = s.findMatchingTarget(user.ForwardTargets, subject, sender)
	}

	if target == nil {
		// 没有匹配的目标，标记为跳过
		emailLog.Status = models.EmailStatusSkipped
		s.db.Save(emailLog)
		return nil
	}

	// 更新邮件日志
	emailLog.ForwardTargetID = &target.ID
	emailLog.MatchedKeyword = &target.Keyword
	emailLog.Status = models.EmailStatusProcessing
	s.db.Save(emailLog)

	// 使用Forwarder转发邮件
	var forwardErr error
	if s.forwarder != nil {
		// 获取邮件正文
		body, _ := s.getMessageBody(message)
		
		// 构建转发请求
		request := &ForwardRequest{
			EmailLog:      emailLog,
			ForwardTarget: target,
			Method:        ForwardMethodAuto,
			OriginalEmail: &OriginalEmail{
				Subject: subject,
				From:    sender,
				To:      recipient,
				Body:    body,
				Headers: make(map[string]string),
			},
		}
		
		result, err := s.forwarder.ForwardEmail(ctx, request)
		if err != nil || !result.Success {
			if err != nil {
				forwardErr = err
			} else {
				forwardErr = fmt.Errorf(result.Error)
			}
		}
	} else {
		// 回退到原有逻辑
		forwardErr = s.ForwardEmail(ctx, emailLog, target.TargetEmail)
	}

	if forwardErr != nil {
		// 转发失败
		errorMsg := forwardErr.Error()
		emailLog.Status = models.EmailStatusFailed
		emailLog.ErrorMessage = &errorMsg
		emailLog.RetryCount++
	} else {
		// 转发成功
		emailLog.Status = models.EmailStatusForwarded
		now := time.Now()
		emailLog.ProcessedAt = &now
		
		// 更新目标匹配次数
		target.MatchCount++
		s.db.Save(target)
	}

	s.db.Save(emailLog)
	return nil
}

// parseEmailHeaders 解析邮件头
func (s *EmailServiceImpl) parseEmailHeaders(message *gmail.Message) (subject, sender, recipient string) {
	for _, header := range message.Payload.Headers {
		switch header.Name {
		case "Subject":
			subject = header.Value
		case "From":
			sender = header.Value
		case "To":
			recipient = header.Value
		}
	}

	// 清理邮件地址
	if addr, err := mail.ParseAddress(sender); err == nil {
		sender = addr.Address
	}
	if addr, err := mail.ParseAddress(recipient); err == nil {
		recipient = addr.Address
	}

	return
}

// findMatchingTarget 查找匹配的转发目标
func (s *EmailServiceImpl) findMatchingTarget(targets []models.ForwardTarget, subject, sender string) *models.ForwardTarget {
	var bestMatch *models.ForwardTarget
	highestPriority := -1

	for i := range targets {
		target := &targets[i]
		if !target.IsActive {
			continue
		}

		// 检查关键字匹配
		if s.matchesKeyword(target.Keyword, subject, sender) {
			if target.Priority > highestPriority {
				bestMatch = target
				highestPriority = target.Priority
			}
		}
	}

	return bestMatch
}

// matchesKeyword 检查关键字是否匹配
func (s *EmailServiceImpl) matchesKeyword(keyword, subject, sender string) bool {
	// 转换为小写进行匹配
	keyword = strings.ToLower(keyword)
	subject = strings.ToLower(subject)
	sender = strings.ToLower(sender)

	// 支持多种匹配模式
	if strings.HasPrefix(keyword, "regex:") {
		// 正则表达式匹配
		pattern := strings.TrimPrefix(keyword, "regex:")
		regex, err := regexp.Compile(pattern)
		if err != nil {
			return false
		}
		return regex.MatchString(subject) || regex.MatchString(sender)
	} else if strings.HasPrefix(keyword, "sender:") {
		// 发件人匹配
		pattern := strings.TrimPrefix(keyword, "sender:")
		return strings.Contains(sender, pattern)
	} else {
		// 默认主题匹配
		return strings.Contains(subject, keyword)
	}
}

// buildForwardMessage 构建转发邮件
func (s *EmailServiceImpl) buildForwardMessage(originalMessage *gmail.Message, targetEmail string, emailLog *models.EmailLog) (*gmail.Message, error) {
	// 获取原始邮件内容
	body, err := s.getMessageBody(originalMessage)
	if err != nil {
		return nil, fmt.Errorf("failed to get message body: %w", err)
	}

	// 构建转发邮件内容
	forwardSubject := fmt.Sprintf("Fwd: %s", emailLog.Subject)
	forwardBody := fmt.Sprintf(`
---------- Forwarded message ----------
From: %s
Subject: %s
To: %s

%s`,
		emailLog.Sender, emailLog.Subject, emailLog.Recipient, body)

	// 构建邮件
	messageStr := fmt.Sprintf(`To: %s
Subject: %s
Content-Type: text/plain; charset=UTF-8

%s`,
		targetEmail, forwardSubject, forwardBody)

	// 编码邮件
	encodedMessage := base64.URLEncoding.EncodeToString([]byte(messageStr))

	return &gmail.Message{
		Raw: encodedMessage,
	}, nil
}

// getMessageBody 获取邮件正文
func (s *EmailServiceImpl) getMessageBody(message *gmail.Message) (string, error) {
	if message.Payload.Body.Data != "" {
		// 直接从body获取
		data, err := base64.URLEncoding.DecodeString(message.Payload.Body.Data)
		if err != nil {
			return "", err
		}
		return string(data), nil
	}

	// 从parts中获取
	for _, part := range message.Payload.Parts {
		if part.MimeType == "text/plain" && part.Body.Data != "" {
			data, err := base64.URLEncoding.DecodeString(part.Body.Data)
			if err != nil {
				return "", err
			}
			return string(data), nil
		}
	}

	return "[邮件内容无法解析]", nil
}