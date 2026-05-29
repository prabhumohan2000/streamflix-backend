package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/streamflix/backend/internal/container"
	"github.com/streamflix/backend/internal/web"
)

func main() {
	setupLogger(os.Getenv("APP_ENV"))

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	c, err := container.New(ctx)
	if err != nil {
		slog.Error("container init failed", "err", err)
		os.Exit(1)
	}

	router := web.Routes(c)

	srv := &http.Server{
		Addr:    ":" + c.Config.AppPort,
		Handler: router,
	}

	go func() {
		slog.Info("server starting", "port", c.Config.AppPort, "env", c.Config.AppEnv)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("shutdown initiated")

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown forced", "err", err)
		os.Exit(1)
	}

	slog.Info("server exited")
}

func setupLogger(env string) {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	var h slog.Handler
	if strings.EqualFold(env, "local") {
		h = slog.NewTextHandler(os.Stdout, opts)
	} else {
		h = slog.NewJSONHandler(os.Stdout, opts)
	}
	slog.SetDefault(slog.New(h))
}
