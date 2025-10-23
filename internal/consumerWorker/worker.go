package consumerWorker

import (
	"context"
	"os"

	"third/internal/dto"
	"third/internal/logger"
	"third/internal/mailer"
	"third/internal/rabbit"
	"third/internal/repo"
)

type Reader struct {
	RMQ    *rabbit.Client
	repo   repo.Repository
	done   chan struct{}
	cancel context.CancelFunc
	log    *logger.AsyncLogger
}

func NewReader(rmq *rabbit.Client, repo repo.Repository, log *logger.AsyncLogger) *Reader {
	return &Reader{
		RMQ:  rmq,
		repo: repo,
		done: make(chan struct{}),
		log:  log,
	}
}

func (r *Reader) Start(ctx context.Context) {
	cctx, cancel := context.WithCancel(ctx)
	r.cancel = cancel

	r.log.Infow("RabbitMQ Reminder Reader started")

	go func() {
		defer close(r.done)

		handler := func(msg dto.ReminderMessage) error {
			r.log.Infow("Received reminder message", "event_id", msg.EventID, "start_time", msg.StartTime)

			event, err := r.repo.GetEventByID(ctx, int64(msg.EventID))
			if err != nil {
				r.log.Errorw("failed to get event from DB", "event_id", msg.EventID, "error", err)
				return nil // не фейлим воркер
			}

			if event == nil {
				r.log.Infow("event not found in DB, skipping", "event_id", msg.EventID)
				return nil
			}

			// проверяем, совпадает ли время
			if !event.StartTime.Equal(msg.StartTime) {
				r.log.Infow("event start_time differs, skipping", "event_id", msg.EventID, "db_time", event.StartTime, "msg_time", msg.StartTime)
				return nil
			}

			recipient := os.Getenv("USER_EMAIL")
			if err := mailer.SendEventReminderEmail(r.log, event, recipient); err != nil {
				r.log.Errorw("failed to send reminder email", "event_id", msg.EventID, "error", err)
			}

			return nil
		}

		if err := r.RMQ.ConsumeReminders(handler); err != nil {
			r.log.Errorw("failed to start consuming reminders", "error", err)
			return
		}

		<-cctx.Done()
		r.log.Infow("RabbitMQ Reminder Reader stopped by context")
	}()
}

func (r *Reader) Stop() {
	if r.cancel != nil {
		r.cancel()
		<-r.done
	}
}
