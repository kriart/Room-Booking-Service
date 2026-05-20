package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTP     HTTPConfig
	Database DatabaseConfig
	Auth     AuthConfig
	Slots    SlotsConfig
}

type HTTPConfig struct {
	Port int
}

type DatabaseConfig struct {
	Host            string
	Port            int
	User            string
	Password        string
	Name            string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

type AuthConfig struct {
	JWTSecret string
}

type SlotsConfig struct {
	RefreshInterval time.Duration
}

func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}

	cfg := Config{
		HTTP: HTTPConfig{
			Port: mustInt(getenv("HTTP_PORT", "8080")),
		},
		Database: DatabaseConfig{
			Host:            getenv("DB_HOST", ""),
			Port:            mustInt(getenv("DB_PORT", "5432")),
			User:            getenv("DB_USER", ""),
			Password:        getenv("DB_PASSWORD", ""),
			Name:            getenv("DB_NAME", ""),
			SSLMode:         getenv("DB_SSLMODE", "disable"),
			MaxOpenConns:    mustInt(getenv("DB_MAX_OPEN_CONNS", "10")),
			MaxIdleConns:    mustInt(getenv("DB_MAX_IDLE_CONNS", "10")),
			ConnMaxLifetime: mustDuration(getenv("DB_CONN_MAX_LIFETIME", "30m")),
		},
		Auth: AuthConfig{
			JWTSecret: getenv("JWT_SECRET", ""),
		},
		Slots: SlotsConfig{
			RefreshInterval: mustDuration(getenv("SLOTS_REFRESH_INTERVAL", "1h")),
		},
	}

	return cfg, validate(cfg)
}

func (c DatabaseConfig) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		c.Host,
		c.Port,
		c.User,
		c.Password,
		c.Name,
		c.SSLMode,
	)
}

func getenv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func loadDotEnv(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", path, err)
	}

	file, err := os.Open(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer func() {
		_ = file.Close()
	}()

	scanner := bufio.NewScanner(file)
	for lineNo := 1; scanner.Scan(); lineNo++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")

		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("%s:%d: invalid env line", path, lineNo)
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		value = strings.Trim(value, `"'`)
		if key == "" {
			return fmt.Errorf("%s:%d: empty env key", path, lineNo)
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("set %s from %s: %w", key, path, err)
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("scan %s: %w", path, err)
	}

	return nil
}

func validate(cfg Config) error {
	required := map[string]string{
		"DB_HOST":     cfg.Database.Host,
		"DB_USER":     cfg.Database.User,
		"DB_PASSWORD": cfg.Database.Password,
		"DB_NAME":     cfg.Database.Name,
		"JWT_SECRET":  cfg.Auth.JWTSecret,
	}

	for key, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s must not be empty", key)
		}
	}

	return nil
}

func mustInt(value string) int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		panic(err)
	}
	return parsed
}

func mustDuration(value string) time.Duration {
	parsed, err := time.ParseDuration(value)
	if err != nil {
		panic(err)
	}
	return parsed
}
