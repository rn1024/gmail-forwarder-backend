package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAuthService_HandleGoogleCallback_Basic 测试HandleGoogleCallback的基本功能
func TestAuthService_HandleGoogleCallback_Basic(t *testing.T) {
	authService, _, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	// 测试无效授权码
	t.Run("invalid authorization code", func(t *testing.T) {
		ctx := context.Background()
		user, err := authService.HandleGoogleCallback(ctx, "invalid-code")
		
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to exchange code")
		assert.Nil(t, user)
	})

	// 测试空授权码
	t.Run("empty authorization code", func(t *testing.T) {
		ctx := context.Background()
		user, err := authService.HandleGoogleCallback(ctx, "")
		
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to exchange code")
		assert.Nil(t, user)
	})
}

// TestAuthService_getUserInfo_Basic 测试getUserInfo的基本功能
func TestAuthService_getUserInfo_Basic(t *testing.T) {
	authService, _, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	// 测试无效token
	t.Run("invalid token", func(t *testing.T) {
		ctx := context.Background()
		userInfo, err := authService.getUserInfo(ctx, nil)
		
		assert.Error(t, err)
		assert.Nil(t, userInfo)
	})
}

// TestAuthService_HandleGoogleCallback_Context 测试上下文处理
func TestAuthService_HandleGoogleCallback_Context(t *testing.T) {
	authService, _, cleanup := setupAuthServiceTest(t)
	defer cleanup()

	// 测试上下文取消
	t.Run("context cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel() // 立即取消上下文

		user, err := authService.HandleGoogleCallback(ctx, "valid-code")
		
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "context canceled")
		assert.Nil(t, user)
	})
}