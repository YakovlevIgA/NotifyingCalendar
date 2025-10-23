package api

import (
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"third/cmd/middleware"
	"third/internal/logger"
	"third/internal/service"
)

type Routers struct {
	Service service.Service
}

func NewRouters(r *Routers, logCh chan middleware.LogEntry, asyncLogger *logger.AsyncLogger) *fiber.App {
	app := fiber.New()

	app.Use(middleware.RequestLogger(logCh))

	go func() {
		for entry := range logCh {
			asyncLogger.Infow("http request",
				"method", entry.Method,
				"path", entry.Path,
				"status", entry.Status,
				"latency_ms", entry.Latency,
				"ip", entry.IP,
				"timestamp", entry.Timestamp,
			)
		}
	}()

	app.Use(cors.New(cors.Config{
		AllowMethods:     "GET, POST, PUT, DELETE",
		AllowHeaders:     "Accept, Authorization, Content-Type, X-CSRF-Token, X-REQUEST-SomeID",
		ExposeHeaders:    "Link",
		AllowCredentials: false,
		MaxAge:           300,
	}))

	apiGroup := app.Group("/v1")

	apiGroup.Post("/events", r.Service.CreateEvent)
	apiGroup.Put("/events/:id", r.Service.UpdateEvent)
	apiGroup.Delete("/events/:id", r.Service.DeleteEvent)
	apiGroup.Get("/eventsForDay/:day", r.Service.GetEventsForDay)
	apiGroup.Get("/eventsForWeek/:week", r.Service.GetEventsForWeek)
	apiGroup.Get("/eventsForMonth/:month", r.Service.GetEventsForMonth)
	apiGroup.Get("/eventsStory", r.Service.GetEventsStory)

	return app
}
