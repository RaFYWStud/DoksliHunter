// Package migration menjalankan migrasi skema database, ekstensi pgvector, dan indeks relasional.
package migration

import (
	"fmt"
	"log"

	dbcfg "doksli-hunter/config/database"
	"doksli-hunter/database/model"

	"gorm.io/gorm"
)

func Run(db *gorm.DB) error {
	if db.Dialector.Name() == "postgres" {
		if err := db.Exec("CREATE EXTENSION IF NOT EXISTS vector").Error; err != nil {
			log.Printf("pgvector extension unavailable, using fallback cosine similarity: %v", err)
		}
	}

	if err := db.AutoMigrate(
		&model.SearchJob{},
		&model.CandidateResult{},
		&model.VisualCache{},
		&model.DomainAuthority{},
		&model.UserFeedback{},
		&model.APIMetric{},
	); err != nil {
		return fmt.Errorf("automigrate failed: %w", err)
	}

	statements := []string{
		"CREATE INDEX IF NOT EXISTS idx_candidate_results_job_rank ON candidate_results (job_id, rank)",
		"CREATE INDEX IF NOT EXISTS idx_candidate_results_job_purity ON candidate_results (job_id, purity_score DESC)",
		"CREATE INDEX IF NOT EXISTS idx_api_metrics_provider_created ON api_metrics (provider, created_at DESC)",
	}

	if dbcfg.HasPGVector(db) {
		statements = append(statements,
			"ALTER TABLE visual_caches ADD COLUMN IF NOT EXISTS embedding_vector vector(64)",
			"CREATE INDEX IF NOT EXISTS idx_visual_caches_embedding_hnsw ON visual_caches USING hnsw (embedding_vector vector_cosine_ops)",
		)
	}

	for _, stmt := range statements {
		if err := db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("migration statement %q failed: %w", stmt, err)
		}
	}

	return nil
}
