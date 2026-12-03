package model

import "time"

type VisualCache struct {
	ID            int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	PHash         string     `gorm:"type:text;index;not null" json:"phash"`
	DHash         string     `gorm:"type:text;index;not null" json:"dhash"`
	EmbeddingJSON string     `gorm:"type:text;not null" json:"-"`
	MediaType     string     `gorm:"type:text;not null" json:"media_type"`
	OriginalJobID string     `gorm:"type:text;uniqueIndex;not null" json:"original_job_id"`
	HitCount      int64      `gorm:"not null;default:0" json:"hit_count"`
	LastHitAt     *time.Time `json:"last_hit_at,omitempty"`
	CreatedAt     time.Time  `gorm:"index;not null" json:"created_at"`
}
