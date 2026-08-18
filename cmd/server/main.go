package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"lostfound/internal/auth"
	"lostfound/internal/config"
	"lostfound/internal/httpapi"
	"lostfound/internal/model"
	"lostfound/internal/outbox"
	"lostfound/internal/postgres"
	"lostfound/internal/repository"
	"lostfound/internal/service"
	"lostfound/internal/storage"
	"lostfound/internal/worker"
)

func main() {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL, cfg.MaxConns, cfg.MinConns)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer pool.Close()

	store := repository.NewStore(pool)
	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.TokenTTL)
	svc := service.NewWithAuth(store, tokens, auth.NewPasswordHasher())

	objStore := storage.NewLocal(cfg.StorageDir)
	handler := httpapi.NewRouter(svc, pool, objStore)

	srv := &http.Server{
		Addr:    cfg.Addr,
		Handler: handler,
	}

	go func() {
		log.Printf("server listening on %s", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	// Background outbox delivery worker.
	outboxWorker := outbox.NewWorker(store, deliverNotification, cfg.OutboxInterval, cfg.OutboxBatch)
	go outboxWorker.Run(ctx)

	// Background expired-item auto-close job.
	expiryJob := worker.NewExpiryJob(svc, time.Duration(cfg.ExpiryRetentionDays)*24*time.Hour, cfg.ExpiryInterval, 0)
	go expiryJob.Run(ctx)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("shutting down...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

// deliverNotification is the outbox delivery sink. In production this would push
// to a real channel (APNs/FCM/email); here it simply acknowledges delivery.
func deliverNotification(ctx context.Context, msg model.OutboxMessage) error {
	log.Printf("outbox: delivered event %q (attempt %d)", msg.EventType, msg.Attempts)
	return nil
}
