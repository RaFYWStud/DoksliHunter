package model

import "time"

type UserFeedback struct {
	ID           int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	JobID        string    `gorm:"type:text;index;not null" json:"job_id"`
	CandidateURL string    `gorm:"type:text;not null" json:"candidate_url"`
	Domain       string    `gorm:"type:text;index;not null" json:"domain"`
	Label        string    `gorm:"type:text;not null" json:"label"`
	Notes        string    `gorm:"type:text" json:"notes,omitempty"`
	CreatedAt    time.Time `gorm:"index;not null" json:"created_at"`
}

type APIMetric struct {
	ID        int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	JobID     string    `gorm:"type:text;index;not null" json:"job_id"`
	Provider  string    `gorm:"type:text;index;not null" json:"provider"`
	LatencyMs int64     `gorm:"not null;default:0" json:"latency_ms"`
	Success   bool      `gorm:"not null;default:true" json:"success"`
	CostUSD   float64   `gorm:"not null;default:0" json:"cost_usd"`
	CreatedAt time.Time `gorm:"index;not null" json:"created_at"`
}
