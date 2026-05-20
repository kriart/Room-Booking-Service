package app

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"

	"room-booking-service/internal/config"
)

func testConfig() config.Config {
	return config.Config{
		HTTP: config.HTTPConfig{Port: 18080},
		Database: config.DatabaseConfig{
			Host:            "127.0.0.1",
			Port:            1,
			User:            "postgres",
			Password:        "postgres",
			Name:            "room_booking",
			SSLMode:         "disable",
			MaxOpenConns:    2,
			MaxIdleConns:    2,
			ConnMaxLifetime: 0,
		},
		Auth:  config.AuthConfig{JWTSecret: "secret"},
		Slots: config.SlotsConfig{RefreshInterval: 0},
	}
}

func TestNewInitializesApp(t *testing.T) {
	t.Parallel()

	app, err := New(testConfig())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer app.Close()

	if app.db == nil {
		t.Fatal("expected db to be initialized")
	}
	if app.httpServer == nil || app.httpServer.Addr != ":18080" {
		t.Fatalf("unexpected http server: %+v", app.httpServer)
	}
}

func TestRunReturnsPingErrorWhenContextCanceled(t *testing.T) {
	t.Parallel()

	app, err := New(testConfig())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer app.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = app.Run(ctx)
	if err == nil || !strings.Contains(err.Error(), "ping db") {
		t.Fatalf("expected ping db error, got %v", err)
	}
}

func TestRunShutsDownOnContextCancel(t *testing.T) {
	t.Parallel()

	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock.New() error = %v", err)
	}
	defer db.Close()

	mock.ExpectPing()

	app := &App{
		cfg: config.Config{
			Slots: config.SlotsConfig{RefreshInterval: 0},
		},
		db: db,
		httpServer: &http.Server{
			Addr:              "127.0.0.1:0",
			Handler:           http.NewServeMux(),
			ReadHeaderTimeout: time.Second,
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	if err := app.Run(ctx); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("ExpectationsWereMet() error = %v", err)
	}
}

func TestCloseHandlesNilDB(t *testing.T) {
	t.Parallel()

	app := &App{}
	app.Close()
}
