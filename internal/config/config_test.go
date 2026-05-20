package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDatabaseDSN(t *testing.T) {
	t.Parallel()

	dsn := DatabaseConfig{
		Host:     "db",
		Port:     5432,
		User:     "postgres",
		Password: "postgres",
		Name:     "room_booking",
		SSLMode:  "disable",
	}.DSN()
	if dsn == "" {
		t.Fatal("expected DSN")
	}
}

func TestLoadUsesEnvironment(t *testing.T) {
	t.Setenv("HTTP_PORT", "8081")
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_PORT", "5433")
	t.Setenv("DB_USER", "user")
	t.Setenv("DB_PASSWORD", "password")
	t.Setenv("DB_NAME", "dbname")
	t.Setenv("DB_SSLMODE", "disable")
	t.Setenv("JWT_SECRET", "secret")
	t.Setenv("SLOTS_REFRESH_INTERVAL", "2h")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTP.Port != 8081 || cfg.Database.Port != 5433 || cfg.Slots.RefreshInterval != 2*time.Hour {
		t.Fatalf("unexpected config: %#v", cfg)
	}
}

func TestLoadUsesDotEnv(t *testing.T) {
	for _, key := range []string{
		"HTTP_PORT",
		"DB_HOST",
		"DB_PORT",
		"DB_USER",
		"DB_PASSWORD",
		"DB_NAME",
		"DB_SSLMODE",
		"JWT_SECRET",
	} {
		original, existed := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("Unsetenv(%s) error = %v", key, err)
		}
		defer func(k, v string, ok bool) {
			if ok {
				_ = os.Setenv(k, v)
				return
			}
			_ = os.Unsetenv(k)
		}(key, original, existed)
	}

	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, ".env")
	envContent := "HTTP_PORT=18080\nDB_HOST=127.0.0.1\nDB_PORT=5432\nDB_USER=postgres\nDB_PASSWORD=postgres\nDB_NAME=room_booking\nDB_SSLMODE=disable\nJWT_SECRET=test-secret\nSLOTS_REFRESH_INTERVAL=90m\n"
	if err := os.WriteFile(envPath, []byte(envContent), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("Chdir() error = %v", err)
	}
	defer func() {
		_ = os.Chdir(wd)
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTP.Port != 18080 || cfg.Database.Host != "127.0.0.1" || cfg.Auth.JWTSecret != "test-secret" || cfg.Slots.RefreshInterval != 90*time.Minute {
		t.Fatalf("unexpected config from .env: %#v", cfg)
	}
}

func TestLoadRequiresJWTSecret(t *testing.T) {
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_PORT", "5432")
	t.Setenv("DB_USER", "user")
	t.Setenv("DB_PASSWORD", "password")
	t.Setenv("DB_NAME", "dbname")
	t.Setenv("DB_SSLMODE", "disable")
	t.Setenv("JWT_SECRET", "")

	_, err := Load()
	if err == nil {
		t.Fatal("expected Load() to fail without JWT_SECRET")
	}
}

func TestValidateRequiresDatabaseHost(t *testing.T) {
	t.Parallel()

	err := validate(Config{
		Database: DatabaseConfig{User: "user", Password: "password", Name: "dbname"},
		Auth:     AuthConfig{JWTSecret: "secret"},
	})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestMustIntPanicsOnInvalidValue(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()

	_ = mustInt("not-an-int")
}

func TestMustDurationPanicsOnInvalidValue(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()

	_ = mustDuration("not-a-duration")
}
