package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	// Embed the time zone database: the runtime image ships none.
	_ "time/tzdata"

	"github.com/Arsolitt/tabiletki_bot/internal/config"
	"github.com/Arsolitt/tabiletki_bot/internal/ops"
)

func main() {
	if err := run(); err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("application failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger, err := ops.NewLogger(os.Stdout, cfg.LogLevel)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app, err := New(ctx, cfg, logger, Options{})
	if err != nil {
		return err
	}

	return app.Run(ctx)
}
