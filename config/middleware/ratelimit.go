package middleware

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"doksli-hunter/config/pkg"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

type memoryBucket struct {
	count   int
	resetAt time.Time
}

type RateLimiter struct {
	limit   int
	window  time.Duration
	redis   *redis.Client
	mu      sync.Mutex
	buckets map[string]*memoryBucket
}

func NewRateLimiter(limit int, window time.Duration, redisClient *redis.Client) *RateLimiter {
	return &RateLimiter{
		limit:   limit,
		window:  window,
		redis:   redisClient,
		buckets: make(map[string]*memoryBucket),
	}
}

func (rl *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if rl.limit <= 0 {
			c.Next()
			return
		}

		ip := c.ClientIP()
		allowed, remaining := rl.allow(c.Request.Context(), ip)
		c.Header("X-RateLimit-Limit", strconv.Itoa(rl.limit))
		c.Header("X-RateLimit-Remaining", strconv.Itoa(remaining))

		if !allowed {
			err := pkg.ErrRateLimited("batas permintaan pencarian tercapai, silakan coba lagi sebentar")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error":   err.Code,
				"message": err.Message,
			})
			return
		}

		c.Next()
	}
}

func (rl *RateLimiter) allow(ctx context.Context, ip string) (bool, int) {
	if rl.redis != nil {
		key := fmt.Sprintf("doksli:ratelimit:%s", ip)
		pipe := rl.redis.TxPipeline()
		incr := pipe.Incr(ctx, key)
		pipe.Expire(ctx, key, rl.window)
		if _, err := pipe.Exec(ctx); err == nil {
			count := int(incr.Val())
			remaining := rl.limit - count
			if remaining < 0 {
				remaining = 0
			}
			return count <= rl.limit, remaining
		}
	}

	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	b, ok := rl.buckets[ip]
	if !ok || now.After(b.resetAt) {
		b = &memoryBucket{count: 0, resetAt: now.Add(rl.window)}
		rl.buckets[ip] = b
	}

	b.count++
	remaining := rl.limit - b.count
	if remaining < 0 {
		remaining = 0
	}
	return b.count <= rl.limit, remaining
}
