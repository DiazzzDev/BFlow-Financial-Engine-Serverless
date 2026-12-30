package logging

import (
	"io"
	"log/slog"
	"os"
)

// New returns the JSON logger configured by LOG_LEVEL.
func New() *slog.Logger {
	return slog.New(slog.NewJSONHandler(output(), &slog.HandlerOptions{Level: level()}))
}

func output() io.Writer {
	return os.Stderr
}

func level() slog.Level {
	switch os.Getenv("LOG_LEVEL") {
	case "DEBUG":
		return slog.LevelDebug
	case "WARN":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
