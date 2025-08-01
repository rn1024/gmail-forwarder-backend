package db

import (
	"fmt"
	"gmail-forwarder-backend/internal/models"

	"gorm.io/gorm"
)

// Migration 数据库迁移结构
type Migration struct {
	Version     string
	Description string
	Up          func(*gorm.DB) error
	Down        func(*gorm.DB) error
}

// GetMigrations 获取所有迁移
func GetMigrations() []Migration {
	return []Migration{
		{
			Version:     "001",
			Description: "Create initial tables",
			Up:          migration001Up,
			Down:        migration001Down,
		},
		{
			Version:     "002",
			Description: "Add indexes for performance",
			Up:          migration002Up,
			Down:        migration002Down,
		},
	}
}

// migration001Up 创建初始表结构
func migration001Up(db *gorm.DB) error {
	// 创建用户表
	if err := db.AutoMigrate(&models.User{}); err != nil {
		return fmt.Errorf("failed to create users table: %w", err)
	}

	// 创建转发目标表
	if err := db.AutoMigrate(&models.ForwardTarget{}); err != nil {
		return fmt.Errorf("failed to create forward_targets table: %w", err)
	}

	// 创建邮件日志表
	if err := db.AutoMigrate(&models.EmailLog{}); err != nil {
		return fmt.Errorf("failed to create email_logs table: %w", err)
	}

	// 创建系统配置表
	if err := db.AutoMigrate(&models.SystemConfig{}); err != nil {
		return fmt.Errorf("failed to create system_configs table: %w", err)
	}

	return nil
}

// migration001Down 删除初始表结构
func migration001Down(db *gorm.DB) error {
	// 按依赖关系逆序删除表
	tables := []interface{}{
		&models.EmailLog{},
		&models.ForwardTarget{},
		&models.SystemConfig{},
		&models.User{},
	}

	for _, table := range tables {
		if err := db.Migrator().DropTable(table); err != nil {
			return fmt.Errorf("failed to drop table: %w", err)
		}
	}

	return nil
}

// migration002Up 添加性能索引
func migration002Up(db *gorm.DB) error {
	// 为forward_targets表添加复合索引
	if err := db.Exec("CREATE INDEX IF NOT EXISTS idx_forward_targets_user_keyword ON forward_targets(user_id, keyword)").Error; err != nil {
		return fmt.Errorf("failed to create forward_targets index: %w", err)
	}

	// 为email_logs表添加复合索引
	if err := db.Exec("CREATE INDEX IF NOT EXISTS idx_email_logs_user_status ON email_logs(user_id, status)").Error; err != nil {
		return fmt.Errorf("failed to create email_logs index: %w", err)
	}

	// 为email_logs表添加时间索引
	if err := db.Exec("CREATE INDEX IF NOT EXISTS idx_email_logs_created_at ON email_logs(created_at)").Error; err != nil {
		return fmt.Errorf("failed to create email_logs time index: %w", err)
	}

	// 为email_logs表添加Gmail消息ID索引
	if err := db.Exec("CREATE INDEX IF NOT EXISTS idx_email_logs_gmail_message_id ON email_logs(gmail_message_id)").Error; err != nil {
		return fmt.Errorf("failed to create gmail_message_id index: %w", err)
	}

	return nil
}

// migration002Down 删除性能索引
func migration002Down(db *gorm.DB) error {
	indexes := []string{
		"idx_forward_targets_user_keyword",
		"idx_email_logs_user_status",
		"idx_email_logs_created_at",
		"idx_email_logs_gmail_message_id",
	}

	for _, index := range indexes {
		if err := db.Exec(fmt.Sprintf("DROP INDEX IF EXISTS %s", index)).Error; err != nil {
			return fmt.Errorf("failed to drop index %s: %w", index, err)
		}
	}

	return nil
}

// RunMigrations 运行数据库迁移
func RunMigrations(db *gorm.DB) error {
	// 创建迁移记录表
	if err := db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(255) PRIMARY KEY,
			applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)
	`).Error; err != nil {
		return fmt.Errorf("failed to create schema_migrations table: %w", err)
	}

	migrations := GetMigrations()
	for _, migration := range migrations {
		// 检查迁移是否已应用
		var count int64
		db.Raw("SELECT COUNT(*) FROM schema_migrations WHERE version = ?", migration.Version).Scan(&count)
		
		if count == 0 {
			// 运行迁移
			if err := migration.Up(db); err != nil {
				return fmt.Errorf("failed to run migration %s: %w", migration.Version, err)
			}
			
			// 记录迁移
			if err := db.Exec("INSERT INTO schema_migrations (version) VALUES (?)", migration.Version).Error; err != nil {
				return fmt.Errorf("failed to record migration %s: %w", migration.Version, err)
			}
			
			fmt.Printf("Applied migration %s: %s\n", migration.Version, migration.Description)
		}
	}

	return nil
}

// RollbackMigration 回滚指定版本的迁移
func RollbackMigration(db *gorm.DB, version string) error {
	migrations := GetMigrations()
	
	for _, migration := range migrations {
		if migration.Version == version {
			// 检查迁移是否已应用
			var count int64
			db.Raw("SELECT COUNT(*) FROM schema_migrations WHERE version = ?", version).Scan(&count)
			
			if count > 0 {
				// 运行回滚
				if err := migration.Down(db); err != nil {
					return fmt.Errorf("failed to rollback migration %s: %w", version, err)
				}
				
				// 删除迁移记录
				if err := db.Exec("DELETE FROM schema_migrations WHERE version = ?", version).Error; err != nil {
					return fmt.Errorf("failed to remove migration record %s: %w", version, err)
				}
				
				fmt.Printf("Rolled back migration %s: %s\n", version, migration.Description)
				return nil
			}
			
			return fmt.Errorf("migration %s is not applied", version)
		}
	}
	
	return fmt.Errorf("migration %s not found", version)
}