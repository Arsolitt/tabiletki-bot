package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/mymmrac/telego"
	"github.com/mymmrac/telego/telegoapi"
	"github.com/mymmrac/telego/telegohandler"

	"github.com/Arsolitt/tabiletki_bot/internal/bot"
	"github.com/Arsolitt/tabiletki_bot/internal/config"
	"github.com/Arsolitt/tabiletki_bot/internal/domain"
	"github.com/Arsolitt/tabiletki_bot/internal/messages"
	"github.com/Arsolitt/tabiletki_bot/internal/ops"
	"github.com/Arsolitt/tabiletki_bot/internal/scheduler"
	"github.com/Arsolitt/tabiletki_bot/internal/sender"
	"github.com/Arsolitt/tabiletki_bot/internal/storage"
)

const (
	defaultBackupInterval = 24 * time.Hour
	handlerStopTimeout    = 10 * time.Second
	telegramHTTPTimeout   = 60 * time.Second
	tickAgeFactor         = 3
	serviceCount          = 3

	updatesLimit = 100
	updatesWait  = 30
)

type Options struct {
	Scheduler      scheduler.Options
	senderOptions  sender.Options
	BackupInterval time.Duration
}

type App struct {
	store       *storage.Store
	telegram    *telego.Bot
	sender      *sender.Sender
	scheduler   *scheduler.Scheduler
	bot         *bot.Bot
	health      *ops.HealthServer
	backup      *ops.BackupRunner
	logger      *slog.Logger
	pollerReady atomic.Bool
}

func New(ctx context.Context, cfg config.Config, logger *slog.Logger, opts Options) (*App, error) {
	if logger == nil {
		logger = slog.Default()
	}

	store, err := storage.Open(ctx, cfg.DBPath)
	if err != nil {
		return nil, fmt.Errorf("open storage: %w", err)
	}

	telegram, err := newTelegramBot(cfg)
	if err != nil {
		_ = store.Close()

		return nil, fmt.Errorf("create telegram bot: %w", err)
	}

	if err := checkToken(ctx, telegram, logger); err != nil {
		_ = store.Close()

		return nil, err
	}

	schedOpts := opts.Scheduler
	if schedOpts.TickInterval <= 0 {
		schedOpts.TickInterval = cfg.SchedulerTick
	}

	now := clockOr(schedOpts.Clock)
	snd := newSender(store, telegram, opts.senderOptions, now, logger)
	sched := scheduler.New(store, snd, schedOpts, logger)

	app := &App{
		store:     store,
		telegram:  telegram,
		sender:    snd,
		scheduler: sched,
		logger:    logger,
	}

	app.bot = bot.New(bot.Deps{
		Bot:     telegram,
		Store:   store,
		Sender:  snd,
		Logger:  logger,
		Trigger: sched.Trigger,
	})
	app.bot.Mount(app.bot.MedRoutes())
	app.bot.Mount(app.bot.ReminderRoutes())

	app.health = ops.NewHealthServer(cfg.HTTPAddr, ops.HealthDeps{
		PingDB:      store.Ping,
		LastTickAt:  sched.LastTickAt,
		PollerReady: app.pollerReady.Load,
		Clock:       opts.Scheduler.Clock,
		MaxTickAge:  tickAgeFactor * cfg.SchedulerTick,
	}, logger)

	backup, err := ops.NewBackupRunner(backupInterval(opts.BackupInterval), func(ctx context.Context) error {
		_, snapshotErr := store.Snapshot(ctx, cfg.BackupDir, cfg.BackupKeep)

		return snapshotErr
	}, logger)
	if err != nil {
		_ = store.Close()

		return nil, fmt.Errorf("create backup runner: %w", err)
	}
	app.backup = backup

	return app, nil
}

