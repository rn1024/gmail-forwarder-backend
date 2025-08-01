package services

import (
	"context"
	"fmt"
	"gmail-forwarder-backend/internal/models"
	"log"
	"sync"
	"time"

	"gorm.io/gorm"
)

// SchedulerService 调度服务接口
type SchedulerService interface {
	Start(ctx context.Context) error
	Stop() error
	AddJob(job *Job) error
	RemoveJob(jobID string) error
	GetJobs() []*Job
	GetJobStatus(jobID string) (*JobStatus, error)
	TriggerJob(jobID string) error
	IsRunning() bool
}

// Job 任务定义
type Job struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Interval    time.Duration `json:"interval"`
	Handler     JobHandler    `json:"-"`
	Enabled     bool          `json:"enabled"`
	CreatedAt   time.Time     `json:"created_at"`
	LastRun     *time.Time    `json:"last_run,omitempty"`
	NextRun     *time.Time    `json:"next_run,omitempty"`
}

// JobHandler 任务处理器
type JobHandler func(ctx context.Context) error

// JobStatus 任务状态
type JobStatus struct {
	JobID       string        `json:"job_id"`
	Running     bool          `json:"running"`
	LastRun     *time.Time    `json:"last_run,omitempty"`
	NextRun     *time.Time    `json:"next_run,omitempty"`
	RunCount    int64         `json:"run_count"`
	SuccessCount int64        `json:"success_count"`
	ErrorCount  int64         `json:"error_count"`
	LastError   string        `json:"last_error,omitempty"`
	AvgDuration time.Duration `json:"avg_duration"`
}

// SchedulerServiceImpl 调度服务实现
type SchedulerServiceImpl struct {
	db       *gorm.DB
	services *Services
	jobs     map[string]*Job
	statuses map[string]*JobStatus
	running  bool
	cancel   context.CancelFunc
	mu       sync.RWMutex
	wg       sync.WaitGroup
}

// NewSchedulerService 创建调度服务实例
func NewSchedulerService(db *gorm.DB, services *Services) SchedulerService {
	s := &SchedulerServiceImpl{
		db:       db,
		services: services,
		jobs:     make(map[string]*Job),
		statuses: make(map[string]*JobStatus),
		running:  false,
	}
	
	// 注册默认任务
	s.registerDefaultJobs()
	
	return s
}

// Start 启动调度器
func (s *SchedulerServiceImpl) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	if s.running {
		return fmt.Errorf("scheduler is already running")
	}
	
	// 创建可取消的上下文
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.running = true
	
	// 启动任务调度
	for _, job := range s.jobs {
		if job.Enabled {
			s.wg.Add(1)
			go s.runJob(ctx, job)
		}
	}
	
	log.Printf("Scheduler started with %d jobs", len(s.jobs))
	return nil
}

// Stop 停止调度器
func (s *SchedulerServiceImpl) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	if !s.running {
		return fmt.Errorf("scheduler is not running")
	}
	
	// 取消所有任务
	if s.cancel != nil {
		s.cancel()
	}
	
	// 等待所有任务完成
	s.wg.Wait()
	
	s.running = false
	log.Println("Scheduler stopped")
	return nil
}

// AddJob 添加任务
func (s *SchedulerServiceImpl) AddJob(job *Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	if job.ID == "" {
		return fmt.Errorf("job ID is required")
	}
	
	if job.Handler == nil {
		return fmt.Errorf("job handler is required")
	}
	
	if job.Interval <= 0 {
		return fmt.Errorf("job interval must be positive")
	}
	
	// 设置默认值
	if job.CreatedAt.IsZero() {
		job.CreatedAt = time.Now()
	}
	
	// 计算下次运行时间
	nextRun := time.Now().Add(job.Interval)
	job.NextRun = &nextRun
	
	// 添加任务
	s.jobs[job.ID] = job
	s.statuses[job.ID] = &JobStatus{
		JobID:   job.ID,
		Running: false,
		NextRun: job.NextRun,
	}
	
	// 如果调度器正在运行且任务启用，立即启动
	if s.running && job.Enabled {
		s.wg.Add(1)
		go s.runJob(context.Background(), job)
	}
	
	return nil
}

// RemoveJob 移除任务
func (s *SchedulerServiceImpl) RemoveJob(jobID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	if _, exists := s.jobs[jobID]; !exists {
		return fmt.Errorf("job %s not found", jobID)
	}
	
	delete(s.jobs, jobID)
	delete(s.statuses, jobID)
	
	return nil
}

