package vault

import (
	"log/slog"
	"regexp"
	"strings"

	"xinskillvault/internal/ipc"
)

const maxClientLogBytes = 2048

var (
	clientLogQueryPattern = regexp.MustCompile(`(https?://[^\s?"']+)\?[^\s"']*`)
	clientLogHomePattern  = regexp.MustCompile(`(?i)((?:[a-z]:\\users\\|/home/|/users/))[^\\\s"']+`)
	clientLogScopePattern = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
)

// sanitizeLogText 去掉日志中可能携带的 URL 查询参数（签名/token）与家目录路径，并限长。
func sanitizeLogText(text string) string {
	if len(text) > maxClientLogBytes {
		text = text[:maxClientLogBytes] + "...(truncated)"
	}
	text = clientLogQueryPattern.ReplaceAllString(text, "$1?<redacted>")
	text = clientLogHomePattern.ReplaceAllString(text, "$1<redacted>")
	return text
}

// LogClientError writes uncaught frontend errors to the application logger.
func (s *Service) LogClientError(req ipc.LogClientErrorRequest) {
	slog.Error("frontend error",
		"message", sanitizeLogText(req.Message),
		"stack", sanitizeLogText(req.Stack),
		"source", sanitizeLogText(req.Source),
	)
}

// LogClientEvent writes a frontend stage marker to the application logger.
// Used to tell whether a UI action reached the backend binding or stalled earlier.
func (s *Service) LogClientEvent(req ipc.LogClientEventRequest) {
	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	if !clientLogScopePattern.MatchString(scope) {
		scope = "client"
	}
	attrs := []any{"scope", scope, "message", sanitizeLogText(req.Message)}
	if req.Level == "warn" {
		slog.Warn("frontend event", attrs...)
		return
	}
	slog.Info("frontend event", attrs...)
}
