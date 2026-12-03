package repository

import (
	"context"
	"encoding/json"

	"doksli-hunter/contract"
	"doksli-hunter/database/model"

	"gorm.io/gorm"
)

type candidateRepository struct {
	db *gorm.DB
}

func NewCandidateRepository(db *gorm.DB) contract.CandidateRepository {
	return &candidateRepository{db: db}
}

func (r *candidateRepository) ReplaceForJob(ctx context.Context, jobID string, candidates []model.CandidateResult) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("job_id = ?", jobID).Delete(&model.CandidateResult{}).Error; err != nil {
			return err
		}
		if len(candidates) == 0 {
			return nil
		}
		for i := range candidates {
			candidates[i].JobID = jobID
			rawReasons, err := json.Marshal(candidates[i].Reasons)
			if err != nil {
				rawReasons = []byte("[]")
			}
			candidates[i].ReasonsJSON = string(rawReasons)
		}
		return tx.Create(&candidates).Error
	})
}

func (r *candidateRepository) FindByJobID(ctx context.Context, jobID string) ([]model.CandidateResult, error) {
	var rows []model.CandidateResult
	err := r.db.WithContext(ctx).
		Where("job_id = ?", jobID).
		Order("rank ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].ReasonsJSON != "" {
			_ = json.Unmarshal([]byte(rows[i].ReasonsJSON), &rows[i].Reasons)
		}
		if rows[i].Reasons == nil {
			rows[i].Reasons = []string{}
		}
	}
	return rows, nil
}
