package repo

import (
	"context"
	"fmt"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pkg/errors"
	"go.uber.org/zap"
	"net/url"
	"third/internal/configs"
	"third/internal/models"
	"time"
)

type Repository interface {
	CreateEvent(ctx context.Context, event *models.Event) error
	UpdateEvent(ctx context.Context, id int64, event *models.Event) error
	DeleteEvent(ctx context.Context, id int64) error
	GetEventsForDay(ctx context.Context, day time.Time) ([]models.Event, error)
	GetEventsForWeek(ctx context.Context, weekStart time.Time) ([]models.Event, error)
	GetEventsForMonth(ctx context.Context, monthStart time.Time) ([]models.Event, error)
	GetEventByID(ctx context.Context, eventID int64) (*models.Event, error)
	GetEventsStory(ctx context.Context) ([]models.ArchivedEvent, error)
	ArchivePastEvents(ctx context.Context) (int64, error)
}

type repository struct {
	pool   *pgxpool.Pool
	logger *zap.SugaredLogger
}

func runMigrations(pool *pgxpool.Pool, logger *zap.SugaredLogger) error {
	config := pool.Config().ConnConfig

	migrateConnURL := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
		url.PathEscape(config.User),
		url.PathEscape(config.Password),
		config.Host,
		config.Port,
		config.Database)

	m, err := migrate.New(
		"file://migrations/postgres",
		migrateConnURL)
	if err != nil {
		return fmt.Errorf("failed to initialize migrator: %w", err)
	}

	defer func() {
		srcErr, dbErr := m.Close()
		if srcErr != nil {
			logger.Warnf("failed to close migration source: %v", srcErr)
		}
		if dbErr != nil {
			logger.Warnf("failed to close migration database: %v", dbErr)
		}
	}()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("failed to apply migrations: %w", err)
	}

	version, dirty, err := m.Version()
	if err != nil && !errors.Is(err, migrate.ErrNilVersion) {
		return fmt.Errorf("failed to get migration version: %w", err)
	}

	logger.Infof("Database migrations applied. Current version: %d (dirty: %v)", version, dirty)
	return nil
}

func RollbackMigrations(repo Repository, logger *zap.SugaredLogger) error {
	r, ok := repo.(*repository)
	if !ok {
		return fmt.Errorf("repository is not of expected type *repository")
	}

	pool := r.pool
	config := pool.Config().ConnConfig

	migrateConnURL := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
		url.PathEscape(config.User),
		url.PathEscape(config.Password),
		config.Host,
		config.Port,
		config.Database)

	m, err := migrate.New(
		"file://migrations/postgres",
		migrateConnURL)
	if err != nil {
		return fmt.Errorf("failed to initialize migrator: %w", err)
	}

	defer func() {
		srcErr, dbErr := m.Close()
		if srcErr != nil {
			logger.Warnf("failed to close migration source: %v", srcErr)
		}
		if dbErr != nil {
			logger.Warnf("failed to close migration database: %v", dbErr)
		}
	}()

	if err := m.Down(); err != nil {
		if errors.Is(err, migrate.ErrNoChange) {
			logger.Info("No migrations to rollback")
			return nil
		}
		return fmt.Errorf("failed to rollback migrations: %w", err)
	}

	logger.Info("Migrations rolled back successfully")
	return nil
}

func NewRepository(ctx context.Context, cfg configs.PostgreSQL, logger *zap.SugaredLogger) (Repository, error) {
	connString := fmt.Sprintf(
		`user=%s password=%s host=%s port=%d dbname=%s sslmode=%s 
        pool_max_conns=%d pool_max_conn_lifetime=%s pool_max_conn_idle_time=%s`,
		cfg.User,
		cfg.Password,
		cfg.Host,
		cfg.Port,
		cfg.Name,
		cfg.SSLMode,
		cfg.PoolMaxConns,
		cfg.PoolMaxConnLifetime.String(),
		cfg.PoolMaxConnIdleTime.String(),
	)

	config, err := pgxpool.ParseConfig(connString)
	if err != nil {
		return nil, errors.Wrap(err, "failed to parse PostgreSQL config")
	}
	config.ConnConfig.ConnectTimeout = 5 * time.Second
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeCacheDescribe

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create PostgreSQL connection pool")
	}

	connCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := pool.Ping(connCtx); err != nil {
		return nil, errors.Wrap(err, "failed to ping database")
	}

	if err := runMigrations(pool, logger); err != nil {
		return nil, errors.Wrap(err, "failed to apply migrations")
	}

	logger.Infof("Successfully connected to PostgreSQL at %s:%d", cfg.Host, cfg.Port)

	return &repository{
		pool:   pool,
		logger: logger,
	}, nil
}

func (r *repository) CreateEvent(ctx context.Context, event *models.Event) error {
	query := `
		INSERT INTO events (title, description, start_time, end_time, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`

	row := r.pool.QueryRow(ctx, query,
		event.Title,
		event.Description,
		event.StartTime,
		event.EndTime,
		event.CreatedAt,
		event.UpdatedAt,
	)

	var id int64
	if err := row.Scan(&id); err != nil {
		return err
	}

	event.ID = int(id)
	return nil
}

