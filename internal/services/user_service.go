package services

import (
	"fmt"
	"gmail-forwarder-backend/internal/models"
	"strings"

	"gorm.io/gorm"
)

// UserServiceImpl 用户服务实现
type UserServiceImpl struct {
	db *gorm.DB
}

// NewUserService 创建用户服务实例
func NewUserService(db *gorm.DB) UserService {
	return &UserServiceImpl{
		db: db,
	}
}

// GetUser 获取用户信息
func (s *UserServiceImpl) GetUser(userID uint) (*models.User, error) {
	var user models.User
	if err := s.db.Preload("ForwardTargets").First(&user, userID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	return &user, nil
}

// GetUserByEmail 通过邮箱获取用户信息
func (s *UserServiceImpl) GetUserByEmail(email string) (*models.User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		return nil, fmt.Errorf("email cannot be empty")
	}

	var user models.User
	if err := s.db.Preload("ForwardTargets").Where("email = ?", email).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	return &user, nil
}

// CreateUser 创建新用户
func (s *UserServiceImpl) CreateUser(email, name string) (*models.User, error) {
	// 清理和验证输入
	email = strings.TrimSpace(strings.ToLower(email))
	name = strings.TrimSpace(name)

	if email == "" {
		return nil, fmt.Errorf("email cannot be empty")
	}

	if name == "" {
		return nil, fmt.Errorf("name cannot be empty")
	}

	// 检查邮箱是否已存在
	var existingUser models.User
	if err := s.db.Where("email = ?", email).First(&existingUser).Error; err == nil {
		return nil, fmt.Errorf("user with email '%s' already exists", email)
	} else if err != gorm.ErrRecordNotFound {
		return nil, fmt.Errorf("failed to check existing user: %w", err)
	}

	// 创建新用户
	user := &models.User{
		Email:    email,
		Name:     name,
		IsActive: true,
	}

	if err := s.db.Create(user).Error; err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	return user, nil
}

// UpdateUser 更新用户信息
func (s *UserServiceImpl) UpdateUser(userID uint, updates map[string]interface{}) error {
	// 验证更新字段
	allowedFields := map[string]bool{
		"name":      true,
		"is_active": true,
	}

	validUpdates := make(map[string]interface{})
	for key, value := range updates {
		if allowedFields[key] {
			validUpdates[key] = value
		}
	}

	if len(validUpdates) == 0 {
		return fmt.Errorf("no valid fields to update")
	}

	// 执行更新
	result := s.db.Model(&models.User{}).Where("id = ?", userID).Updates(validUpdates)
	if result.Error != nil {
		return fmt.Errorf("failed to update user: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("user not found")
	}

	return nil
}

// DeleteUser 删除用户
func (s *UserServiceImpl) DeleteUser(userID uint) error {
	// 软删除用户（GORM会自动处理关联的软删除）
	result := s.db.Delete(&models.User{}, userID)
	if result.Error != nil {
		return fmt.Errorf("failed to delete user: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return fmt.Errorf("user not found")
	}

	return nil
}

// CreateForwardTarget 创建转发目标
func (s *UserServiceImpl) CreateForwardTarget(userID uint, target *models.ForwardTarget) error {
	// 验证用户存在
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("user not found")
		}
		return fmt.Errorf("failed to verify user: %w", err)
	}

	// 设置用户ID
	target.UserID = userID

	// 验证关键字唯一性（同一用户下）
	var count int64
	s.db.Model(&models.ForwardTarget{}).Where("user_id = ? AND keyword = ? AND deleted_at IS NULL", userID, target.Keyword).Count(&count)
	if count > 0 {
		return fmt.Errorf("keyword '%s' already exists for this user", target.Keyword)
	}

	// 清理和验证数据
	target.Keyword = strings.TrimSpace(target.Keyword)
	target.TargetEmail = strings.TrimSpace(strings.ToLower(target.TargetEmail))
	target.Description = strings.TrimSpace(target.Description)

	if target.Keyword == "" {
		return fmt.Errorf("keyword cannot be empty")
	}

	if target.TargetEmail == "" {
		return fmt.Errorf("target email cannot be empty")
	}

	// 创建转发目标
	if err := s.db.Create(target).Error; err != nil {
		return fmt.Errorf("failed to create forward target: %w", err)
	}

	return nil
}

// GetForwardTargets 获取用户的转发目标列表
func (s *UserServiceImpl) GetForwardTargets(userID uint, activeOnly bool) ([]models.ForwardTarget, error) {
	// 验证用户存在
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to verify user: %w", err)
	}

	// 构建查询
	query := s.db.Where("user_id = ?", userID)
	if activeOnly {
		query = query.Where("is_active = ?", true)
	}

	var targets []models.ForwardTarget
	if err := query.Order("priority DESC, created_at ASC").Find(&targets).Error; err != nil {
		return nil, fmt.Errorf("failed to get forward targets: %w", err)
	}

	return targets, nil
}

// GetForwardTarget 获取单个转发目标
func (s *UserServiceImpl) GetForwardTarget(userID, targetID uint) (*models.ForwardTarget, error) {
	var target models.ForwardTarget
	if err := s.db.Where("id = ? AND user_id = ?", targetID, userID).First(&target).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("forward target not found")
		}
		return nil, fmt.Errorf("failed to get forward target: %w", err)
	}
	return &target, nil
}

