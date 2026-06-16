package middleware

import (
	"fmt"
	"runtime/debug"

	"github.com/gofiber/fiber/v2"
	recovermw "github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/rs/zerolog"
)

func Recovery(log zerolog.Logger) fiber.Handler {
	return recovermw.New(recovermw.Config{
		EnableStackTrace: true,
		StackTraceHandler: func(c *fiber.Ctx, recovered interface{}) {
			log.Error().Str("method", c.Method()).Str("path", c.OriginalURL()).Msg(fmt.Sprintf("panic: %v\n%s", recovered, debug.Stack()))
		},
	})
}
