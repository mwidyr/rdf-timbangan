package config

import (
	"os"
	"strconv"
)

// Config holds everything read from the environment. Defaults suit local development only;
// production values come from the .env file via docker-compose.prod.yml.
type Config struct {
	Port        string
	DatabaseURL string
	JWTSecret   string
	// Time zone used for shift boundaries and daily totals (IANA name).
	TimeZone string
	// How often the videotron screens refresh themselves, in seconds.
	TVRefreshSeconds int
	// Optional first-start bootstrap: when the users table is empty and both are set, a Plant
	// Manager account is created. Ignored once any user exists.
	AdminUsername string
	AdminPassword string
}

func Load() Config {
	return Config{
		Port:             getenv("PORT", "8080"),
		DatabaseURL:      getenv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/timbangan?sslmode=disable"),
		JWTSecret:        getenv("JWT_SECRET", "dev-secret-change-me"),
		TimeZone:         getenv("TZ", "Asia/Jakarta"),
		TVRefreshSeconds: getenvInt("TV_REFRESH_SECONDS", 600),
		AdminUsername:    os.Getenv("ADMIN_USERNAME"),
		AdminPassword:    os.Getenv("ADMIN_PASSWORD"),
	}
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil && n > 0 {
		return n
	}
	return def
}
