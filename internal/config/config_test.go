package config

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"
)

func TestReadEnvAppliesDefaults(t *testing.T) {
	isolateEnv(t)
	t.Setenv("BOT_TOKEN", "defaults-token")

	cfg, err := ReadEnv()
	if err != nil {
		t.Fatalf("ReadEnv() error = %v", err)
	}

	want := Config{
		BotToken:       "defaults-token",
		TelegramAPIURL: "",
		DBPath:         "/data/tabiletki-bot.db",
		BackupDir:      "/data/backups",
		HTTPAddr:       ":8080",
		LogLevel:       "info",
		SchedulerTick:  30 * time.Second,
		BackupKeep:     3,
	}
	if cfg != want {
		t.Fatalf("ReadEnv() = %+v, want %+v", cfg, want)
	}
}

func TestReadEnvReadsOverrides(t *testing.T) {
	isolateEnv(t)
	t.Setenv("BOT_TOKEN", "override-token")
	t.Setenv("TELEGRAM_API_URL", "https://api.telegram.test/bot")
	t.Setenv("SCHEDULER_TICK", "10s")
	t.Setenv("BACKUP_KEEP", "5")
	t.Setenv("LOG_LEVEL", "debug")

	cfg, err := ReadEnv()
	if err != nil {
		t.Fatalf("ReadEnv() error = %v", err)
	}

	want := Config{
		BotToken:       "override-token",
		TelegramAPIURL: "https://api.telegram.test/bot",
		DBPath:         "/data/tabiletki-bot.db",
		BackupDir:      "/data/backups",
		HTTPAddr:       ":8080",
		LogLevel:       "debug",
		SchedulerTick:  10 * time.Second,
		BackupKeep:     5,
	}
	if cfg != want {
		t.Fatalf("ReadEnv() = %+v, want %+v", cfg, want)
	}
}

func TestReadEnvRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		envs  map[string]string
		name  string
		field string
		tag   string
	}{
		{
			name:  "missing token",
			envs:  map[string]string{},
			field: "BotToken",
			tag:   "required",
		},
		{
			name:  "unknown log level",
			envs:  map[string]string{"BOT_TOKEN": "invalid-token", "LOG_LEVEL": "verbose"},
			field: "LogLevel",
			tag:   "oneof",
		},
		{
			name:  "zero backup retention",
			envs:  map[string]string{"BOT_TOKEN": "invalid-token", "BACKUP_KEEP": "0"},
			field: "BackupKeep",
			tag:   "gte",
		},
		{
			name:  "zero scheduler tick",
			envs:  map[string]string{"BOT_TOKEN": "invalid-token", "SCHEDULER_TICK": "0s"},
			field: "SchedulerTick",
			tag:   "gt",
		},
		{
			name:  "malformed api url",
			envs:  map[string]string{"BOT_TOKEN": "invalid-token", "TELEGRAM_API_URL": "notaurl"},
			field: "TelegramAPIURL",
			tag:   "url",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateEnv(t)
			for key, value := range tt.envs {
				t.Setenv(key, value)
			}

			cfg, err := ReadEnv()
			if err == nil {
				t.Fatalf("ReadEnv() = %+v, want validation error", cfg)
			}
			if cfg != (Config{}) {
				t.Fatalf("ReadEnv() = %+v, want a zero config on error", cfg)
			}

			var validationErrs validator.ValidationErrors
			if !errors.As(err, &validationErrs) {
				t.Fatalf("ReadEnv() error = %v, want validator.ValidationErrors", err)
			}
			if len(validationErrs) != 1 {
				t.Fatalf("ReadEnv() validation errors = %v, want exactly one", validationErrs)
			}
			if got := validationErrs[0].Field(); got != tt.field {
				t.Fatalf("validation field = %q, want %q", got, tt.field)
			}
			if got := validationErrs[0].Tag(); got != tt.tag {
				t.Fatalf("validation tag = %q, want %q", got, tt.tag)
			}
		})
	}
}

func TestLoadWithoutDotEnv(t *testing.T) {
	isolateEnv(t)
	t.Chdir(t.TempDir())
	t.Setenv("BOT_TOKEN", "load-token")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.BotToken != "load-token" {
		t.Fatalf("Load().BotToken = %q, want %q", cfg.BotToken, "load-token")
	}
	if cfg.DBPath != "/data/tabiletki-bot.db" {
		t.Fatalf("Load().DBPath = %q, want %q", cfg.DBPath, "/data/tabiletki-bot.db")
	}
}

func TestLoadReadsDotEnv(t *testing.T) {
	isolateEnv(t)
	dir := t.TempDir()
	t.Chdir(dir)
	writeDotEnv(t, dir, "BOT_TOKEN=dotenv-token\nLOG_LEVEL=debug\n")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.BotToken != "dotenv-token" {
		t.Fatalf("Load().BotToken = %q, want %q", cfg.BotToken, "dotenv-token")
	}
	if cfg.LogLevel != "debug" {
		t.Fatalf("Load().LogLevel = %q, want %q", cfg.LogLevel, "debug")
	}
}

func TestLoadRejectsMalformedDotEnv(t *testing.T) {
	isolateEnv(t)
	dir := t.TempDir()
	t.Chdir(dir)
	writeDotEnv(t, dir, "BOT_TOKEN='unterminated\n")

	cfg, err := Load()
	if err == nil {
		t.Fatalf("Load() = %+v, want a parse error", cfg)
	}
	if errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Load() error = %v, want a parse error rather than a missing file", err)
	}
}

func TestLogValueRedactsToken(t *testing.T) {
	cfg := Config{
		BotToken:       "0123456789:secret-bot-token",
		TelegramAPIURL: "https://api.telegram.test/bot",
		DBPath:         "/data/test.db",
		BackupDir:      "/data/test-backups",
		HTTPAddr:       ":9090",
		LogLevel:       "debug",
		SchedulerTick:  15 * time.Second,
		BackupKeep:     2,
	}

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	logger.InfoContext(t.Context(), "startup", slog.Any("config", cfg))

	output := buf.String()
	if strings.Contains(output, cfg.BotToken) {
		t.Fatalf("log output contains the bot token: %s", output)
	}
	if !strings.Contains(output, "[REDACTED]") {
		t.Fatalf("log output lacks the redacted marker: %s", output)
	}
	for _, value := range []string{cfg.TelegramAPIURL, cfg.DBPath, cfg.BackupDir, cfg.HTTPAddr, cfg.LogLevel} {
		if !strings.Contains(output, value) {
			t.Fatalf("log output lacks %q: %s", value, output)
		}
	}
}

func writeDotEnv(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
}

func isolateEnv(t *testing.T) {
	t.Helper()
	for _, name := range configEnvNames() {
		if err := os.Unsetenv(name); err != nil {
			t.Fatalf("unset %s: %v", name, err)
		}
	}
}

func configEnvNames() []string {
	structType := reflect.TypeFor[Config]()
	names := make([]string, 0, structType.NumField())
	for field := range structType.Fields() {
		names = append(names, field.Tag.Get("env"))
	}
	return names
}
