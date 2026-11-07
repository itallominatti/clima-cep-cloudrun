package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/itallominatti/clima-cep-cloudrun/internal/cep"
	"github.com/itallominatti/clima-cep-cloudrun/internal/handler"
	"github.com/itallominatti/clima-cep-cloudrun/internal/weather"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("server stopped with error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	apiKey := os.Getenv("WEATHER_API_KEY")
	if apiKey == "" {
		return errors.New("WEATHER_API_KEY is required")
	}
	port := envOr("PORT", "8080") // o Cloud Run injeta PORT

	httpClient := &http.Client{Timeout: 10 * time.Second}
	h := handler.NewWeatherHandler(
		cep.NewViaCEPClient(os.Getenv("VIACEP_BASE_URL"), httpClient),
		weather.NewWeatherAPIClient(os.Getenv("WEATHERAPI_BASE_URL"), apiKey, httpClient),
		logger,
	)

	srv := &http.Server{
		Addr:              net.JoinHostPort("", port),
		Handler:           handler.NewRouter(h),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server listening", "port", port)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	// O Cloud Run envia SIGTERM e dá ~10s antes de encerrar o contêiner.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	logger.Info("shutting down")
	return srv.Shutdown(shutdownCtx)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
