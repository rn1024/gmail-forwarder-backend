package services

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"gmail-forwarder-backend/internal/config"
	"gmail-forwarder-backend/internal/models"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
	"gorm.io/gorm"
)

// AuthServiceImpl 认证服务实现
type AuthServiceImpl struct {
	db     *gorm.DB
	config *config.Config
}

// NewAuthService 创建认证服务实例
func NewAuthService(db *gorm.DB, cfg *config.Config) AuthService {
	return &AuthServiceImpl{
		db:     db,
		config: cfg,
	}
}

// GenerateToken 生成JWT令牌
func (s *AuthServiceImpl) GenerateToken(userID uint) (string, error) {
	// 创建JWT声明
	claims := jwt.MapClaims{
		"user_id": userID,
		"exp":     time.Now().Add(time.Duration(s.config.JWT.ExpirationHours) * time.Hour).Unix(),
		"iat":     time.Now().Unix(),
		"iss":     s.config.JWT.Issuer,
	}

	// 创建令牌
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	// 签名令牌
	tokenString, err := token.SignedString([]byte(s.config.JWT.SecretKey))
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}

	return tokenString, nil
}

// ValidateToken 验证JWT令牌
func (s *AuthServiceImpl) ValidateToken(tokenString string) (uint, error) {
	// 解析令牌
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		// 验证签名方法
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.config.JWT.SecretKey), nil
	})

	if err != nil {
		return 0, fmt.Errorf("failed to parse token: %w", err)
	}

	// 验证令牌有效性
	if !token.Valid {
		return 0, fmt.Errorf("invalid token")
	}

	// 提取用户ID
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return 0, fmt.Errorf("invalid token claims")
	}

	userIDFloat, ok := claims["user_id"].(float64)
	if !ok {
		return 0, fmt.Errorf("invalid user_id in token")
	}

	return uint(userIDFloat), nil
}

// RefreshToken 刷新JWT令牌
func (s *AuthServiceImpl) RefreshToken(tokenString string) (string, error) {
	// 尝试解析令牌（忽略过期错误）
	token, err := jwt.ParseWithClaims(tokenString, jwt.MapClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.config.JWT.SecretKey), nil
	})

	// 即使令牌过期，我们也可以提取claims
	if token == nil {
		return "", fmt.Errorf("failed to parse token: %w", err)
	}

	// 提取用户ID
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return "", fmt.Errorf("invalid token claims")
	}

	userIDFloat, ok := claims["user_id"].(float64)
	if !ok {
		return "", fmt.Errorf("invalid user_id in token")
	}

	// 生成新令牌
	return s.GenerateToken(uint(userIDFloat))
}

// GetGoogleAuthURL 获取Google OAuth2认证URL
func (s *AuthServiceImpl) GetGoogleAuthURL(state string) string {
	oauth2Config := s.getOAuth2Config()
	return oauth2Config.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.ApprovalForce)
}

// HandleGoogleCallback 处理Google OAuth2回调
func (s *AuthServiceImpl) HandleGoogleCallback(ctx context.Context, code string) (*models.User, error) {
	oauth2Config := s.getOAuth2Config()

	// 交换授权码获取令牌
	token, err := oauth2Config.Exchange(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("failed to exchange code: %w", err)
	}

	// 获取用户信息
	userInfo, err := s.getUserInfo(ctx, token)
	if err != nil {
		return nil, fmt.Errorf("failed to get user info: %w", err)
	}

	// 查找或创建用户
	var user models.User
	result := s.db.Where("email = ?", userInfo.Email).First(&user)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			// 创建新用户
			user = models.User{
				Email:        userInfo.Email,
				Name:         userInfo.Name,
				AccessToken:  token.AccessToken,
				RefreshToken: token.RefreshToken,
				TokenExpiry:  &token.Expiry,
				IsActive:     true,
			}

			if err := s.db.Create(&user).Error; err != nil {
				return nil, fmt.Errorf("failed to create user: %w", err)
			}
		} else {
			return nil, fmt.Errorf("failed to query user: %w", result.Error)
		}
	} else {
		// 更新现有用户的令牌
		user.AccessToken = token.AccessToken
		if token.RefreshToken != "" {
			user.RefreshToken = token.RefreshToken
		}
		user.TokenExpiry = &token.Expiry
		user.IsActive = true

		if err := s.db.Save(&user).Error; err != nil {
			return nil, fmt.Errorf("failed to update user: %w", err)
		}
	}

	return &user, nil
}

// GenerateState 生成OAuth2状态参数
func (s *AuthServiceImpl) GenerateState() (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return "", fmt.Errorf("failed to generate random state: %w", err)
	}
	return base64.URLEncoding.EncodeToString(b), nil
}

// ValidateState 验证OAuth2状态参数
func (s *AuthServiceImpl) ValidateState(state, expectedState string) bool {
	return state != "" && state == expectedState
}

// getOAuth2Config 获取OAuth2配置
func (s *AuthServiceImpl) getOAuth2Config() *oauth2.Config {
	return &oauth2.Config{
		ClientID:     s.config.Gmail.ClientID,
		ClientSecret: s.config.Gmail.ClientSecret,
		RedirectURL:  s.config.Gmail.RedirectURL,
		Scopes:       s.config.Gmail.Scopes,
		Endpoint:     google.Endpoint,
	}
}

// UserInfo 用户信息结构
type UserInfo struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

// getUserInfo 获取用户信息
func (s *AuthServiceImpl) getUserInfo(ctx context.Context, token *oauth2.Token) (*UserInfo, error) {
	// 创建HTTP客户端
	client := s.getOAuth2Config().Client(ctx, token)

	// 创建Gmail服务
	gmailService, err := gmail.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("failed to create gmail service: %w", err)
	}

	// 获取用户profile
	profile, err := gmailService.Users.GetProfile("me").Do()
	if err != nil {
		return nil, fmt.Errorf("failed to get user profile: %w", err)
	}

	return &UserInfo{
		Email: profile.EmailAddress,
		Name:  profile.EmailAddress, // Gmail API不直接提供用户名，使用邮箱地址
	}, nil
}

// RevokeToken 撤销用户令牌
func (s *AuthServiceImpl) RevokeToken(ctx context.Context, userID uint) error {
	// 获取用户信息
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}

	// 清除用户令牌
	user.AccessToken = ""
	user.RefreshToken = ""
	user.TokenExpiry = nil
	user.IsActive = false

	if err := s.db.Save(&user).Error; err != nil {
		return fmt.Errorf("failed to update user: %w", err)
	}

	return nil
}

// GetUserByID 根据ID获取用户
func (s *AuthServiceImpl) GetUserByID(userID uint) (*models.User, error) {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	return &user, nil
}