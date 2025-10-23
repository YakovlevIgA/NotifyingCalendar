package main

import (
	"context"
	"fmt"
	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"
	"github.com/pkg/errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"third/cmd/middleware"
	"third/internal/archiverWorker"
	"third/internal/consumerWorker"
	"third/internal/rabbit"
	"time"

	"third/internal/api"
	"third/internal/configs"
	"third/internal/logger"
	"third/internal/repo"
	"third/internal/service"
)

func main() {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("Recovered from panic:", r)
		}
	}()

	if err := godotenv.Load(".env"); err != nil {
		log.Println("⚠️  Файл .env не найден — используется системное окружение")
	}

	var cfg configs.AppConfig
	if err := envconfig.Process("", &cfg); err != nil {
		log.Fatal(errors.Wrap(err, "failed to load configuration"))
	}

	baseLogger, err := logger.NewLogger(cfg.LogLevel)
	if err != nil {
		log.Fatal(errors.Wrap(err, "error initializing zap logger"))
	}
	time.Sleep(time.Second * 2)
	baseLogger.Infow("Logger initialized successfully")
	logCh := make(chan middleware.LogEntry, 1000)

	asyncLogger := logger.NewAsyncLogger(baseLogger, 1000)
	asyncLogger.Infow("Async logger initialized successfully")

	defer asyncLogger.Close()

	repository, err := repo.NewRepository(context.Background(), cfg.PostgreSQL, baseLogger)
	if err != nil {
		baseLogger.Errorw("failed to initialize repository", "error", err)
		_ = baseLogger.Sync()

	}

	rabbitClient, err := rabbit.New(
		cfg.RabbitMQ.URL,
		cfg.RabbitMQ.Exchange,
		cfg.RabbitMQ.Queue,
		asyncLogger,
	)
	if err != nil {
		baseLogger.Fatalw("failed to initialize RabbitMQ client", "error", err)
	}
	defer rabbitClient.Close()

	asyncLogger.Infow("RabbitMQ client initialized successfully")

	serviceInstance := service.NewService(repository, asyncLogger, rabbitClient)

	app := api.NewRouters(&api.Routers{Service: serviceInstance}, logCh, asyncLogger)

	go func() {
		baseLogger.Infow("Starting server", "address", cfg.Rest.ListenAddress)
		if err := app.Listen(cfg.Rest.ListenAddress); err != nil {
			baseLogger.Errorw("failed to start server", "error", err)
		}
	}()
	reminderWorker := consumerWorker.NewReader(rabbitClient, repository, asyncLogger)

	reminderWorker.Start(context.Background())
	baseLogger.Infow("Reminder worker started")
	archiver := archiverWorker.NewArchiver(repository, asyncLogger)
	archiver.Start(2 * time.Minute) // (для отладки установлено 2 * time.Minute)
	baseLogger.Infow("Archiver worker started")

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	baseLogger.Infow("Shutting down gracefully...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reminderWorker.Stop()
	baseLogger.Infow("Reminder worker stopped")
	archiver.Stop()
	baseLogger.Infow("Archiver worker stopped")
	if err := app.ShutdownWithContext(ctx); err != nil {
		baseLogger.Errorw("Error shutting down Fiber", "error", err)
	}

	baseLogger.Infow("Attempting to rollback migrations...")
	if err := repo.RollbackMigrations(repository, baseLogger); err != nil {
		baseLogger.Errorw("Failed to rollback migrations", "error", err)
	} else {
		baseLogger.Infow("Migrations successfully rolled back")
	}

	baseLogger.Infow("Server stopped successfully")
}
