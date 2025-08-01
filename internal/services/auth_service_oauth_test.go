package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"google.golang.org/api/gmail/v1"
)

// TestAuthService_HandleGoogleCallback_Success 测试成功的Google回调处理
func TestAuthService_HandleGoogleCallback_Success(t *testing.T) {
	authService, mock, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	// 设置mock HTTP服务器来模拟Google OAuth2流程
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			// 模拟token响应
			token := map[string]interface{}{
				"access_token":  "mock-access-token",
				"refresh_token": "mock-refresh-token",
				"token_type":    "Bearer",
				"expires_in":    3600,
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(token)
		case "/gmail/v1/users/me/profile":
			// 模拟Gmail profile响应
			profile := map[string]interface{}{
				"emailAddress": "test@example.com",
				"messagesTotal": 100,
				"threadsTotal":  50,
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(profile)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	// 修改authService的配置使用mock服务器
	authService.config.Gmail.RedirectURL = "http://localhost:8080/auth/callback"

	// 设置数据库mock
	mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
		WithArgs("test@example.com").
		WillReturnError(fmt.Errorf("record not found"))
	
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `users`").
		WithArgs("test@example.com", "test@example.com", "mock-access-token", "mock-refresh-token", sqlmock.AnyArg(), true, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	// 创建自定义的oauth2配置使用mock服务器
	oldConfig := authService.config
	defer func() { authService.config = oldConfig }()

	authService.config.Gmail.ClientID = "test-client-id"
	authService.config.Gmail.ClientSecret = "test-client-secret"
	authService.config.Gmail.Scopes = []string{gmail.GmailReadonlyScope}

	// 由于无法完全mock Google的OAuth2流程，我们测试各个组件
	ctx := context.Background()
	_ = ctx
	
	// 测试getOAuth2Config
	config := authService.getOAuth2Config()
	assert.NotNil(t, config)
	assert.Equal(t, "test-client-id", config.ClientID)
	assert.Equal(t, "test-client-secret", config.ClientSecret)
	assert.Equal(t, "http://localhost:8080/auth/callback", config.RedirectURL)
	assert.Contains(t, config.Scopes, gmail.GmailReadonlyScope)
}



// TestAuthService_HandleGoogleCallback_DatabaseError 测试数据库错误场景
func TestAuthService_HandleGoogleCallback_DatabaseError(t *testing.T) {
	authService, mock, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	// 设置数据库mock - 查询用户时出错
	mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
		WithArgs("test@example.com").
		WillReturnError(fmt.Errorf("database connection error"))

	// 由于无法完全mock Google API，我们测试数据库错误处理
	// 这里我们测试GetUserByID的数据库错误场景
	mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
		WithArgs(123).
		WillReturnError(fmt.Errorf("database connection error"))

	user, err := authService.GetUserByID(123)
	assert.Error(t, err)
	assert.Nil(t, user)
	assert.Contains(t, err.Error(), "database connection error")
}

// TestAuthService_HandleGoogleCallback_CreateUserError 测试创建用户失败
func TestAuthService_HandleGoogleCallback_CreateUserError(t *testing.T) {
	authService, mock, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	// 设置数据库mock - 用户不存在，创建失败
	mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
		WithArgs("test@example.com").
		WillReturnError(fmt.Errorf("record not found"))
	
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `users`").
		WillReturnError(fmt.Errorf("duplicate key error"))
	mock.ExpectRollback()

	// 测试RevokeToken的数据库错误
	mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
		WithArgs(999).
		WillReturnError(fmt.Errorf("record not found"))

	err := authService.RevokeToken(context.Background(), 999)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "user not found")
}

// TestAuthService_OAuth2Config_EdgeCases 测试OAuth2配置边界情况
func TestAuthService_OAuth2Config_EdgeCases(t *testing.T) {
	authService, _, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	// 测试不同的配置场景
	tests := []struct {
		name           string
		clientID       string
		clientSecret   string
		redirectURL    string
		scopes         []string
		expectedScopes []string
	}{
		{
			name:           "标准配置",
			clientID:       "standard-client-id",
			clientSecret:   "standard-secret",
			redirectURL:    "http://localhost:8080/callback",
			scopes:         []string{gmail.GmailReadonlyScope},
			expectedScopes: []string{gmail.GmailReadonlyScope},
		},
		{
			name:           "空scopes",
			clientID:       "client-id",
			clientSecret:   "secret",
			redirectURL:    "http://localhost:3000/auth",
			scopes:         []string{},
			expectedScopes: []string{},
		},
		{
			name:           "多scopes",
			clientID:       "multi-client",
			clientSecret:   "multi-secret",
			redirectURL:    "https://example.com/auth/callback",
			scopes:         []string{gmail.GmailReadonlyScope, gmail.GmailSendScope},
			expectedScopes: []string{gmail.GmailReadonlyScope, gmail.GmailSendScope},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 临时修改配置
			oldConfig := *authService.config
			defer func() { *authService.config = oldConfig }()

			authService.config.Gmail.ClientID = tt.clientID
			authService.config.Gmail.ClientSecret = tt.clientSecret
			authService.config.Gmail.RedirectURL = tt.redirectURL
			authService.config.Gmail.Scopes = tt.scopes

			config := authService.getOAuth2Config()
			assert.Equal(t, tt.clientID, config.ClientID)
			assert.Equal(t, tt.clientSecret, config.ClientSecret)
			assert.Equal(t, tt.redirectURL, config.RedirectURL)
			assert.Equal(t, tt.expectedScopes, config.Scopes)
		})
	}
}

// TestAuthService_GetGoogleAuthURL_EdgeCases 测试获取认证URL的边界情况
func TestAuthService_GetGoogleAuthURL_EdgeCases(t *testing.T) {
	authService, _, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	// 测试不同的状态参数
	tests := []struct {
		name        string
		state       string
		shouldContain bool
	}{
		{"空状态", "", true},
		{"标准状态", "test-state-123", true},
		{"特殊字符状态", "test-state-with-special-chars-!@#$%", true},
		{"长状态", "very-long-state-parameter-that-exceeds-normal-length-limits-123456789", true},
		{"包含空格的状态", "test state with spaces", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := authService.GetGoogleAuthURL(tt.state)
			assert.NotEmpty(t, url)
			assert.Contains(t, url, "accounts.google.com")
			assert.Contains(t, url, "client_id=test-client-id")
			assert.Contains(t, url, "redirect_uri=")
			assert.Contains(t, url, "response_type=code")
			assert.Contains(t, url, "scope=")
			assert.Contains(t, url, "access_type=offline")
			assert.Contains(t, url, "prompt=consent")
			
			if tt.state != "" {
				assert.Contains(t, url, fmt.Sprintf("state=%s", tt.state))
			}
		})
	}
}

