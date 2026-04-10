package dispatcher

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"syncrowd/internal/store"
)

type Service struct {
	logger       *slog.Logger
	store        *store.Store
	interval     time.Duration
	activeWindow time.Duration
	claimLease   time.Duration
}

func New(logger *slog.Logger, dataStore *store.Store, interval time.Duration, activeWindow time.Duration, claimLease time.Duration) *Service {
	return &Service{
		logger:       logger,
		store:        dataStore,
		interval:     interval,
		activeWindow: activeWindow,
		claimLease:   claimLease,
	}
}

func (service *Service) Run(ctx context.Context) error {
	ticker := time.NewTicker(service.interval)
	defer ticker.Stop()

	service.logger.Info("dispatcher started", "interval", service.interval.String(), "activeWindow", service.activeWindow.String())
	if err := service.dispatch(ctx); err != nil {
		service.logger.Error("initial dispatch failed", "error", err.Error())
	}

	for {
		select {
		case <-ctx.Done():
			service.logger.Info("dispatcher stopping")
			return nil
		case <-ticker.C:
			if err := service.dispatch(ctx); err != nil {
				service.logger.Error("dispatch iteration failed", "error", err.Error())
			}
		}
	}
}

func (service *Service) dispatch(ctx context.Context) error {
	workers, err := service.store.ListActiveWorkers(ctx, service.activeWindow)
	if err != nil {
		return err
	}

	assigned := 0
	for _, worker := range workers {
		if worker.ClaimedTasks > 0 {
			continue
		}

		task, err := service.store.ClaimNextOpenTask(ctx, worker.ID, service.claimLease)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				break
			}
			return err
		}

		assigned++
		service.logger.Info("task dispatched", "taskId", task.ID, "workerId", worker.ID, "workerEmail", worker.Email)
	}

	if assigned > 0 {
		service.logger.Info("dispatch iteration complete", "assigned", assigned, "activeWorkers", len(workers))
	}
	return nil
}
