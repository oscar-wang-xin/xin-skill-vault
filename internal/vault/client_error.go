package vault

import (
	"log/slog"

	"xinskillvault/internal/ipc"
)

// LogClientError writes uncaught frontend errors to the application logger.
func (s *Service) LogClientError(req ipc.LogClientErrorRequest) {
	slog.Error("frontend error",
		"message", req.Message,
		"stack", req.Stack,
		"source", req.Source,
	)
}
