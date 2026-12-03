package model

import "time"

type CandidateResult struct {
	ID                   int64     `gorm:"primaryKey;autoIncrement" json:"-"`
	JobID                string    `gorm:"type:text;index;not null" json:"-"`
	Rank                 int       `gorm:"not null" json:"rank"`
	SourceURL            string    `gorm:"type:text;not null" json:"source_url"`
	Domain               string    `gorm:"type:text;index;not null" json:"domain"`
	Title                string    `gorm:"type:text" json:"title,omitempty"`
	ThumbnailURL         string    `gorm:"type:text" json:"thumbnail_url,omitempty"`
	PurityScore          int       `gorm:"not null;index" json:"purity_score"`
	EstimatedDate        string    `gorm:"type:text" json:"estimated_date"`
	Resolution           string    `gorm:"type:text" json:"resolution"`
	Width                int       `gorm:"not null;default:0" json:"-"`
	Height               int       `gorm:"not null;default:0" json:"-"`
	AspectRatio          float64   `gorm:"not null;default:0" json:"-"`
	OCRTextDetected      bool      `gorm:"not null;default:false" json:"ocr_text_detected"`
	OCRTextCount         int       `gorm:"not null;default:0" json:"-"`
	PHash                string    `gorm:"type:text" json:"-"`
	HammingDistance      int       `gorm:"not null;default:0" json:"-"`
	DomainAuthorityScore float64   `gorm:"not null;default:0" json:"-"`
	ContextConfidence    float64   `gorm:"not null;default:0" json:"-"`
	VisionVerified       bool      `gorm:"not null;default:false" json:"vision_verified"`
	EngineSource         string    `gorm:"type:text" json:"engine_source,omitempty"`
	ReasonsJSON          string    `gorm:"type:text;not null" json:"-"`
	Reasons              []string  `gorm:"-" json:"reasons"`
	CreatedAt            time.Time `gorm:"not null" json:"-"`
}
