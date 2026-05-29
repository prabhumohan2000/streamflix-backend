package videos

import "context"

type Service interface {
	ListVideos(ctx context.Context, parentID string) ([]DriveItem, error)
	GetVideo(ctx context.Context, fileID string) (*DriveItem, error)
}

type service struct {
	client DriveClient
}

func NewService(client DriveClient) Service {
	return &service{client: client}
}

func (s *service) ListVideos(ctx context.Context, parentID string) ([]DriveItem, error) {
	return s.client.ListItems(ctx, parentID)
}

func (s *service) GetVideo(ctx context.Context, fileID string) (*DriveItem, error) {
	return s.client.GetVideo(ctx, fileID)
}
