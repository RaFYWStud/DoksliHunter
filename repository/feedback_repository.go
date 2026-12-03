package repository

import (
	"context"

	"doksli-hunter/contract"
	"doksli-hunter/database/model"

	"gorm.io/gorm"
)

type feedbackRepository struct {
	db *gorm.DB
}

func NewFeedbackRepository(db *gorm.DB) contract.FeedbackRepository {
	return &feedbackRepository{db: db}
}

func (r *feedbackRepository) Create(ctx context.Context, feedback *model.UserFeedback) error {
	return r.db.WithContext(ctx).Create(feedback).Error
}

type metricsRepository struct {
	db *gorm.DB
}

func NewMetricsRepository(db *gorm.DB) contract.MetricsRepository {
	return &metricsRepository{db: db}
}

func (r *metricsRepository) Record(ctx context.Context, metric *model.APIMetric) error {
	return r.db.WithContext(ctx).Create(metric).Error
}
