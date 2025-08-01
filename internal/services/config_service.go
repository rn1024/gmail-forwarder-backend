package services

import (
	"fmt"
	"gmail-forwarder-backend/internal/models"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

// ConfigServiceImpl 系统配置服务实现
type ConfigServiceImpl struct {
	db *gorm.DB
}

// NewConfigService 创建系统配置服务实例
func NewConfigService(db *gorm.DB) ConfigService {
	return &ConfigServiceImpl{
		db: db,
	}
}

// GetConfig 获取配置值
func (s *ConfigServiceImpl) GetConfig(key string) (*models.SystemConfig, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("config key cannot be empty")
	}

	var config models.SystemConfig
	if err := s.db.Where("key = ?", key).First(&config).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("config key '%s' not found", key)
		}
		return nil, fmt.Errorf("failed to get config: %w", err)
	}

	return &config, nil
}

// GetConfigValue 获取配置值（字符串）
func (s *ConfigServiceImpl) GetConfigValue(key string) (string, error) {
	config, err := s.GetConfig(key)
	if err != nil {
		return "", err
	}
	return config.Value, nil
}

// GetConfigValueWithDefault 获取配置值，如果不存在则返回默认值
func (s *ConfigServiceImpl) GetConfigValueWithDefault(key, defaultValue string) string {
	value, err := s.GetConfigValue(key)
	if err != nil {
		return defaultValue
	}
	return value
}

// GetConfigInt 获取整数配置值
func (s *ConfigServiceImpl) GetConfigInt(key string) (int, error) {
	value, err := s.GetConfigValue(key)
	if err != nil {
		return 0, err
	}

	intValue, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("config value '%s' is not a valid integer: %w", value, err)
	}

	return intValue, nil
}

// GetConfigIntWithDefault 获取整数配置值，如果不存在或无效则返回默认值
func (s *ConfigServiceImpl) GetConfigIntWithDefault(key string, defaultValue int) int {
	value, err := s.GetConfigInt(key)
	if err != nil {
		return defaultValue
	}
	return value
}

// GetConfigBool 获取布尔配置值
func (s *ConfigServiceImpl) GetConfigBool(key string) (bool, error) {
	value, err := s.GetConfigValue(key)
	if err != nil {
		return false, err
	}

	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "true", "1", "yes", "on":
		return true, nil
	case "false", "0", "no", "off":
		return false, nil
	default:
		return false, fmt.Errorf("config value '%s' is not a valid boolean", value)
	}
}

// GetConfigBoolWithDefault 获取布尔配置值，如果不存在或无效则返回默认值
func (s *ConfigServiceImpl) GetConfigBoolWithDefault(key string, defaultValue bool) bool {
	value, err := s.GetConfigBool(key)
	if err != nil {
		return defaultValue
	}
	return value
}

// SetConfig 设置配置值
func (s *ConfigServiceImpl) SetConfig(key, value, description, dataType string) error {
	key = strings.TrimSpace(key)
	value = strings.TrimSpace(value)
	description = strings.TrimSpace(description)

	if key == "" {
		return fmt.Errorf("config key cannot be empty")
	}

	// 验证数据类型
	if err := s.validateConfigValue(value, dataType); err != nil {
		return fmt.Errorf("invalid config value: %w", err)
	}

	// 检查配置是否存在
	var existingConfig models.SystemConfig
	err := s.db.Where("key = ?", key).First(&existingConfig).Error

	if err == gorm.ErrRecordNotFound {
		// 创建新配置
		newConfig := &models.SystemConfig{
			Key:         key,
			Value:       value,
			Description: description,
			DataType:    dataType,
			IsReadonly:  false,
		}

		if err := s.db.Create(newConfig).Error; err != nil {
			return fmt.Errorf("failed to create config: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("failed to check existing config: %w", err)
	} else {
		// 更新现有配置
		if existingConfig.IsReadonly {
			return fmt.Errorf("config key '%s' is readonly", key)
		}

		updates := map[string]interface{}{
			"value":     value,
			"data_type": dataType,
		}

		if description != "" {
			updates["description"] = description
		}

		if err := s.db.Model(&existingConfig).Updates(updates).Error; err != nil {
			return fmt.Errorf("failed to update config: %w", err)
		}
	}

	return nil
}

// DeleteConfig 删除配置
func (s *ConfigServiceImpl) DeleteConfig(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("config key cannot be empty")
	}

	// 检查配置是否存在且不是只读的
	var config models.SystemConfig
	if err := s.db.Where("key = ?", key).First(&config).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("config key '%s' not found", key)
		}
		return fmt.Errorf("failed to get config: %w", err)
	}

	if config.IsReadonly {
		return fmt.Errorf("config key '%s' is readonly and cannot be deleted", key)
	}

	// 删除配置
	if err := s.db.Delete(&config).Error; err != nil {
		return fmt.Errorf("failed to delete config: %w", err)
	}

	return nil
}

// GetAllConfigs 获取所有配置
func (s *ConfigServiceImpl) GetAllConfigs() ([]models.SystemConfig, error) {
	var configs []models.SystemConfig
	if err := s.db.Order("key ASC").Find(&configs).Error; err != nil {
		return nil, fmt.Errorf("failed to get all configs: %w", err)
	}
	return configs, nil
}

