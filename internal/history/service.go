package history

import "context"

type Service interface {
	RecordOpened(ctx context.Context, userID, driveFileID, title string, thumbnail *string) error
	RecordProgress(ctx context.Context, userID, driveFileID, title string, positionSeconds int) error
	RecordCompleted(ctx context.Context, userID, driveFileID, title string) error
	ListByUser(ctx context.Context, userID string) ([]*WatchHistory, error)
}

type service struct{ repo Repository }

func NewService(repo Repository) Service { return &service{repo: repo} }

func (s *service) RecordOpened(ctx context.Context, userID, driveFileID, title string, thumbnail *string) error {
	return s.repo.RecordOpened(ctx, userID, driveFileID, title, thumbnail)
}
func (s *service) RecordProgress(ctx context.Context, userID, driveFileID, title string, positionSeconds int) error {
	return s.repo.RecordProgress(ctx, userID, driveFileID, title, positionSeconds)
}
func (s *service) RecordCompleted(ctx context.Context, userID, driveFileID, title string) error {
	return s.repo.RecordCompleted(ctx, userID, driveFileID, title)
}
func (s *service) ListByUser(ctx context.Context, userID string) ([]*WatchHistory, error) {
	return s.repo.ListByUser(ctx, userID)
}
