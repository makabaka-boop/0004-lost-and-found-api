package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds all environment-driven settings for the service.
type Config struct {
	Addr            string
	DatabaseURL     string
	MaxConns        int32
	MinConns        int32
	ShutdownTimeout time.Duration

	// JWT 鉴权
	JWTSecret string
	TokenTTL  time.Duration

	// 对象存储（本地文件实现）
	StorageDir string

	// 过期物品自动关闭后台任务
	ExpiryRetentionDays int
	ExpiryInterval      time.Duration

	// outbox 后台投递
	OutboxInterval time.Duration
	OutboxBatch    int
}

// Load reads configuration from environment variables with sane defaults.
func Load() Config {
	return Config{
		Addr:                getStr("ADDR", ":8080"),
		DatabaseURL:         getStr("DATABASE_URL", ""),
		MaxConns:            int32(getInt("DB_MAX_CONNS", 20)),
		MinConns:            int32(getInt("DB_MIN_CONNS", 2)),
		ShutdownTimeout:     10 * time.Second,
		JWTSecret:           getStr("JWT_SECRET", "dev-insecure-secret-change-me"),
		TokenTTL:            getDuration("TOKEN_TTL", 24*time.Hour),
		StorageDir:          getStr("STORAGE_DIR", "./data/uploads"),
		ExpiryRetentionDays: getInt("EXPIRY_RETENTION_DAYS", 90),
		ExpiryInterval:      getDuration("EXPIRY_INTERVAL", time.Hour),
		OutboxInterval:      getDuration("OUTBOX_INTERVAL", 5*time.Second),
		OutboxBatch:         getInt("OUTBOX_BATCH", 20),
	}
}

func getStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

func (c Config) Validate() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if c.JWTSecret == "" {
		return fmt.Errorf("JWT_SECRET is required")
	}
	return nil
}
