package web

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/streamflix/backend/internal/auth"
	"github.com/streamflix/backend/internal/container"
)

const (
	stateCookieName    = "sf_oauth_state"
	verifierCookieName = "sf_oauth_verifier"
)

type Handler struct {
	c *container.Container
}

func NewHandler(c *container.Container) *Handler { return &Handler{c: c} }

// --- views ---------------------------------------------------------------

func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	if _, err := r.Cookie(h.c.Config.JWTCookieName); err == nil {
		http.Redirect(w, r, "/streamflix", http.StatusFound)
		return
	}
	http.Redirect(w, r, "/login", http.StatusFound)
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	Render(w, h.c.Config, "login.html", map[string]any{
		"AppName": h.c.Config.AppName,
	})
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	sqlDB, err := h.c.DB.DB()
	if err != nil {
		http.Error(w, "db unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		http.Error(w, "db ping failed", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- Microsoft OAuth -----------------------------------------------------

func (h *Handler) AuthMicrosoft(w http.ResponseWriter, r *http.Request) {
	state, err := auth.RandomString(32)
	if err != nil {
		http.Error(w, "state gen", http.StatusInternalServerError)
		return
	}
	verifier, err := auth.RandomString(48)
	if err != nil {
		http.Error(w, "verifier gen", http.StatusInternalServerError)
		return
	}

	signedState := auth.SignValue(state, h.c.Config.JWTSecret)
	signedVerifier := auth.SignValue(verifier, h.c.Config.JWTSecret)

	setShortCookie(w, h.c.Config.CookieSecure, stateCookieName, signedState)
	setShortCookie(w, h.c.Config.CookieSecure, verifierCookieName, signedVerifier)

	http.Redirect(w, r, h.c.MicrosoftAuth.AuthCodeURL(state, verifier), http.StatusFound)
}

func (h *Handler) AuthMicrosoftCallback(w http.ResponseWriter, r *http.Request) {
	if oauthErr := r.URL.Query().Get("error"); oauthErr != "" {
		desc := r.URL.Query().Get("error_description")
		slog.Warn("microsoft callback error", "error", oauthErr, "description", desc)
		http.Error(w, oauthErr+": "+desc, http.StatusBadGateway)
		return
	}
	got := r.URL.Query().Get("state")
	if got == "" {
		http.Error(w, "missing state", http.StatusBadRequest)
		return
	}

	stateCookie, err := r.Cookie(stateCookieName)
	if err != nil {
		http.Error(w, "missing state cookie", http.StatusBadRequest)
		return
	}
	expectedState, ok := auth.VerifySigned(stateCookie.Value, h.c.Config.JWTSecret)
	if !ok || expectedState != got {
		http.Error(w, "invalid state", http.StatusBadRequest)
		return
	}

	verifierCookie, err := r.Cookie(verifierCookieName)
	if err != nil {
		http.Error(w, "missing verifier cookie", http.StatusBadRequest)
		return
	}
	verifier, ok := auth.VerifySigned(verifierCookie.Value, h.c.Config.JWTSecret)
	if !ok {
		http.Error(w, "invalid verifier", http.StatusBadRequest)
		return
	}

	clearShortCookie(w, h.c.Config.CookieSecure, stateCookieName)
	clearShortCookie(w, h.c.Config.CookieSecure, verifierCookieName)

	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "missing code", http.StatusBadRequest)
		return
	}

	tok, err := h.c.MicrosoftAuth.Exchange(r.Context(), code, verifier)
	if err != nil {
		slog.Error("microsoft exchange", "err", err)
		http.Error(w, "token exchange failed", http.StatusBadGateway)
		return
	}

	gu, err := h.c.MicrosoftAuth.FetchUser(r.Context(), tok)
	if err != nil {
		slog.Error("graph fetch", "err", err)
		http.Error(w, "userinfo failed", http.StatusBadGateway)
		return
	}
	if gu.ID == "" || gu.Mail == "" || gu.DisplayName == "" {
		http.Error(w, "incomplete user profile", http.StatusBadGateway)
		return
	}

	user, err := h.c.UsersSvc.UpsertByMSSub(r.Context(), gu.ID, gu.Mail, gu.DisplayName, nil)
	if err != nil {
		slog.Error("user upsert", "err", err)
		http.Error(w, "upsert user", http.StatusInternalServerError)
		return
	}

	jwtID := uuid.NewString()
	expiresAt := time.Now().Add(h.c.Config.JWTExpiry)

	if err := h.c.SessionsSvc.Create(r.Context(), user.ID, jwtID, expiresAt, clientIP(r), r.UserAgent()); err != nil {
		slog.Error("session create", "err", err)
		http.Error(w, "session", http.StatusInternalServerError)
		return
	}

	signed, err := auth.GenerateJWT(h.c.Config.JWTSecret, user.ID, user.Email, user.Name, jwtID, h.c.Config.JWTExpiry)
	if err != nil {
		http.Error(w, "jwt", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     h.c.Config.JWTCookieName,
		Value:    signed,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(h.c.Config.JWTExpiry.Seconds()),
		HttpOnly: true,
		Secure:   h.c.Config.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})

	// Redirect to Next.js frontend (default port 3000) or home
	if h.c.Config.IsLocal() {
		http.Redirect(w, r, "http://localhost:3000/", http.StatusFound)
	} else {
		http.Redirect(w, r, "/", http.StatusFound)
	}
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "cross-origin request rejected", http.StatusForbidden)
		return
	}
	if cookie, err := r.Cookie(h.c.Config.JWTCookieName); err == nil {
		if claims, err := auth.VerifyJWT(h.c.Config.JWTSecret, cookie.Value); err == nil {
			_ = h.c.SessionsSvc.Revoke(r.Context(), claims.JWTID)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     h.c.Config.JWTCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.c.Config.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/login", http.StatusFound)
}

var allowedLogoutOrigins = map[string]struct{}{
	"localhost:3000": {},
	"localhost:8080": {},
}

func sameOrigin(r *http.Request) bool {
	host := r.Host
	if host == "" {
		return false
	}
	check := func(raw string) bool {
		if raw == "" {
			return false
		}
		u, err := url.Parse(raw)
		if err != nil {
			return false
		}
		if u.Host == host {
			return true
		}
		_, ok := allowedLogoutOrigins[u.Host]
		return ok
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		return check(origin)
	}
	if ref := r.Header.Get("Referer"); ref != "" {
		return check(ref)
	}
	return false
}

// --- protected views -----------------------------------------------------

func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	videos, err := h.c.VideosSvc.ListVideos(r.Context(), "")
	if err != nil {
		slog.Error("list videos", "err", err)
		Render(w, h.c.Config, "error.html", map[string]any{
			"User":    auth.GetUser(r.Context()),
			"Message": "Couldn't load the video library. Try again in a minute.",
		})
		return
	}
	Render(w, h.c.Config, "home.html", map[string]any{
		"User":   auth.GetUser(r.Context()),
		"Videos": videos,
	})
}

