package services

import (
	"fmt"
	"gmail-forwarder-backend/internal/models"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func setupUserServiceTest() (*UserServiceImpl, sqlmock.Sqlmock, *gorm.DB) {
	// 创建模拟数据库
	db, mock, err := sqlmock.New()
	if err != nil {
		panic(fmt.Sprintf("Failed to create mock database: %v", err))
	}

	// 创建GORM实例
	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	if err != nil {
		panic(fmt.Sprintf("Failed to create GORM instance: %v", err))
	}

	// 创建用户服务
	service := NewUserService(gormDB).(*UserServiceImpl)

	return service, mock, gormDB
}

func TestUserService_GetUser(t *testing.T) {
	tests := []struct {
		name          string
		userID        uint
		setupMock     func(sqlmock.Sqlmock)
		expectedError string
		expectedUser  *models.User
	}{
		{
			name:   "user found",
			userID: 1,
			setupMock: func(mock sqlmock.Sqlmock) {
				userRows := sqlmock.NewRows([]string{"id", "email", "name", "is_active", "created_at", "updated_at"}).
					AddRow(1, "test@example.com", "Test User", true, time.Now(), time.Now())
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(1).
					WillReturnRows(userRows)
				mock.ExpectQuery("SELECT \\* FROM `forward_targets`").
					WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "keyword", "target_email", "is_active", "priority"}))
			},
			expectedUser: &models.User{
				ID:       1,
				Email:    "test@example.com",
				Name:     "Test User",
				IsActive: true,
			},
		},
		{
			name:   "user not found",
			userID: 999,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(999).
					WillReturnError(gorm.ErrRecordNotFound)
			},
			expectedError: "user not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mock, _ := setupUserServiceTest()
			defer mock.ExpectationsWereMet()

			if tt.setupMock != nil {
				tt.setupMock(mock)
			}

			user, err := service.GetUser(tt.userID)

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				assert.Nil(t, user)
			} else {
				require.NoError(t, err)
				require.NotNil(t, user)
				assert.Equal(t, tt.expectedUser.ID, user.ID)
				assert.Equal(t, tt.expectedUser.Email, user.Email)
				assert.Equal(t, tt.expectedUser.Name, user.Name)
				assert.Equal(t, tt.expectedUser.IsActive, user.IsActive)
			}
		})
	}
}

func TestUserService_GetUserByEmail(t *testing.T) {
	tests := []struct {
		name          string
		email         string
		setupMock     func(sqlmock.Sqlmock)
		expectedError string
		expectedUser  *models.User
	}{
		{
			name:  "user found",
			email: "test@example.com",
			setupMock: func(mock sqlmock.Sqlmock) {
				userRows := sqlmock.NewRows([]string{"id", "email", "name", "is_active", "created_at", "updated_at"}).
					AddRow(1, "test@example.com", "Test User", true, time.Now(), time.Now())
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs("test@example.com").
					WillReturnRows(userRows)
				mock.ExpectQuery("SELECT \\* FROM `forward_targets`").
					WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "keyword", "target_email", "is_active", "priority"}))
			},
			expectedUser: &models.User{
				ID:       1,
				Email:    "test@example.com",
				Name:     "Test User",
				IsActive: true,
			},
		},
		{
			name:          "empty email",
			email:         "",
			expectedError: "email cannot be empty",
		},
		{
			name:  "user not found",
			email: "notfound@example.com",
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs("notfound@example.com").
					WillReturnError(gorm.ErrRecordNotFound)
			},
			expectedError: "user not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mock, _ := setupUserServiceTest()
			defer mock.ExpectationsWereMet()

			if tt.setupMock != nil {
				tt.setupMock(mock)
			}

			user, err := service.GetUserByEmail(tt.email)

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				assert.Nil(t, user)
			} else {
				require.NoError(t, err)
				require.NotNil(t, user)
				assert.Equal(t, tt.expectedUser.ID, user.ID)
				assert.Equal(t, tt.expectedUser.Email, user.Email)
				assert.Equal(t, tt.expectedUser.Name, user.Name)
				assert.Equal(t, tt.expectedUser.IsActive, user.IsActive)
			}
		})
	}
}

