package service

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"doksli-hunter/config"
	"doksli-hunter/contract"

	"github.com/redis/go-redis/v9"
)

type jobQueue struct {
	cfg         *config.Config
	redisClient *redis.Client
	redisReady  bool
	localCh     chan string
	mu          sync.RWMutex
	subs        map[string][]chan contract.ProgressEvent
}

func NewJobQueue(cfg *config.Config, redisClient *redis.Client) contract.JobQueue {
	redisReady := false
	if cfg.RedisEnabled && redisClient != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := redisClient.Ping(ctx).Err(); err == nil {
			redisReady = true
		} else {
			log.Printf("redis unavailable (%v), falling back to bounded in-memory worker queue", err)
		}
		cancel()
	}

	return &jobQueue{
		cfg:         cfg,
		redisClient: redisClient,
		redisReady:  redisReady,
		localCh:     make(chan string, 256),
		subs:        make(map[string][]chan contract.ProgressEvent),
	}
}

func (q *jobQueue) IsRedisConnected() bool {
	return q.redisReady
}

func (q *jobQueue) Enqueue(ctx context.Context, jobID string) error {
	if q.redisReady && q.redisClient != nil {
		if err := q.redisClient.RPush(ctx, q.cfg.RedisQueueKey, jobID).Err(); err == nil {
			return nil
		}
	}

	select {
	case q.localCh <- jobID:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (q *jobQueue) Start(ctx context.Context, handler func(context.Context, string) error) {
	concurrency := max(1, q.cfg.WorkerConcurrency)
	for i := 0; i < concurrency; i++ {
		go q.runWorker(ctx, handler)
	}
}

func (q *jobQueue) runWorker(ctx context.Context, handler func(context.Context, string) error) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		if q.redisReady && q.redisClient != nil {
			res, err := q.redisClient.BLPop(ctx, 2*time.Second, q.cfg.RedisQueueKey).Result()
			if err == nil && len(res) >= 2 {
				if err := handler(ctx, res[1]); err != nil {
					log.Printf("worker job=%s error=%v", res[1], err)
				}
				continue
			}
			if err != nil && !errors.Is(err, redis.Nil) && ctx.Err() == nil {
				select {
				case jobID := <-q.localCh:
					if err := handler(ctx, jobID); err != nil {
						log.Printf("worker job=%s error=%v", jobID, err)
					}
				case <-time.After(250 * time.Millisecond):
				}
			}
			continue
		}

		select {
		case <-ctx.Done():
			return
		case jobID := <-q.localCh:
			if err := handler(ctx, jobID); err != nil {
				log.Printf("worker job=%s error=%v", jobID, err)
			}
		}
	}
}

func (q *jobQueue) PublishProgress(event contract.ProgressEvent) {
	q.mu.RLock()
	listeners := append([]chan contract.ProgressEvent(nil), q.subs[event.JobID]...)
	q.mu.RUnlock()

	for _, ch := range listeners {
		select {
		case ch <- event:
		default:
		}
	}
}

func (q *jobQueue) Subscribe(jobID string) (<-chan contract.ProgressEvent, func()) {
	ch := make(chan contract.ProgressEvent, 16)
	q.mu.Lock()
	q.subs[jobID] = append(q.subs[jobID], ch)
	q.mu.Unlock()

	unsubscribe := func() {
		q.mu.Lock()
		defer q.mu.Unlock()
		list := q.subs[jobID]
		for i, item := range list {
			if item == ch {
				q.subs[jobID] = append(list[:i], list[i+1:]...)
				close(ch)
				break
			}
		}
		if len(q.subs[jobID]) == 0 {
			delete(q.subs, jobID)
		}
	}
	return ch, unsubscribe
}
