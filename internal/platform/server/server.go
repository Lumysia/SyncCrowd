package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

const (
	readHeaderTimeout = 5 * time.Second
	shutdownTimeout   = 10 * time.Second
)

func ListenAndServe(ctx context.Context, logger *slog.Logger, address string, handler http.Handler) error {
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
	}

	errorChannel := make(chan error, 1)
	go func() {
		logger.Info("http server starting", "address", address)
		errorChannel <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		logger.Info("http server stopping", "address", address)
		return server.Shutdown(shutdownContext)
	case err := <-errorChannel:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}