func TestUserService_CreateUser(t *testing.T) {
	tests := []struct {
		name          string
		email         string
		userName      string
		setupMock     func(sqlmock.Sqlmock)
		expectedError string
	}{
		{
			name:     "successful creation",
			email:    "new@example.com",
			userName: "New User",
			setupMock: func(mock sqlmock.Sqlmock) {
				// 检查用户是否存在
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs("new@example.com").
					WillReturnError(gorm.ErrRecordNotFound)
				// 创建用户
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO `users`").
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:          "empty email",
			email:         "",
			userName:      "User",
			expectedError: "email cannot be empty",
		},
		{
			name:          "empty name",
			email:         "test@example.com",
			userName:      "",
			expectedError: "name cannot be empty",
		},
		{
			name:     "user already exists",
			email:    "existing@example.com",
			userName: "User",
			setupMock: func(mock sqlmock.Sqlmock) {
				userRows := sqlmock.NewRows([]string{"id", "email", "name", "is_active"}).
					AddRow(1, "existing@example.com", "Existing User", true)
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs("existing@example.com").
					WillReturnRows(userRows)
			},
			expectedError: "user with email 'existing@example.com' already exists",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mock, _ := setupUserServiceTest()
			defer mock.ExpectationsWereMet()

			if tt.setupMock != nil {
				tt.setupMock(mock)
			}

			user, err := service.CreateUser(tt.email, tt.userName)

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				assert.Nil(t, user)
			} else {
				require.NoError(t, err)
				require.NotNil(t, user)
				assert.Equal(t, tt.email, user.Email)
				assert.Equal(t, tt.userName, user.Name)
				assert.True(t, user.IsActive)
			}
		})
	}
}

func TestUserService_UpdateUser(t *testing.T) {
	tests := []struct {
		name          string
		userID        uint
		updates       map[string]interface{}
		setupMock     func(sqlmock.Sqlmock)
		expectedError string
	}{
		{
			name:   "successful update",
			userID: 1,
			updates: map[string]interface{}{
				"name":      "Updated Name",
				"is_active": false,
			},
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE `users`").
					WithArgs(false, "Updated Name", sqlmock.AnyArg(), 1).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:   "user not found",
			userID: 999,
			updates: map[string]interface{}{
				"name": "Updated Name",
			},
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE `users`").
					WithArgs("Updated Name", sqlmock.AnyArg(), 999).
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectCommit()
			},
			expectedError: "user not found",
		},
		{
			name:   "no valid fields",
			userID: 1,
			updates: map[string]interface{}{
				"invalid_field": "value",
			},
			expectedError: "no valid fields to update",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mock, _ := setupUserServiceTest()
			defer mock.ExpectationsWereMet()

			if tt.setupMock != nil {
				tt.setupMock(mock)
			}

			err := service.UpdateUser(tt.userID, tt.updates)

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestUserService_CreateForwardTarget(t *testing.T) {
	tests := []struct {
		name          string
		userID        uint
		target        *models.ForwardTarget
		setupMock     func(sqlmock.Sqlmock)
		expectedError string
	}{
		{
			name:   "successful creation",
			userID: 1,
			target: &models.ForwardTarget{
				Keyword:     "urgent",
				TargetEmail: "urgent@example.com",
				Description: "Urgent emails",
				IsActive:    true,
				Priority:    1,
			},
			setupMock: func(mock sqlmock.Sqlmock) {
				// 验证用户存在
				userRows := sqlmock.NewRows([]string{"id", "email", "name", "is_active"}).
					AddRow(1, "test@example.com", "Test User", true)
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(1).
					WillReturnRows(userRows)
				// 检查关键字唯一性
				mock.ExpectQuery("SELECT count\\(\\*\\) FROM `forward_targets`").
					WithArgs(1, "urgent").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
				// 创建转发目标
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO `forward_targets`").
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
		},
		{
			name:   "user not found",
			userID: 999,
			target: &models.ForwardTarget{
				Keyword:     "urgent",
				TargetEmail: "urgent@example.com",
			},
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(999).
					WillReturnError(gorm.ErrRecordNotFound)
			},
			expectedError: "user not found",
		},
		{
			name:   "empty keyword",
			userID: 1,
			target: &models.ForwardTarget{
				Keyword:     "",
				TargetEmail: "urgent@example.com",
			},
			setupMock: func(mock sqlmock.Sqlmock) {
				userRows := sqlmock.NewRows([]string{"id", "email", "name", "is_active"}).
					AddRow(1, "test@example.com", "Test User", true)
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(1).
					WillReturnRows(userRows)
				// 检查关键字唯一性（即使是空字符串也会检查）
				mock.ExpectQuery("SELECT count\\(\\*\\) FROM `forward_targets`").
					WithArgs(1, "").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			},
			expectedError: "keyword cannot be empty",
		},
		{
			name:   "empty target email",
			userID: 1,
			target: &models.ForwardTarget{
				Keyword:     "urgent",
				TargetEmail: "",
			},
			setupMock: func(mock sqlmock.Sqlmock) {
				userRows := sqlmock.NewRows([]string{"id", "email", "name", "is_active"}).
					AddRow(1, "test@example.com", "Test User", true)
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(1).
					WillReturnRows(userRows)
				mock.ExpectQuery("SELECT count\\(\\*\\) FROM `forward_targets`").
					WithArgs(1, "urgent").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			},
			expectedError: "target email cannot be empty",
		},
		{
			name:   "duplicate keyword",
			userID: 1,
			target: &models.ForwardTarget{
				Keyword:     "urgent",
				TargetEmail: "urgent@example.com",
			},
			setupMock: func(mock sqlmock.Sqlmock) {
				userRows := sqlmock.NewRows([]string{"id", "email", "name", "is_active"}).
					AddRow(1, "test@example.com", "Test User", true)
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(1).
					WillReturnRows(userRows)
				mock.ExpectQuery("SELECT count\\(\\*\\) FROM `forward_targets`").
					WithArgs(1, "urgent").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			},
			expectedError: "keyword 'urgent' already exists for this user",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mock, _ := setupUserServiceTest()
			defer mock.ExpectationsWereMet()

			if tt.setupMock != nil {
				tt.setupMock(mock)
			}

			err := service.CreateForwardTarget(tt.userID, tt.target)

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.userID, tt.target.UserID)
			}
		})
	}
}

