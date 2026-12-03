package service

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"doksli-hunter/config"
	dbcfg "doksli-hunter/config/database"
	"doksli-hunter/config/pkg"
	"doksli-hunter/contract"
	"doksli-hunter/database/model"

	"gorm.io/gorm"
)

const publicIndexNotice = "Pencarian hanya mencakup indeks web publik. Sumber dari akun privat, grup tertutup, atau konten yang telah dihapus permanen tidak dapat diakses."

type searchService struct {
	cfg       *config.Config
	db        *gorm.DB
	jobRepo   contract.SearchJobRepository
	candRepo  contract.CandidateRepository
	cacheRepo contract.VisualCacheRepository
	storage   contract.StorageService
	media     contract.MediaProcessor
	discovery contract.DiscoveryEngine
	verifier  contract.VerificationEngine
	queue     contract.JobQueue
}

func NewSearchService(
	cfg *config.Config,
	db *gorm.DB,
	jobRepo contract.SearchJobRepository,
	candRepo contract.CandidateRepository,
	cacheRepo contract.VisualCacheRepository,
	storage contract.StorageService,
	media contract.MediaProcessor,
	discovery contract.DiscoveryEngine,
	verifier contract.VerificationEngine,
	queue contract.JobQueue,
) contract.SearchService {
	return &searchService{
		cfg:       cfg,
		db:        db,
		jobRepo:   jobRepo,
		candRepo:  candRepo,
		cacheRepo: cacheRepo,
		storage:   storage,
		media:     media,
		discovery: discovery,
		verifier:  verifier,
		queue:     queue,
	}
}

