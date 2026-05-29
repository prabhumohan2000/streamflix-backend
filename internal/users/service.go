package users

import "context"

type Service interface {
	UpsertByMSSub(ctx context.Context, msSub, email, name string, avatarURL *string) (*User, error)
	GetByID(ctx context.Context, id string) (*User, error)
}

type service struct {
	repo Repository
}

func NewService(repo Repository) Service { return &service{repo: repo} }

func (s *service) UpsertByMSSub(ctx context.Context, msSub, email, name string, avatarURL *string) (*User, error) {
	return s.repo.UpsertByMSSub(ctx, msSub, email, name, avatarURL)
}

func (s *service) GetByID(ctx context.Context, id string) (*User, error) {
	return s.repo.GetByID(ctx, id)
}
