// Package service mengimplementasikan logika bisnis inti Doksli Hunter meliputi storage, preprocessing media, antrean worker, discovery paralel, dan verifikasi skor kemurnian.
package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"doksli-hunter/config"
	"doksli-hunter/contract"
)

type storageService struct {
	tempDir string
	fileTTL time.Duration
	jobRepo contract.SearchJobRepository
}

func NewStorageService(cfg *config.Config, jobRepo contract.SearchJobRepository) contract.StorageService {
	_ = os.MkdirAll(cfg.TempDir, 0o755)
	return &storageService{
		tempDir: cfg.TempDir,
		fileTTL: cfg.FileTTL,
		jobRepo: jobRepo,
	}
}

func (s *storageService) SaveTempFile(jobID, ext string, data []byte) (string, error) {
	if err := os.MkdirAll(s.tempDir, 0o755); err != nil {
		return "", fmt.Errorf("create temp dir: %w", err)
	}
	cleanExt := strings.TrimPrefix(strings.ToLower(ext), ".")
	if cleanExt == "" {
		cleanExt = "bin"
	}
	target := filepath.Join(s.tempDir, fmt.Sprintf("%s.%s", jobID, cleanExt))
	if err := os.WriteFile(target, data, 0o600); err != nil {
		return "", fmt.Errorf("write temp file: %w", err)
	}
	return target, nil
}

func (s *storageService) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

func (s *storageService) DeleteFile(path string) error {
	if path == "" {
		return nil
	}
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *storageService) StartCleanupWorker(ctx context.Context) {
	s.cleanupExpired(ctx)
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.cleanupExpired(ctx)
		}
	}
}

func (s *storageService) cleanupExpired(ctx context.Context) {
	now := time.Now().UTC()
	if s.jobRepo != nil {
		jobs, err := s.jobRepo.ListExpired(ctx, now)
		if err == nil {
			for i := range jobs {
				_ = s.DeleteFile(jobs[i].FilePath)
				jobs[i].FilePath = ""
				_ = s.jobRepo.Update(ctx, &jobs[i])
			}
		}
	}

	entries, err := os.ReadDir(s.tempDir)
	if err != nil {
		return
	}
	cutoff := now.Add(-s.fileTTL)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().UTC().Before(cutoff) {
			_ = os.Remove(filepath.Join(s.tempDir, entry.Name()))
		}
	}
}
