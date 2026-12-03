// Package repository mengimplementasikan akses persistensi GORM dan query pgvector untuk seluruh kontrak repository.
package repository

import (
	"context"
	"time"

	"doksli-hunter/contract"
	"doksli-hunter/database/model"

	"gorm.io/gorm"
)

type searchJobRepository struct {
	db *gorm.DB
}

func NewSearchJobRepository(db *gorm.DB) contract.SearchJobRepository {
	return &searchJobRepository{db: db}
}

func (r *searchJobRepository) Create(ctx context.Context, job *model.SearchJob) error {
	return r.db.WithContext(ctx).Create(job).Error
}

func (r *searchJobRepository) Update(ctx context.Context, job *model.SearchJob) error {
	return r.db.WithContext(ctx).Save(job).Error
}

func (r *searchJobRepository) UpdateStage(ctx context.Context, jobID, status, stage string) error {
	return r.db.WithContext(ctx).
		Model(&model.SearchJob{}).
		Where("job_id = ?", jobID).
		Updates(map[string]any{
			"status":         status,
			"progress_stage": stage,
			"updated_at":     time.Now().UTC(),
		}).Error
}

func (r *searchJobRepository) FindByJobID(ctx context.Context, jobID string) (*model.SearchJob, error) {
	var job model.SearchJob
	err := r.db.WithContext(ctx).Where("job_id = ?", jobID).First(&job).Error
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (r *searchJobRepository) ListExpired(ctx context.Context, before time.Time) ([]model.SearchJob, error) {
	var jobs []model.SearchJob
	err := r.db.WithContext(ctx).
		Where("file_path <> '' AND expires_at <= ?", before).
		Find(&jobs).Error
	return jobs, err
}

func (r *searchJobRepository) GetStats(ctx context.Context) (*contract.SystemStats, error) {
	stats := &contract.SystemStats{}

	if err := r.db.WithContext(ctx).Model(&model.SearchJob{}).Count(&stats.TotalSearches).Error; err != nil {
		return nil, err
	}
	if err := r.db.WithContext(ctx).Model(&model.SearchJob{}).Where("cache_hit = ?", true).Count(&stats.CacheHits).Error; err != nil {
		return nil, err
	}
	if err := r.db.WithContext(ctx).Model(&model.SearchJob{}).Where("status = ?", "completed").Count(&stats.CompletedJobs).Error; err != nil {
		return nil, err
	}
	if err := r.db.WithContext(ctx).Model(&model.SearchJob{}).Where("status = ?", "failed").Count(&stats.FailedJobs).Error; err != nil {
		return nil, err
	}
	if err := r.db.WithContext(ctx).Model(&model.UserFeedback{}).Count(&stats.FeedbackCount).Error; err != nil {
		return nil, err
	}

	var totalCost float64
	if err := r.db.WithContext(ctx).Model(&model.SearchJob{}).
		Select("COALESCE(SUM(api_cost_usd), 0)").
		Scan(&totalCost).Error; err != nil {
		return nil, err
	}
	stats.TotalAPICostUSD = totalCost

	if stats.TotalSearches > 0 {
		stats.CacheHitRate = float64(stats.CacheHits) / float64(stats.TotalSearches)
		stats.AvgCostPerSearchUSD = totalCost / float64(stats.TotalSearches)
	}
	finished := stats.CompletedJobs + stats.FailedJobs
	if finished > 0 {
		stats.PipelineSuccessRate = float64(stats.CompletedJobs) / float64(finished)
	}

	return stats, nil
}
