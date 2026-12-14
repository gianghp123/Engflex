package models

import "time"

// UserSettings is the central per-user app settings row (profiles-owned, not
// review-specific). A missing row means defaults; the repository surfaces
// not-found and the service applies them.
type UserSettings struct {
	UserID           string    `gorm:"type:text;primaryKey" json:"userId"`
	NewPerDay        int       `gorm:"column:new_per_day;not null;default:20" json:"newPerDay"`
	ReviewsPerDay    int       `gorm:"column:reviews_per_day;not null;default:100" json:"reviewsPerDay"`
	RequestRetention float64   `gorm:"column:request_retention;not null;default:0.9" json:"requestRetention"`
	MaximumInterval  int       `gorm:"column:maximum_interval;not null;default:36500" json:"maximumInterval"`
	UpdatedAt        time.Time `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (UserSettings) TableName() string { return "user_settings" }
