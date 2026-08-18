package worker

import (
	"context"
	"log"
	"time"

	"lostfound/internal/service"
)

// ExpiryJob periodically closes items past their retention window.
type ExpiryJob struct {
	svc        *service.Service
	retention  time.Duration
	interval   time.Duration
	operatorID int64
}

// NewExpiryJob builds a background expiry job. operatorID is the system identity
// recorded on auto-close transitions.
func NewExpiryJob(svc *service.Service, retention, interval time.Duration, operatorID int64) *ExpiryJob {
	return &ExpiryJob{svc: svc, retention: retention, interval: interval, operatorID: operatorID}
}

// Run executes the close pass on an interval until ctx is cancelled.
func (j *ExpiryJob) Run(ctx context.Context) {
	ticker := time.NewTicker(j.interval)
	defer ticker.Stop()
	for {
		j.runOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (j *ExpiryJob) runOnce(ctx context.Context) {
	res, err := j.svc.CloseExpiredItems(ctx, j.retention, j.operatorID)
	if err != nil {
		log.Printf("expiry: close pass failed: %v", err)
		return
	}
	if res.Closed > 0 || res.Failed > 0 {
		log.Printf("expiry: closed=%d failed=%d", res.Closed, res.Failed)
	}
}
