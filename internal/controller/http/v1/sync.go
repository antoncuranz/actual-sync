package v1

import (
	"errors"

	"actual-sync/internal/usecase"

	"github.com/gofiber/fiber/v2"
)

var errSyncFailed = errors.New("sync failed")

type syncHandler struct {
	service usecase.SyncService
}

func NewSyncRoutes(group fiber.Router, service usecase.SyncService) {
	h := syncHandler{service: service}
	group.Post("/sync", h.sync)
}

func (h syncHandler) sync(c *fiber.Ctx) error {
	result, err := h.service.SyncAll(c.UserContext())
	if err != nil {
		status := fiber.StatusInternalServerError
		if result.Status == "failed" {
			status = fiber.StatusBadGateway
		}
		return c.Status(status).JSON(result)
	}
	return c.JSON(result)
}
