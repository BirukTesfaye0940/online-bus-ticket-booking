package service

import (
	"context"
	"time"

	"github.com/biruk/bus-ticket/booking-service/internal/domain"
	"go.uber.org/zap"
)

// StartExpiryWorker periodically expires stale PENDING bookings until ctx is cancelled.
func StartExpiryWorker(ctx context.Context, svc domain.BookingService, interval, olderThan time.Duration, logger *zap.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			count, err := svc.ExpireStalePendingBookings(runCtx, olderThan)
			cancel()
			if err != nil {
				logger.Error("failed expiring stale pending bookings", zap.Error(err))
				continue
			}
			if count > 0 {
				logger.Info("expired stale pending bookings", zap.Int("count", count))
			}
		}
	}
}
