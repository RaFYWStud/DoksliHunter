package model

import "time"

type DomainAuthority struct {
	ID                 int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Domain             string    `gorm:"type:text;uniqueIndex;not null" json:"domain"`
	Category           string    `gorm:"type:text;not null" json:"category"`
	BaseWeight         int       `gorm:"not null;default:50" json:"base_weight"`
	FeedbackAdjustment float64   `gorm:"not null;default:0" json:"feedback_adjustment"`
	PositiveVotes      int64     `gorm:"not null;default:0" json:"positive_votes"`
	NegativeVotes      int64     `gorm:"not null;default:0" json:"negative_votes"`
	CreatedAt          time.Time `gorm:"not null" json:"created_at"`
	UpdatedAt          time.Time `gorm:"not null" json:"updated_at"`
}
