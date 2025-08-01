package models

import (
	"time"

	"gorm.io/gorm"
)

// User 用户模型
type User struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`

	Email        string `gorm:"uniqueIndex;not null;size:255" json:"email" validate:"required,email"`
	Name         string `gorm:"not null;size:100" json:"name" validate:"required,min=1,max=100"`
	AccessToken  string `gorm:"type:text" json:"-"`
	RefreshToken string `gorm:"type:text" json:"-"`
	TokenExpiry  *time.Time `json:"token_expiry,omitempty"`
	LastSyncAt   *time.Time `json:"last_sync_at,omitempty"`
	IsActive     bool       `gorm:"default:true" json:"is_active"`

	// 关联关系
	ForwardTargets []ForwardTarget `gorm:"foreignKey:UserID" json:"forward_targets,omitempty"`
	EmailLogs      []EmailLog      `gorm:"foreignKey:UserID" json:"email_logs,omitempty"`
}

// ForwardTarget 转发目标模型
type ForwardTarget struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`

	UserID      uint   `gorm:"not null;index" json:"user_id" validate:"required"`
	Keyword     string `gorm:"not null;size:255" json:"keyword" validate:"required,min=1,max=255"`
	TargetEmail string `gorm:"not null;size:255" json:"target_email" validate:"required,email"`
	Description string `gorm:"size:500" json:"description" validate:"max=500"`
	IsActive    bool   `gorm:"default:true" json:"is_active"`
	Priority    int    `gorm:"default:0" json:"priority"` // 优先级，数字越大优先级越高
	MatchCount  int    `gorm:"default:0" json:"match_count"` // 匹配次数统计

	// 关联关系
	User      User       `gorm:"foreignKey:UserID" json:"user,omitempty"`
	EmailLogs []EmailLog `gorm:"foreignKey:ForwardTargetID" json:"email_logs,omitempty"`
}

// EmailLog 邮件日志模型
type EmailLog struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`

	UserID           uint    `gorm:"not null;index" json:"user_id" validate:"required"`
	ForwardTargetID  *uint   `gorm:"index" json:"forward_target_id,omitempty"`
	GmailMessageID   string  `gorm:"not null;uniqueIndex;size:255" json:"gmail_message_id" validate:"required"`
	Subject          string  `gorm:"type:text" json:"subject"`
	Sender           string  `gorm:"not null;size:255" json:"sender" validate:"required,email"`
	Recipient        string  `gorm:"not null;size:255" json:"recipient" validate:"required,email"`
	MatchedKeyword   *string `gorm:"size:255" json:"matched_keyword,omitempty"`
	Status           string  `gorm:"not null;default:'pending';size:20" json:"status" validate:"required,oneof=pending processing forwarded failed skipped"` // pending, processing, forwarded, failed, skipped
	ErrorMessage     *string `gorm:"type:text" json:"error_message,omitempty"`
	ProcessedAt      *time.Time `json:"processed_at,omitempty"`
	RetryCount       int     `gorm:"default:0" json:"retry_count"` // 重试次数
	EmailSize        int64   `gorm:"default:0" json:"email_size"` // 邮件大小(字节)

	// 关联关系
	User          User           `gorm:"foreignKey:UserID" json:"user,omitempty"`
	ForwardTarget *ForwardTarget `gorm:"foreignKey:ForwardTargetID" json:"forward_target,omitempty"`
}

// SystemConfig 系统配置模型
type SystemConfig struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`

	Key         string `gorm:"uniqueIndex;not null;size:100" json:"key" validate:"required,min=1,max=100"`
	Value       string `gorm:"type:text" json:"value"`
	Description string `gorm:"type:text" json:"description"`
	DataType    string `gorm:"size:20;default:'string'" json:"data_type" validate:"oneof=string int bool float json"` // 数据类型
	IsActive    bool   `gorm:"default:true" json:"is_active"`
	IsReadonly  bool   `gorm:"default:false" json:"is_readonly"` // 是否只读
}

// TableName 指定表名
func (User) TableName() string {
	return "users"
}

func (ForwardTarget) TableName() string {
	return "forward_targets"
}

func (EmailLog) TableName() string {
	return "email_logs"
}

func (SystemConfig) TableName() string {
	return "system_configs"
}

// EmailStatus 邮件状态常量
const (
	EmailStatusPending    = "pending"
	EmailStatusProcessing = "processing"
	EmailStatusForwarded  = "forwarded"
	EmailStatusFailed     = "failed"
	EmailStatusSkipped    = "skipped"
)

// ConfigDataType 配置数据类型常量
const (
	ConfigTypeString = "string"
	ConfigTypeInt    = "int"
	ConfigTypeBool   = "bool"
	ConfigTypeFloat  = "float"
	ConfigTypeJSON   = "json"
)

// 默认系统配置键
const (
	ConfigKeyEmailCheckInterval = "email_check_interval"     // 邮件检查间隔(秒)
	ConfigKeyMaxRetryCount      = "max_retry_count"           // 最大重试次数
	ConfigKeyRetryDelay         = "retry_delay"               // 重试延迟(秒)
	ConfigKeyMaxEmailSize       = "max_email_size"            // 最大邮件大小(MB)
	ConfigKeyEnableDebugLog     = "enable_debug_log"          // 启用调试日志
	ConfigKeyGmailBatchSize     = "gmail_batch_size"          // Gmail批量处理大小
	ConfigKeyForwardTimeout     = "forward_timeout"           // 转发超时时间(秒)
)