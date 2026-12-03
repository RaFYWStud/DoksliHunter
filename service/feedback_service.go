package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"doksli-hunter/config/pkg"
	"doksli-hunter/contract"
	"doksli-hunter/database/model"

	"gorm.io/gorm"
)

type feedbackService struct {
	jobRepo       contract.SearchJobRepository
	feedbackRepo  contract.FeedbackRepository
	authorityRepo contract.DomainAuthorityRepository
}

func NewFeedbackService(
	jobRepo contract.SearchJobRepository,
	feedbackRepo contract.FeedbackRepository,
	authorityRepo contract.DomainAuthorityRepository,
) contract.FeedbackService {
	return &feedbackService{
		jobRepo:       jobRepo,
		feedbackRepo:  feedbackRepo,
		authorityRepo: authorityRepo,
	}
}

func (s *feedbackService) SubmitFeedback(ctx context.Context, input contract.FeedbackInput) (*model.UserFeedback, error) {
	label := strings.ToLower(strings.TrimSpace(input.Label))
	if label != "is_doksli" && label != "still_edited" {
		return nil, pkg.ErrBadRequest("label harus bernilai 'is_doksli' atau 'still_edited'", nil)
	}

	if _, err := s.jobRepo.FindByJobID(ctx, input.JobID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkg.ErrNotFound("job_id tidak ditemukan")
		}
		return nil, pkg.ErrInternal("gagal memverifikasi job_id", err)
	}

	domain := pkg.ExtractDomain(input.CandidateURL)
	if domain == "" {
		return nil, pkg.ErrBadRequest("candidate_url tidak valid", nil)
	}

	fb := &model.UserFeedback{
		JobID:        input.JobID,
		CandidateURL: strings.TrimSpace(input.CandidateURL),
		Domain:       domain,
		Label:        label,
		Notes:        strings.TrimSpace(input.Notes),
		CreatedAt:    time.Now().UTC(),
	}

	if err := s.feedbackRepo.Create(ctx, fb); err != nil {
		return nil, pkg.ErrInternal("gagal menyimpan umpan balik", err)
	}

	if err := s.authorityRepo.ApplyFeedback(ctx, domain, label); err != nil {
		return nil, pkg.ErrInternal("gagal memperbarui bobot otoritas domain", err)
	}

	return fb, nil
}
