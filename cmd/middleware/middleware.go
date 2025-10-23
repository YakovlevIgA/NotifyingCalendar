package middleware

import (
	"time"

	"github.com/gofiber/fiber/v2"
)

type LogEntry struct {
	Method    string
	Path      string
	Status    int
	Latency   int64
	IP        string
	Timestamp time.Time
}

func RequestLogger(logCh chan<- LogEntry) fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()

		entry := LogEntry{
			Method:    c.Method(),
			Path:      c.Path(),
			Status:    c.Response().StatusCode(),
			Latency:   time.Since(start).Milliseconds(),
			IP:        c.IP(),
			Timestamp: time.Now(),
		}

		select {
		case logCh <- entry:
		default:

		}

		return err
	}
}
