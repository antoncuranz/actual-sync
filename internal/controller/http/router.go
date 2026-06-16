package http

import (
	"net/http"

	"actual-sync/internal/controller/http/middleware"
	v1 "actual-sync/internal/controller/http/v1"
	"actual-sync/internal/usecase"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog"
)

func NewRouter(app *fiber.App, useCases usecase.UseCases, log zerolog.Logger) {
	app.Use(middleware.Logger())
	app.Use(middleware.Recovery(log))
	app.Get("/healthz", func(c *fiber.Ctx) error { return c.SendStatus(http.StatusOK) })
	api := app.Group("/api/v1")
	v1.NewSyncRoutes(api, useCases.Sync, log)
}
