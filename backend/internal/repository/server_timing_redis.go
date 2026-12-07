package repository

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/Wei-Shaw/sub2api/internal/pkg/servertiming"
	"github.com/redis/go-redis/v9"
)

type serverTimingRedisHook struct{}

func (serverTimingRedisHook) DialHook(next redis.DialHook) redis.DialHook {
	return next
}

func (serverTimingRedisHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if !servertiming.Active(ctx) && requesttiming.From(ctx) == nil {
			return next(ctx, cmd)
		}
		startedAt := time.Now()
		err := next(ctx, cmd)
		servertiming.Record(ctx, servertiming.MetricRedis, startedAt, time.Now(), 1)
		requesttiming.RecordWireIO(ctx, "redis_command", time.Since(startedAt), err != nil && err != redis.Nil, 1)
		return err
	}
}

func (serverTimingRedisHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		if !servertiming.Active(ctx) && requesttiming.From(ctx) == nil {
			return next(ctx, cmds)
		}
		startedAt := time.Now()
		err := next(ctx, cmds)
		servertiming.Record(ctx, servertiming.MetricRedis, startedAt, time.Now(), len(cmds))
		requesttiming.RecordWireIO(ctx, "redis_pipeline", time.Since(startedAt), err != nil && err != redis.Nil, len(cmds))
		return err
	}
}
