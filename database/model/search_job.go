// Package model mendefinisikan skema entitas GORM untuk pipeline pencarian, cache visual, otoritas domain, dan feedback.
package model

import "time"

type SearchJob struct {
	ID               int64             `gorm:"primaryKey;autoIncrement" json:"-"`
	JobID            string            `gorm:"type:text;uniqueIndex;not null" json:"job_id"`
	Status           string            `gorm:"type:text;index;not null;default:queued" json:"status"`
	ProgressStage    string            `gorm:"type:text;not null;default:queued" json:"progress_stage"`
	CacheHit         bool              `gorm:"not null;default:false" json:"cache_hit"`
	MediaType        string            `gorm:"type:text;not null" json:"media_type"`
	FilePath         string            `gorm:"type:text" json:"-"`
	MimeType         string            `gorm:"type:text;not null" json:"mime_type"`
	FileSize         int64             `gorm:"not null;default:0" json:"file_size"`
	CropX            int               `gorm:"not null;default:0" json:"crop_x"`
	CropY            int               `gorm:"not null;default:0" json:"crop_y"`
	CropW            int               `gorm:"not null;default:0" json:"crop_w"`
	CropH            int               `gorm:"not null;default:0" json:"crop_h"`
	FlipFallback     bool              `gorm:"not null;default:true" json:"flip_fallback"`
	StyleHint        string            `gorm:"type:text;default:auto" json:"style_hint"`
	PHash            string            `gorm:"type:text;index" json:"phash,omitempty"`
	DHash            string            `gorm:"type:text;index" json:"dhash,omitempty"`
	EmbeddingJSON    string            `gorm:"type:text" json:"-"`
	Width            int               `gorm:"not null;default:0" json:"width"`
	Height           int               `gorm:"not null;default:0" json:"height"`
	OCRTextDetected  bool              `gorm:"not null;default:false" json:"ocr_text_detected"`
	OCRTextSample    string            `gorm:"type:text" json:"ocr_text_sample,omitempty"`
	APICostUSD       float64           `gorm:"not null;default:0" json:"api_cost_usd"`
	ErrorMessage     string            `gorm:"type:text" json:"error_message,omitempty"`
	ExpiresAt        time.Time         `gorm:"index;not null" json:"expires_at"`
	CreatedAt        time.Time         `gorm:"index;not null" json:"created_at"`
	UpdatedAt        time.Time         `gorm:"not null" json:"updated_at"`
	CandidateResults []CandidateResult `gorm:"foreignKey:JobID;references:JobID;constraint:OnDelete:CASCADE" json:"results,omitempty"`
}
