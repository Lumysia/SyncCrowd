package reaper

import (
	"context"
	"log/slog"
	"time"

	"syncrowd/internal/store"
)

type Service struct {
	logger   *slog.Logger
	store    *store.Store
	interval time.Duration
}

func New(logger *slog.Logger, dataStore *store.Store, interval time.Duration) *Service {
	return &Service{logger: logger, store: dataStore, interval: interval}
}

func (service *Service) Run(ctx context.Context) error {
	ticker := time.NewTicker(service.interval)
	defer ticker.Stop()
	service.logger.Info("reaper started", "interval", service.interval.String())
	for {
		select {
		case <-ctx.Done():
			service.logger.Info("reaper stopping")
			return nil
		case <-ticker.C:
			releasedCount, err := service.store.ReleaseExpiredClaims(ctx)
			if err != nil {
				service.logger.Error("reaper failed", "error", err.Error())
				continue
			}
			if releasedCount > 0 {
				service.logger.Info("expired claims released", "releasedCount", releasedCount)
			}
		}
	}
}
