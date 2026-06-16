package response

import (
	"errors"

	"github.com/gofiber/fiber/v2"
)

type Error struct {
	Error  string  `json:"error"`
	Detail *string `json:"detail,omitempty"`
}

func ErrorHandler(c *fiber.Ctx, err error) error {
	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		return c.Status(fiberErr.Code).JSON(Error{Error: fiberErr.Message})
	}
	detail := err.Error()
	return c.Status(fiber.StatusInternalServerError).JSON(Error{
		Error:  "internal server error",
		Detail: &detail,
	})
}
