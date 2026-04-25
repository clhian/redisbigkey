package analyzer

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Config struct {
	Addr         string
	Password     string
	DB           int
	ScanCount    int64
	PipelineSize int
	Sleep        time.Duration
	TopN         int
	PrefixDepth  int
	OnProgress   func(Progress)
}

type Analyzer struct {
	client *redis.Client
	config Config
}

func New(config Config) (*Analyzer, error) {
	if config.Addr == "" {
		return nil, errors.New("addr is required")
	}
	if config.ScanCount <= 0 {
		return nil, errors.New("scan-count must be greater than 0")
	}
	if config.PipelineSize <= 0 {
		return nil, errors.New("pipeline-size must be greater than 0")
	}
	if config.TopN < 0 {
		return nil, errors.New("top must be greater than or equal to 0")
	}
	if config.PrefixDepth < 0 {
		return nil, errors.New("prefix-depth must be greater than or equal to 0")
	}

	client := redis.NewClient(&redis.Options{
		Addr:     config.Addr,
		Password: config.Password,
		DB:       config.DB,
	})

	return &Analyzer{client: client, config: config}, nil
}

func (a *Analyzer) Close() error {
	return a.client.Close()
}

func (a *Analyzer) Analyze(ctx context.Context) (*Summary, error) {
	if err := a.client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	summary := NewSummary(a.config.PrefixDepth, a.config.TopN)
	var cursor uint64

	for {
		keys, nextCursor, err := a.client.Scan(ctx, cursor, "*", a.config.ScanCount).Result()
		if err != nil {
			return nil, fmt.Errorf("scan cursor %d: %w", cursor, err)
		}

		for start := 0; start < len(keys); start += a.config.PipelineSize {
			end := start + a.config.PipelineSize
			if end > len(keys) {
				end = len(keys)
			}
			a.analyzeBatch(ctx, keys[start:end], summary)
		}

		cursor = nextCursor
		a.reportProgress(summary, cursor)
		if cursor == 0 {
			break
		}
		if a.config.Sleep > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(a.config.Sleep):
			}
		}
	}

	return summary, nil
}

func (a *Analyzer) reportProgress(summary *Summary, cursor uint64) {
	if a.config.OnProgress == nil {
		return
	}
	a.config.OnProgress(summary.Progress(cursor))
}

func (a *Analyzer) analyzeBatch(ctx context.Context, keys []string, summary *Summary) {
	if len(keys) == 0 {
		return
	}

	pipe := a.client.Pipeline()
	typeCmds := make([]*redis.StatusCmd, len(keys))
	memoryCmds := make([]*redis.IntCmd, len(keys))
	ttlCmds := make([]*redis.DurationCmd, len(keys))

	for i, key := range keys {
		typeCmds[i] = pipe.Type(ctx, key)
		memoryCmds[i] = pipe.MemoryUsage(ctx, key)
		ttlCmds[i] = pipe.TTL(ctx, key)
	}

	_, _ = pipe.Exec(ctx)

	for i, key := range keys {
		if err := typeCmds[i].Err(); err != nil {
			summary.AddError()
			continue
		}
		if err := ttlCmds[i].Err(); err != nil {
			summary.AddError()
			continue
		}

		ttl := ttlCmds[i].Val()
		status := ExpireStatusFromTTL(ttl)
		if status == ExpireStatusDeleted {
			summary.AddDeleted()
			continue
		}

		if err := memoryCmds[i].Err(); err != nil {
			summary.AddError()
			continue
		}

		summary.Add(KeyStat{
			Key:          key,
			Type:         typeCmds[i].Val(),
			Bytes:        memoryCmds[i].Val(),
			TTLSeconds:   TTLSeconds(ttl),
			ExpireStatus: status,
		})
	}
}
