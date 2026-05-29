package videos

import "time"

type DriveItem struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	MimeType     string    `json:"mime_type"`
	IsFolder     bool      `json:"is_folder"`
	ThumbnailURL string    `json:"thumbnail_url"`
	WebViewLink  string    `json:"web_view_link"`
	CreatedTime  time.Time `json:"created_time"`
	ModifiedTime time.Time `json:"modified_time"`
}
