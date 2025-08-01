package services

import (
	"context"
	"fmt"
	"gmail-forwarder-backend/internal/config"
	"gmail-forwarder-backend/internal/models"
	"log"
	"os"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/gmail/v1"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// MockParserService 模拟解析服务
type MockParserService struct {
	parseResult *ParseResult
}

func (m *MockParserService) ParseSubject(subject string) *ParseResult {
	return m.parseResult
}

// MockRouterService 模拟路由服务
type MockRouterService struct {
	routeResult *RouteResult
	routeError  error
}

func (m *MockRouterService) RouteEmail(ctx context.Context, userID uint, keyword, sender string) (*RouteResult, error) {
	return m.routeResult, m.routeError
}

// MockForwarderService 模拟转发服务
type MockForwarderService struct {
	forwardResult *ForwardResult
	forwardError  error
}

func (m *MockForwarderService) ForwardEmail(ctx context.Context, request *ForwardRequest) (*ForwardResult, error) {
	return m.forwardResult, m.forwardError
}

func setupEmailServiceTest() (*EmailServiceImpl, sqlmock.Sqlmock, *gorm.DB) {
	// 创建模拟数据库
	db, mock, err := sqlmock.New()
	if err != nil {
		panic(fmt.Sprintf("Failed to create mock database: %v", err))
	}

	// 创建GORM实例
	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	if err != nil {
		panic(fmt.Sprintf("Failed to create GORM instance: %v", err))
	}

	// 创建配置
	cfg := &config.Config{
		Gmail: config.GmailConfig{
			ClientID:     "test-client-id",
			ClientSecret: "test-client-secret",
			BatchSize:    10,
		},
	}

	// 创建日志器
	logger := log.New(os.Stdout, "[TEST] ", log.LstdFlags)

	// 创建邮件服务
	service := NewEmailService(gormDB, cfg, logger).(*EmailServiceImpl)

	return service, mock, gormDB
}

func TestEmailService_ProcessEmails(t *testing.T) {
	tests := []struct {
		name          string
		userID        uint
		setupMock     func(sqlmock.Sqlmock)
		setupServices func(*EmailServiceImpl)
		expectedError string
	}{
		{
			name:   "user not found",
			userID: 1,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(1).
					WillReturnError(gorm.ErrRecordNotFound)
			},
			expectedError: "failed to get user",
		},
		{
			name:   "user not active",
			userID: 1,
			setupMock: func(mock sqlmock.Sqlmock) {
				userRows := sqlmock.NewRows([]string{"id", "email", "is_active", "access_token", "refresh_token", "token_expiry"}).
					AddRow(1, "test@example.com", false, "token", "refresh", time.Now().Add(time.Hour))
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(1).
					WillReturnRows(userRows)
				mock.ExpectQuery("SELECT \\* FROM `forward_targets`").
					WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "keyword", "target_email", "is_active", "priority"}))
			},
			expectedError: "user 1 is not active",
		},
		{
			name:   "user has no access token",
			userID: 1,
			setupMock: func(mock sqlmock.Sqlmock) {
				userRows := sqlmock.NewRows([]string{"id", "email", "is_active", "access_token", "refresh_token", "token_expiry"}).
					AddRow(1, "test@example.com", true, "", "refresh", time.Now().Add(time.Hour))
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(1).
					WillReturnRows(userRows)
				mock.ExpectQuery("SELECT \\* FROM `forward_targets`").
					WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "keyword", "target_email", "is_active", "priority"}))
			},
			expectedError: "user 1 has no access token",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mock, _ := setupEmailServiceTest()
			defer mock.ExpectationsWereMet()

			if tt.setupMock != nil {
				tt.setupMock(mock)
			}

			if tt.setupServices != nil {
				tt.setupServices(service)
			}

			err := service.ProcessEmails(context.Background(), tt.userID)

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestEmailService_ForwardEmail(t *testing.T) {
	tests := []struct {
		name          string
		emailLog      *models.EmailLog
		targetEmail   string
		setupMock     func(sqlmock.Sqlmock)
		expectedError string
	}{
		{
			name: "user not found",
			emailLog: &models.EmailLog{
				UserID:         1,
				GmailMessageID: "msg123",
				Subject:        "Test Subject",
				Sender:         "sender@example.com",
				Recipient:      "recipient@example.com",
			},
			targetEmail: "target@example.com",
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(1).
					WillReturnError(gorm.ErrRecordNotFound)
			},
			expectedError: "failed to get user",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mock, _ := setupEmailServiceTest()
			defer mock.ExpectationsWereMet()

			if tt.setupMock != nil {
				tt.setupMock(mock)
			}

			err := service.ForwardEmail(context.Background(), tt.emailLog, tt.targetEmail)

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestEmailService_parseEmailHeaders(t *testing.T) {
	tests := []struct {
		name              string
		message           *gmail.Message
		expectedSubject   string
		expectedSender    string
		expectedRecipient string
	}{
		{
			name: "normal headers",
			message: &gmail.Message{
				Payload: &gmail.MessagePart{
					Headers: []*gmail.MessagePartHeader{
						{Name: "Subject", Value: "Test Subject"},
						{Name: "From", Value: "sender@example.com"},
						{Name: "To", Value: "recipient@example.com"},
					},
				},
			},
			expectedSubject:   "Test Subject",
			expectedSender:    "sender@example.com",
			expectedRecipient: "recipient@example.com",
		},
		{
			name: "headers with display names",
			message: &gmail.Message{
				Payload: &gmail.MessagePart{
					Headers: []*gmail.MessagePartHeader{
						{Name: "Subject", Value: "Test Subject"},
						{Name: "From", Value: "John Doe <sender@example.com>"},
						{Name: "To", Value: "Jane Doe <recipient@example.com>"},
					},
				},
			},
			expectedSubject:   "Test Subject",
			expectedSender:    "sender@example.com",
			expectedRecipient: "recipient@example.com",
		},
		{
			name: "missing headers",
			message: &gmail.Message{
				Payload: &gmail.MessagePart{
					Headers: []*gmail.MessagePartHeader{},
				},
			},
			expectedSubject:   "",
			expectedSender:    "",
			expectedRecipient: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, _, _ := setupEmailServiceTest()

			subject, sender, recipient := service.parseEmailHeaders(tt.message)

			assert.Equal(t, tt.expectedSubject, subject)
			assert.Equal(t, tt.expectedSender, sender)
			assert.Equal(t, tt.expectedRecipient, recipient)
		})
	}
}

func TestEmailService_matchesKeyword(t *testing.T) {
	tests := []struct {
		name     string
		keyword  string
		subject  string
		sender   string
		expected bool
	}{
		{
			name:     "simple subject match",
			keyword:  "urgent",
			subject:  "Urgent: Please review",
			sender:   "sender@example.com",
			expected: true,
		},
		{
			name:     "case insensitive match",
			keyword:  "URGENT",
			subject:  "urgent: please review",
			sender:   "sender@example.com",
			expected: true,
		},
		{
			name:     "no match",
			keyword:  "urgent",
			subject:  "Normal email",
			sender:   "sender@example.com",
			expected: false,
		},
		{
			name:     "sender match",
			keyword:  "sender:example.com",
			subject:  "Any subject",
			sender:   "user@example.com",
			expected: true,
		},
		{
			name:     "regex match",
			keyword:  "regex:^urgent",
			subject:  "Urgent: Please review",
			sender:   "sender@example.com",
			expected: true,
		},
		{
			name:     "invalid regex",
			keyword:  "regex:[invalid",
			subject:  "Any subject",
			sender:   "sender@example.com",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, _, _ := setupEmailServiceTest()

			result := service.matchesKeyword(tt.keyword, tt.subject, tt.sender)

			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEmailService_findMatchingTarget(t *testing.T) {
	tests := []struct {
		name     string
		targets  []models.ForwardTarget
		subject  string
		sender   string
		expected *models.ForwardTarget
	}{
		{
			name: "single matching target",
			targets: []models.ForwardTarget{
				{ID: 1, Keyword: "urgent", TargetEmail: "urgent@example.com", IsActive: true, Priority: 1},
			},
			subject:  "Urgent: Please review",
			sender:   "sender@example.com",
			expected: &models.ForwardTarget{ID: 1, Keyword: "urgent", TargetEmail: "urgent@example.com", IsActive: true, Priority: 1},
		},
		{
			name: "multiple targets, highest priority wins",
			targets: []models.ForwardTarget{
				{ID: 1, Keyword: "urgent", TargetEmail: "urgent@example.com", IsActive: true, Priority: 1},
				{ID: 2, Keyword: "urgent", TargetEmail: "high-priority@example.com", IsActive: true, Priority: 5},
			},
			subject:  "Urgent: Please review",
			sender:   "sender@example.com",
			expected: &models.ForwardTarget{ID: 2, Keyword: "urgent", TargetEmail: "high-priority@example.com", IsActive: true, Priority: 5},
		},
		{
			name: "inactive target ignored",
			targets: []models.ForwardTarget{
				{ID: 1, Keyword: "urgent", TargetEmail: "urgent@example.com", IsActive: false, Priority: 1},
			},
			subject:  "Urgent: Please review",
			sender:   "sender@example.com",
			expected: nil,
		},
		{
			name:     "no matching targets",
			targets:  []models.ForwardTarget{},
			subject:  "Normal email",
			sender:   "sender@example.com",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, _, _ := setupEmailServiceTest()

			result := service.findMatchingTarget(tt.targets, tt.subject, tt.sender)

			if tt.expected == nil {
				assert.Nil(t, result)
			} else {
				require.NotNil(t, result)
				assert.Equal(t, tt.expected.ID, result.ID)
				assert.Equal(t, tt.expected.Keyword, result.Keyword)
				assert.Equal(t, tt.expected.TargetEmail, result.TargetEmail)
				assert.Equal(t, tt.expected.Priority, result.Priority)
			}
		})
	}
}