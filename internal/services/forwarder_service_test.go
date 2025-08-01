package services

import (
	"context"
	"fmt"
	"gmail-forwarder-backend/internal/config"
	"gmail-forwarder-backend/internal/models"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestForwarderService_ValidateForwardRequest(t *testing.T) {
	tests := []struct {
		name    string
		request *ForwardRequest
		wantErr bool
		errMsg  string
	}{
		{
			name:    "nil request",
			request: nil,
			wantErr: true,
			errMsg:  "request is nil",
		},
		{
			name: "nil email log",
			request: &ForwardRequest{
				EmailLog: nil,
			},
			wantErr: true,
			errMsg:  "email log is nil",
		},
		{
			name: "nil forward target",
			request: &ForwardRequest{
				EmailLog:      &models.EmailLog{},
				ForwardTarget: nil,
			},
			wantErr: true,
			errMsg:  "forward target is nil",
		},
		{
			name: "nil original email",
			request: &ForwardRequest{
				EmailLog:      &models.EmailLog{},
				ForwardTarget: &models.ForwardTarget{},
				OriginalEmail: nil,
			},
			wantErr: true,
			errMsg:  "original email is nil",
		},
		{
			name: "empty target email",
			request: &ForwardRequest{
				EmailLog:      &models.EmailLog{},
				ForwardTarget: &models.ForwardTarget{TargetEmail: ""},
				OriginalEmail: &OriginalEmail{},
			},
			wantErr: true,
			errMsg:  "target email is empty",
		},
		{
			name: "empty subject",
			request: &ForwardRequest{
				EmailLog:      &models.EmailLog{},
				ForwardTarget: &models.ForwardTarget{TargetEmail: "test@example.com"},
				OriginalEmail: &OriginalEmail{Subject: ""},
			},
			wantErr: true,
			errMsg:  "original email subject is empty",
		},
		{
			name: "valid request",
			request: &ForwardRequest{
				EmailLog:      &models.EmailLog{},
				ForwardTarget: &models.ForwardTarget{TargetEmail: "test@example.com"},
				OriginalEmail: &OriginalEmail{Subject: "Test Subject"},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, _, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()

			gormDB, err := gorm.Open(mysql.New(mysql.Config{
				Conn:                      db,
				SkipInitializeWithVersion: true,
			}), &gorm.Config{})
			require.NoError(t, err)

			cfg := &config.Config{}
			service := NewForwarderService(gormDB, cfg)

			err = service.ValidateForwardRequest(tt.request)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.errMsg)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestForwarderService_GetOptimalMethod(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	cfg := &config.Config{}
	service := NewForwarderService(gormDB, cfg)

	ctx := context.Background()
	method := service.GetOptimalMethod(ctx, 1)

	assert.Equal(t, ForwardMethodGmailAPI, method)
}

func TestForwarderService_buildForwardBody(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	cfg := &config.Config{}
	service := NewForwarderService(gormDB, cfg).(*ForwarderServiceImpl)

	keyword := "test"
	request := &ForwardRequest{
		EmailLog: &models.EmailLog{
			MatchedKeyword: &keyword,
		},
		ForwardTarget: &models.ForwardTarget{
			Keyword: "test",
		},
		OriginalEmail: &OriginalEmail{
			Subject: "Test Subject",
			From:    "sender@example.com",
			To:      "receiver@example.com",
			Body:    "Test body content",
		},
	}

	body := service.buildForwardBody(request)

	assert.Contains(t, body, "Test Subject")
	assert.Contains(t, body, "sender@example.com")
	assert.Contains(t, body, "receiver@example.com")
	assert.Contains(t, body, "Test body content")
	assert.Contains(t, body, "test")
}

func TestForwarderService_getMatchedKeyword(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	cfg := &config.Config{}
	service := NewForwarderService(gormDB, cfg).(*ForwarderServiceImpl)

	tests := []struct {
		name     string
		request  *ForwardRequest
		expected string
	}{
		{
			name: "with matched keyword",
			request: &ForwardRequest{
				EmailLog: &models.EmailLog{
					MatchedKeyword: func() *string { s := "matched"; return &s }(),
				},
				ForwardTarget: &models.ForwardTarget{
					Keyword: "target",
				},
			},
			expected: "matched",
		},
		{
			name: "without matched keyword",
			request: &ForwardRequest{
				EmailLog: &models.EmailLog{
					MatchedKeyword: nil,
				},
				ForwardTarget: &models.ForwardTarget{
					Keyword: "target",
				},
			},
			expected: "target",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := service.getMatchedKeyword(tt.request)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestForwarderService_formatEmailBody(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	cfg := &config.Config{}
	service := NewForwarderService(gormDB, cfg).(*ForwarderServiceImpl)

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "html content",
			input:    "<html><body>Test</body></html>",
			expected: "<html><body>Test</body></html>",
		},
		{
			name:     "plain text with newlines",
			input:    "Line 1\nLine 2\nLine 3",
			expected: "Line 1<br>Line 2<br>Line 3",
		},
		{
			name:     "text with tabs and spaces",
			input:    "Text\twith  spaces",
			expected: "Text&nbsp;&nbsp;&nbsp;&nbsp;with&nbsp;&nbsp;spaces",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := service.formatEmailBody(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestForwarderService_isRetryableError(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	cfg := &config.Config{}
	service := NewForwarderService(gormDB, cfg).(*ForwarderServiceImpl)

	tests := []struct {
		name      string
		err       error
		retryable bool
	}{
		{
			name:      "timeout error",
			err:       fmt.Errorf("connection timeout"),
			retryable: true,
		},
		{
			name:      "rate limit error",
			err:       fmt.Errorf("rate limit exceeded"),
			retryable: true,
		},
		{
			name:      "connection reset error",
			err:       fmt.Errorf("connection reset by peer"),
			retryable: true,
		},
		{
			name:      "authentication error",
			err:       fmt.Errorf("authentication failed"),
			retryable: false,
		},
		{
			name:      "validation error",
			err:       fmt.Errorf("invalid email format"),
			retryable: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := service.isRetryableError(tt.err)
			assert.Equal(t, tt.retryable, result)
		})
	}
}

func TestForwarderService_GetForwardStats(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	cfg := &config.Config{}
	service := NewForwarderService(gormDB, cfg).(*ForwarderServiceImpl)

	userID := uint(1)
	days := 7

	// Mock total count
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `email_logs`").
		WithArgs(userID, sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(100))

	// Mock success count
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `email_logs`").
		WithArgs(userID, models.EmailStatusForwarded, sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(80))

	// Mock failed count
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `email_logs`").
		WithArgs(userID, models.EmailStatusFailed, sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(10))

	// Mock pending count
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `email_logs`").
		WithArgs(userID, models.EmailStatusPending, sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))

	// Mock skipped count
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `email_logs`").
		WithArgs(userID, models.EmailStatusSkipped, sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))

	ctx := context.Background()
	stats, err := service.GetForwardStats(ctx, userID, days)

	assert.NoError(t, err)
	assert.Equal(t, int64(100), stats["total"])
	assert.Equal(t, int64(80), stats["success"])
	assert.Equal(t, int64(10), stats["failed"])
	assert.Equal(t, int64(5), stats["pending"])
	assert.Equal(t, int64(5), stats["skipped"])
	assert.Equal(t, float64(80), stats["success_rate"])
	assert.Equal(t, days, stats["period_days"])

	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestForwarderService_ForwardEmail_InvalidRequest(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	cfg := &config.Config{}
	service := NewForwarderService(gormDB, cfg)

	ctx := context.Background()
	result, err := service.ForwardEmail(ctx, nil)

	assert.NoError(t, err)
	assert.False(t, result.Success)
	assert.Contains(t, result.Error, "invalid request")
	assert.False(t, result.Retryable)
}

func TestForwarderService_ForwardEmail_UnsupportedMethod(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	cfg := &config.Config{}
	service := NewForwarderService(gormDB, cfg)

	request := &ForwardRequest{
		EmailLog:      &models.EmailLog{},
		ForwardTarget: &models.ForwardTarget{TargetEmail: "test@example.com"},
		OriginalEmail: &OriginalEmail{Subject: "Test"},
		Method:        ForwardMethod("unsupported"),
	}

	ctx := context.Background()
	result, err := service.ForwardEmail(ctx, request)

	assert.NoError(t, err)
	assert.False(t, result.Success)
	assert.Contains(t, result.Error, "unsupported forward method")
	assert.False(t, result.Retryable)
}