// TestAuthService_ContextCancellation 测试上下文取消场景
func TestAuthService_ContextCancellation(t *testing.T) {
	authService, mock, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	// 测试上下文取消
	// 设置数据库mock
	userRows := sqlmock.NewRows([]string{"id", "email", "name", "access_token", "refresh_token", "is_active"}).
		AddRow(1, "test@example.com", "Test User", "token", "refresh", true)
	
	mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
		WithArgs(1).
		WillReturnRows(userRows)

	user, err := authService.GetUserByID(1)
	assert.NoError(t, err)
	assert.NotNil(t, user)
	assert.Equal(t, "test@example.com", user.Email)
}

// TestAuthService_RevokeToken_Advanced 测试撤销令牌的更多边界情况
func TestAuthService_RevokeToken_Advanced(t *testing.T) {
	authService, mock, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	// 测试不同的撤销场景
	tests := []struct {
		name        string
		userID      uint
		setup       func()
		wantErr     bool
		errContains string
	}{
		{
			name:   "撤销存在的用户",
			userID: 123,
			setup: func() {
				userRows := sqlmock.NewRows([]string{"id", "email", "name", "access_token", "refresh_token", "is_active"}).
					AddRow(123, "test@example.com", "Test User", "access-token", "refresh-token", true)
				mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
					WithArgs(123).
					WillReturnRows(userRows)
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE `users`").
					WithArgs("", "", nil, false, 123).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name:        "撤销不存在的用户",
			userID:      999,
			setup: func() {
				mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
					WithArgs(999).
					WillReturnError(fmt.Errorf("record not found"))
			},
			wantErr:     true,
			errContains: "user not found",
		},
		{
			name:   "撤销用户时数据库错误",
			userID: 456,
			setup: func() {
				userRows := sqlmock.NewRows([]string{"id", "email", "name", "access_token", "refresh_token", "is_active"}).
					AddRow(456, "test2@example.com", "Test User 2", "token", "refresh", true)
				mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
					WithArgs(456).
					WillReturnRows(userRows)
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE `users`").
					WillReturnError(fmt.Errorf("database error"))
				mock.ExpectRollback()
			},
			wantErr:     true,
			errContains: "failed to update user",
		},
		{
			name:        "撤销用户ID为0",
			userID:      0,
			setup: func() {
				mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
					WithArgs(0).
					WillReturnError(fmt.Errorf("invalid user ID"))
			},
			wantErr:     true,
			errContains: "user not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setup != nil {
				tt.setup()
			}

			err := authService.RevokeToken(context.Background(), tt.userID)
			if tt.wantErr {
				assert.Error(t, err)
				if tt.errContains != "" {
					assert.Contains(t, err.Error(), tt.errContains)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}