func (s *searchService) SubmitSearch(ctx context.Context, input contract.SearchSubmitInput) (*contract.SearchResponse, int, error) {
	if len(input.Data) == 0 {
		return nil, http.StatusBadRequest, pkg.ErrBadRequest("file media wajib diunggah", nil)
	}

	mediaType, mimeType, err := pkg.DetectMediaType(input.Data)
	if err != nil {
		return nil, http.StatusUnsupportedMediaType, err
	}

	if mediaType == "image" && int64(len(input.Data)) > s.cfg.MaxImageBytes {
		return nil, http.StatusRequestEntityTooLarge, pkg.ErrPayloadTooLarge("ukuran gambar melebihi batas maksimal 10 MB")
	}
	if mediaType == "video" && int64(len(input.Data)) > s.cfg.MaxVideoBytes {
		return nil, http.StatusRequestEntityTooLarge, pkg.ErrPayloadTooLarge("ukuran video melebihi batas maksimal 25 MB")
	}

	jobID := pkg.GenerateJobID()
	now := time.Now().UTC()

	pre, err := s.media.Preprocess(ctx, contract.PreprocessInput{
		Data:      input.Data,
		MediaType: mediaType,
		MimeType:  mimeType,
		CropX:     input.CropX,
		CropY:     input.CropY,
		CropW:     input.CropW,
		CropH:     input.CropH,
		StyleHint: input.StyleHint,
	})
	if err != nil {
		return nil, http.StatusBadRequest, err
	}

	if cached, sim, err := s.cacheRepo.FindSimilar(ctx, pre.Embedding, pre.PHash, s.cfg.VectorSimilarityThreshold, s.cfg.PHashMaxDistance); err == nil && cached != nil {
		cachedResults, err := s.candRepo.FindByJobID(ctx, cached.OriginalJobID)
		if err == nil && len(cachedResults) > 0 {
			_ = s.cacheRepo.IncrementHit(ctx, cached.ID)
			hitJob := &model.SearchJob{
				JobID:           jobID,
				Status:          "completed",
				ProgressStage:   "completed",
				CacheHit:        true,
				MediaType:       mediaType,
				MimeType:        mimeType,
				FileSize:        int64(len(input.Data)),
				CropX:           input.CropX,
				CropY:           input.CropY,
				CropW:           input.CropW,
				CropH:           input.CropH,
				FlipFallback:    input.EnableFlipFallback,
				StyleHint:       input.StyleHint,
				PHash:           pre.PHash,
				DHash:           pre.DHash,
				EmbeddingJSON:   pkg.MarshalEmbedding(pre.Embedding),
				Width:           pre.Width,
				Height:          pre.Height,
				OCRTextDetected: pre.OCRTextDetected,
				OCRTextSample:   pre.OCRTextSample,
				ExpiresAt:       now.Add(s.cfg.FileTTL),
				CreatedAt:       now,
				UpdatedAt:       now,
			}
			_ = s.jobRepo.Create(ctx, hitJob)
			cloned := cloneResultsForJob(jobID, cachedResults)
			_ = s.candRepo.ReplaceForJob(ctx, jobID, cloned)

			return &contract.SearchResponse{
				JobID:           jobID,
				Status:          "completed",
				ProgressStage:   "completed",
				CacheHit:        true,
				MediaType:       mediaType,
				SimilarityScore: sim,
				Notice:          publicIndexNotice,
				Results:         cloned,
			}, http.StatusOK, nil
		}
	}

	ext := strings.TrimPrefix(filepath.Ext(input.Filename), ".")
	if ext == "" {
		ext = extFromMime(mimeType)
	}
	savedPath, err := s.storage.SaveTempFile(jobID, ext, input.Data)
	if err != nil {
		return nil, http.StatusInternalServerError, pkg.ErrInternal("gagal menyimpan file sementara", err)
	}

	job := &model.SearchJob{
		JobID:           jobID,
		Status:          "queued",
		ProgressStage:   "queued",
		CacheHit:        false,
		MediaType:       mediaType,
		FilePath:        savedPath,
		MimeType:        mimeType,
		FileSize:        int64(len(input.Data)),
		CropX:           input.CropX,
		CropY:           input.CropY,
		CropW:           input.CropW,
		CropH:           input.CropH,
		FlipFallback:    input.EnableFlipFallback,
		StyleHint:       input.StyleHint,
		PHash:           pre.PHash,
		DHash:           pre.DHash,
		EmbeddingJSON:   pkg.MarshalEmbedding(pre.Embedding),
		Width:           pre.Width,
		Height:          pre.Height,
		OCRTextDetected: pre.OCRTextDetected,
		OCRTextSample:   pre.OCRTextSample,
		ExpiresAt:       now.Add(s.cfg.FileTTL),
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	if err := s.jobRepo.Create(ctx, job); err != nil {
		_ = s.storage.DeleteFile(savedPath)
		return nil, http.StatusInternalServerError, pkg.ErrInternal("gagal membuat antrean job", err)
	}

	s.emitProgress(jobID, "queued", "queued", "Job ditambahkan ke antrean pencarian", false)
	if err := s.queue.Enqueue(ctx, jobID); err != nil {
		return nil, http.StatusInternalServerError, pkg.ErrInternal("gagal mengirim job ke worker pool", err)
	}

	return &contract.SearchResponse{
		JobID:         jobID,
		Status:        "queued",
		ProgressStage: "queued",
		CacheHit:      false,
		MediaType:     mediaType,
		Notice:        publicIndexNotice,
		Results:       []model.CandidateResult{},
	}, http.StatusAccepted, nil
}

func (s *searchService) ProcessQueuedJob(ctx context.Context, jobID string) error {
	job, err := s.jobRepo.FindByJobID(ctx, jobID)
	if err != nil {
		return err
	}

	s.updateJobStage(ctx, job, "preprocessing", "preprocessing", "Memproses gambar/keyframe, OCR, dan hash visual")
	rawBytes, err := s.storage.ReadFile(job.FilePath)
	if err != nil {
		s.failJob(ctx, job, "file sementara tidak ditemukan")
		return err
	}

	pre, err := s.media.Preprocess(ctx, contract.PreprocessInput{
		FilePath:  job.FilePath,
		Data:      rawBytes,
		MediaType: job.MediaType,
		MimeType:  job.MimeType,
		CropX:     job.CropX,
		CropY:     job.CropY,
		CropW:     job.CropW,
		CropH:     job.CropH,
		StyleHint: job.StyleHint,
	})
	if err != nil {
		s.failJob(ctx, job, err.Error())
		return err
	}

	job.PHash = pre.PHash
	job.DHash = pre.DHash
	job.EmbeddingJSON = pkg.MarshalEmbedding(pre.Embedding)
	job.Width = pre.Width
	job.Height = pre.Height
	job.OCRTextDetected = pre.OCRTextDetected
	job.OCRTextSample = pre.OCRTextSample

	s.updateJobStage(ctx, job, "discovering", "discovering", "Menjalankan pencarian visual paralel dan targeted scraping")
	discOut, err := s.discovery.Discover(ctx, contract.DiscoveryInput{
		JobID:              job.JobID,
		MediaType:          job.MediaType,
		StyleHint:          job.StyleHint,
		IsIllustration:     pre.IsIllustration,
		EnableFlipFallback: job.FlipFallback,
		PrimaryImage:       pre.CleanImageBytes,
		OCRCroppedImage:    pre.OCRCroppedBytes,
		FlippedImage:       pre.FlippedBytes,
		Keyframes:          pre.Keyframes,
		OCRTextSample:      pre.OCRTextSample,
	})
	if err != nil {
		s.failJob(ctx, job, "pencarian kandidat gagal: "+err.Error())
		return err
	}

	s.updateJobStage(ctx, job, "verifying", "verifying", "Mengekstrak metadata, deduplikasi, dan menghitung skor kemurnian")
	results, visionCost, err := s.verifier.VerifyAndScore(ctx, job, pre, discOut.Candidates)
	if err != nil {
		s.failJob(ctx, job, "verifikasi kandidat gagal: "+err.Error())
		return err
	}

	if err := s.candRepo.ReplaceForJob(ctx, job.JobID, results); err != nil {
		s.failJob(ctx, job, "gagal menyimpan hasil kandidat")
		return err
	}

	job.APICostUSD = discOut.TotalCostUSD + visionCost
	job.Status = "completed"
	job.ProgressStage = "completed"
	job.UpdatedAt = time.Now().UTC()
	if err := s.jobRepo.Update(ctx, job); err != nil {
		return err
	}

	if len(results) > 0 {
		_ = s.cacheRepo.Save(ctx, &model.VisualCache{
			PHash:         pre.PHash,
			DHash:         pre.DHash,
			MediaType:     job.MediaType,
			OriginalJobID: job.JobID,
			CreatedAt:     time.Now().UTC(),
		}, pre.Embedding)
	}

	s.emitProgress(job.JobID, "completed", "completed", "Pencarian doksli selesai", false)
	return nil
}

func (s *searchService) GetJobStatus(ctx context.Context, jobID string) (*contract.SearchResponse, error) {
	job, err := s.jobRepo.FindByJobID(ctx, jobID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkg.ErrNotFound("job pencarian tidak ditemukan")
		}
		return nil, pkg.ErrInternal("gagal mengambil status job", err)
	}

	results := []model.CandidateResult{}
	if job.Status == "completed" {
		if rows, err := s.candRepo.FindByJobID(ctx, job.JobID); err == nil {
			results = rows
		}
	}

	return &contract.SearchResponse{
		JobID:         job.JobID,
		Status:        job.Status,
		ProgressStage: job.ProgressStage,
		CacheHit:      job.CacheHit,
		MediaType:     job.MediaType,
		Notice:        publicIndexNotice,
		ErrorMessage:  job.ErrorMessage,
		Results:       results,
	}, nil
}