func (r *repository) UpdateEvent(ctx context.Context, id int64, event *models.Event) error {
	query := `
		UPDATE events
		SET title = $1, description = $2, start_time = $3, end_time = $4, updated_at = $5
		WHERE id = $6
	`
	cmdTag, err := r.pool.Exec(ctx, query,
		event.Title,
		event.Description,
		event.StartTime,
		event.EndTime,
		event.UpdatedAt,
		id,
	)
	if err != nil {
		return err
	}
	if cmdTag.RowsAffected() == 0 {
		return fmt.Errorf("event with id %d not found", id)
	}
	event.ID = int(id)
	return nil
}

func (r *repository) DeleteEvent(ctx context.Context, id int64) error {
	query := `DELETE FROM events WHERE id = $1`
	cmdTag, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return err
	}
	if cmdTag.RowsAffected() == 0 {
		return fmt.Errorf("event with id %d not found", id)
	}
	return nil
}

func (r *repository) GetEventsForDay(ctx context.Context, day time.Time) ([]models.Event, error) {
	start := day.Truncate(24 * time.Hour)
	end := start.Add(24*time.Hour - time.Nanosecond)

	query := `SELECT id, title, description, start_time, end_time, created_at, updated_at
			  FROM events
			  WHERE start_time >= $1 AND start_time <= $2
			  ORDER BY start_time`
	rows, err := r.pool.Query(ctx, query, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []models.Event
	for rows.Next() {
		var e models.Event
		if err := rows.Scan(&e.ID, &e.Title, &e.Description, &e.StartTime, &e.EndTime, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}

func (r *repository) GetEventsForWeek(ctx context.Context, weekStart time.Time) ([]models.Event, error) {
	start := weekStart.Truncate(24 * time.Hour)
	end := start.AddDate(0, 0, 7).Add(-time.Nanosecond)

	query := `SELECT id, title, description, start_time, end_time, created_at, updated_at
			  FROM events
			  WHERE start_time >= $1 AND start_time <= $2
			  ORDER BY start_time`
	rows, err := r.pool.Query(ctx, query, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []models.Event
	for rows.Next() {
		var e models.Event
		if err := rows.Scan(&e.ID, &e.Title, &e.Description, &e.StartTime, &e.EndTime, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}

func (r *repository) GetEventsForMonth(ctx context.Context, monthStart time.Time) ([]models.Event, error) {
	start := time.Date(monthStart.Year(), monthStart.Month(), 1, 0, 0, 0, 0, monthStart.Location())
	end := start.AddDate(0, 1, 0).Add(-time.Nanosecond)

	query := `SELECT id, title, description, start_time, end_time, created_at, updated_at
			  FROM events
			  WHERE start_time >= $1 AND start_time <= $2
			  ORDER BY start_time`
	rows, err := r.pool.Query(ctx, query, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []models.Event
	for rows.Next() {
		var e models.Event
		if err := rows.Scan(&e.ID, &e.Title, &e.Description, &e.StartTime, &e.EndTime, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}

func (r *repository) GetEventByID(ctx context.Context, eventID int64) (*models.Event, error) {
	var event models.Event
	query := `
		SELECT id, title, description, start_time, end_time, created_at, updated_at
		FROM events
		WHERE id = $1
	`

	row := r.pool.QueryRow(ctx, query, eventID)
	err := row.Scan(
		&event.ID,
		&event.Title,
		&event.Description,
		&event.StartTime,
		&event.EndTime,
		&event.CreatedAt,
		&event.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	return &event, nil
}

func (r *repository) GetEventsStory(ctx context.Context) ([]models.ArchivedEvent, error) {
	query := `
		SELECT id, title, description, start_time, end_time, created_at, updated_at, archived_at
		FROM archived_events
		ORDER BY start_time DESC
	`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []models.ArchivedEvent
	for rows.Next() {
		var e models.ArchivedEvent
		if err := rows.Scan(
			&e.ID, &e.Title, &e.Description,
			&e.StartTime, &e.EndTime,
			&e.CreatedAt, &e.UpdatedAt, &e.ArchivedAt,
		); err != nil {
			return nil, err
		}
		events = append(events, e)
	}

	return events, nil
}

func (r *repository) ArchivePastEvents(ctx context.Context) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	insertQuery := `
		INSERT INTO archived_events (title, description, start_time, end_time, created_at, updated_at)
		SELECT title, description, start_time, end_time, created_at, updated_at
		FROM events
		WHERE end_time < NOW()
		RETURNING id
	`

	rows, err := tx.Query(ctx, insertQuery)
	if err != nil {
		return 0, fmt.Errorf("failed to insert into archived_events: %w", err)
	}
	defer rows.Close()

	var archivedCount int64
	for rows.Next() {
		archivedCount++
	}

	deleteQuery := `DELETE FROM events WHERE end_time < NOW()`
	_, err = tx.Exec(ctx, deleteQuery)
	if err != nil {
		return 0, fmt.Errorf("failed to delete archived events from events: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("failed to commit archive transaction: %w", err)
	}

	if archivedCount == 0 {
		r.logger.Info("No past events to archive")
	}

	return archivedCount, nil
}
