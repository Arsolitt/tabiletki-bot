package config

import (
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/ilyakaznacheev/cleanenv"
	"github.com/joho/godotenv"
)

const redactedToken = "[REDACTED]"

type Config struct {
	BotToken       string        `env:"BOT_TOKEN"        validate:"required"`
	TelegramAPIURL string        `env:"TELEGRAM_API_URL" validate:"omitempty,url"               env-default:""`
	DBPath         string        `env:"DB_PATH"          validate:"required"                    env-default:"/data/tabiletki-bot.db"`
	BackupDir      string        `env:"BACKUP_DIR"       validate:"required"                    env-default:"/data/backups"`
	HTTPAddr       string        `env:"HTTP_ADDR"        validate:"required"                    env-default:":8080"`
	LogLevel       string        `env:"LOG_LEVEL"        validate:"oneof=debug info warn error" env-default:"info"`
	SchedulerTick  time.Duration `env:"SCHEDULER_TICK"   validate:"gt=0"                        env-default:"30s"`
	BackupKeep     int           `env:"BACKUP_KEEP"      validate:"gte=1"                       env-default:"3"`
}

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}

	return ReadEnv()
}

func ReadEnv() (Config, error) {
	var cfg Config
	if err := cleanenv.ReadEnv(&cfg); err != nil {
		return Config{}, err
	}

	if err := validator.New().Struct(cfg); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("bot_token", redactedToken),
		slog.String("telegram_api_url", c.TelegramAPIURL),
		slog.String("db_path", c.DBPath),
		slog.String("backup_dir", c.BackupDir),
		slog.String("http_addr", c.HTTPAddr),
		slog.String("log_level", c.LogLevel),
		slog.Duration("scheduler_tick", c.SchedulerTick),
		slog.Int("backup_keep", c.BackupKeep),
	)
}