func (h *Handler) Watch(w http.ResponseWriter, r *http.Request) {
	fileID := chi.URLParam(r, "id")
	video, err := h.c.VideosSvc.GetVideo(r.Context(), fileID)
	if err != nil {
		http.Error(w, "video not found", http.StatusNotFound)
		return
	}
	user := auth.GetUser(r.Context())
	thumb := video.ThumbnailURL
	var thumbPtr *string
	if thumb != "" {
		thumbPtr = &thumb
	}
	if err := h.c.HistorySvc.RecordOpened(r.Context(), user.ID, video.ID, video.Name, thumbPtr); err != nil {
		slog.Warn("record opened (server-side)", "err", err)
	}
	Render(w, h.c.Config, "watch.html", map[string]any{
		"User":  user,
		"Video": video,
	})
}

func (h *Handler) History(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUser(r.Context())
	rows, err := h.c.HistorySvc.ListByUser(r.Context(), user.ID)
	if err != nil {
		http.Error(w, "history error", http.StatusInternalServerError)
		return
	}
	Render(w, h.c.Config, "history.html", map[string]any{
		"User":      user,
		"Histories": rows,
	})
}

// --- JSON APIs for Next.js -----------------------------------------------

func (h *Handler) UserMe(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUser(r.Context())
	writeJSON(w, http.StatusOK, user)
}

