package history

import (
	"context"

	"gorm.io/gorm"
)

type Repository interface {
	RecordOpened(ctx context.Context, userID, driveFileID, title string, thumbnail *string) error
	RecordProgress(ctx context.Context, userID, driveFileID, title string, positionSeconds int) error
	RecordCompleted(ctx context.Context, userID, driveFileID, title string) error
	ListByUser(ctx context.Context, userID string) ([]*WatchHistory, error)
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func (r *repository) RecordOpened(ctx context.Context, userID, driveFileID, title string, thumbnail *string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(
			`INSERT INTO watch_events (user_id, drive_file_id, video_title, event_type, position_seconds)
			 VALUES (?, ?, ?, 'opened', 0)`,
			userID, driveFileID, title,
		).Error; err != nil {
			return err
		}
		const upsert = `
			INSERT INTO watch_history (user_id, drive_file_id, video_title, thumbnail_url, watch_count, first_watched_at, last_watched_at)
			VALUES (?, ?, ?, ?, 1, NOW(), NOW())
			ON CONFLICT (user_id, drive_file_id) DO UPDATE
			SET video_title    = EXCLUDED.video_title,
			    thumbnail_url  = COALESCE(EXCLUDED.thumbnail_url, watch_history.thumbnail_url),
			    watch_count    = CASE
			        WHEN watch_history.last_watched_at < NOW() - INTERVAL '30 minutes'
			            THEN watch_history.watch_count + 1
			        ELSE watch_history.watch_count
			    END,
			    last_watched_at = NOW(),
			    updated_at      = NOW()
		`
		return tx.Exec(upsert, userID, driveFileID, title, thumbnail).Error
	})
}

func (r *repository) RecordProgress(ctx context.Context, userID, driveFileID, title string, positionSeconds int) error {
	if title == "" {
		title = driveFileID
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(
			`INSERT INTO watch_events (user_id, drive_file_id, video_title, event_type, position_seconds)
			 VALUES (?, ?, ?, 'progress', ?)`,
			userID, driveFileID, title, positionSeconds,
		).Error; err != nil {
			return err
		}
		return tx.Exec(
			`UPDATE watch_history
			 SET last_position_seconds = ?, last_watched_at = NOW(), updated_at = NOW()
			 WHERE user_id = ? AND drive_file_id = ?`,
			positionSeconds, userID, driveFileID,
		).Error
	})
}

func (r *repository) RecordCompleted(ctx context.Context, userID, driveFileID, title string) error {
	if title == "" {
		title = driveFileID
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(
			`INSERT INTO watch_events (user_id, drive_file_id, video_title, event_type, position_seconds)
			 VALUES (?, ?, ?, 'completed', 0)`,
			userID, driveFileID, title,
		).Error; err != nil {
			return err
		}
		return tx.Exec(
			`UPDATE watch_history
			 SET completed = TRUE, last_watched_at = NOW(), updated_at = NOW()
			 WHERE user_id = ? AND drive_file_id = ?`,
			userID, driveFileID,
		).Error
	})
}

func (r *repository) ListByUser(ctx context.Context, userID string) ([]*WatchHistory, error) {
	var rows []*WatchHistory
	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("last_watched_at DESC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}
