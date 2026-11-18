package service

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"go.uber.org/zap"
)

const (
	// defaultVideoTaskCleanupInterval 是过期清扫周期。
	// 懒轮询方案里客户端不轮询就不会有状态推进，必须有这个兜底，
	// 否则任务会永远停在 processing、预扣金额永远不解冻。
	defaultVideoTaskCleanupInterval = 10 * time.Minute
	// defaultVideoTaskCleanupBatchSize 是单次扫描上限，避免长事务。
	defaultVideoTaskCleanupBatchSize = 200
	// defaultVideoStorageRetention 是转存产物的保留时长。
	// 对齐批量生图 72h 的输出保留期；真正的空间回收靠这里的对象删除，
	// bucket lifecycle 只作为兜底。
	defaultVideoStorageRetention = 72 * time.Hour
)

// VideoTaskCleanupService 定期把过期但未终结的任务标记为 expired。
//
// SQL repository transitions and releases the owned balance hold atomically.
type VideoTaskCleanupService struct {
	repo     VideoTaskRepository
	uploader *VideoResultUploader
	interval time.Duration
	batch    int

	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

func NewVideoTaskCleanupService(repo VideoTaskRepository) *VideoTaskCleanupService {
	return &VideoTaskCleanupService{
		repo:     repo,
		interval: defaultVideoTaskCleanupInterval,
		batch:    defaultVideoTaskCleanupBatchSize,
	}
}

// NewVideoTaskCleanupServiceWithUploader 构造带对象删除能力的清理服务。
// uploader 为 nil 或底层不支持删除时，存储清理自动跳过（保留对象）。
func NewVideoTaskCleanupServiceWithUploader(repo VideoTaskRepository, uploader *VideoResultUploader) *VideoTaskCleanupService {
	svc := NewVideoTaskCleanupService(repo)
	svc.uploader = uploader
	return svc
}

// Start 启动后台清扫。重复调用是幂等的。
func (s *VideoTaskCleanupService) Start() {
	if s == nil || s.repo == nil {
		return
	}
	s.once.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		s.cancel = cancel
		s.done = make(chan struct{})
		go s.loop(ctx)
	})
}

// Stop 停止清扫并等待退出。
func (s *VideoTaskCleanupService) Stop() {
	if s == nil || s.cancel == nil {
		return
	}
	s.cancel()
	if s.done != nil {
		<-s.done
	}
}

func (s *VideoTaskCleanupService) loop(ctx context.Context) {
	defer close(s.done)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	// 启动后先跑一次，处理进程重启期间累积的过期任务。
	s.sweepOnce(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.sweepOnce(ctx)
		}
	}
}

func (s *VideoTaskCleanupService) sweepOnce(ctx context.Context) {
	defer s.sweepStorageOnce(ctx)
	tasks, err := s.repo.ListExpired(ctx, s.batch)
	if err != nil {
		logger.L().Warn("video_task.cleanup_list_failed", zap.Error(err))
		return
	}
	if len(tasks) == 0 {
		return
	}
	expired := 0
	for _, task := range tasks {
		if err := s.repo.MarkExpired(ctx, task.TaskID); err != nil {
			logger.L().Warn("video_task.cleanup_mark_failed",
				zap.String("task_id", task.TaskID), zap.Error(err))
			continue
		}
		expired++
	}
	if expired > 0 {
		logger.L().Info("video_task.cleanup_expired",
			zap.Int("count", expired), zap.Int("scanned", len(tasks)))
	}
}

// sweepStorageOnce 删除超过保留期的已转存对象并落标记。
//
// 删除失败不落标记，下一轮重试；对象存储不支持删除时跳过删除但落标记，
// 空间回收交给 bucket lifecycle 规则。
func (s *VideoTaskCleanupService) sweepStorageOnce(ctx context.Context) {
	if s.uploader == nil {
		return
	}
	tasks, err := s.repo.ListStorableExpired(ctx, time.Now().UTC().Add(-defaultVideoStorageRetention), s.batch)
	if err != nil {
		logger.L().Warn("video_task.storage_cleanup_list_failed", zap.Error(err))
		return
	}
	if len(tasks) == 0 {
		return
	}
	deleted, skipped := 0, 0
	for _, task := range tasks {
		if task.StorageKey == nil || strings.TrimSpace(*task.StorageKey) == "" {
			continue
		}
		supported, err := s.uploader.Delete(ctx, *task.StorageKey)
		if err != nil {
			logger.L().Warn("video_task.storage_cleanup_delete_failed",
				zap.String("task_id", task.TaskID),
				zap.String("storage_key", *task.StorageKey),
				zap.Error(err))
			continue
		}
		if !supported {
			skipped++
		} else {
			deleted++
		}
		// 无论底层是否支持删除都落标记：不支持删除时靠 lifecycle 兜底，
		// 这里落标记只为避免每轮空扫。
		if err := s.repo.MarkStorageDeleted(ctx, task.TaskID); err != nil {
			logger.L().Warn("video_task.storage_cleanup_mark_failed",
				zap.String("task_id", task.TaskID), zap.Error(err))
		}
	}
	if deleted > 0 || skipped > 0 {
		logger.L().Info("video_task.storage_cleanup_done",
			zap.Int("deleted", deleted), zap.Int("skipped_unsupported", skipped),
			zap.Int("scanned", len(tasks)))
	}
}
