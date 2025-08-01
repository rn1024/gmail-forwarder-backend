package services

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"gmail-forwarder-backend/internal/models"
)

var fixedTime = time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)

func TestRouterService_RouteEmail(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	router := NewRouterService(gormDB)

	tests := []struct {
		name           string
		userID         uint
		keyword        string
		setupMock      func()
		expectedResult *RouteResult
		expectedError  string
	}{
		{
			name:    "successful routing",
			userID:  1,
			keyword: "work",
			setupMock: func() {
				mock.ExpectQuery("SELECT \\* FROM `forward_targets`").
					WithArgs(1, true).
					WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "keyword", "target_email", "is_active", "created_at", "updated_at", "deleted_at", "description", "priority", "match_count"}).
						AddRow(1, 1, "work", "work@example.com", true, fixedTime, fixedTime, nil, "", 0, 0))
			},
			expectedResult: &RouteResult{
				Matched: true,
				Targets: []models.ForwardTarget{
					{ID: 1, CreatedAt: fixedTime, UpdatedAt: fixedTime, UserID: 1, Keyword: "work", TargetEmail: "work@example.com", IsActive: true},
				},
			},
		},
		{
				name:    "no matching rules",
				userID:  1,
				keyword: "nonexistent",
				setupMock: func() {
				mock.ExpectQuery("SELECT \\* FROM `forward_targets`").
					WithArgs(1, true).
					WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "keyword", "target_email", "is_active", "created_at", "updated_at", "deleted_at", "description", "priority", "match_count"}))
			},
				expectedResult: &RouteResult{
				Matched: false,
				Targets: nil,
				CacheHit: false,
			},
			},
			{
					name:    "multiple matching rules",
					userID:  1,
					keyword: "urgent",
					setupMock: func() {
					mock.ExpectQuery("SELECT \\* FROM `forward_targets`").
						WithArgs(1, true).
						WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "keyword", "target_email", "is_active", "created_at", "updated_at", "deleted_at", "description", "priority", "match_count"}).
							AddRow(1, 1, "urgent", "urgent1@example.com", true, fixedTime, fixedTime, nil, "", 0, 0).
						AddRow(2, 1, "urgent", "urgent2@example.com", true, fixedTime, fixedTime, nil, "", 0, 0))
				},
					expectedResult: &RouteResult{
						Matched: true,
						Targets: []models.ForwardTarget{
							{ID: 1, CreatedAt: fixedTime, UpdatedAt: fixedTime, UserID: 1, Keyword: "urgent", TargetEmail: "urgent1@example.com", IsActive: true},
							{ID: 2, CreatedAt: fixedTime, UpdatedAt: fixedTime, UserID: 1, Keyword: "urgent", TargetEmail: "urgent2@example.com", IsActive: true},
						},
					},
				},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Clear cache before each test
			router.InvalidateCache(0)
			tt.setupMock()

			result, err := router.RouteEmail(context.Background(), tt.userID, tt.keyword, "")

			if tt.expectedError != "" {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
			} else {
				assert.NoError(t, err)
				// Ignore ProcessTime field as it varies
				result.ProcessTime = 0
				assert.Equal(t, tt.expectedResult, result)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestRouterService_GetTargetsForKeyword(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	router := NewRouterService(gormDB)

	tests := []struct {
		name            string
		userID          uint
		keyword         string
		setupMock       func()
		expectedTargets []models.ForwardTarget
		expectedError   string
	}{
		{
			name:    "found targets",
			userID:  1,
			keyword: "work",
			setupMock: func() {
				mock.ExpectQuery("SELECT \\* FROM `forward_targets`").
					WithArgs(1, true).
					WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "keyword", "target_email", "is_active", "created_at", "updated_at", "deleted_at", "description", "priority", "match_count"}).
						AddRow(1, 1, "work", "work@example.com", true, fixedTime, fixedTime, nil, "", 0, 0))
			},
			expectedTargets: []models.ForwardTarget{
				{ID: 1, CreatedAt: fixedTime, UpdatedAt: fixedTime, UserID: 1, Keyword: "work", TargetEmail: "work@example.com", IsActive: true},
			},
		},
		{
			name:    "no targets found",
			userID:  1,
			keyword: "nonexistent",
			setupMock: func() {
				mock.ExpectQuery("SELECT \\* FROM `forward_targets`").
					WithArgs(1, true).
					WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "keyword", "target_email", "is_active", "created_at", "updated_at", "deleted_at", "description", "priority", "match_count"}))
			},
			expectedTargets: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Clear cache before each test
			router.InvalidateCache(0)
			tt.setupMock()

			targets, err := router.GetTargetsForKeyword(context.Background(), tt.userID, tt.keyword)

			if tt.expectedError != "" {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedTargets, targets)
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestRouterService_InvalidateCache(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	router := NewRouterService(gormDB)

	// Test InvalidateCache
	err = router.InvalidateCache(0)
	assert.NoError(t, err)

	// Test InvalidateUserCache
	err = router.InvalidateUserCache(1)
	assert.NoError(t, err)

	// No assertions needed as these are void methods
	// Just ensure they don't panic
}

