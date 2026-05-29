package auth

import (
	"context"
	"net/http"

	"github.com/streamflix/backend/internal/config"
	"github.com/streamflix/backend/internal/sessions"
	"github.com/streamflix/backend/internal/users"
)

type contextKey string
const UserCtxKey contextKey = "user"

func RequireAuth(cfg *config.Config, sessionSvc sessions.Service, userSvc users.Service, mode string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(cfg.JWTCookieName)
			if err != nil {
				unauthorized(w, r, mode)
				return
			}

			claims, err := VerifyJWT(cfg.JWTSecret, cookie.Value)
			if err != nil {
				unauthorized(w, r, mode)
				return
			}

			if !sessionSvc.IsValid(r.Context(), claims.JWTID) {
				unauthorized(w, r, mode)
				return
			}

			user, err := userSvc.GetByID(r.Context(), claims.UserID)
			if err != nil {
				unauthorized(w, r, mode)
				return
			}

			ctx := context.WithValue(r.Context(), UserCtxKey, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func unauthorized(w http.ResponseWriter, r *http.Request, mode string) {
	if mode == "api" {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":"unauthorized"}`))
	} else {
		http.Redirect(w, r, "/login", http.StatusFound)
	}
}

func GetUser(ctx context.Context) *users.User {
	u, _ := ctx.Value(UserCtxKey).(*users.User)
	return u
}