// GetConfigsByType 根据数据类型获取配置
func (s *ConfigServiceImpl) GetConfigsByType(dataType string) ([]models.SystemConfig, error) {
	var configs []models.SystemConfig
	if err := s.db.Where("data_type = ?", dataType).Order("key ASC").Find(&configs).Error; err != nil {
		return nil, fmt.Errorf("failed to get configs by type: %w", err)
	}
	return configs, nil
}

// InitializeDefaultConfigs 初始化默认配置
func (s *ConfigServiceImpl) InitializeDefaultConfigs() error {
	defaultConfigs := []models.SystemConfig{
		{
			Key:         models.ConfigKeyEmailCheckInterval,
			Value:       "300", // 5分钟
			Description: "邮件检查间隔（秒）",
			DataType:    models.ConfigTypeInt,
			IsReadonly:  false,
		},
		{
			Key:         models.ConfigKeyMaxRetryCount,
			Value:       "3",
			Description: "邮件转发最大重试次数",
			DataType:    models.ConfigTypeInt,
			IsReadonly:  false,
		},
		{
			Key:         models.ConfigKeyRetryDelay,
			Value:       "60", // 1分钟
			Description: "重试延迟时间（秒）",
			DataType:    models.ConfigTypeInt,
			IsReadonly:  false,
		},
		{
			Key:         models.ConfigKeyGmailBatchSize,
			Value:       "50",
			Description: "批量处理邮件数量",
			DataType:    models.ConfigTypeInt,
			IsReadonly:  false,
		},
		{
			Key:         models.ConfigKeyMaxEmailSize,
			Value:       "25",
			Description: "最大邮件大小（MB）",
			DataType:    models.ConfigTypeInt,
			IsReadonly:  false,
		},
		{
			Key:         models.ConfigKeyEnableDebugLog,
			Value:       "false",
			Description: "是否启用调试日志",
			DataType:    models.ConfigTypeBool,
			IsReadonly:  false,
		},
		{
			Key:         models.ConfigKeyForwardTimeout,
			Value:       "30",
			Description: "转发超时时间（秒）",
			DataType:    models.ConfigTypeInt,
			IsReadonly:  false,
		},
	}

	// 开始事务
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// 逐个检查并创建默认配置
	for _, config := range defaultConfigs {
		var existingConfig models.SystemConfig
		err := tx.Where("key = ?", config.Key).First(&existingConfig).Error

		if err == gorm.ErrRecordNotFound {
			// 配置不存在，创建新配置
			if err := tx.Create(&config).Error; err != nil {
				tx.Rollback()
				return fmt.Errorf("failed to create default config '%s': %w", config.Key, err)
			}
		} else if err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to check existing config '%s': %w", config.Key, err)
		}
		// 如果配置已存在，跳过
	}

	// 提交事务
	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// validateConfigValue 验证配置值的数据类型
func (s *ConfigServiceImpl) validateConfigValue(value string, dataType string) error {
	switch dataType {
	case models.ConfigTypeString:
		// 字符串类型无需特殊验证
		return nil
	case models.ConfigTypeInt:
		if _, err := strconv.Atoi(value); err != nil {
			return fmt.Errorf("value '%s' is not a valid integer", value)
		}
		return nil
	case models.ConfigTypeBool:
		value = strings.ToLower(strings.TrimSpace(value))
		validBoolValues := []string{"true", "false", "1", "0", "yes", "no", "on", "off"}
		for _, validValue := range validBoolValues {
			if value == validValue {
				return nil
			}
		}
		return fmt.Errorf("value '%s' is not a valid boolean", value)
	case models.ConfigTypeFloat:
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return fmt.Errorf("value '%s' is not a valid float", value)
		}
		return nil
	case models.ConfigTypeJSON:
		// 简单的JSON格式检查
		value = strings.TrimSpace(value)
		if !strings.HasPrefix(value, "{") || !strings.HasSuffix(value, "}") {
			if !strings.HasPrefix(value, "[") || !strings.HasSuffix(value, "]") {
				return fmt.Errorf("value '%s' is not a valid JSON format", value)
			}
		}
		return nil
	default:
		return fmt.Errorf("unknown data type: %s", dataType)
	}
}

// UpdateConfigDescription 更新配置描述
func (s *ConfigServiceImpl) UpdateConfigDescription(key, description string) error {
	key = strings.TrimSpace(key)
	description = strings.TrimSpace(description)

	if key == "" {
		return fmt.Errorf("config key cannot be empty")
	}

	// 检查配置是否存在
	var config models.SystemConfig
	if err := s.db.Where("key = ?", key).First(&config).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("config key '%s' not found", key)
		}
		return fmt.Errorf("failed to get config: %w", err)
	}

	// 更新描述
	if err := s.db.Model(&config).Update("description", description).Error; err != nil {
		return fmt.Errorf("failed to update config description: %w", err)
	}

	return nil
}

// ToggleReadonlyStatus 切换配置的只读状态
func (s *ConfigServiceImpl) ToggleReadonlyStatus(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("config key cannot be empty")
	}

	// 获取配置
	var config models.SystemConfig
	if err := s.db.Where("key = ?", key).First(&config).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("config key '%s' not found", key)
		}
		return fmt.Errorf("failed to get config: %w", err)
	}

	// 切换只读状态
	config.IsReadonly = !config.IsReadonly

	// 保存更改
	if err := s.db.Save(&config).Error; err != nil {
		return fmt.Errorf("failed to toggle readonly status: %w", err)
	}

	return nil
}