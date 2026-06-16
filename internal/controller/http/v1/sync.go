package v1

import (
	"errors"

	"actual-sync/internal/usecase"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog"
)

var errSyncFailed = errors.New("sync failed")

type syncHandler struct {
	service usecase.SyncService
	log     zerolog.Logger
}

func NewSyncRoutes(group fiber.Router, service usecase.SyncService, log zerolog.Logger) {
	h := syncHandler{service: service, log: log}
	group.Post("/sync", h.sync)
}

func (h syncHandler) sync(c *fiber.Ctx) error {
	result, err := h.service.SyncAll(c.UserContext())
	if err != nil {
		status := fiber.StatusInternalServerError
		if result.Status == "failed" {
			status = fiber.StatusBadGateway
		}
		h.log.Error().Err(err).Int("status", status).Any("result", result).Msg("sync request failed")
		return c.Status(status).JSON(result)
	}
	return c.JSON(result)
}
