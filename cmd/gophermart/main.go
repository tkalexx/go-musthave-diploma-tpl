package main

import (
	"context"
	"log"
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
	cfg := config.Parse()
	if cfg.DatabaseURI == "" {
		log.Fatal("DATABASE_URI / -d is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := storage.NewPostgres(ctx, cfg.DatabaseURI)
	if err != nil {
		log.Fatalf("database: %v", err)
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
		log.Printf("gophermart listening on %s", cfg.RunAddress)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
