// Package contract mendefinisikan antarmuka abstraksi layer repository dan service pada arsitektur Doksli Hunter.
package contract

import (
	"context"
	"time"

	"doksli-hunter/database/model"
)

type SystemStats struct {
	TotalSearches       int64   `json:"total_searches"`
	CacheHits           int64   `json:"cache_hits"`
	CacheHitRate        float64 `json:"cache_hit_rate"`
	CompletedJobs       int64   `json:"completed_jobs"`
	FailedJobs          int64   `json:"failed_jobs"`
	PipelineSuccessRate float64 `json:"pipeline_success_rate"`
	TotalAPICostUSD     float64 `json:"total_api_cost_usd"`
	AvgCostPerSearchUSD float64 `json:"avg_cost_per_search_usd"`
	FeedbackCount       int64   `json:"feedback_count"`
}

type SearchJobRepository interface {
	Create(ctx context.Context, job *model.SearchJob) error
	Update(ctx context.Context, job *model.SearchJob) error
	UpdateStage(ctx context.Context, jobID, status, stage string) error
	FindByJobID(ctx context.Context, jobID string) (*model.SearchJob, error)
	ListExpired(ctx context.Context, before time.Time) ([]model.SearchJob, error)
	GetStats(ctx context.Context) (*SystemStats, error)
}

type CandidateRepository interface {
	ReplaceForJob(ctx context.Context, jobID string, candidates []model.CandidateResult) error
	FindByJobID(ctx context.Context, jobID string) ([]model.CandidateResult, error)
}

type VisualCacheRepository interface {
	Save(ctx context.Context, cache *model.VisualCache, embedding []float32) error
	FindSimilar(ctx context.Context, embedding []float32, phash string, minSimilarity float64, maxPHashDist int) (*model.VisualCache, float64, error)
	IncrementHit(ctx context.Context, id int64) error
}

type DomainAuthorityRepository interface {
	GetByDomain(ctx context.Context, domain string) (*model.DomainAuthority, error)
	GetWeightMap(ctx context.Context, domains []string) (map[string]model.DomainAuthority, error)
	ApplyFeedback(ctx context.Context, domain, label string) error
}

type FeedbackRepository interface {
	Create(ctx context.Context, feedback *model.UserFeedback) error
}

type MetricsRepository interface {
	Record(ctx context.Context, metric *model.APIMetric) error
}
