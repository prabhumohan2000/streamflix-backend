package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"golang.org/x/oauth2"

	"github.com/streamflix/backend/internal/config"
)

// MicrosoftOAuth wraps the oauth2.Config + Graph helpers for Entra ID sign-in.
type MicrosoftOAuth struct {
	cfg    *config.Config
	client *oauth2.Config
}

func NewMicrosoftOAuth(cfg *config.Config) *MicrosoftOAuth {
	return &MicrosoftOAuth{
		cfg: cfg,
		client: &oauth2.Config{
			ClientID:     cfg.MicrosoftClientID,
			ClientSecret: cfg.MicrosoftClientSecret,
			RedirectURL:  cfg.MicrosoftRedirectURL,
			Scopes:       []string{"openid", "profile", "email", "User.Read"},
			Endpoint: oauth2.Endpoint{
				AuthURL:  cfg.MicrosoftAuthURL(),
				TokenURL: cfg.MicrosoftTokenURL(),
			},
		},
	}
}

// AuthCodeURL builds the redirect URL for the authorize endpoint, with PKCE.
func (m *MicrosoftOAuth) AuthCodeURL(state, verifier string) string {
	return m.client.AuthCodeURL(state,
		oauth2.AccessTypeOnline,
		oauth2.SetAuthURLParam("code_challenge", pkceChallenge(verifier)),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
		oauth2.SetAuthURLParam("response_mode", "query"),
	)
}

// Exchange swaps the auth code for an access token, sending the PKCE verifier.
func (m *MicrosoftOAuth) Exchange(ctx context.Context, code, verifier string) (*oauth2.Token, error) {
	return m.client.Exchange(ctx, code,
		oauth2.SetAuthURLParam("code_verifier", verifier),
	)
}

// GraphUser is the subset of Microsoft Graph /me we care about.
type GraphUser struct {
	ID                string `json:"id"`                  // = Entra `oid` for the user
	DisplayName       string `json:"displayName"`
	Mail              string `json:"mail"`                // primary email; can be empty for personal accounts
	UserPrincipalName string `json:"userPrincipalName"`   // fallback for Mail
}

// FetchUser calls Graph /me using the access token.
func (m *MicrosoftOAuth) FetchUser(ctx context.Context, tok *oauth2.Token) (*GraphUser, error) {
	httpClient := m.client.Client(ctx, tok)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://graph.microsoft.com/v1.0/me", nil)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("graph /me: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("graph /me status %d", resp.StatusCode)
	}
	var u GraphUser
	if err := json.NewDecoder(resp.Body).Decode(&u); err != nil {
		return nil, fmt.Errorf("graph /me decode: %w", err)
	}
	if u.Mail == "" {
		u.Mail = u.UserPrincipalName
	}
	return &u, nil
}

// --- random + PKCE + signed-state helpers --------------------------------

// RandomString returns a URL-safe base64 string of n random bytes.
func RandomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// pkceChallenge derives the S256 code_challenge from a verifier.
func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// SignValue produces "<value>.<hmac>" using the JWT secret.
func SignValue(value, secret string) string {
	mac := hmacB64(value, secret)
	return value + "." + mac
}

// VerifySigned splits "<value>.<hmac>" and returns the value if the hmac is valid.
func VerifySigned(signed, secret string) (string, bool) {
	idx := strings.LastIndex(signed, ".")
	if idx <= 0 {
		return "", false
	}
	value, mac := signed[:idx], signed[idx+1:]
	expected := hmacB64(value, secret)
	if !hmac.Equal([]byte(mac), []byte(expected)) {
		return "", false
	}
	return value, true
}

func hmacB64(value, secret string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(value))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
