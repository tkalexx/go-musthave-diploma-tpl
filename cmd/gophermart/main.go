package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tkalexx/internal/accrual"
	"github.com/tkalexx/internal/auth"
	"github.com/tkalexx/internal/config"
	"github.com/tkalexx/internal/handlers"
	"github.com/tkalexx/internal/storage"
)

const jwtSecret = "gophermart-secret-key"

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg := config.Parse()
	if cfg.DatabaseURI == "" {
		slog.Error("DATABASE_URI / -d is required")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := storage.NewPostgres(ctx, cfg.DatabaseURI)
	if err != nil {
		slog.Error("database", slog.Any("err", err))
		os.Exit(1)
	}
	defer store.Close()

	tokens := auth.NewTokenManager(jwtSecret)
	api := handlers.New(store, tokens)

	if cfg.AccrualSystemAddress != "" {
		client := accrual.NewClient(cfg.AccrualSystemAddress)
		worker := accrual.NewWorker(store, client)
		go worker.Run(ctx)
	}

	srv := &http.Server{
		Addr:              cfg.RunAddress,
		Handler:           api.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		slog.Info("gophermart listening", slog.String("addr", cfg.RunAddress))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server", slog.Any("err", err))
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
