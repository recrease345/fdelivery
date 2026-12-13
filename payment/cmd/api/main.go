package main

import (
	"context"
	"database/sql"
	"errors"
	"fdelivery_payment/internal/config"
	"fdelivery_payment/internal/logger"
	"fdelivery_payment/internal/storage/pg"
	"fdelivery_payment/migrations"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/pressly/goose/v3"
)

func main() {
	// логгер
	slogger, err := logger.New()
	if err != nil {
		log.Fatalf("failed to initialize logger: %v", err)
	}

	cfg, err := config.LoadCFG()
	if err != nil {
		slogger.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	// флаг чек
	migrateOnly := flag.Bool("migrate", false, "run db migrations and exit")
	flag.Parse()

	if *migrateOnly {
		if err := runMigrations(cfg.DBURL); err != nil {
			slogger.Error("migration failed", "error", err)
			os.Exit(1)
		}
		slogger.Info("migrations successfully")
		os.Exit(0)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool, err := pg.NewPool(ctx, *cfg)
	if err != nil {
		slogger.Error("failed to create pool", "error", err)
		os.Exit(1)
	}

	serverErr := make(chan error, 2)

	mux := http.NewServeMux()

	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 500*time.Millisecond)
		defer cancel()

		if err := pool.Ping(ctx); err != nil {
			w.WriteHeader(503)
			return
		}

		w.WriteHeader(200)
	})

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`)) // потом тело
	})

	server := http.Server{
		Addr:              ":8082",
		Handler:           mux,
		ReadTimeout:       10 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	slogger.Info("Starting server", "port", server.Addr)

	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slogger.Error("server error", "error", err)
			serverErr <- err
		}
	}()

	select {
	case <-quit:
	case <-serverErr:
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 8*time.Second)

	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		slogger.Error("Server stopped forcibly", "error", err)
	}
	cancel()

	done := make(chan struct{})
	timeout := time.Second * 5

	go func() {
		pool.Close()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(timeout):
		stat := pool.Stat()
		slogger.Error("database pool didnt stopped at budget",
			"acquired_conns", stat.AcquiredConns(),
			"total_Conns", stat.TotalConns(),
			"idle_conns", stat.IdleConns())
	}

	slogger.Info("Server stopped")
}

func runMigrations(dbURL string) error {
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer db.Close()

	pingCtx, pingCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer pingCancel()

	if err := db.PingContext(pingCtx); err != nil {
		return fmt.Errorf("db is unreachable: %w", err)
	}

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}
	goose.SetTableName("goose_db_version_payment")

	upCtx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := goose.UpContext(upCtx, db, "."); err != nil {
		return fmt.Errorf("goose up: %w", err)
	}

	return nil
}