func TestUserService_GetForwardTargets(t *testing.T) {
	tests := []struct {
		name          string
		userID        uint
		activeOnly    bool
		setupMock     func(sqlmock.Sqlmock)
		expectedError string
		expectedCount int
	}{
		{
			name:       "get all targets",
			userID:     1,
			activeOnly: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				// 验证用户存在
				userRows := sqlmock.NewRows([]string{"id", "email", "name", "is_active"}).
					AddRow(1, "test@example.com", "Test User", true)
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(1).
					WillReturnRows(userRows)
				// 获取转发目标
				targetRows := sqlmock.NewRows([]string{"id", "user_id", "keyword", "target_email", "is_active", "priority"}).
					AddRow(1, 1, "urgent", "urgent@example.com", true, 1).
					AddRow(2, 1, "normal", "normal@example.com", false, 2)
				mock.ExpectQuery("SELECT \\* FROM `forward_targets`").
					WithArgs(1).
					WillReturnRows(targetRows)
			},
			expectedCount: 2,
		},
		{
			name:       "get active targets only",
			userID:     1,
			activeOnly: true,
			setupMock: func(mock sqlmock.Sqlmock) {
				// 验证用户存在
				userRows := sqlmock.NewRows([]string{"id", "email", "name", "is_active"}).
					AddRow(1, "test@example.com", "Test User", true)
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(1).
					WillReturnRows(userRows)
				// 获取活跃转发目标
				targetRows := sqlmock.NewRows([]string{"id", "user_id", "keyword", "target_email", "is_active", "priority"}).
					AddRow(1, 1, "urgent", "urgent@example.com", true, 1)
				mock.ExpectQuery("SELECT \\* FROM `forward_targets`").
					WithArgs(1, true).
					WillReturnRows(targetRows)
			},
			expectedCount: 1,
		},
		{
			name:       "user not found",
			userID:     999,
			activeOnly: false,
			setupMock: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("SELECT \\* FROM `users`").
					WithArgs(999).
					WillReturnError(gorm.ErrRecordNotFound)
			},
			expectedError: "user not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, mock, _ := setupUserServiceTest()
			defer mock.ExpectationsWereMet()

			if tt.setupMock != nil {
				tt.setupMock(mock)
			}

			targets, err := service.GetForwardTargets(tt.userID, tt.activeOnly)

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				assert.Nil(t, targets)
			} else {
				require.NoError(t, err)
				assert.Len(t, targets, tt.expectedCount)
			}
		})
	}
}