// GetJobs 获取所有任务
func (s *SchedulerServiceImpl) GetJobs() []*Job {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	jobs := make([]*Job, 0, len(s.jobs))
	for _, job := range s.jobs {
		jobs = append(jobs, job)
	}
	
	return jobs
}

// GetJobStatus 获取任务状态
func (s *SchedulerServiceImpl) GetJobStatus(jobID string) (*JobStatus, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	status, exists := s.statuses[jobID]
	if !exists {
		return nil, fmt.Errorf("job %s not found", jobID)
	}
	
	return status, nil
}

// TriggerJob 手动触发任务
func (s *SchedulerServiceImpl) TriggerJob(jobID string) error {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	
	if !exists {
		return fmt.Errorf("job %s not found", jobID)
	}
	
	if !job.Enabled {
		return fmt.Errorf("job %s is disabled", jobID)
	}
	
	// 在新的goroutine中执行任务
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		
		s.executeJob(ctx, job)
	}()
	
	return nil
}

// IsRunning 检查调度器是否运行中
func (s *SchedulerServiceImpl) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

// runJob 运行任务
func (s *SchedulerServiceImpl) runJob(ctx context.Context, job *Job) {
	defer s.wg.Done()
	
	ticker := time.NewTicker(job.Interval)
	defer ticker.Stop()
	
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if job.Enabled {
				s.executeJob(ctx, job)
			}
		}
	}
}

// executeJob 执行任务
func (s *SchedulerServiceImpl) executeJob(ctx context.Context, job *Job) {
	start := time.Now()
	
	// 更新状态
	s.mu.Lock()
	status := s.statuses[job.ID]
	status.Running = true
	status.RunCount++
	s.mu.Unlock()
	
	// 执行任务
	err := job.Handler(ctx)
	
	// 更新执行结果
	s.mu.Lock()
	status.Running = false
	now := time.Now()
	status.LastRun = &now
	nextRun := now.Add(job.Interval)
	status.NextRun = &nextRun
	job.LastRun = &now
	job.NextRun = &nextRun
	
	if err != nil {
		status.ErrorCount++
		status.LastError = err.Error()
		log.Printf("Job %s failed: %v", job.ID, err)
	} else {
		status.SuccessCount++
		status.LastError = ""
	}
	
	// 更新平均执行时间
	duration := time.Since(start)
	if status.RunCount > 0 {
		status.AvgDuration = time.Duration((int64(status.AvgDuration)*(status.RunCount-1) + int64(duration)) / status.RunCount)
	} else {
		status.AvgDuration = duration
	}
	s.mu.Unlock()
}

// registerDefaultJobs 注册默认任务
func (s *SchedulerServiceImpl) registerDefaultJobs() {
	// 邮件处理任务
	emailJob := &Job{
		ID:          "email_processor",
		Name:        "邮件处理任务",
		Description: "定期检查和处理新邮件",
		Interval:    5 * time.Minute, // 每5分钟执行一次
		Handler:     s.processEmailsJob,
		Enabled:     true,
		CreatedAt:   time.Now(),
	}
	s.jobs[emailJob.ID] = emailJob
	s.statuses[emailJob.ID] = &JobStatus{
		JobID:   emailJob.ID,
		Running: false,
	}
	
	// 缓存清理任务
	cacheCleanupJob := &Job{
		ID:          "cache_cleanup",
		Name:        "缓存清理任务",
		Description: "定期清理过期缓存",
		Interval:    10 * time.Minute, // 每10分钟执行一次
		Handler:     s.cacheCleanupJob,
		Enabled:     true,
		CreatedAt:   time.Now(),
	}
	s.jobs[cacheCleanupJob.ID] = cacheCleanupJob
	s.statuses[cacheCleanupJob.ID] = &JobStatus{
		JobID:   cacheCleanupJob.ID,
		Running: false,
	}
	
	// 失败邮件重试任务
	retryJob := &Job{
		ID:          "retry_failed_emails",
		Name:        "失败邮件重试任务",
		Description: "重试处理失败的邮件",
		Interval:    15 * time.Minute, // 每15分钟执行一次
		Handler:     s.retryFailedEmailsJob,
		Enabled:     true,
		CreatedAt:   time.Now(),
	}
	s.jobs[retryJob.ID] = retryJob
	s.statuses[retryJob.ID] = &JobStatus{
		JobID:   retryJob.ID,
		Running: false,
	}
	
	// 统计数据更新任务
	statsJob := &Job{
		ID:          "update_stats",
		Name:        "统计数据更新任务",
		Description: "更新转发目标的匹配统计",
		Interval:    30 * time.Minute, // 每30分钟执行一次
		Handler:     s.updateStatsJob,
		Enabled:     true,
		CreatedAt:   time.Now(),
	}
	s.jobs[statsJob.ID] = statsJob
	s.statuses[statsJob.ID] = &JobStatus{
		JobID:   statsJob.ID,
		Running: false,
	}
}

