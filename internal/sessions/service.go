package sessions

import (
	"context"
	"time"
)

type Service interface {
	Create(ctx context.Context, userID, jwtID string, expiresAt time.Time, ip, ua string) error
	IsValid(ctx context.Context, jwtID string) bool
	Revoke(ctx context.Context, jwtID string) error
}

type service struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func (s *service) Create(ctx context.Context, userID, jwtID string, expiresAt time.Time, ip, ua string) error {
	var ipPtr, uaPtr *string
	if ip != "" {
		ipPtr = &ip
	}
	if ua != "" {
		uaPtr = &ua
	}
	return s.repo.Create(ctx, userID, jwtID, expiresAt, ipPtr, uaPtr)
}

func (s *service) IsValid(ctx context.Context, jwtID string) bool {
	session, err := s.repo.GetByJWTID(ctx, jwtID)
	if err != nil {
		return false
	}
	if session.RevokedAt != nil {
		return false
	}
	if time.Now().After(session.JWTExpiresAt) {
		return false
	}
	return true
}

func (s *service) Revoke(ctx context.Context, jwtID string) error {
	return s.repo.Revoke(ctx, jwtID)
}
