package users

import "time"

// User represents an authenticated StreamFlix viewer.
// MSSub is the Microsoft Entra `oid` claim (stable per-tenant user GUID).
type User struct {
	ID          string     `json:"id"           gorm:"column:id"`
	MSSub       string     `json:"ms_sub"       gorm:"column:ms_sub"`
	Email       string     `json:"email"        gorm:"column:email"`
	Name        string     `json:"name"         gorm:"column:name"`
	AvatarURL   *string    `json:"avatar_url"   gorm:"column:avatar_url"`
	CreatedAt   time.Time  `json:"created_at"   gorm:"column:created_at"`
	UpdatedAt   time.Time  `json:"updated_at"   gorm:"column:updated_at"`
	LastLoginAt *time.Time `json:"last_login_at" gorm:"column:last_login_at"`
}

// TableName overrides default GORM pluralization (users — happens to match,
// but explicit guards against future renames).
func (User) TableName() string { return "users" }
