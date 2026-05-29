package history

import "time"

type WatchHistory struct {
	ID                  string    `json:"id"                    gorm:"column:id"`
	UserID              string    `json:"user_id"               gorm:"column:user_id"`
	DriveFileID         string    `json:"drive_file_id"         gorm:"column:drive_file_id"`
	VideoTitle          string    `json:"video_title"           gorm:"column:video_title"`
	ThumbnailURL        *string   `json:"thumbnail_url"         gorm:"column:thumbnail_url"`
	WatchCount          int       `json:"watch_count"           gorm:"column:watch_count"`
	FirstWatchedAt      time.Time `json:"first_watched_at"      gorm:"column:first_watched_at"`
	LastWatchedAt       time.Time `json:"last_watched_at"       gorm:"column:last_watched_at"`
	LastPositionSeconds int       `json:"last_position_seconds" gorm:"column:last_position_seconds"`
	Completed           bool      `json:"completed"             gorm:"column:completed"`
	CreatedAt           time.Time `json:"created_at"            gorm:"column:created_at"`
	UpdatedAt           time.Time `json:"updated_at"            gorm:"column:updated_at"`
}

// Override GORM pluralization (which would otherwise look for "watch_histories").
func (WatchHistory) TableName() string { return "watch_history" }