// processEmailsJob 邮件处理任务
func (s *SchedulerServiceImpl) processEmailsJob(ctx context.Context) error {
	// 获取所有活跃用户
	var users []models.User
	err := s.db.WithContext(ctx).Where("is_active = ?", true).Find(&users).Error
	if err != nil {
		return fmt.Errorf("failed to get active users: %w", err)
	}
	
	// 为每个用户处理邮件
	for _, user := range users {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			err := s.services.Email.ProcessEmails(ctx, user.ID)
			if err != nil {
				log.Printf("Failed to process emails for user %d: %v", user.ID, err)
				// 继续处理其他用户，不返回错误
			}
		}
	}
	
	return nil
}

// cacheCleanupJob 缓存清理任务
func (s *SchedulerServiceImpl) cacheCleanupJob(ctx context.Context) error {
	// 这里可以添加缓存清理逻辑
	// 例如清理过期的路由缓存等
	log.Println("Cache cleanup job executed")
	return nil
}

// retryFailedEmailsJob 失败邮件重试任务
func (s *SchedulerServiceImpl) retryFailedEmailsJob(ctx context.Context) error {
	// 获取需要重试的失败邮件
	var failedLogs []models.EmailLog
	err := s.db.WithContext(ctx).
		Where("status = ? AND retry_count < ?", models.EmailStatusFailed, 3).
		Where("updated_at < ?", time.Now().Add(-10*time.Minute)). // 10分钟前失败的
		Limit(50). // 限制处理数量
		Find(&failedLogs).Error
	if err != nil {
		return fmt.Errorf("failed to get failed emails: %w", err)
	}
	
	// 重试处理
	for _, emailLog := range failedLogs {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			// 更新重试次数
			err := s.db.WithContext(ctx).Model(&emailLog).
				Update("retry_count", emailLog.RetryCount+1).Error
			if err != nil {
				log.Printf("Failed to update retry count for email %d: %v", emailLog.ID, err)
				continue
			}
			
			// 重新处理邮件
			err = s.services.Email.ProcessEmails(ctx, emailLog.UserID)
			if err != nil {
				log.Printf("Failed to retry email processing for user %d: %v", emailLog.UserID, err)
			}
		}
	}
	
	return nil
}

// updateStatsJob 统计数据更新任务
func (s *SchedulerServiceImpl) updateStatsJob(ctx context.Context) error {
	// 更新转发目标的匹配统计
	var targets []models.ForwardTarget
	err := s.db.WithContext(ctx).Find(&targets).Error
	if err != nil {
		return fmt.Errorf("failed to get forward targets: %w", err)
	}
	
	for _, target := range targets {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			// 统计匹配次数
			var count int64
			err := s.db.WithContext(ctx).Model(&models.EmailLog{}).
				Where("forward_target_id = ? AND status = ?", target.ID, models.EmailStatusForwarded).
				Count(&count).Error
			if err != nil {
				log.Printf("Failed to count matches for target %d: %v", target.ID, err)
				continue
			}
			
			// 更新统计
			err = s.db.WithContext(ctx).Model(&target).
				Update("match_count", count).Error
			if err != nil {
				log.Printf("Failed to update match count for target %d: %v", target.ID, err)
			}
		}
	}
	
	return nil
}

// GetSchedulerStats 获取调度器统计信息
func (s *SchedulerServiceImpl) GetSchedulerStats() map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	totalJobs := len(s.jobs)
	enabledJobs := 0
	runningJobs := 0
	
	for _, job := range s.jobs {
		if job.Enabled {
			enabledJobs++
		}
	}
	
	for _, status := range s.statuses {
		if status.Running {
			runningJobs++
		}
	}
	
	return map[string]interface{}{
		"total_jobs":   totalJobs,
		"enabled_jobs": enabledJobs,
		"running_jobs": runningJobs,
		"scheduler_running": s.running,
	}
}