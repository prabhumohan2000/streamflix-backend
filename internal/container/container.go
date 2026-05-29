package container

import (
	"context"
	"fmt"

	streamflix "github.com/streamflix/backend"
	"github.com/streamflix/backend/internal/auth"
	"github.com/streamflix/backend/internal/config"
	"github.com/streamflix/backend/internal/db"
	"github.com/streamflix/backend/internal/history"
	"github.com/streamflix/backend/internal/sessions"
	"github.com/streamflix/backend/internal/users"
	"github.com/streamflix/backend/internal/videos"

	"gorm.io/gorm"
)

// Container is the application's dependency-injection root. main.go builds
// it once at boot, hands it to web.Routes, and otherwise leaves it alone.
type Container struct {
	Config *config.Config
	DB     *gorm.DB

	MicrosoftAuth *auth.MicrosoftOAuth

	UsersSvc    users.Service
	SessionsSvc sessions.Service
	HistorySvc  history.Service
	VideosSvc   videos.Service
}

func New(ctx context.Context) (*Container, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	gdb, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("db connect: %w", err)
	}

	if err := db.Run(ctx, gdb, streamflix.MigrationsFS); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}

	driveClient, err := videos.NewDriveClient(ctx, cfg.DriveAPIKey, cfg.DriveFolderID)
	if err != nil {
		return nil, fmt.Errorf("drive client: %w", err)
	}

	userRepo := users.NewRepository(gdb)
	sessionRepo := sessions.NewRepository(gdb)
	historyRepo := history.NewRepository(gdb)

	return &Container{
		Config:        cfg,
		DB:            gdb,
		MicrosoftAuth: auth.NewMicrosoftOAuth(cfg),
		UsersSvc:      users.NewService(userRepo),
		SessionsSvc:   sessions.NewService(sessionRepo),
		HistorySvc:    history.NewService(historyRepo),
		VideosSvc:     videos.NewService(driveClient),
	}, nil
}
