package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bypara/PickMe/internal/adoptions"
	"github.com/bypara/PickMe/internal/config"
	"github.com/bypara/PickMe/internal/httpserver"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	// Docker останавливает контейнер через SIGTERM, а при локальном запуске работает Ctrl+C.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, logger); err != nil {
		logger.Error("application stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		// В строке подключения может быть пароль, поэтому в журнал попадёт общее сообщение.
		return errors.New("invalid DATABASE_URL")
	}

	db, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer db.Close()

	// Пул подключается по мере запросов. Ping проверяет доступность БД до запуска API.
	startupCtx, cancelStartup := context.WithTimeout(ctx, 5*time.Second)
	err = db.Ping(startupCtx)
	cancelStartup()
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}

	workerCtx, stopWorker := context.WithCancel(ctx)
	defer stopWorker()
	go adoptions.Run(workerCtx, db, logger)

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpserver.New(db, logger, cfg.CookieSecure),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	serveError := make(chan error, 1)
	go func() {
		serveError <- server.ListenAndServe()
	}()
	logger.Info("API starting", "address", cfg.HTTPAddr)

	select {
	case err = <-serveError:
	case <-ctx.Done():
		// Контекст запуска уже отменён. Даём активным запросам отдельный срок на завершение.
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelShutdown()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shut down API: %w", err)
		}
		err = <-serveError
	}
	if !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP: %w", err)
	}
	return nil
}
