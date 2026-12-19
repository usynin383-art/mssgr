package logger

import (
	"log/slog"
	"os"
)

func New(env string) *slog.Logger {
	var level slog.Level

	switch env {
	case "local":
		level = slog.LevelDebug
	default:
		level = slog.LevelInfo
	}
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: level,
	})

	return slog.New(handler)
}