func (a *App) Run(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	updates, err := a.telegram.UpdatesViaLongPolling(runCtx, updatesParams())
	if err != nil {
		_ = a.store.Close()

		return fmt.Errorf("start long polling: %w", err)
	}

	handler, err := a.bot.Handler(updates)
	if err != nil {
		cancel()
		_ = a.store.Close()

		return fmt.Errorf("create update handler: %w", err)
	}

	handlerErr := make(chan error, 1)
	go func() {
		handlerErr <- handler.Start()
	}()

	if err := a.sender.SetCommands(runCtx, messages.Commands()); err != nil {
		a.logger.WarnContext(runCtx, "set bot commands failed", "error", err)
	}
	a.pollerReady.Store(true)

	servicesErr := make(chan error, 1)
	go func() {
		servicesErr <- a.runServices(runCtx)
	}()

	var result error

	select {
	case err := <-handlerErr:
		result = err
		handlerErr = nil
	case err := <-servicesErr:
		result = err
		servicesErr = nil
	}
	cancel()

	if err := stopHandler(handler); err != nil {
		result = firstErr(result, fmt.Errorf("stop update handler: %w", err))
	}

	if handlerErr != nil {
		result = firstErr(result, <-handlerErr)
	}

	if servicesErr != nil {
		result = firstErr(result, <-servicesErr)
	}

	if err := a.store.Close(); err != nil {
		result = firstErr(result, fmt.Errorf("close storage: %w", err))
	}

	if ctx.Err() != nil {
		return nil
	}

	return result
}

func (a *App) HealthAddr() string {
	return a.health.Addr()
}

func (a *App) runServices(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	errs := make(chan error, serviceCount)

	go func() {
		errs <- a.health.Run(ctx)
	}()
	go func() {
		errs <- a.scheduler.Run(ctx)
	}()
	go func() {
		errs <- a.backup.Run(ctx)
	}()

	var first error

	for range serviceCount {
		if err := <-errs; err != nil && first == nil {
			first = err
			cancel()
		}
	}

	return first
}

func newTelegramBot(cfg config.Config) (*telego.Bot, error) {
	options := []telego.BotOption{
		telego.WithDiscardLogger(),
		telego.WithHTTPClient(&http.Client{Timeout: telegramHTTPTimeout}),
	}
	if cfg.TelegramAPIURL != "" {
		options = append(options, telego.WithAPIServer(cfg.TelegramAPIURL))
	}

	return telego.NewBot(cfg.BotToken, options...)
}

func checkToken(ctx context.Context, telegram *telego.Bot, logger *slog.Logger) error {
	me, err := telegram.GetMe(ctx)
	if err == nil {
		logger.InfoContext(ctx, "telegram bot authorized", "username", me.Username)

		return nil
	}

	var apiErr *telegoapi.Error
	if errors.As(err, &apiErr) && apiErr.ErrorCode == http.StatusUnauthorized {
		return fmt.Errorf("telegram rejected the bot token: %w", err)
	}

	logger.WarnContext(ctx, "telegram token check failed", "error", err)

	return nil
}

func newSender(
	store *storage.Store,
	telegram *telego.Bot,
	opts sender.Options,
	now func() time.Time,
	logger *slog.Logger,
) *sender.Sender {
	opts.OnBlocked = func(ctx context.Context, chatID int64) {
		if err := store.SetUserDeliveryStatus(ctx, chatID, domain.DeliveryBlocked, now()); err != nil {
			logger.ErrorContext(ctx, "mark chat blocked failed", "chat_id", chatID, "error", err)
		}
	}

	return sender.New(telegram, opts, logger)
}

func updatesParams() *telego.GetUpdatesParams {
	return &telego.GetUpdatesParams{
		Limit:   updatesLimit,
		Timeout: updatesWait,
		AllowedUpdates: []string{
			telego.MessageUpdates,
			telego.CallbackQueryUpdates,
		},
	}
}

func stopHandler(handler *telegohandler.BotHandler) error {
	stopCtx, cancel := context.WithTimeout(context.Background(), handlerStopTimeout)
	defer cancel()

	return handler.StopWithContext(stopCtx)
}

func backupInterval(value time.Duration) time.Duration {
	if value <= 0 {
		return defaultBackupInterval
	}

	return value
}

func clockOr(clock func() time.Time) func() time.Time {
	if clock == nil {
		return time.Now
	}

	return clock
}

func firstErr(current, next error) error {
	if current != nil {
		return current
	}

	return next
}
