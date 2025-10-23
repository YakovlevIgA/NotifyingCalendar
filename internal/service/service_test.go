package service_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"third/internal/models"

	"errors"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"time"

	"third/internal/dto"
	"third/internal/service"
	mock_logger "third/mocks/logger"
	mock_rabbit "third/mocks/rabbit"
	mock_repo "third/mocks/repo"
)

func setupService(t *testing.T) (service.Service, *mock_repo.Repository, *mock_logger.Logger, *mock_rabbit.ClientInterface) {
	repoMock := &mock_repo.Repository{}
	loggerMock := &mock_logger.Logger{}
	rabbitMock := &mock_rabbit.ClientInterface{}

	svc := service.NewService(repoMock, loggerMock, rabbitMock)
	return svc, repoMock, loggerMock, rabbitMock
}

func fiberTestRequest(app *fiber.App, method, path string, body any) *http.Response {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		panic(err)
	}
	return resp
}

func TestCreateEvent_Success(t *testing.T) {
	svc, repoMock, logMock, rabbitMock := setupService(t)
	app := fiber.New()
	app.Post("/", func(c *fiber.Ctx) error { return svc.CreateEvent(c) })

	eventDTO := dto.EventCreate{
		Title:       "Test Event",
		Description: "Description",
		StartTime:   time.Now().Add(time.Hour),
		EndTime:     time.Now().Add(2 * time.Hour),
	}

	repoMock.On("CreateEvent", mock.Anything, mock.AnythingOfType("*models.Event")).Return(nil)
	rabbitMock.On("PublishReminder", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	logMock.On("Errorw", mock.Anything, mock.Anything, mock.Anything).Return()

	resp := fiberTestRequest(app, "POST", "/", eventDTO)
	assert.Equal(t, 200, resp.StatusCode)

	repoMock.AssertCalled(t, "CreateEvent", mock.Anything, mock.AnythingOfType("*models.Event"))
	rabbitMock.AssertCalled(t, "PublishReminder", mock.Anything, mock.Anything, mock.Anything)
}

func TestCreateEvent_InvalidBody(t *testing.T) {
	svc, repoMock, logMock, _ := setupService(t)
	app := fiber.New()
	app.Post("/", func(c *fiber.Ctx) error { return svc.CreateEvent(c) })

	logMock.On("Errorw", mock.Anything, mock.Anything, mock.Anything).Return()

	resp := fiberTestRequest(app, "POST", "/", "invalid json")
	assert.Equal(t, 400, resp.StatusCode)
	repoMock.AssertNotCalled(t, "CreateEvent", mock.Anything, mock.Anything)
}

func TestCreateEvent_RepoError(t *testing.T) {
	svc, repoMock, logMock, _ := setupService(t)
	app := fiber.New()
	app.Post("/", func(c *fiber.Ctx) error { return svc.CreateEvent(c) })

	eventDTO := dto.EventCreate{
		Title:       "Test Event",
		Description: "Description",
		StartTime:   time.Now().Add(time.Hour),
		EndTime:     time.Now().Add(2 * time.Hour),
	}

	repoMock.On("CreateEvent", mock.Anything, mock.AnythingOfType("*models.Event")).Return(errors.New("db error"))
	logMock.On("Errorw", mock.Anything, mock.Anything, mock.Anything).Return()

	resp := fiberTestRequest(app, "POST", "/", eventDTO)
	assert.Equal(t, 500, resp.StatusCode)
}

func TestUpdateEvent_InvalidID(t *testing.T) {
	svc, _, logMock, _ := setupService(t)
	app := fiber.New()
	app.Put("/:id", func(c *fiber.Ctx) error { return svc.UpdateEvent(c) })

	logMock.On("Errorw", mock.Anything, mock.Anything, mock.Anything).Return()

	resp := fiberTestRequest(app, "PUT", "/", map[string]string{})
	assert.Equal(t, 404, resp.StatusCode)
}

func TestUpdateEvent_Success(t *testing.T) {
	svc, repoMock, logMock, rabbitMock := setupService(t)
	app := fiber.New()
	app.Put("/:id", func(c *fiber.Ctx) error { return svc.UpdateEvent(c) })

	eventDTO := dto.EventUpdate{
		Title:       "Updated",
		Description: "Desc",
		StartTime:   time.Now().Add(time.Hour),
		EndTime:     time.Now().Add(2 * time.Hour),
	}

	repoMock.On("UpdateEvent", mock.Anything, int64(1), mock.AnythingOfType("*models.Event")).Return(nil)
	rabbitMock.On("PublishReminder", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	logMock.On("Errorw", mock.Anything, mock.Anything, mock.Anything).Return()

	resp := fiberTestRequest(app, "PUT", "/1", eventDTO)
	assert.Equal(t, 200, resp.StatusCode)
}

func TestDeleteEvent_Success(t *testing.T) {
	svc, repoMock, logMock, _ := setupService(t)
	app := fiber.New()
	app.Delete("/:id", func(c *fiber.Ctx) error { return svc.DeleteEvent(c) })

	repoMock.On("DeleteEvent", mock.Anything, int64(1)).Return(nil)
	logMock.On("Errorw", mock.Anything, mock.Anything, mock.Anything).Return()

	resp := fiberTestRequest(app, "DELETE", "/1", nil)
	assert.Equal(t, 200, resp.StatusCode)
}

func TestDeleteEvent_InvalidID(t *testing.T) {
	svc, _, logMock, _ := setupService(t)
	app := fiber.New()
	app.Delete("/:id", func(c *fiber.Ctx) error { return svc.DeleteEvent(c) })

	logMock.On("Errorw", mock.Anything, mock.Anything, mock.Anything).Return()

	resp := fiberTestRequest(app, "DELETE", "/", nil)
	assert.Equal(t, 404, resp.StatusCode)
}

func TestGetEventsForDay_Success(t *testing.T) {
	svc, repoMock, logMock, _ := setupService(t)
	app := fiber.New()
	day := time.Now().Format("2006-01-02")
	app.Get("/:day", func(c *fiber.Ctx) error { return svc.GetEventsForDay(c) })

	repoMock.On("GetEventsForDay", mock.Anything, mock.Anything).Return([]models.Event{{Title: "A"}}, nil)
	logMock.On("Errorw", mock.Anything, mock.Anything, mock.Anything).Return()

	resp := fiberTestRequest(app, "GET", "/"+day, nil)
	assert.Equal(t, 200, resp.StatusCode)
}

func TestGetEventsForDay_InvalidParam(t *testing.T) {
	svc, _, logMock, _ := setupService(t)
	app := fiber.New()
	app.Get("/:day", func(c *fiber.Ctx) error { return svc.GetEventsForDay(c) })

	logMock.On("Errorw", mock.Anything, mock.Anything, mock.Anything).Return()

	resp := fiberTestRequest(app, "GET", "/invalid-day", nil)
	assert.Equal(t, 400, resp.StatusCode)
}

func TestGetEventsStory_Success(t *testing.T) {
	svc, repoMock, logMock, _ := setupService(t)
	app := fiber.New()
	app.Get("/", func(c *fiber.Ctx) error { return svc.GetEventsStory(c) })

	repoMock.On("GetEventsStory", mock.Anything).Return([]models.ArchivedEvent{
		{
			Event: models.Event{
				Title: "A",
			},
			ArchivedAt: time.Now(),
		},
	}, nil)

	logMock.On("Infow", mock.Anything, mock.Anything, mock.Anything).Return()

	resp := fiberTestRequest(app, "GET", "/", nil)
	assert.Equal(t, 200, resp.StatusCode)
}

func TestGetEventsStory_Empty(t *testing.T) {
	svc, repoMock, logMock, _ := setupService(t)
	app := fiber.New()
	app.Get("/", func(c *fiber.Ctx) error { return svc.GetEventsStory(c) })

	repoMock.On("GetEventsStory", mock.Anything).Return([]models.ArchivedEvent{}, nil)
	logMock.On("Infow", mock.Anything, mock.Anything, mock.Anything).Return()

	resp := fiberTestRequest(app, "GET", "/", nil)
	assert.Equal(t, 200, resp.StatusCode)
}
