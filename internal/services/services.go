package services

import (
	"context"
	"fmt"
	"gmail-forwarder-backend/internal/config"
	"gmail-forwarder-backend/internal/db"
	"gmail-forwarder-backend/internal/models"
)

// Services 服务容器
type Services struct {
	Config       *config.Config
	Email        EmailService
	Auth         AuthService
	User         UserService
	SystemConfig ConfigService
	Parser       ParserService
	Router       RouterService
	Forwarder    ForwarderService
	Scheduler    SchedulerService
	Metrics      MetricsService
}

// EmailService 邮件服务接口
type EmailService interface {
	ProcessEmails(ctx context.Context, userID uint) error
	ForwardEmail(ctx context.Context, emailLog *models.EmailLog, targetEmail string) error
}

// AuthService 认证服务接口
type AuthService interface {
	GenerateToken(userID uint) (string, error)
	ValidateToken(token string) (uint, error)
	RefreshToken(refreshToken string) (string, error)
	GenerateState() (string, error)
	GetGoogleAuthURL(state string) string
	HandleGoogleCallback(ctx context.Context, code string) (*models.User, error)
	ValidateState(state, expectedState string) bool
}

// ConfigService 系统配置服务接口
type ConfigService interface {
	// 配置获取
	GetConfig(key string) (*models.SystemConfig, error)
	GetConfigValue(key string) (string, error)
	GetConfigValueWithDefault(key, defaultValue string) string
	GetConfigInt(key string) (int, error)
	GetConfigIntWithDefault(key string, defaultValue int) int
	GetConfigBool(key string) (bool, error)
	GetConfigBoolWithDefault(key string, defaultValue bool) bool

	// 配置设置
	SetConfig(key, value, description, dataType string) error
	DeleteConfig(key string) error
	UpdateConfigDescription(key, description string) error
	ToggleReadonlyStatus(key string) error

	// 配置查询
	GetAllConfigs() ([]models.SystemConfig, error)
	GetConfigsByType(dataType string) ([]models.SystemConfig, error)

	// 初始化
	InitializeDefaultConfigs() error
}

// UserService 用户服务接口
type UserService interface {
	// 用户管理
	GetUser(userID uint) (*models.User, error)
	GetUserByEmail(email string) (*models.User, error)
	CreateUser(email, name string) (*models.User, error)
	UpdateUser(userID uint, updates map[string]interface{}) error
	DeleteUser(userID uint) error

	// 转发目标管理
	CreateForwardTarget(userID uint, target *models.ForwardTarget) error
	GetForwardTargets(userID uint, activeOnly bool) ([]models.ForwardTarget, error)
	GetForwardTarget(userID, targetID uint) (*models.ForwardTarget, error)
	UpdateForwardTarget(userID, targetID uint, updates map[string]interface{}) error
	DeleteForwardTarget(userID, targetID uint) error
	ToggleForwardTargetStatus(userID, targetID uint) error
	BatchUpdateForwardTargetPriority(userID uint, priorities map[uint]int) error

	// 邮件日志管理
	GetEmailLogs(userID uint, limit, offset int, status string) ([]models.EmailLog, int64, error)
	GetEmailLogStats(userID uint) (map[string]int64, error)
}

// NewServices 创建服务容器
func NewServices(cfg *config.Config) *Services {
	return &Services{
		Config: cfg,
	}
}

// Init 初始化所有服务
func (s *Services) Init() error {
	// 获取数据库连接
	db := db.GetDB()
	if db == nil {
		return fmt.Errorf("database connection is nil")
	}

	// 初始化各个服务
	s.Auth = NewAuthService(db, s.Config)
	s.User = NewUserService(db)
	s.SystemConfig = NewConfigService(db)
	s.Parser = NewParserService()
	s.Router = NewRouterService(db)
	s.Forwarder = NewForwarderService(db, s.Config)
	s.Email = NewEmailService(db, s.Config, nil) // logger可以后续添加
	s.Scheduler = NewSchedulerService(db, s)
	s.Metrics = NewMetricsService()
	
	// 设置EmailService的依赖关系
	if emailImpl, ok := s.Email.(*EmailServiceImpl); ok {
		emailImpl.SetDependencies(s.Parser, s.Router, s.Forwarder)
	}

	// 初始化默认配置
	if err := s.SystemConfig.InitializeDefaultConfigs(); err != nil {
		return fmt.Errorf("failed to initialize default configs: %w", err)
	}

	return nil
}

// Close 关闭所有服务
func (s *Services) Close() error {
	// 目前没有需要特别清理的资源
	return nil
}