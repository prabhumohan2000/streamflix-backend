package users

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

type Repository interface {
	UpsertByMSSub(ctx context.Context, msSub, email, name string, avatarURL *string) (*User, error)
	GetByID(ctx context.Context, id string) (*User, error)
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) UpsertByMSSub(ctx context.Context, msSub, email, name string, avatarURL *string) (*User, error) {
	const q = `
		INSERT INTO users (ms_sub, email, name, avatar_url, last_login_at)
		VALUES (?, ?, ?, ?, NOW())
		ON CONFLICT (ms_sub) DO UPDATE
		SET email = EXCLUDED.email,
		    name = EXCLUDED.name,
		    avatar_url = EXCLUDED.avatar_url,
		    last_login_at = NOW(),
		    updated_at = NOW()
		RETURNING id, ms_sub, email, name, avatar_url, created_at, updated_at, last_login_at
	`
	user := &User{}
	if err := r.db.WithContext(ctx).Raw(q, msSub, email, name, avatarURL).Scan(user).Error; err != nil {
		return nil, fmt.Errorf("upsert user: %w", err)
	}
	if user.ID == "" {
		return nil, fmt.Errorf("upsert user: empty id returned")
	}
	return user, nil
}

func (r *repository) GetByID(ctx context.Context, id string) (*User, error) {
	user := &User{}
	err := r.db.WithContext(ctx).Where("id = ?", id).First(user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("user not found")
	}
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	return user, nil
}
