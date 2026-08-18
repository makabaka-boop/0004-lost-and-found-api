package outbox

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5"

	"lostfound/internal/model"
	"lostfound/internal/repository"
)

// DeliveryFn simulates delivering one outbox event to an external system.
type DeliveryFn func(ctx context.Context, msg model.OutboxMessage) error

// Store is the subset of the repository store needed by the worker.
type Store interface {
	WithTx(ctx context.Context, fn repository.TxFunc) error
}

// Worker polls the outbox table and delivers pending messages via fn.
type Worker struct {
	store    Store
	deliver  DeliveryFn
	interval time.Duration
	batch    int
}

// NewWorker builds an outbox worker with the given delivery function.
func NewWorker(store Store, deliver DeliveryFn, interval time.Duration, batch int) *Worker {
	if batch < 1 {
		batch = 20
	}
	return &Worker{store: store, deliver: deliver, interval: interval, batch: batch}
}

// Run polls until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		w.processBatch(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *Worker) processBatch(ctx context.Context) {
	err := w.store.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		outboxRepo := repository.NewOutboxRepo(tx)
		msgs, err := outboxRepo.ListPending(ctx, w.batch)
		if err != nil {
			return err
		}
		for _, msg := range msgs {
			if err := w.deliver(ctx, msg); err != nil {
				if markErr := outboxRepo.MarkFailed(ctx, msg.ID); markErr != nil {
					return markErr
				}
				log.Printf("outbox: delivery failed for %d: %v", msg.ID, err)
				continue
			}
			if err := outboxRepo.MarkSent(ctx, msg.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("outbox: batch failed: %v", err)
	}
}
