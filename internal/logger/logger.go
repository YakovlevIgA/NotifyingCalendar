package logger

import (
	"fmt"
	"github.com/pkg/errors"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type AsyncLogger struct {
	log   *zap.SugaredLogger
	queue chan func(*zap.SugaredLogger)
}
type Logger interface {
	Infow(msg string, keysAndValues ...any)
	Errorw(msg string, keysAndValues ...any)
	Close()
}

func NewAsyncLogger(base *zap.SugaredLogger, bufferSize int) *AsyncLogger {
	al := &AsyncLogger{
		log:   base,
		queue: make(chan func(*zap.SugaredLogger), bufferSize),
	}

	go func() {
		for fn := range al.queue {
			func() {
				defer func() {
					if r := recover(); r != nil {
						fmt.Println("Recovered panic in async logger:", r)
					}
				}()
				fn(base)
			}()
		}
	}()

	return al
}

func (a *AsyncLogger) Infow(msg string, keysAndValues ...any) {
	select {
	case a.queue <- func(l *zap.SugaredLogger) { l.Infow(msg, keysAndValues...) }:
	default:

	}
}

func (a *AsyncLogger) Errorw(msg string, keysAndValues ...any) {
	select {
	case a.queue <- func(l *zap.SugaredLogger) { l.Errorw(msg, keysAndValues...) }:
	default:
	}
}

func (a *AsyncLogger) Close() {
	close(a.queue)
}
func NewLogger(level string) (*zap.SugaredLogger, error) {
	var zapLevel zapcore.Level
	if err := zapLevel.UnmarshalText([]byte(level)); err != nil {
		return nil, errors.Wrapf(err, "invalid log level: %s", level)
	}

	cfg := zap.Config{
		Level:            zap.NewAtomicLevelAt(zapLevel),
		Encoding:         "console",
		OutputPaths:      []string{"stdout"},
		ErrorOutputPaths: []string{"stderr"},
		EncoderConfig: zapcore.EncoderConfig{
			TimeKey:        "timestamp",
			MessageKey:     "message",
			LevelKey:       "level",
			NameKey:        "logger",
			CallerKey:      "caller",
			StacktraceKey:  "stacktrace",
			EncodeLevel:    zapcore.LowercaseLevelEncoder,
			EncodeTime:     zapcore.RFC3339TimeEncoder,
			EncodeDuration: zapcore.MillisDurationEncoder,
		},
		DisableStacktrace: true,
	}

	l, err := cfg.Build()
	if err != nil {
		return nil, errors.Wrap(err, "failed to build zap logger")
	}

	return l.Sugar(), nil
}
