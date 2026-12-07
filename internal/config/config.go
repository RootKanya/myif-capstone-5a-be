package config

import (
	"net"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	Port           string
	DatabaseURL    string
	AllowedOrigins []string
}

func Load() Config {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		databaseURL = localDatabaseURL()
	}

	var origins []string
	for _, origin := range strings.Split(os.Getenv("CORS_ALLOWED_ORIGINS"), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			origins = append(origins, strings.TrimRight(origin, "/"))
		}
	}

	return Config{
		Port:           envOr("PORT", "8080"),
		DatabaseURL:    databaseURL,
		AllowedOrigins: origins,
	}
}

func localDatabaseURL() string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(envOr("DB_USER", "capstone_5a"), os.Getenv("DB_PASSWORD")),
		Host:   net.JoinHostPort(envOr("DB_HOST", "localhost"), envOr("DB_PORT", "5432")),
		Path:   envOr("DB_NAME", "myif_capstone_5a"),
	}
	query := u.Query()
	query.Set("sslmode", envOr("DB_SSLMODE", "disable"))
	u.RawQuery = query.Encode()
	return u.String()
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
