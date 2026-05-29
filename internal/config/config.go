package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppName     string
	AppEnv      string
	AppPort     string
	DatabaseURL string

	JWTSecret     string
	JWTExpiry     time.Duration
	JWTCookieName string
	CookieSecure  bool

	MicrosoftTenantID     string
	MicrosoftClientID     string
	MicrosoftClientSecret string
	MicrosoftRedirectURL  string

	DriveFolderID string
	DriveAPIKey   string
}

// Load reads .env (best-effort) and the process environment.
func Load() (*Config, error) {
	for _, p := range []string{".env", "../.env"} {
		_ = godotenv.Load(p)
	}

	c := &Config{
		AppName:               getenv("APP_NAME", "StreamFlix"),
		AppEnv:                getenv("APP_ENV", "local"),
		AppPort:               getenv("APP_PORT", "8080"),
		DatabaseURL:           os.Getenv("DATABASE_URL"),
		JWTSecret:             os.Getenv("JWT_SECRET"),
		JWTCookieName:         getenv("JWT_COOKIE_NAME", "streamflix_token"),
		CookieSecure:          strings.EqualFold(getenv("COOKIE_SECURE", "false"), "true"),
		MicrosoftTenantID:     getenv("MICROSOFT_TENANT_ID", "common"),
		MicrosoftClientID:     os.Getenv("MICROSOFT_CLIENT_ID"),
		MicrosoftClientSecret: os.Getenv("MICROSOFT_CLIENT_SECRET"),
		MicrosoftRedirectURL:  getenv("MICROSOFT_REDIRECT_URL", "http://localhost:8080/auth/microsoft/callback"),
		DriveAPIKey:           os.Getenv("GOOGLE_DRIVE_API_KEY"),
	}

	hours, _ := strconv.Atoi(getenv("JWT_EXPIRY_HOURS", "6"))
	if hours <= 0 {
		hours = 6
	}
	c.JWTExpiry = time.Duration(hours) * time.Hour

	folderID := os.Getenv("GOOGLE_DRIVE_FOLDER_ID")
	if folderID == "" {
		folderID = ExtractFolderID(os.Getenv("GOOGLE_DRIVE_FOLDER_URL"))
	}
	c.DriveFolderID = folderID

	if err := c.validate(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) IsLocal() bool { return strings.EqualFold(c.AppEnv, "local") }

// MicrosoftAuthURL returns the tenant-aware authorize endpoint.
func (c *Config) MicrosoftAuthURL() string {
	return fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/authorize", c.MicrosoftTenantID)
}

// MicrosoftTokenURL returns the tenant-aware token endpoint.
func (c *Config) MicrosoftTokenURL() string {
	return fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/token", c.MicrosoftTenantID)
}

func (c *Config) validate() error {
	var missing []string
	if c.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if c.JWTSecret == "" {
		missing = append(missing, "JWT_SECRET")
	} else if c.JWTSecret == "change_me_super_secret" && !c.IsLocal() {
		return errors.New("JWT_SECRET must not use the example value outside local")
	}
	if c.MicrosoftClientID == "" {
		missing = append(missing, "MICROSOFT_CLIENT_ID")
	}
	if c.MicrosoftClientSecret == "" {
		missing = append(missing, "MICROSOFT_CLIENT_SECRET")
	}
	if c.DriveAPIKey == "" {
		missing = append(missing, "GOOGLE_DRIVE_API_KEY")
	}
	if c.DriveFolderID == "" {
		missing = append(missing, "GOOGLE_DRIVE_FOLDER_ID or GOOGLE_DRIVE_FOLDER_URL")
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required config: %s", strings.Join(missing, ", "))
	}
	return nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

var folderRe = regexp.MustCompile(`/folders/([A-Za-z0-9_-]+)`)

// ExtractFolderID pulls the folder ID out of a Drive folder URL.
// Handles desktop, mobile, and ?pli=1-style trailing-query variants.
func ExtractFolderID(url string) string {
	url = strings.TrimSpace(url)
	if url == "" {
		return ""
	}
	if !strings.Contains(url, "/") {
		return url
	}
	if m := folderRe.FindStringSubmatch(url); len(m) == 2 {
		return m[1]
	}
	return ""
}
