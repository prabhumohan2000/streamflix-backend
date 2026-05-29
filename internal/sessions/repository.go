package sessions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

type Repository interface {
	Create(ctx context.Context, userID, jwtID string, expiresAt time.Time, ip, ua *string) error
	GetByJWTID(ctx context.Context, jwtID string) (*Session, error)
	Revoke(ctx context.Context, jwtID string) error
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) Create(ctx context.Context, userID, jwtID string, expiresAt time.Time, ip, ua *string) error {
	query := `
		INSERT INTO login_sessions (user_id, jwt_id, jwt_expires_at, ip_address, user_agent)
		VALUES (?, ?, ?, ?, ?)
	`
	err := r.db.WithContext(ctx).Exec(query, userID, jwtID, expiresAt, ip, ua).Error
	if err != nil {
		return fmt.Errorf("failed to create session: %w", err)
	}
	return nil
}

func (r *repository) GetByJWTID(ctx context.Context, jwtID string) (*Session, error) {
	s := &Session{}
	err := r.db.WithContext(ctx).Table("login_sessions").Where("jwt_id = ?", jwtID).First(s).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("session not found")
		}
		return nil, fmt.Errorf("failed to get session: %w", err)
	}
	return s, nil
}

func (r *repository) Revoke(ctx context.Context, jwtID string) error {
	query := `UPDATE login_sessions SET revoked_at = NOW(), logout_at = NOW() WHERE jwt_id = ?`
	return r.db.WithContext(ctx).Exec(query, jwtID).Error
}
