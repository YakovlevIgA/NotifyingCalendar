package service

import (
	"fmt"
	"github.com/gofiber/fiber/v2"
	"third/internal/dto"
	"third/internal/logger"
	"third/internal/models"
	"third/internal/rabbit"
	"third/internal/repo"
	"third/pkg/validator"
	"time"
)

type Service interface {
	CreateEvent(ctx *fiber.Ctx) error
	UpdateEvent(ctx *fiber.Ctx) error
	DeleteEvent(ctx *fiber.Ctx) error
	GetEventsForDay(ctx *fiber.Ctx) error
	GetEventsForWeek(ctx *fiber.Ctx) error
	GetEventsForMonth(ctx *fiber.Ctx) error
	GetEventsStory(ctx *fiber.Ctx) error
}

type service struct {
	repo         repo.Repository
	log          logger.Logger
	rabbitClient rabbit.ClientInterface
}

func NewService(r repo.Repository, asyncLogger logger.Logger, rabbitClient rabbit.ClientInterface) Service {
	return &service{
		repo:         r,
		log:          asyncLogger,
		rabbitClient: rabbitClient,
	}
}

func (s *service) CreateEvent(ctx *fiber.Ctx) error {
	var input dto.EventCreate
	if err := ctx.BodyParser(&input); err != nil {
		s.log.Errorw("failed to parse request body", "error", err)
		return dto.BadResponseError(ctx, dto.FieldBadFormat, "invalid request body")
	}

	if vErr := validator.Validate(ctx.Context(), input); vErr != nil {
		s.log.Errorw("validation failed", "error", vErr.Desc)
		return dto.BadResponseError(ctx, vErr.Code, vErr.Desc)
	}

	event := models.Event{
		Title:       input.Title,
		Description: input.Description,
		StartTime:   input.StartTime,
		EndTime:     input.EndTime,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := s.repo.CreateEvent(ctx.Context(), &event); err != nil {
		s.log.Errorw("failed to save event", "error", err)
		return dto.InternalServerError(ctx)
	}

	if s.rabbitClient != nil {
		msg := dto.ReminderMessage{
			EventID:   event.ID,
			StartTime: event.StartTime,
		}

		delayHour := time.Until(event.StartTime.Add(-3 * time.Minute))
		if delayHour > 0 {
			if err := s.rabbitClient.PublishReminder(ctx.Context(), msg, delayHour); err != nil {
				s.log.Errorw("failed to publish 1-hour reminder", "error", err)
			}
		}

		delay15min := time.Until(event.StartTime.Add(-1 * time.Minute))
		if delay15min > 0 {
			if err := s.rabbitClient.PublishReminder(ctx.Context(), msg, delay15min); err != nil {
				s.log.Errorw("failed to publish 15-min reminder", "error", err)
			}
		}
	}

	return dto.SuccessResponse(ctx, event)
}

func (s *service) UpdateEvent(ctx *fiber.Ctx) error {
	id, err := ctx.ParamsInt("id")
	if err != nil {
		s.log.Errorw("invalid id param", "error", err)
		return dto.BadResponseError(ctx, dto.FieldBadFormat, "invalid id")
	}

	var input dto.EventUpdate
	if err := ctx.BodyParser(&input); err != nil {
		s.log.Errorw("failed to parse request body", "error", err)
		return dto.BadResponseError(ctx, dto.FieldBadFormat, "invalid request body")
	}

	if vErr := validator.Validate(ctx.Context(), input); vErr != nil {
		s.log.Errorw("validation failed", "error", vErr.Desc)
		return dto.BadResponseError(ctx, vErr.Code, vErr.Desc)
	}

	event := models.Event{
		Title:       input.Title,
		Description: input.Description,
		StartTime:   input.StartTime,
		EndTime:     input.EndTime,
		UpdatedAt:   time.Now(),
	}

	if err := s.repo.UpdateEvent(ctx.Context(), int64(id), &event); err != nil {
		s.log.Errorw("failed to update event", "id", id, "error", err)
		return dto.BadResponseError(ctx, dto.FieldIncorrect, "event with this id doesn't exist")
	}

	if s.rabbitClient != nil && !input.StartTime.IsZero() {
		msg := dto.ReminderMessage{
			EventID:   id,
			StartTime: input.StartTime,
		}

		delayHour := time.Until(input.StartTime.Add(-3 * time.Minute))
		if delayHour > 0 {
			if err := s.rabbitClient.PublishReminder(ctx.Context(), msg, delayHour); err != nil {
				s.log.Errorw("failed to publish 1-hour reminder", "error", err)
			}
		}

		delay15min := time.Until(input.StartTime.Add(-1 * time.Minute))
		if delay15min > 0 {
			if err := s.rabbitClient.PublishReminder(ctx.Context(), msg, delay15min); err != nil {
				s.log.Errorw("failed to publish 15-min reminder", "error", err)
			}
		}
	}

	return dto.SuccessResponse(ctx, event)
}

func (s *service) DeleteEvent(ctx *fiber.Ctx) error {
	id, err := ctx.ParamsInt("id")
	if err != nil {
		s.log.Errorw("invalid id param", "error", err)
		return dto.BadResponseError(ctx, dto.FieldBadFormat, "invalid id")
	}

	if err := s.repo.DeleteEvent(ctx.Context(), int64(id)); err != nil {
		s.log.Errorw("failed to delete event", "id", id, "error", err)
		return dto.BadResponseError(ctx, dto.FieldIncorrect, "event with this id doesn't exist")
	}

	return dto.SuccessResponse(ctx, map[string]string{"deleted_id": fmt.Sprint(id)})
}

func (s *service) GetEventsForDay(ctx *fiber.Ctx) error {
	dayStr := ctx.Params("day")
	day, err := time.Parse("2006-01-02", dayStr)
	if err != nil {
		s.log.Errorw("invalid day param", "error", err)
		return dto.BadResponseError(ctx, dto.FieldBadFormat, "invalid day format")
	}

	events, err := s.repo.GetEventsForDay(ctx.Context(), day)
	if err != nil {
		s.log.Errorw("failed to get events for day", "day", day, "error", err)
		return dto.InternalServerError(ctx)
	}

	return dto.SuccessResponse(ctx, events)
}

func (s *service) GetEventsForWeek(ctx *fiber.Ctx) error {
	weekStr := ctx.Params("week")
	weekStart, err := time.Parse("2006-01-02", weekStr)
	if err != nil {
		s.log.Errorw("invalid week param", "error", err)
		return dto.BadResponseError(ctx, dto.FieldBadFormat, "invalid week format")
	}

	events, err := s.repo.GetEventsForWeek(ctx.Context(), weekStart)
	if err != nil {
		s.log.Errorw("failed to get events for week", "weekStart", weekStart, "error", err)
		return dto.InternalServerError(ctx)
	}

	return dto.SuccessResponse(ctx, events)
}

func (s *service) GetEventsForMonth(ctx *fiber.Ctx) error {
	monthStr := ctx.Params("month")
	monthStart, err := time.Parse("2006-01", monthStr)
	if err != nil {
		s.log.Errorw("invalid month param", "error", err)
		return dto.BadResponseError(ctx, dto.FieldBadFormat, "invalid month format")
	}

	events, err := s.repo.GetEventsForMonth(ctx.Context(), monthStart)
	if err != nil {
		s.log.Errorw("failed to get events for month", "monthStart", monthStart, "error", err)
		return dto.InternalServerError(ctx)
	}

	return dto.SuccessResponse(ctx, events)
}

func (s *service) GetEventsStory(ctx *fiber.Ctx) error {
	s.log.Infow("request to get events story received")

	events, err := s.repo.GetEventsStory(ctx.Context())
	if err != nil {
		s.log.Errorw("failed to get events story", "error", err)
		return dto.InternalServerError(ctx)
	}

	if len(events) == 0 {
		s.log.Infow("no events found in story")
		return dto.SuccessResponse(ctx, []models.Event{})
	}

	s.log.Infow("events story successfully retrieved", "count", len(events))
	return dto.SuccessResponse(ctx, events)
}
