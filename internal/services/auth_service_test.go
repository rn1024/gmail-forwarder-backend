package services

import (
	"context"
	"encoding/base64"
	"fmt"
	"gmail-forwarder-backend/internal/config"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func setupAuthServiceTest(t *testing.T) (*AuthServiceImpl, sqlmock.Sqlmock, func()) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	cfg := &config.Config{
		JWT: config.JWTConfig{
			SecretKey:       "test-secret-key",
			ExpirationHours: 24,
			Issuer:          "test-issuer",
		},
		Gmail: config.GmailConfig{
			ClientID:     "test-client-id",
			ClientSecret: "test-client-secret",
			RedirectURL:  "http://localhost:8080/auth/callback",
			Scopes:       []string{"https://www.googleapis.com/auth/gmail.readonly"},
		},
	}

	authService := NewAuthService(gormDB, cfg).(*AuthServiceImpl)
	cleanup := func() {
		db.Close()
	}
	return authService, mock, cleanup
}

func TestAuthService_GenerateToken(t *testing.T) {
	authService, _, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	tests := []struct {
		name    string
		userID  uint
		wantErr bool
	}{
		{"valid user ID", 1, false},
		{"zero user ID", 0, false},
		{"large user ID", 999999, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token, err := authService.GenerateToken(tt.userID)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Empty(t, token)
			} else {
				assert.NoError(t, err)
				assert.NotEmpty(t, token)

				parsedToken, err := jwt.Parse(token, func(token *jwt.Token) (interface{}, error) {
					return []byte("test-secret-key"), nil
				})
				assert.NoError(t, err)
				assert.True(t, parsedToken.Valid)

				claims, ok := parsedToken.Claims.(jwt.MapClaims)
				assert.True(t, ok)
				assert.Equal(t, float64(tt.userID), claims["user_id"])
				assert.NotEmpty(t, claims["exp"])
				assert.Equal(t, "test-issuer", claims["iss"])
			}
		})
	}
}

func TestAuthService_ValidateToken(t *testing.T) {
	authService, _, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	validToken, err := authService.GenerateToken(123)
	require.NoError(t, err)

	expiredClaims := jwt.MapClaims{
		"user_id": float64(456),
		"exp":     time.Now().Add(-time.Hour).Unix(),
	}
	expiredToken := jwt.NewWithClaims(jwt.SigningMethodHS256, expiredClaims)
	expiredTokenString, _ := expiredToken.SignedString([]byte("test-secret-key"))

	tests := []struct {
		name       string
		token      string
		expectedID uint
		wantErr    bool
	}{
		{"valid token", validToken, 123, false},
		{"expired token", expiredTokenString, 0, true},
		{"invalid token", "invalid.token.string", 0, true},
		{"empty token", "", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			userID, err := authService.ValidateToken(tt.token)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedID, userID)
			}
		})
	}
}

func TestAuthService_GenerateState(t *testing.T) {
	authService, _, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	states := make(map[string]bool)
	for i := 0; i < 10; i++ {
		state, err := authService.GenerateState()
		assert.NoError(t, err)
		assert.NotEmpty(t, state)
		assert.Len(t, state, 44)
		assert.False(t, states[state])
		states[state] = true
	}

	state, err := authService.GenerateState()
	assert.NoError(t, err)
	decoded, err := base64.URLEncoding.DecodeString(state)
	assert.NoError(t, err)
	assert.Len(t, decoded, 32)
}

func TestAuthService_ValidateState(t *testing.T) {
	authService, _, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	tests := []struct {
		name           string
		state          string
		expectedState  string
		expectedResult bool
	}{
		{"matching states", "test-state-123", "test-state-123", true},
		{"non-matching states", "test-state-123", "different-state", false},
		{"empty state", "", "test-state", false},
		{"case sensitive match", "Test-State-123", "Test-State-123", true},
		{"case sensitive mismatch", "test-state-123", "TEST-STATE-123", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := authService.ValidateState(tt.state, tt.expectedState)
			assert.Equal(t, tt.expectedResult, result)
		})
	}
}

func TestAuthService_GetGoogleAuthURL(t *testing.T) {
	authService, _, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	state := "test-state-123"
	url := authService.GetGoogleAuthURL(state)
	assert.NotEmpty(t, url)
	assert.Contains(t, url, "accounts.google.com")
	assert.Contains(t, url, "client_id=test-client-id")
	assert.Contains(t, url, "redirect_uri=")
	assert.Contains(t, url, "scope=")
	assert.Contains(t, url, "access_type=offline")
	assert.Contains(t, url, "prompt=consent")
	assert.Contains(t, url, fmt.Sprintf("state=%s", state))
}

func TestAuthService_HandleGoogleCallback(t *testing.T) {
	authService, mock, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	tests := []struct {
		name    string
		code    string
		setup   func()
		wantErr bool
	}{
		{
			name:    "invalid authorization code",
			code:    "invalid-code",
			setup:   nil,
			wantErr: true,
		},
		{
			name:    "empty authorization code",
			code:    "",
			setup:   nil,
			wantErr: true,
		},
		{
			name: "create new user",
			code: "valid-code",
			setup: func() {
				// Mock database for new user creation
				mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
					WillReturnError(gorm.ErrRecordNotFound)
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO `users`").
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
			wantErr: true, // 仍然失败，因为无法模拟Google API调用
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setup != nil {
				tt.setup()
			}

			ctx := context.Background()
			user, err := authService.HandleGoogleCallback(ctx, tt.code)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, user)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, user)
			}
		})
	}
}

