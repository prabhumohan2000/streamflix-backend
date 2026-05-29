package sessions

import "time"

type Session struct {
	ID           string     `json:"id"`
	UserID       string     `json:"user_id"`
	JWTID        string     `json:"jwt_id"`
	LoginAt      time.Time  `json:"login_at"`
	LogoutAt     *time.Time `json:"logout_at"`
	JWTExpiresAt time.Time  `json:"jwt_expires_at"`
	IPAddress    *string    `json:"ip_address"`
	UserAgent    *string    `json:"user_agent"`
	RevokedAt    *time.Time `json:"revoked_at"`
	CreatedAt    time.Time  `json:"created_at"`
}
