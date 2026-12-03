package repository

import (
	"context"
	"time"

	dbcfg "doksli-hunter/config/database"
	"doksli-hunter/config/pkg"
	"doksli-hunter/contract"
	"doksli-hunter/database/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type visualCacheRepository struct {
	db          *gorm.DB
	hasPGVector bool
}

func NewVisualCacheRepository(db *gorm.DB) contract.VisualCacheRepository {
	return &visualCacheRepository{
		db:          db,
		hasPGVector: dbcfg.HasPGVector(db),
	}
}

func (r *visualCacheRepository) Save(ctx context.Context, cache *model.VisualCache, embedding []float32) error {
	cache.EmbeddingJSON = pkg.MarshalEmbedding(embedding)
	err := r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "original_job_id"}},
		DoNothing: true,
	}).Create(cache).Error
	if err != nil {
		return err
	}

	if r.hasPGVector && len(embedding) == 64 {
		vecLit := pkg.FormatVectorLiteral(embedding)
		return r.db.WithContext(ctx).Exec(
			"UPDATE visual_caches SET embedding_vector = ?::vector WHERE original_job_id = ?",
			vecLit, cache.OriginalJobID,
		).Error
	}
	return nil
}

func (r *visualCacheRepository) FindSimilar(
	ctx context.Context,
	embedding []float32,
	phash string,
	minSimilarity float64,
	maxPHashDist int,
) (*model.VisualCache, float64, error) {
	if r.hasPGVector && len(embedding) == 64 {
		type vectorMatch struct {
			model.VisualCache
			Similarity float64
		}
		var match vectorMatch
		vecLit := pkg.FormatVectorLiteral(embedding)
		err := r.db.WithContext(ctx).Raw(
			`SELECT id, p_hash, d_hash, embedding_json, media_type, original_job_id, hit_count, last_hit_at, created_at,
			        1 - (embedding_vector <=> ?::vector) AS similarity
			 FROM visual_caches
			 WHERE embedding_vector IS NOT NULL
			 ORDER BY embedding_vector <=> ?::vector ASC
			 LIMIT 1`,
			vecLit, vecLit,
		).Scan(&match).Error
		if err == nil && match.ID > 0 && match.Similarity >= minSimilarity {
			return &match.VisualCache, match.Similarity, nil
		}
	}

	if phash != "" {
		var exactRows []model.VisualCache
		if err := r.db.WithContext(ctx).Where("p_hash = ?", phash).Limit(1).Find(&exactRows).Error; err == nil && len(exactRows) > 0 {
			return &exactRows[0], 1.0, nil
		}
	}

	var entries []model.VisualCache
	if err := r.db.WithContext(ctx).Order("created_at DESC").Limit(500).Find(&entries).Error; err != nil {
		return nil, 0, err
	}

	var best *model.VisualCache
	bestSim := 0.0
	for i := range entries {
		entry := &entries[i]
		sim := 0.0
		if len(embedding) > 0 && entry.EmbeddingJSON != "" {
			sim = pkg.CosineSimilarity(embedding, pkg.UnmarshalEmbedding(entry.EmbeddingJSON))
		}
		if phash != "" && entry.PHash != "" {
			if dist, err := pkg.HammingDistanceHex(phash, entry.PHash); err == nil && dist <= maxPHashDist {
				hashSim := 1.0 - float64(dist)/64.0
				if hashSim > sim {
					sim = hashSim
				}
			}
		}
		if sim >= minSimilarity && sim > bestSim {
			best = entry
			bestSim = sim
		}
	}
	if best == nil {
		return nil, 0, nil
	}
	return best, bestSim, nil
}

func (r *visualCacheRepository) IncrementHit(ctx context.Context, id int64) error {
	now := time.Now().UTC()
	return r.db.WithContext(ctx).
		Model(&model.VisualCache{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"hit_count":   gorm.Expr("hit_count + 1"),
			"last_hit_at": &now,
		}).Error
}
