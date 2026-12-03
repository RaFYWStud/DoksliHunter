// Package config memuat dan menyimpan seluruh konfigurasi runtime aplikasi Doksli Hunter dari environment variables dan file .env.
package config

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv                    string
	Port                      string
	CORSAllowOrigins          []string
	DBDriver                  string
	DBHost                    string
	DBPort                    string
	DBUser                    string
	DBPassword                string
	DBName                    string
	DBSSLMode                 string
	DBSQLitePath              string
	DBAutoMigrate             bool
	DBSeed                    bool
	DBMaxOpenConns            int
	DBMaxIdleConns            int
	DBConnMaxLifetime         time.Duration
	RedisEnabled              bool
	RedisAddr                 string
	RedisPassword             string
	RedisDB                   int
	RedisQueueKey             string
	TempDir                   string
	FileTTL                   time.Duration
	MaxImageBytes             int64
	MaxVideoBytes             int64
	WorkerConcurrency         int
	RateLimitRPM              int
	VectorSimilarityThreshold float64
	PHashMaxDistance          int
	DiscoveryTimeout          time.Duration
	APITokenSecret            string
	AdminAPIToken             string
	SerpAPIKey                string
	YandexSearchAPIKey        string
	TinEyeAPIKey              string
	SauceNAOAPIKey            string
	TraceMoeAPIKey            string
	VisionLLMBaseURL          string
	VisionLLMAPIKey           string
	VisionLLMModel            string
	FFmpegPath                string
	TesseractPath             string
}

func Load() *Config {
	_ = godotenv.Load()

	return &Config{
		AppEnv:                    getEnv("APP_ENV", "development"),
		Port:                      getEnv("PORT", "8080"),
		CORSAllowOrigins:          splitEnv("CORS_ALLOW_ORIGINS", []string{"http://localhost:5173", "http://127.0.0.1:5173"}),
		DBDriver:                  strings.ToLower(getEnv("DB_DRIVER", "postgres")),
		DBHost:                    getEnv("DB_HOST", "localhost"),
		DBPort:                    getEnv("DB_PORT", "5432"),
		DBUser:                    getEnv("DB_USER", "postgres"),
		DBPassword:                getEnv("DB_PASSWORD", "postgres"),
		DBName:                    getEnv("DB_NAME", "doksli_hunter"),
		DBSSLMode:                 getEnv("DB_SSLMODE", "disable"),
		DBSQLitePath:              getEnv("DB_SQLITE_PATH", "./tmp/doksli.db"),
		DBAutoMigrate:             getBoolEnv("DB_AUTO_MIGRATE", true),
		DBSeed:                    getBoolEnv("DB_SEED", true),
		DBMaxOpenConns:            getIntEnv("DB_MAX_OPEN_CONNS", 25),
		DBMaxIdleConns:            getIntEnv("DB_MAX_IDLE_CONNS", 10),
		DBConnMaxLifetime:         time.Duration(getIntEnv("DB_CONN_MAX_LIFETIME_SEC", 300)) * time.Second,
		RedisEnabled:              getBoolEnv("REDIS_ENABLED", true),
		RedisAddr:                 getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:             getEnv("REDIS_PASSWORD", ""),
		RedisDB:                   getIntEnv("REDIS_DB", 0),
		RedisQueueKey:             getEnv("REDIS_QUEUE_KEY", "doksli:jobs"),
		TempDir:                   getEnv("TEMP_DIR", "./tmp/uploads"),
		FileTTL:                   time.Duration(getIntEnv("FILE_TTL_SECONDS", 3600)) * time.Second,
		MaxImageBytes:             getInt64Env("MAX_IMAGE_BYTES", 10*1024*1024),
		MaxVideoBytes:             getInt64Env("MAX_VIDEO_BYTES", 25*1024*1024),
		WorkerConcurrency:         getIntEnv("WORKER_CONCURRENCY", 4),
		RateLimitRPM:              getIntEnv("RATE_LIMIT_RPM", 30),
		VectorSimilarityThreshold: getFloatEnv("VECTOR_SIMILARITY_THRESHOLD", 0.96),
		PHashMaxDistance:          getIntEnv("PHASH_MAX_DISTANCE", 6),
		DiscoveryTimeout:          time.Duration(getIntEnv("DISCOVERY_TIMEOUT_SEC", 10)) * time.Second,
		APITokenSecret:            getEnv("API_TOKEN_SECRET", "change-me-in-production"),
		AdminAPIToken:             getEnv("ADMIN_API_TOKEN", ""),
		SerpAPIKey:                getEnv("SERPAPI_KEY", ""),
		YandexSearchAPIKey:        getEnv("YANDEX_SEARCH_API_KEY", ""),
		TinEyeAPIKey:              getEnv("TINEYE_API_KEY", ""),
		SauceNAOAPIKey:            getEnv("SAUCENAO_API_KEY", ""),
		TraceMoeAPIKey:            getEnv("TRACEMOE_API_KEY", ""),
		VisionLLMBaseURL:          strings.TrimRight(getEnv("VISION_LLM_BASE_URL", "https://api.openai.com/v1"), "/"),
		VisionLLMAPIKey:           getEnv("VISION_LLM_API_KEY", ""),
		VisionLLMModel:            getEnv("VISION_LLM_MODEL", "gpt-4o-mini"),
		FFmpegPath:                getEnv("FFMPEG_PATH", "ffmpeg"),
		TesseractPath:             getEnv("TESSERACT_PATH", "tesseract"),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getBoolEnv(key string, fallback bool) bool {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		parsed, err := strconv.ParseBool(v)
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func getIntEnv(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		parsed, err := strconv.Atoi(v)
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func getInt64Env(key string, fallback int64) int64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		parsed, err := strconv.ParseInt(v, 10, 64)
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func getFloatEnv(key string, fallback float64) float64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		parsed, err := strconv.ParseFloat(v, 64)
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func splitEnv(key string, fallback []string) []string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}
