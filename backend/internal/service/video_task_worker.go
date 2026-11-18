package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"go.uber.org/zap"
	"sync"
	"time"
)

type VideoTaskWorker struct {
	cancel  context.CancelFunc
	done    chan struct{}
	cleanup *VideoTaskCleanupService
}

// Independent pools prevent downloads or billing retries from starving polling.
// SQL leases and persisted due times coordinate multiple application instances.
func StartVideoTaskWorker(tasks *VideoTaskService, settle func(context.Context, *VideoSettlement) error) *VideoTaskWorker {
	if tasks == nil {
		return nil
	}
	repo, ok := tasks.repo.(VideoTaskOperationsRepository)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &VideoTaskWorker{cancel: cancel, done: make(chan struct{}), cleanup: NewVideoTaskCleanupServiceWithUploader(tasks.repo, tasks.uploader)}
	w.cleanup.Start()
	var pools sync.WaitGroup
	for _, pool := range []struct {
		phase   string
		workers int
	}{{VideoWorkPoll, 4}, {VideoWorkStorage, 2}, {VideoWorkSettlement, 2}} {
		pools.Add(1)
		go func(phase string, workers int) {
			defer pools.Done()
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			for {
				if tasks.Enabled() || phase == VideoWorkSettlement {
					pending, err := repo.ListWork(ctx, phase, workers*2)
					if err != nil {
						logger.L().Warn("video_task.worker_list_failed", zap.String("phase", phase), zap.Error(err))
					}
					jobs := make(chan *VideoTask)
					var wg sync.WaitGroup
					for i := 0; i < workers; i++ {
						wg.Add(1)
						go func() {
							defer wg.Done()
							for task := range jobs {
								tasks.runWork(ctx, task, settle)
							}
						}()
					}
					for _, task := range pending {
						if ctx.Err() != nil {
							break
						}
						select {
						case jobs <- task:
						case <-ctx.Done():
						}
					}
					close(jobs)
					wg.Wait()
				}
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}(pool.phase, pool.workers)
	}
	go func() { pools.Wait(); close(w.done) }()
	return w
}

func (s *VideoTaskService) runWork(ctx context.Context, task *VideoTask, settle func(context.Context, *VideoSettlement) error) {
	limit := 45 * time.Second
	if task.WorkPhase == VideoWorkStorage {
		limit = 6 * time.Minute
	}
	workCtx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	out, err := s.process(workCtx, VideoTaskOwner{UserID: task.UserID, APIKeyID: task.APIKeyID}, task.TaskID, task.WorkPhase)
	if err == nil && out != nil && out.Settlement != nil {
		billingCtx, done := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		err = settle(billingCtx, out.Settlement)
		if err == nil {
			err = s.CompleteWithSettlement(billingCtx, out.Settlement)
		}
		s.finishWorkAttempt(billingCtx, out.Settlement.Task, err)
		_ = s.ReleaseSettlementClaim(billingCtx, out.Settlement.Task)
		done()
	}
	if err != nil {
		logger.L().Warn("video_task.worker_retry", zap.String("task_id", task.TaskID), zap.String("phase", task.WorkPhase), zap.Error(err))
	}
}

func (w *VideoTaskWorker) Stop() {
	if w == nil {
		return
	}
	w.cancel()
	w.cleanup.Stop()
	<-w.done
}