func (h *Handler) APIVideos(w http.ResponseWriter, r *http.Request) {
	parentID := r.URL.Query().Get("parent")
	videos, err := h.c.VideosSvc.ListVideos(r.Context(), parentID)
	if err != nil {
		http.Error(w, "list videos", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, videos)
}

func (h *Handler) APIVideoGet(w http.ResponseWriter, r *http.Request) {
	fileID := chi.URLParam(r, "id")
	video, err := h.c.VideosSvc.GetVideo(r.Context(), fileID)
	if err != nil {
		http.Error(w, "video not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, video)
}

func (h *Handler) APIHistory(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUser(r.Context())
	rows, err := h.c.HistorySvc.ListByUser(r.Context(), user.ID)
	if err != nil {
		http.Error(w, "history error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

// --- watch APIs ----------------------------------------------------------

type openedReq struct {
	VideoTitle   string `json:"video_title"`
	ThumbnailURL string `json:"thumbnail_url"`
}

func decodeOptional(r *http.Request, dst any) {
	if r.Body == nil || r.ContentLength == 0 {
		return
	}
	_ = json.NewDecoder(r.Body).Decode(dst)
}

var driveIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{10,}$`)

func validDriveFileID(id string) bool {
	if id == "" || id == "undefined" || id == "null" {
		return false
	}
	return driveIDPattern.MatchString(id)
}

func (h *Handler) APIWatchOpened(w http.ResponseWriter, r *http.Request) {
	fileID := chi.URLParam(r, "id")
	if !validDriveFileID(fileID) {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	var body openedReq
	decodeOptional(r, &body)
	title := body.VideoTitle
	if title == "" {
		title = fileID
	}
	user := auth.GetUser(r.Context())
	var thumb *string
	if body.ThumbnailURL != "" {
		thumb = &body.ThumbnailURL
	}
	if err := h.c.HistorySvc.RecordOpened(r.Context(), user.ID, fileID, title, thumb); err != nil {
		http.Error(w, "record opened", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type progressReq struct {
	VideoTitle      string `json:"video_title"`
	PositionSeconds int    `json:"position_seconds"`
}

func (h *Handler) APIWatchProgress(w http.ResponseWriter, r *http.Request) {
	fileID := chi.URLParam(r, "id")
	if !validDriveFileID(fileID) {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	var body progressReq
	decodeOptional(r, &body)
	user := auth.GetUser(r.Context())
	if err := h.c.HistorySvc.RecordProgress(r.Context(), user.ID, fileID, body.VideoTitle, body.PositionSeconds); err != nil {
		http.Error(w, "record progress", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type completedReq struct {
	VideoTitle string `json:"video_title"`
}

func (h *Handler) APIWatchCompleted(w http.ResponseWriter, r *http.Request) {
	fileID := chi.URLParam(r, "id")
	if !validDriveFileID(fileID) {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	var body completedReq
	decodeOptional(r, &body)
	user := auth.GetUser(r.Context())
	if err := h.c.HistorySvc.RecordCompleted(r.Context(), user.ID, fileID, body.VideoTitle); err != nil {
		http.Error(w, "record completed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- helpers -------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func setShortCookie(w http.ResponseWriter, secure bool, name, value string) {
	// OAuth cookies need SameSite=None to work with cross-origin redirects from Microsoft.
	// For localhost (secure=false), browsers may block SameSite=None, so we omit it entirely.
	sameSite := http.SameSiteDefaultMode
	if secure {
		sameSite = http.SameSiteNoneMode
	}
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   600,
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
	})
}

func clearShortCookie(w http.ResponseWriter, secure bool, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if i := strings.IndexByte(xff, ','); i > 0 {
			return strings.TrimSpace(xff[:i])
		}
		return strings.TrimSpace(xff)
	}
	if r.RemoteAddr != "" {
		if i := strings.LastIndex(r.RemoteAddr, ":"); i > 0 {
			return r.RemoteAddr[:i]
		}
		return r.RemoteAddr
	}
	return ""
}

// Sentinel error preserved for any external callers that switched on it.
var ErrUnauthorized = errors.New("unauthorized")