func (s *searchService) SubscribeProgress(jobID string) (<-chan contract.ProgressEvent, func()) {
	return s.queue.Subscribe(jobID)
}

func (s *searchService) GetStats(ctx context.Context) (*contract.SystemStats, error) {
	return s.jobRepo.GetStats(ctx)
}

func (s *searchService) Health(ctx context.Context) *contract.HealthStatus {
	dbStatus := "ok"
	if sqlDB, err := s.db.DB(); err != nil || sqlDB.PingContext(ctx) != nil {
		dbStatus = "degraded"
	}

	redisStatus := "fallback_memory"
	if s.queue.IsRedisConnected() {
		redisStatus = "connected"
	}

	return &contract.HealthStatus{
		Status:        "ok",
		Database:      dbStatus,
		Redis:         redisStatus,
		PGVector:      dbcfg.HasPGVector(s.db),
		FFmpeg:        s.media.HasFFmpeg(),
		Tesseract:     s.media.HasTesseract(),
		ActiveWorkers: s.cfg.WorkerConcurrency,
	}
}

func (s *searchService) updateJobStage(ctx context.Context, job *model.SearchJob, status, stage, msg string) {
	job.Status = status
	job.ProgressStage = stage
	job.UpdatedAt = time.Now().UTC()
	_ = s.jobRepo.UpdateStage(ctx, job.JobID, status, stage)
	s.emitProgress(job.JobID, status, stage, msg, false)
}

func (s *searchService) failJob(ctx context.Context, job *model.SearchJob, reason string) {
	job.Status = "failed"
	job.ProgressStage = "failed"
	job.ErrorMessage = reason
	job.UpdatedAt = time.Now().UTC()
	_ = s.jobRepo.Update(ctx, job)
	s.emitProgress(job.JobID, "failed", "failed", reason, false)
}

func (s *searchService) emitProgress(jobID, status, stage, msg string, cacheHit bool) {
	s.queue.PublishProgress(contract.ProgressEvent{
		JobID:         jobID,
		Status:        status,
		ProgressStage: stage,
		Message:       msg,
		CacheHit:      cacheHit,
		Timestamp:     time.Now().UTC(),
	})
}

func cloneResultsForJob(jobID string, src []model.CandidateResult) []model.CandidateResult {
	cloned := make([]model.CandidateResult, len(src))
	now := time.Now().UTC()
	for i, item := range src {
		item.ID = 0
		item.JobID = jobID
		item.CreatedAt = now
		cloned[i] = item
	}
	return cloned
}

func extFromMime(mimeType string) string {
	switch mimeType {
	case "image/jpeg":
		return "jpg"
	case "image/png":
		return "png"
	case "image/webp":
		return "webp"
	case "video/mp4":
		return "mp4"
	case "video/quicktime":
		return "mov"
	case "video/webm":
		return "webm"
	default:
		return "bin"
	}
}
