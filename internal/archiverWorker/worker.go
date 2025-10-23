package archiverWorker

import (
	"context"
	"time"

	"third/internal/logger"
	"third/internal/repo"
)

type Archiver struct {
	repo repo.Repository
	log  *logger.AsyncLogger
	quit chan struct{}
}

func NewArchiver(r repo.Repository, log *logger.AsyncLogger) *Archiver {
	return &Archiver{
		repo: r,
		log:  log,
		quit: make(chan struct{}),
	}
}

func (a *Archiver) Start(interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		a.log.Infow("🕒 Archiver worker started", "interval", interval)

		for {
			select {
			case <-ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				if err := a.archivePastEvents(ctx); err != nil {
					a.log.Errorw("archiver worker failed", "error", err)
				}
				cancel()
			case <-a.quit:
				a.log.Infow("🛑 Archiver worker stopped")
				return
			}
		}
	}()
}

func (a *Archiver) Stop() {
	close(a.quit)
}

func (a *Archiver) archivePastEvents(ctx context.Context) error {
	archivedCount, err := a.repo.ArchivePastEvents(ctx)
	if err != nil {
		return err
	}

	if archivedCount > 0 {
		a.log.Infow("📦 Archived past events successfully", "count", archivedCount)
	} else {
		a.log.Infow("no past events to archive")
	}

	return nil
}
