package v1

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"actual-sync/internal/domain"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog"
)

type stubSyncService struct {
	result domain.SyncRunResult
	err    error
}

func (s stubSyncService) SyncAll(context.Context) (domain.SyncRunResult, error) {
	return s.result, s.err
}

func TestSyncRouteSuccess(t *testing.T) {
	app := fiber.New()
	NewSyncRoutes(app.Group("/api/v1"), stubSyncService{result: domain.SyncRunResult{Status: "ok"}}, zerolog.Nop())
	request := httptest.NewRequest("POST", "/api/v1/sync", nil)
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if response.StatusCode != fiber.StatusOK {
		t.Fatalf("expected 200, got %d", response.StatusCode)
	}
}

func TestSyncRouteFailure(t *testing.T) {
	app := fiber.New()
	NewSyncRoutes(app.Group("/api/v1"), stubSyncService{result: domain.SyncRunResult{Status: "failed"}, err: errors.New("boom")}, zerolog.Nop())
	request := httptest.NewRequest("POST", "/api/v1/sync", nil)
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if response.StatusCode != fiber.StatusBadGateway {
		t.Fatalf("expected 502, got %d", response.StatusCode)
	}
}

func TestSyncRouteInternalError(t *testing.T) {
	app := fiber.New()
	NewSyncRoutes(app.Group("/api/v1"), stubSyncService{result: domain.SyncRunResult{Status: "ok"}, err: errors.New("boom")}, zerolog.Nop())
	request := httptest.NewRequest("POST", "/api/v1/sync", nil)
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if response.StatusCode != fiber.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", response.StatusCode)
	}
}
