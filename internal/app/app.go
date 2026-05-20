package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"room-booking-service/internal/clock"
	"room-booking-service/internal/config"
	httptransport "room-booking-service/internal/http"
	"room-booking-service/internal/repository/postgres"
	"room-booking-service/internal/slotgen"
)

type App struct {
	cfg        config.Config
	db         *sql.DB
	httpServer *http.Server
	refresher  slotgen.Refresher
}

func New(cfg config.Config) (*App, error) {
	db, err := sql.Open("pgx", cfg.Database.DSN())
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	db.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	db.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.Database.ConnMaxLifetime)

	store := postgres.NewStore(db)

	router := httptransport.NewRouter(httptransport.Dependencies{
		JWTSecret: cfg.Auth.JWTSecret,
		Store:     store,
	})

	refresher := slotgen.NewRefresher(store, clock.SystemClock{}, cfg.Slots.RefreshInterval)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.HTTP.Port),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	return &App{cfg: cfg, db: db, httpServer: srv, refresher: refresher}, nil
}

func (a *App) Run(ctx context.Context) error {
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := a.db.PingContext(pingCtx); err != nil {
		return fmt.Errorf("ping db: %w", err)
	}

	if a.cfg.Slots.RefreshInterval > 0 {
		log.Printf("slot refresher enabled with interval %s", a.cfg.Slots.RefreshInterval)
		a.refresher.Start(ctx)
	}

	errCh := make(chan error, 1)
	go func() {
		if err := a.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown http server: %w", err)
		}
		return nil
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("http server: %w", err)
		}
		return nil
	}
}

func (a *App) Close() {
	if a.db != nil {
		_ = a.db.Close()
	}
}
