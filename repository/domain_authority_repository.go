package repository

import (
	"context"
	"time"

	"doksli-hunter/contract"
	"doksli-hunter/database/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type domainAuthorityRepository struct {
	db *gorm.DB
}

func NewDomainAuthorityRepository(db *gorm.DB) contract.DomainAuthorityRepository {
	return &domainAuthorityRepository{db: db}
}

func (r *domainAuthorityRepository) GetByDomain(ctx context.Context, domain string) (*model.DomainAuthority, error) {
	var da model.DomainAuthority
	err := r.db.WithContext(ctx).Where("domain = ?", domain).First(&da).Error
	if err != nil {
		return nil, err
	}
	return &da, nil
}

func (r *domainAuthorityRepository) GetWeightMap(ctx context.Context, domains []string) (map[string]model.DomainAuthority, error) {
	result := make(map[string]model.DomainAuthority)
	if len(domains) == 0 {
		return result, nil
	}
	var rows []model.DomainAuthority
	if err := r.db.WithContext(ctx).Where("domain IN ?", domains).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.Domain] = row
	}
	return result, nil
}

func (r *domainAuthorityRepository) ApplyFeedback(ctx context.Context, domain, label string) error {
	if domain == "" {
		return nil
	}

	now := time.Now().UTC()
	base := model.DomainAuthority{
		Domain:     domain,
		Category:   "unknown",
		BaseWeight: 50,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "domain"}},
		DoNothing: true,
	}).Create(&base).Error; err != nil {
		return err
	}

	updates := map[string]any{"updated_at": now}
	if label == "is_doksli" {
		updates["positive_votes"] = gorm.Expr("positive_votes + 1")
		updates["feedback_adjustment"] = gorm.Expr("CASE WHEN feedback_adjustment + 1.5 > 20 THEN 20 ELSE feedback_adjustment + 1.5 END")
	} else {
		updates["negative_votes"] = gorm.Expr("negative_votes + 1")
		updates["feedback_adjustment"] = gorm.Expr("CASE WHEN feedback_adjustment - 2.0 < -25 THEN -25 ELSE feedback_adjustment - 2.0 END")
	}

	return r.db.WithContext(ctx).
		Model(&model.DomainAuthority{}).
		Where("domain = ?", domain).
		Updates(updates).Error
}
