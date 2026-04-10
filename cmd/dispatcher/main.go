package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"syncrowd/internal/platform/config"
	"syncrowd/internal/platform/database"
	"syncrowd/internal/platform/logging"
	"syncrowd/internal/service/dispatcher"
	"syncrowd/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()
	logger := logging.New(cfg.ServiceName)
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool); err != nil {
		log.Fatal(err)
	}

	dataStore := store.New(pool)
	service := dispatcher.New(logger, dataStore, cfg.DispatcherInterval, cfg.WorkerActivityWindow, cfg.ClaimLeaseDuration)
	if err := service.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
