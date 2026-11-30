package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	stdlog "log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/bq"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/format"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/ratelimit"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/receive"
)

const (
	reportsAnHour  = 60
	installs       = 100_000
	reportsAMinute = 1200
)

const (
	bytesAMinute = 5 << 20
	bytesADay    = 1 << 30
)

type config struct {
	port       string
	edgeSecret string
	project    string
	dataset    string
	formatURL  string
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := readConfig(os.Getenv)
	if err != nil {
		log.Error("config", "error", err.Error())
		os.Exit(2)
	}
	if err := run(cfg, log); err != nil {
		log.Error("stopped", "error", err.Error())
		os.Exit(1)
	}
}

func readConfig(env func(string) string) (config, error) {
	cfg := config{
		port:       or(env("PORT"), "8080"),
		edgeSecret: env("EDGE_SECRET"),
		project:    env("BQ_PROJECT"),
		dataset:    or(env("BQ_DATASET"), "bento_reports"),
		formatURL:  or(env("FORMAT_URL"), format.DefaultURL),
	}
	var missing []error
	if cfg.edgeSecret == "" {
		missing = append(missing, errors.New("EDGE_SECRET is empty"))
	}
	if cfg.project == "" {
		missing = append(missing, errors.New("BQ_PROJECT is empty"))
	}
	return cfg, errors.Join(missing...)
}

func or(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func run(cfg config, log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	writer, err := bq.New(context.WithoutCancel(ctx), cfg.project, cfg.dataset)
	if err != nil {
		return err
	}
	defer writer.Close()

	stats := receive.NewStats()
	statsCtx, stopStats := context.WithCancel(context.WithoutCancel(ctx))
	statsDone := make(chan struct{})
	go func() {
		defer close(statsDone)
		stats.Log(statsCtx, log, time.Minute)
	}()
	defer func() {
		stopStats()
		<-statsDone
	}()

	handler := receive.New(receive.Config{
		EdgeSecret: cfg.edgeSecret,
		Formats: format.NewCache(format.HTTPFetcher{
			URL:    cfg.formatURL,
			Client: &http.Client{Timeout: 15 * time.Second},
		}, time.Now),
		Writer:  writer,
		Limiter: ratelimit.New(reportsAnHour, time.Hour, installs, time.Now),
		Ceiling: ratelimit.NewCeiling(reportsAMinute, time.Minute, time.Now),
		Budget: ratelimit.NewBudget(time.Now,
			ratelimit.Window{Bytes: bytesAMinute, Per: time.Minute},
			ratelimit.Window{Bytes: bytesADay, Per: 24 * time.Hour},
		),
		Stats: stats,
		Now:   time.Now,
	})
	srv := &http.Server{
		Addr:              ":" + cfg.port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      40 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          stdlog.New(io.Discard, "", 0),
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.ListenAndServe() }()
	log.Info("listening", "port", cfg.port, "dataset", cfg.dataset)

	select {
	case err := <-serveErr:
		return fmt.Errorf("serving: %w", err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutting down: %w", err)
	}
	return nil
}
