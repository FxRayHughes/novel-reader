package syncserver

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

// Config 描述同步服务的全部部署参数。
// 用户密钥长期有效，因此生产环境必须由反向代理终止 HTTPS，避免凭据在链路中泄露。
type Config struct {
	Address                  string
	DatabaseURL              string
	BookStoragePath          string
	InitialMaxUploadMB       int
	AllowedOrigins           []string
	InitialAllowRegistration bool
}

// ConfigFromEnv 从环境变量构造部署配置，并对容易产生不安全行为的值进行严格校验。
func ConfigFromEnv() (Config, error) {
	allowRegistration, err := parseBoolEnv("SYNC_ALLOW_REGISTRATION", true)
	if err != nil {
		return Config{}, err
	}

	maxUploadMB, err := parsePositiveIntEnv("SYNC_MAX_UPLOAD_MB", 128)
	if err != nil {
		return Config{}, err
	}
	config := Config{
		Address:                  envOrDefault("SYNC_ADDRESS", ":8080"),
		DatabaseURL:              envOrDefault("SYNC_DATABASE_URL", "postgres://novel:novel@localhost:5432/novel_sync?sslmode=disable"),
		BookStoragePath:          envOrDefault("SYNC_BOOK_STORAGE_PATH", "./data/books"),
		InitialMaxUploadMB:       maxUploadMB,
		AllowedOrigins:           splitCommaList(os.Getenv("SYNC_ALLOWED_ORIGINS")),
		InitialAllowRegistration: allowRegistration,
	}
	if strings.TrimSpace(config.Address) == "" || strings.TrimSpace(config.DatabaseURL) == "" || strings.TrimSpace(config.BookStoragePath) == "" {
		return Config{}, errors.New("SYNC_ADDRESS, SYNC_DATABASE_URL and SYNC_BOOK_STORAGE_PATH must not be empty")
	}
	return config, nil
}

func envOrDefault(key string, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func splitCommaList(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func parsePositiveIntEnv(key string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return 0, errors.New(key + " must be a positive integer")
	}
	return parsed, nil
}

func parseBoolEnv(key string, fallback bool) (bool, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, errors.New(key + " must be true or false")
	}
	return parsed, nil
}
