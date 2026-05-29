package videos

import (
	"context"
	"fmt"
	"sync"
	"time"

	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
)

type DriveClient interface {
	ListItems(ctx context.Context, parentID string) ([]DriveItem, error)
	GetVideo(ctx context.Context, fileID string) (*DriveItem, error)
}

type googleDriveClient struct {
	srv      *drive.Service
	folderID string
}

func NewDriveClient(ctx context.Context, apiKey, folderID string) (DriveClient, error) {
	srv, err := drive.NewService(ctx, option.WithAPIKey(apiKey))
	if err != nil {
		return nil, fmt.Errorf("failed to create drive service: %w", err)
	}
	return &cachedDriveClient{
		client: &googleDriveClient{srv: srv, folderID: folderID},
		cache:  make(map[string]cacheEntry),
	}, nil
}

func (c *googleDriveClient) ListItems(ctx context.Context, parentID string) ([]DriveItem, error) {
	if parentID == "" {
		parentID = c.folderID
	}
	
	// Query both folders and videos
	q := fmt.Sprintf("'%s' in parents and trashed = false and (mimeType contains 'video/' or mimeType = 'application/vnd.google-apps.folder')", parentID)
	call := c.srv.Files.List().Q(q).Fields("files(id,name,mimeType,thumbnailLink,webViewLink,createdTime,modifiedTime)").OrderBy("folder, name")
	r, err := call.Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	
	var items []DriveItem
	for _, f := range r.Files {
		isFolder := f.MimeType == "application/vnd.google-apps.folder"
		
		item := DriveItem{
			ID:           f.Id,
			Name:         f.Name,
			MimeType:     f.MimeType,
			IsFolder:     isFolder,
			ThumbnailURL: f.ThumbnailLink,
			WebViewLink:  f.WebViewLink,
		}
		if t, err := time.Parse(time.RFC3339, f.CreatedTime); err == nil {
			item.CreatedTime = t
		}
		if t, err := time.Parse(time.RFC3339, f.ModifiedTime); err == nil {
			item.ModifiedTime = t
		}

		// If it's a folder, fetch its first video to use as a thumbnail
		if isFolder && item.ThumbnailURL == "" {
			subQ := fmt.Sprintf("'%s' in parents and trashed = false and mimeType contains 'video/'", item.ID)
			subCall := c.srv.Files.List().Q(subQ).Fields("files(thumbnailLink)").PageSize(1)
			subR, subErr := subCall.Context(ctx).Do()
			if subErr == nil && len(subR.Files) > 0 {
				item.ThumbnailURL = subR.Files[0].ThumbnailLink
			}
		}

		items = append(items, item)
	}
	return items, nil
}

func (c *googleDriveClient) GetVideo(ctx context.Context, fileID string) (*DriveItem, error) {
	f, err := c.srv.Files.Get(fileID).Fields("id,name,mimeType,thumbnailLink,webViewLink,createdTime,modifiedTime").Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	v := &DriveItem{
		ID:           f.Id,
		Name:         f.Name,
		MimeType:     f.MimeType,
		ThumbnailURL: f.ThumbnailLink,
		WebViewLink:  f.WebViewLink,
	}
	if t, err := time.Parse(time.RFC3339, f.CreatedTime); err == nil {
		v.CreatedTime = t
	}
	if t, err := time.Parse(time.RFC3339, f.ModifiedTime); err == nil {
		v.ModifiedTime = t
	}
	return v, nil
}

type cacheEntry struct {
	items     []DriveItem
	lastFetch time.Time
}

type cachedDriveClient struct {
	client *googleDriveClient
	mu     sync.Mutex
	cache  map[string]cacheEntry
}

func (c *cachedDriveClient) ListItems(ctx context.Context, parentID string) ([]DriveItem, error) {
	c.mu.Lock()
	entry, exists := c.cache[parentID]
	if exists && time.Since(entry.lastFetch) < 5*time.Minute && len(entry.items) > 0 {
		c.mu.Unlock()
		return entry.items, nil
	}
	c.mu.Unlock()

	list, err := c.client.ListItems(ctx, parentID)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.cache[parentID] = cacheEntry{
		items:     list,
		lastFetch: time.Now(),
	}
	c.mu.Unlock()
	return list, nil
}

func (c *cachedDriveClient) GetVideo(ctx context.Context, fileID string) (*DriveItem, error) {
	return c.client.GetVideo(ctx, fileID)
}
