package web

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"golang.org/x/time/rate"

	"github.com/streamflix/backend/internal/auth"
	"github.com/streamflix/backend/internal/container"
)

func Routes(c *container.Container) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"http://localhost:3000"},
		AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Content-Security-Policy", "frame-src https://drive.google.com")
			next.ServeHTTP(w, req)
		})
	})

	h := NewHandler(c)

	r.Get("/", h.Index)
	r.Get("/login", h.Login)
	r.Get("/health", h.Health)
	r.Get("/auth/microsoft", h.AuthMicrosoft)
	r.Get("/auth/microsoft/callback", h.AuthMicrosoftCallback)

	if c.Config.IsLocal() {
		fs := http.FileServer(http.Dir("frontend/static"))
		r.Handle("/static/*", http.StripPrefix("/static/", fs))
	} else {
		fs := http.FileServer(http.FS(StaticSub()))
		r.Handle("/static/*", http.StripPrefix("/static/", fs))
	}

	r.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth(c.Config, c.SessionsSvc, c.UsersSvc, "web"))

		r.Post("/logout", h.Logout)
		r.Get("/streamflix", h.Home)
		r.Get("/streamflix/watch/{id}", h.Watch)
		r.Get("/streamflix/history", h.History)
	})

	r.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth(c.Config, c.SessionsSvc, c.UsersSvc, "api"))
		r.Use(PerUserRateLimit(rate.Limit(10), 20))

		r.Get("/api/user/me", h.UserMe)
		r.Get("/api/videos", h.APIVideos)
		r.Get("/api/videos/{id}", h.APIVideoGet)
		r.Get("/api/history", h.APIHistory)

		r.Post("/api/videos/{id}/opened", h.APIWatchOpened)
		r.Post("/api/videos/{id}/progress", h.APIWatchProgress)
		r.Post("/api/videos/{id}/completed", h.APIWatchCompleted)
	})

	return r
}