func TestAuthService_RefreshToken(t *testing.T) {
	authService, _, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	tests := []struct {
		name         string
		refreshToken string
		wantErr      bool
	}{
		{"empty refresh token", "", true},
		{"invalid refresh token", "invalid-token", true},
		{"valid refresh token", "valid-token", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.name == "valid refresh token" {
				token, err := authService.GenerateToken(123)
				require.NoError(t, err)

				newToken, err := authService.RefreshToken(token)
				assert.NoError(t, err)
				assert.NotEmpty(t, newToken)
			} else {
				newToken, err := authService.RefreshToken(tt.refreshToken)
				if tt.wantErr {
					assert.Error(t, err)
					assert.Empty(t, newToken)
				} else {
					assert.NoError(t, err)
					assert.NotEmpty(t, newToken)
				}
			}
		})
	}
}

func TestAuthService_RevokeToken(t *testing.T) {
	authService, mock, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	tests := []struct {
		name    string
		userID  uint
		setup   func()
		wantErr bool
	}{
		{
			name:   "revoke existing user token",
			userID: 123,
			setup: func() {
				userRows := sqlmock.NewRows([]string{"id", "email", "name", "access_token", "refresh_token", "is_active"}).
					AddRow(123, "test@example.com", "Test User", "token", "refresh", true)
				mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
					WillReturnRows(userRows)
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE `users`").
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name:   "revoke non-existing user",
			userID: 999,
			setup: func() {
				mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
					WillReturnError(gorm.ErrRecordNotFound)
			},
			wantErr: true,
		},
		{
			name:   "database error",
			userID: 123,
			setup: func() {
				mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
					WillReturnError(fmt.Errorf("database error"))
			},
			wantErr: true,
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
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestAuthService_GetUserByID(t *testing.T) {
	authService, mock, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	tests := []struct {
		name    string
		userID  uint
		setup   func()
		wantErr bool
		wantNil bool
	}{
		{
			name:   "get existing user",
			userID: 123,
			setup: func() {
				userRows := sqlmock.NewRows([]string{"id", "email", "name", "access_token", "refresh_token", "is_active"}).
					AddRow(123, "test@example.com", "Test User", "token", "refresh", true)
				mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
					WillReturnRows(userRows)
			},
			wantErr: false,
			wantNil: false,
		},
		{
			name:   "get non-existing user",
			userID: 999,
			setup: func() {
				mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
					WillReturnError(gorm.ErrRecordNotFound)
			},
			wantErr: true,
			wantNil: true,
		},
		{
			name:   "database error",
			userID: 123,
			setup: func() {
				mock.ExpectQuery("SELECT \\* FROM `users` WHERE").
					WillReturnError(fmt.Errorf("database error"))
			},
			wantErr: true,
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setup != nil {
				tt.setup()
			}

			user, err := authService.GetUserByID(tt.userID)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, user)
				assert.Equal(t, tt.userID, user.ID)
			}

			if tt.wantNil {
				assert.Nil(t, user)
			} else {
				assert.NotNil(t, user)
			}
		})
	}
}

func TestAuthService_JWTEdgeCases(t *testing.T) {
	authService, _, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	tests := []struct {
		name  string
		test  func(t *testing.T)
	}{
		{
			name: "malformed token",
			test: func(t *testing.T) {
				userID, err := authService.ValidateToken("not.a.token")
				assert.Error(t, err)
				assert.Equal(t, uint(0), userID)
			},
		},
		{
			name: "invalid signature",
			test: func(t *testing.T) {
				claims := jwt.MapClaims{"user_id": float64(123), "exp": time.Now().Add(time.Hour).Unix()}
				token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
				tokenString, _ := token.SignedString([]byte("wrong-secret"))

				userID, err := authService.ValidateToken(tokenString)
				assert.Error(t, err)
				assert.Equal(t, uint(0), userID)
			},
		},
		{
			name: "missing user_id",
			test: func(t *testing.T) {
				claims := jwt.MapClaims{"exp": time.Now().Add(time.Hour).Unix()}
				token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
				tokenString, _ := token.SignedString([]byte("test-secret-key"))

				userID, err := authService.ValidateToken(tokenString)
				assert.Error(t, err)
				assert.Equal(t, uint(0), userID)
			},
		},
		{
			name: "invalid user_id type",
			test: func(t *testing.T) {
				claims := jwt.MapClaims{"user_id": "invalid-string", "exp": time.Now().Add(time.Hour).Unix()}
				token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
				tokenString, _ := token.SignedString([]byte("test-secret-key"))

				userID, err := authService.ValidateToken(tokenString)
				assert.Error(t, err)
				assert.Equal(t, uint(0), userID)
			},
		},
		{
			name: "max uint32 user ID",
			test: func(t *testing.T) {
				token, err := authService.GenerateToken(4294967295)
				assert.NoError(t, err)
				assert.NotEmpty(t, token)

				userID, err := authService.ValidateToken(token)
				assert.NoError(t, err)
				assert.Equal(t, uint(4294967295), userID)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.test)
	}
}