package services

import (
	"context"
	"encoding/json"
	"fmt"
	"gmail-forwarder-backend/internal/models"
	"sort"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

// RouteResult 路由结果
type RouteResult struct {
	Targets    []models.ForwardTarget `json:"targets"`
	Matched    bool                   `json:"matched"`
	CacheHit   bool                   `json:"cache_hit"`
	ProcessTime time.Duration         `json:"process_time"`
}

// RouterService 路由服务接口
type RouterService interface {
	RouteEmail(ctx context.Context, userID uint, keyword, target string) (*RouteResult, error)
	GetTargetsForKeyword(ctx context.Context, userID uint, keyword string) ([]models.ForwardTarget, error)
	InvalidateCache(userID uint) error
	InvalidateUserCache(userID uint) error
	GetCacheStats() map[string]interface{}
	WarmupCache(ctx context.Context, userID uint) error
}

// RouterServiceImpl 路由服务实现
type RouterServiceImpl struct {
	db    *gorm.DB
	cache *RouterCache
}

// RouterCache 路由缓存
type RouterCache struct {
	mu       sync.RWMutex
	userData map[uint]*UserRouteData
	stats    *CacheStats
}

// UserRouteData 用户路由数据
type UserRouteData struct {
	Targets   []models.ForwardTarget `json:"targets"`
	UpdatedAt time.Time              `json:"updated_at"`
	TTL       time.Duration          `json:"ttl"`
}

// CacheStats 缓存统计
type CacheStats struct {
	mu       sync.RWMutex
	Hits     int64 `json:"hits"`
	Misses   int64 `json:"misses"`
	Evictions int64 `json:"evictions"`
}

// NewRouterService 创建路由服务实例
func NewRouterService(db *gorm.DB) RouterService {
	return &RouterServiceImpl{
		db: db,
		cache: &RouterCache{
			userData: make(map[uint]*UserRouteData),
			stats: &CacheStats{},
		},
	}
}

// RouteEmail 路由邮件到转发目标
func (r *RouterServiceImpl) RouteEmail(ctx context.Context, userID uint, keyword, target string) (*RouteResult, error) {
	start := time.Now()
	
	result := &RouteResult{
		Matched:    false,
		CacheHit:   false,
		ProcessTime: 0,
	}
	
	// 获取用户的转发目标
	targets, cacheHit, err := r.getUserTargets(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user targets: %w", err)
	}
	
	result.CacheHit = cacheHit
	
	// 匹配转发目标
	matchedTargets := r.matchTargets(targets, keyword, target)
	if len(matchedTargets) > 0 {
		result.Matched = true
		result.Targets = matchedTargets
	}
	
	result.ProcessTime = time.Since(start)
	return result, nil
}

// GetTargetsForKeyword 获取关键字对应的转发目标
func (r *RouterServiceImpl) GetTargetsForKeyword(ctx context.Context, userID uint, keyword string) ([]models.ForwardTarget, error) {
	targets, _, err := r.getUserTargets(ctx, userID)
	if err != nil {
		return nil, err
	}
	
	return r.matchTargets(targets, keyword, ""), nil
}

// getUserTargets 获取用户转发目标（带缓存）
func (r *RouterServiceImpl) getUserTargets(ctx context.Context, userID uint) ([]models.ForwardTarget, bool, error) {
	// 尝试从缓存获取
	if targets, hit := r.getFromCache(userID); hit {
		r.cache.stats.mu.Lock()
		r.cache.stats.Hits++
		r.cache.stats.mu.Unlock()
		return targets, true, nil
	}
	
	// 缓存未命中，从数据库获取
	r.cache.stats.mu.Lock()
	r.cache.stats.Misses++
	r.cache.stats.mu.Unlock()
	
	var targets []models.ForwardTarget
	err := r.db.WithContext(ctx).Where("user_id = ? AND is_active = ?", userID, true).
		Order("priority DESC, created_at ASC").Find(&targets).Error
	if err != nil {
		return nil, false, err
	}
	
	// 存入缓存
	r.setToCache(userID, targets)
	
	return targets, false, nil
}

// getFromCache 从缓存获取数据
func (r *RouterServiceImpl) getFromCache(userID uint) ([]models.ForwardTarget, bool) {
	r.cache.mu.RLock()
	defer r.cache.mu.RUnlock()
	
	userData, exists := r.cache.userData[userID]
	if !exists {
		return nil, false
	}
	
	// 检查是否过期
	if time.Since(userData.UpdatedAt) > userData.TTL {
		return nil, false
	}
	
	return userData.Targets, true
}

// setToCache 设置缓存数据
func (r *RouterServiceImpl) setToCache(userID uint, targets []models.ForwardTarget) {
	r.cache.mu.Lock()
	defer r.cache.mu.Unlock()
	
	r.cache.userData[userID] = &UserRouteData{
		Targets:   targets,
		UpdatedAt: time.Now(),
		TTL:       5 * time.Minute, // 缓存5分钟
	}
}

// matchTargets 匹配转发目标
func (r *RouterServiceImpl) matchTargets(targets []models.ForwardTarget, keyword, target string) []models.ForwardTarget {
	var matched []models.ForwardTarget
	
	for _, t := range targets {
		if r.isTargetMatch(t, keyword, target) {
			matched = append(matched, t)
		}
	}
	
	// 按优先级排序
	sort.Slice(matched, func(i, j int) bool {
		return matched[i].Priority > matched[j].Priority
	})
	
	return matched
}

// isTargetMatch 检查目标是否匹配
func (r *RouterServiceImpl) isTargetMatch(target models.ForwardTarget, keyword, targetStr string) bool {
	// 检查关键字匹配
	if !r.isKeywordMatch(target.Keyword, keyword) {
		return false
	}
	
	// 如果指定了目标字符串，检查目标匹配
	if targetStr != "" && !r.isTargetStringMatch(target.TargetEmail, targetStr) {
		return false
	}
	
	return true
}

// isKeywordMatch 检查关键字是否匹配
func (r *RouterServiceImpl) isKeywordMatch(keywords, keyword string) bool {
	if keywords == "" || keyword == "" {
		return false
	}
	
	// 分割关键字（支持逗号、分号、空格分隔）
	keywordList := r.splitKeywords(keywords)
	normalizedKeyword := strings.ToLower(strings.TrimSpace(keyword))
	
	for _, kw := range keywordList {
		normalizedKw := strings.ToLower(strings.TrimSpace(kw))
		if normalizedKw == normalizedKeyword {
			return true
		}
		
		// 支持模糊匹配
		if strings.Contains(normalizedKeyword, normalizedKw) || strings.Contains(normalizedKw, normalizedKeyword) {
			return true
		}
	}
	
	return false
}

// isTargetStringMatch 检查目标字符串是否匹配
func (r *RouterServiceImpl) isTargetStringMatch(targetEmail, targetStr string) bool {
	normalizedEmail := strings.ToLower(strings.TrimSpace(targetEmail))
	normalizedTarget := strings.ToLower(strings.TrimSpace(targetStr))
	
	// 精确匹配
	if normalizedEmail == normalizedTarget {
		return true
	}
	
	// 部分匹配（邮箱用户名匹配）
	if strings.Contains(normalizedEmail, "@") && strings.Contains(normalizedTarget, "@") {
		emailParts := strings.Split(normalizedEmail, "@")
		targetParts := strings.Split(normalizedTarget, "@")
		if len(emailParts) >= 1 && len(targetParts) >= 1 {
			return emailParts[0] == targetParts[0]
		}
	}
	
	return false
}

// splitKeywords 分割关键字字符串
func (r *RouterServiceImpl) splitKeywords(keywords string) []string {
	// 支持多种分隔符
	separators := []string{",", ";", "|", "\n"}
	
	result := []string{keywords}
	for _, sep := range separators {
		var newResult []string
		for _, item := range result {
			parts := strings.Split(item, sep)
			for _, part := range parts {
				if trimmed := strings.TrimSpace(part); trimmed != "" {
					newResult = append(newResult, trimmed)
				}
			}
		}
		result = newResult
	}
	
	return result
}

// InvalidateCache 清空所有缓存
func (r *RouterServiceImpl) InvalidateCache(userID uint) error {
	r.cache.mu.Lock()
	defer r.cache.mu.Unlock()
	
	if userID == 0 {
		// 清空所有缓存
		r.cache.userData = make(map[uint]*UserRouteData)
		r.cache.stats.mu.Lock()
		r.cache.stats.Evictions += int64(len(r.cache.userData))
		r.cache.stats.mu.Unlock()
	} else {
		// 清空指定用户缓存
		if _, exists := r.cache.userData[userID]; exists {
			delete(r.cache.userData, userID)
			r.cache.stats.mu.Lock()
			r.cache.stats.Evictions++
			r.cache.stats.mu.Unlock()
		}
	}
	
	return nil
}

// InvalidateUserCache 清空指定用户缓存
func (r *RouterServiceImpl) InvalidateUserCache(userID uint) error {
	return r.InvalidateCache(userID)
}

// GetCacheStats 获取缓存统计
func (r *RouterServiceImpl) GetCacheStats() map[string]interface{} {
	r.cache.stats.mu.RLock()
	defer r.cache.stats.mu.RUnlock()
	
	r.cache.mu.RLock()
	userCount := len(r.cache.userData)
	r.cache.mu.RUnlock()
	
	totalRequests := r.cache.stats.Hits + r.cache.stats.Misses
	hitRate := float64(0)
	if totalRequests > 0 {
		hitRate = float64(r.cache.stats.Hits) / float64(totalRequests) * 100
	}
	
	return map[string]interface{}{
		"hits":        r.cache.stats.Hits,
		"misses":      r.cache.stats.Misses,
		"evictions":   r.cache.stats.Evictions,
		"hit_rate":    hitRate,
		"user_count":  userCount,
		"total_requests": totalRequests,
	}
}

// WarmupCache 预热缓存
func (r *RouterServiceImpl) WarmupCache(ctx context.Context, userID uint) error {
	if userID == 0 {
		// 预热所有活跃用户的缓存
		var userIDs []uint
		err := r.db.WithContext(ctx).Model(&models.User{}).
			Where("is_active = ?", true).Pluck("id", &userIDs).Error
		if err != nil {
			return fmt.Errorf("failed to get active users: %w", err)
		}
		
		for _, uid := range userIDs {
			_, _, err := r.getUserTargets(ctx, uid)
			if err != nil {
				// 记录错误但继续处理其他用户
				continue
			}
		}
	} else {
		// 预热指定用户缓存
		_, _, err := r.getUserTargets(ctx, userID)
		if err != nil {
			return fmt.Errorf("failed to warmup cache for user %d: %w", userID, err)
		}
	}
	
	return nil
}

// CleanupExpiredCache 清理过期缓存
func (r *RouterServiceImpl) CleanupExpiredCache() {
	r.cache.mu.Lock()
	defer r.cache.mu.Unlock()
	
	now := time.Now()
	expiredUsers := make([]uint, 0)
	
	for userID, userData := range r.cache.userData {
		if now.Sub(userData.UpdatedAt) > userData.TTL {
			expiredUsers = append(expiredUsers, userID)
		}
	}
	
	for _, userID := range expiredUsers {
		delete(r.cache.userData, userID)
	}
	
	if len(expiredUsers) > 0 {
		r.cache.stats.mu.Lock()
		r.cache.stats.Evictions += int64(len(expiredUsers))
		r.cache.stats.mu.Unlock()
	}
}

// StartCacheCleanup 启动缓存清理定时任务
func (r *RouterServiceImpl) StartCacheCleanup(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Minute) // 每10分钟清理一次
	defer ticker.Stop()
	
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.CleanupExpiredCache()
		}
	}
}

// ExportCacheData 导出缓存数据（用于调试）
func (r *RouterServiceImpl) ExportCacheData() ([]byte, error) {
	r.cache.mu.RLock()
	defer r.cache.mu.RUnlock()
	
	data := map[string]interface{}{
		"user_data": r.cache.userData,
		"stats":     r.GetCacheStats(),
		"timestamp": time.Now(),
	}
	
	return json.Marshal(data)
}