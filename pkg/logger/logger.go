package logger

import (
	"io"
	"os"
	"strings"

	"github.com/rs/zerolog"
)

type Logger struct {
	base zerolog.Logger
}

func New(level string) *Logger {
	parsed := zerolog.InfoLevel
	if value, err := zerolog.ParseLevel(strings.ToLower(level)); err == nil {
		parsed = value
	}
	zerolog.SetGlobalLevel(parsed)
	base := zerolog.New(os.Stdout).With().Timestamp().Logger()
	return &Logger{base: base}
}

func (l *Logger) With() zerolog.Context {
	return l.base.With()
}

func (l *Logger) Output(w io.Writer) *Logger {
	return &Logger{base: l.base.Output(w)}
}

func (l *Logger) Logger() zerolog.Logger {
	return l.base
}
