package services

import (
	"context"
	"time"
)

const schedulerInterval = 5 * time.Second

// RunScheduler runs one immediate tick and stops cleanly when its context ends.
func RunScheduler(ctx context.Context, service RefreshService) {
	ticker := time.NewTicker(schedulerInterval)
	defer ticker.Stop()
	service.RunTick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			service.RunTick(ctx)
		}
	}
}