// UpdateForwardTarget 更新转发目标
func (s *UserServiceImpl) UpdateForwardTarget(userID, targetID uint, updates map[string]interface{}) error {
	// 验证转发目标存在且属于该用户
	var target models.ForwardTarget
	if err := s.db.Where("id = ? AND user_id = ?", targetID, userID).First(&target).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("forward target not found")
		}
		return fmt.Errorf("failed to get forward target: %w", err)
	}

	// 验证更新字段
	allowedFields := map[string]bool{
		"keyword":     true,
		"target_email": true,
		"description": true,
		"is_active":   true,
		"priority":    true,
	}

	validUpdates := make(map[string]interface{})
	for key, value := range updates {
		if allowedFields[key] {
			// 清理字符串字段
			if str, ok := value.(string); ok {
				value = strings.TrimSpace(str)
				if key == "target_email" {
					value = strings.ToLower(value.(string))
				}
			}
			validUpdates[key] = value
		}
	}

	if len(validUpdates) == 0 {
		return fmt.Errorf("no valid fields to update")
	}

	// 如果更新关键字，检查唯一性
	if newKeyword, exists := validUpdates["keyword"]; exists {
		if newKeyword != target.Keyword {
			var count int64
			s.db.Model(&models.ForwardTarget{}).Where("user_id = ? AND keyword = ? AND id != ? AND deleted_at IS NULL", userID, newKeyword, targetID).Count(&count)
			if count > 0 {
				return fmt.Errorf("keyword '%s' already exists for this user", newKeyword)
			}
		}
	}

	// 执行更新
	result := s.db.Model(&target).Updates(validUpdates)
	if result.Error != nil {
		return fmt.Errorf("failed to update forward target: %w", result.Error)
	}

	return nil
}

// DeleteForwardTarget 删除转发目标
func (s *UserServiceImpl) DeleteForwardTarget(userID, targetID uint) error {
	// 验证转发目标存在且属于该用户
	var target models.ForwardTarget
	if err := s.db.Where("id = ? AND user_id = ?", targetID, userID).First(&target).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("forward target not found")
		}
		return fmt.Errorf("failed to get forward target: %w", err)
	}

	// 软删除转发目标
	if err := s.db.Delete(&target).Error; err != nil {
		return fmt.Errorf("failed to delete forward target: %w", err)
	}

	return nil
}

// GetEmailLogs 获取用户的邮件日志
func (s *UserServiceImpl) GetEmailLogs(userID uint, limit, offset int, status string) ([]models.EmailLog, int64, error) {
	// 验证用户存在
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, 0, fmt.Errorf("user not found")
		}
		return nil, 0, fmt.Errorf("failed to verify user: %w", err)
	}

	// 构建查询
	query := s.db.Where("user_id = ?", userID)
	if status != "" {
		query = query.Where("status = ?", status)
	}

	// 获取总数
	var total int64
	if err := query.Model(&models.EmailLog{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count email logs: %w", err)
	}

	// 获取数据
	var logs []models.EmailLog
	if err := query.Preload("ForwardTarget").Order("created_at DESC").Limit(limit).Offset(offset).Find(&logs).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to get email logs: %w", err)
	}

	return logs, total, nil
}

// GetEmailLogStats 获取邮件日志统计
func (s *UserServiceImpl) GetEmailLogStats(userID uint) (map[string]int64, error) {
	// 验证用户存在
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to verify user: %w", err)
	}

	stats := make(map[string]int64)

	// 统计各状态的邮件数量
	statuses := []string{
		models.EmailStatusPending,
		models.EmailStatusProcessing,
		models.EmailStatusForwarded,
		models.EmailStatusFailed,
		models.EmailStatusSkipped,
	}

	for _, status := range statuses {
		var count int64
		s.db.Model(&models.EmailLog{}).Where("user_id = ? AND status = ?", userID, status).Count(&count)
		stats[status] = count
	}

	// 总数
	var total int64
	s.db.Model(&models.EmailLog{}).Where("user_id = ?", userID).Count(&total)
	stats["total"] = total

	return stats, nil
}

// ToggleForwardTargetStatus 切换转发目标状态
func (s *UserServiceImpl) ToggleForwardTargetStatus(userID, targetID uint) error {
	// 获取转发目标
	target, err := s.GetForwardTarget(userID, targetID)
	if err != nil {
		return err
	}

	// 切换状态
	target.IsActive = !target.IsActive

	// 保存更改
	if err := s.db.Save(target).Error; err != nil {
		return fmt.Errorf("failed to toggle forward target status: %w", err)
	}

	return nil
}

// BatchUpdateForwardTargetPriority 批量更新转发目标优先级
func (s *UserServiceImpl) BatchUpdateForwardTargetPriority(userID uint, priorities map[uint]int) error {
	// 验证用户存在
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("user not found")
		}
		return fmt.Errorf("failed to verify user: %w", err)
	}

	// 开始事务
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// 批量更新优先级
	for targetID, priority := range priorities {
		// 验证转发目标属于该用户
		var target models.ForwardTarget
		if err := tx.Where("id = ? AND user_id = ?", targetID, userID).First(&target).Error; err != nil {
			tx.Rollback()
			if err == gorm.ErrRecordNotFound {
				return fmt.Errorf("forward target %d not found", targetID)
			}
			return fmt.Errorf("failed to get forward target %d: %w", targetID, err)
		}

		// 更新优先级
		if err := tx.Model(&target).Update("priority", priority).Error; err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to update priority for target %d: %w", targetID, err)
		}
	}

	// 提交事务
	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}