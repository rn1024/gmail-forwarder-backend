package services

import (
	"gmail-forwarder-backend/internal/models"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestConfigService_GetConfig(t *testing.T) {
	tests := []struct {
		name          string
		key           string
		setupMock     func(sqlmock.Sqlmock)
		expectedError string
		expectedValue *models.SystemConfig
	}{
		{
			name: "config found",
			key:  "test_key",
			setupMock: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows([]string{"id", "key", "value", "description", "data_type", "is_readonly"}).
					AddRow(1, "test_key", "test_value", "Test description", "string", false)
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("test_key").
					WillReturnRows(rows)
			},
			expectedValue: &models.SystemConfig{
				ID:          1,
				Key:         "test_key",
				Value:       "test_value",
				Description: "Test description",
				DataType:    "string",
				IsReadonly:  false,
			},
		},
		{
			name: "config not found",
			key:  "nonexistent_key",
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("nonexistent_key").
					WillReturnError(gorm.ErrRecordNotFound)
			},
			expectedError: "config key 'nonexistent_key' not found",
		},
		{
			name:          "empty key",
			key:           "",
			setupMock:     func(mock sqlmock.Sqlmock) {},
			expectedError: "config key cannot be empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()

			gormDB, err := gorm.Open(mysql.New(mysql.Config{
				Conn:                      db,
				SkipInitializeWithVersion: true,
			}), &gorm.Config{})
			require.NoError(t, err)

			service := NewConfigService(gormDB)
			tt.setupMock(mock)

			result, err := service.GetConfig(tt.key)

			if tt.expectedError != "" {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedValue, result)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestConfigService_GetConfigValue(t *testing.T) {
	tests := []struct {
		name          string
		key           string
		setupMock     func(sqlmock.Sqlmock)
		expectedError string
		expectedValue string
	}{
		{
			name: "get value successfully",
			key:  "test_key",
			setupMock: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows([]string{"id", "key", "value", "description", "data_type", "is_readonly"}).
					AddRow(1, "test_key", "test_value", "Test description", "string", false)
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("test_key").
					WillReturnRows(rows)
			},
			expectedValue: "test_value",
		},
		{
			name: "key not found",
			key:  "nonexistent_key",
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("nonexistent_key").
					WillReturnError(gorm.ErrRecordNotFound)
			},
			expectedError: "config key 'nonexistent_key' not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()

			gormDB, err := gorm.Open(mysql.New(mysql.Config{
				Conn:                      db,
				SkipInitializeWithVersion: true,
			}), &gorm.Config{})
			require.NoError(t, err)

			service := NewConfigService(gormDB)
			tt.setupMock(mock)

			result, err := service.GetConfigValue(tt.key)

			if tt.expectedError != "" {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedValue, result)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestConfigService_GetConfigValueWithDefault(t *testing.T) {
	tests := []struct {
		name          string
		key           string
		defaultValue  string
		setupMock     func(sqlmock.Sqlmock)
		expectedValue string
	}{
		{
			name:         "config exists",
			key:          "test_key",
			defaultValue: "default_value",
			setupMock: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows([]string{"id", "key", "value", "description", "data_type", "is_readonly"}).
					AddRow(1, "test_key", "actual_value", "Test description", "string", false)
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("test_key").
					WillReturnRows(rows)
			},
			expectedValue: "actual_value",
		},
		{
			name:         "config not exists, return default",
			key:          "nonexistent_key",
			defaultValue: "default_value",
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("nonexistent_key").
					WillReturnError(gorm.ErrRecordNotFound)
			},
			expectedValue: "default_value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()

			gormDB, err := gorm.Open(mysql.New(mysql.Config{
				Conn:                      db,
				SkipInitializeWithVersion: true,
			}), &gorm.Config{})
			require.NoError(t, err)

			service := NewConfigService(gormDB)
			tt.setupMock(mock)

			result := service.GetConfigValueWithDefault(tt.key, tt.defaultValue)
			assert.Equal(t, tt.expectedValue, result)

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestConfigService_GetConfigInt(t *testing.T) {
	tests := []struct {
		name          string
		key           string
		setupMock     func(sqlmock.Sqlmock)
		expectedError string
		expectedValue int
	}{
		{
			name: "valid integer",
			key:  "int_key",
			setupMock: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows([]string{"id", "key", "value", "description", "data_type", "is_readonly"}).
					AddRow(1, "int_key", "123", "Integer config", "int", false)
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("int_key").
					WillReturnRows(rows)
			},
			expectedValue: 123,
		},
		{
			name: "invalid integer",
			key:  "invalid_int_key",
			setupMock: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows([]string{"id", "key", "value", "description", "data_type", "is_readonly"}).
					AddRow(1, "invalid_int_key", "not_a_number", "Invalid integer", "int", false)
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("invalid_int_key").
					WillReturnRows(rows)
			},
			expectedError: "config value 'not_a_number' is not a valid integer",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()

			gormDB, err := gorm.Open(mysql.New(mysql.Config{
				Conn:                      db,
				SkipInitializeWithVersion: true,
			}), &gorm.Config{})
			require.NoError(t, err)

			service := NewConfigService(gormDB)
			tt.setupMock(mock)

			result, err := service.GetConfigInt(tt.key)

			if tt.expectedError != "" {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedValue, result)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestConfigService_GetConfigBool(t *testing.T) {
	tests := []struct {
		name          string
		key           string
		setupMock     func(sqlmock.Sqlmock)
		expectedError string
		expectedValue bool
	}{
		{
			name: "true value",
			key:  "bool_key",
			setupMock: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows([]string{"id", "key", "value", "description", "data_type", "is_readonly"}).
					AddRow(1, "bool_key", "true", "Boolean config", "bool", false)
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("bool_key").
					WillReturnRows(rows)
			},
			expectedValue: true,
		},
		{
			name: "false value",
			key:  "bool_key",
			setupMock: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows([]string{"id", "key", "value", "description", "data_type", "is_readonly"}).
					AddRow(1, "bool_key", "false", "Boolean config", "bool", false)
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("bool_key").
					WillReturnRows(rows)
			},
			expectedValue: false,
		},
		{
			name: "invalid boolean",
			key:  "invalid_bool_key",
			setupMock: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows([]string{"id", "key", "value", "description", "data_type", "is_readonly"}).
					AddRow(1, "invalid_bool_key", "maybe", "Invalid boolean", "bool", false)
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("invalid_bool_key").
					WillReturnRows(rows)
			},
			expectedError: "config value 'maybe' is not a valid boolean",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()

			gormDB, err := gorm.Open(mysql.New(mysql.Config{
				Conn:                      db,
				SkipInitializeWithVersion: true,
			}), &gorm.Config{})
			require.NoError(t, err)

			service := NewConfigService(gormDB)
			tt.setupMock(mock)

			result, err := service.GetConfigBool(tt.key)

			if tt.expectedError != "" {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedValue, result)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestConfigService_SetConfig(t *testing.T) {
	tests := []struct {
		name          string
		key           string
		value         string
		description   string
		dataType      string
		setupMock     func(sqlmock.Sqlmock)
		expectedError string
	}{
		{
			name:        "create new config",
			key:         "new_key",
			value:       "new_value",
			description: "New config",
			dataType:    "string",
			setupMock: func(mock sqlmock.Sqlmock) {
				// 检查配置是否存在
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("new_key").
					WillReturnError(gorm.ErrRecordNotFound)
				// 创建新配置
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO `system_configs`").
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:        "update existing config",
			key:         "existing_key",
			value:       "updated_value",
			description: "Updated config",
			dataType:    "string",
			setupMock: func(mock sqlmock.Sqlmock) {
				// 检查配置是否存在
				rows := sqlmock.NewRows([]string{"id", "key", "value", "description", "data_type", "is_readonly"}).
					AddRow(1, "existing_key", "old_value", "Old config", "string", false)
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("existing_key").
					WillReturnRows(rows)
				// 更新配置
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE `system_configs`").
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:          "empty key",
			key:           "",
			value:         "value",
			description:   "description",
			dataType:      "string",
			setupMock:     func(mock sqlmock.Sqlmock) {},
			expectedError: "config key cannot be empty",
		},
		{
			name:        "readonly config",
			key:         "readonly_key",
			value:       "new_value",
			description: "description",
			dataType:    "string",
			setupMock: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows([]string{"id", "key", "value", "description", "data_type", "is_readonly"}).
					AddRow(1, "readonly_key", "old_value", "Readonly config", "string", true)
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("readonly_key").
					WillReturnRows(rows)
			},
			expectedError: "config key 'readonly_key' is readonly",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()

			gormDB, err := gorm.Open(mysql.New(mysql.Config{
				Conn:                      db,
				SkipInitializeWithVersion: true,
			}), &gorm.Config{})
			require.NoError(t, err)

			service := NewConfigService(gormDB)
			tt.setupMock(mock)

			err = service.SetConfig(tt.key, tt.value, tt.description, tt.dataType)

			if tt.expectedError != "" {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
			} else {
				assert.NoError(t, err)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestConfigService_DeleteConfig(t *testing.T) {
	tests := []struct {
		name          string
		key           string
		setupMock     func(sqlmock.Sqlmock)
		expectedError string
	}{
		{
			name: "delete successfully",
			key:  "deletable_key",
			setupMock: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows([]string{"id", "key", "value", "description", "data_type", "is_readonly"}).
					AddRow(1, "deletable_key", "value", "Deletable config", "string", false)
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("deletable_key").
					WillReturnRows(rows)
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE `system_configs` SET `deleted_at`").
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
		},
		{
			name: "config not found",
			key:  "nonexistent_key",
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("nonexistent_key").
					WillReturnError(gorm.ErrRecordNotFound)
			},
			expectedError: "config key 'nonexistent_key' not found",
		},
		{
			name: "readonly config",
			key:  "readonly_key",
			setupMock: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows([]string{"id", "key", "value", "description", "data_type", "is_readonly"}).
					AddRow(1, "readonly_key", "value", "Readonly config", "string", true)
				mock.ExpectQuery("SELECT \\* FROM `system_configs`").
					WithArgs("readonly_key").
					WillReturnRows(rows)
			},
			expectedError: "config key 'readonly_key' is readonly and cannot be deleted",
		},
		{
			name:          "empty key",
			key:           "",
			setupMock:     func(mock sqlmock.Sqlmock) {},
			expectedError: "config key cannot be empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()

			gormDB, err := gorm.Open(mysql.New(mysql.Config{
				Conn:                      db,
				SkipInitializeWithVersion: true,
			}), &gorm.Config{})
			require.NoError(t, err)

			service := NewConfigService(gormDB)
			tt.setupMock(mock)

			err = service.DeleteConfig(tt.key)

			if tt.expectedError != "" {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
			} else {
				assert.NoError(t, err)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}