func TestRouterService_GetCacheStats(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	router := NewRouterService(gormDB)

	stats := router.GetCacheStats()

	assert.NotNil(t, stats)
	assert.GreaterOrEqual(t, stats["user_count"], 0)
	assert.GreaterOrEqual(t, stats["hits"], int64(0))
	assert.GreaterOrEqual(t, stats["misses"], int64(0))
}

func TestRouterService_WarmupCache(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	router := NewRouterService(gormDB)

	tests := []struct {
		name          string
		userID        uint
		setupMock     func()
		expectedError string
	}{
		{
			name:   "successful warmup",
			userID: 1,
			setupMock: func() {
				mock.ExpectQuery("SELECT \\* FROM `forward_targets`").
					WithArgs(1, true).
					WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "keyword", "target_email", "is_active", "created_at", "updated_at", "deleted_at", "description", "priority", "match_count"}).
						AddRow(1, 1, "work", "work@example.com", true, fixedTime, fixedTime, nil, "", 0, 0))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setupMock()

			err := router.WarmupCache(context.Background(), tt.userID)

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

func TestRouterServiceImpl_isKeywordMatch(t *testing.T) {
	router := &RouterServiceImpl{}

	tests := []struct {
		name     string
		rule     string
		keyword  string
		expected bool
	}{
		{
			name:     "exact match",
			rule:     "work",
			keyword:  "work",
			expected: true,
		},
		{
			name:     "no match",
			rule:     "work",
			keyword:  "personal",
			expected: false,
		},
		{
			name:     "case insensitive match",
			rule:     "Work",
			keyword:  "work",
			expected: true,
		},
		{
			name:     "multiple keywords in rule",
			rule:     "work,urgent",
			keyword:  "urgent",
			expected: true,
		},
		{
			name:     "multiple keywords no match",
			rule:     "work,urgent",
			keyword:  "personal",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := router.isKeywordMatch(tt.rule, tt.keyword)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestRouterServiceImpl_isTargetStringMatch(t *testing.T) {
	router := &RouterServiceImpl{}

	tests := []struct {
		name     string
		targets  string
		target   string
		expected bool
	}{
		{
			name:     "exact match",
			targets:  "test@example.com",
			target:   "test@example.com",
			expected: true,
		},
		{
			name:     "no match",
			targets:  "test@example.com",
			target:   "other@example.com",
			expected: false,
		},
		{
			name:     "case insensitive match",
			targets:  "Test@Example.com",
			target:   "test@example.com",
			expected: true,
		},
		{
			name:     "username match",
			targets:  "test@example.com",
			target:   "test@other.com",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := router.isTargetStringMatch(tt.targets, tt.target)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestRouterServiceImpl_splitKeywords(t *testing.T) {
	router := &RouterServiceImpl{}

	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "single keyword",
			input:    "work",
			expected: []string{"work"},
		},
		{
			name:     "multiple keywords",
			input:    "work,urgent,important",
			expected: []string{"work", "urgent", "important"},
		},
		{
			name:     "keywords with spaces",
			input:    "work, urgent , important",
			expected: []string{"work", "urgent", "important"},
		},
		{
			name:     "empty string",
			input:    "",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := router.splitKeywords(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestRouterService_CleanupExpiredCache(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	router := NewRouterService(gormDB).(*RouterServiceImpl)

	// Test CleanupExpiredCache
	router.CleanupExpiredCache()

	// No assertions needed as this is a void method
	// Just ensure it doesn't panic
}

func TestRouterService_StartCacheCleanup(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	router := NewRouterService(gormDB).(*RouterServiceImpl)

	// Test StartCacheCleanup with context
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	// Start cleanup in goroutine
	go router.StartCacheCleanup(ctx)

	// Wait for context to timeout
	<-ctx.Done()

	// No assertions needed, just ensure it doesn't panic
}

func TestRouterService_ExportCacheData(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err)

	router := NewRouterService(gormDB).(*RouterServiceImpl)

	data, err := router.ExportCacheData()

	assert.NoError(t, err)
	assert.NotNil(t, data)
	// The data should be valid JSON
	assert.Greater(t, len(data), 0)
}