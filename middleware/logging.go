package middleware

import (
	"log/slog"
	"time"

	"go.laravel.com/web"
)

// LogRequests logs each HTTP request and its response with configurable detail
// level. Its zero value logs method, path, status, and duration at INFO level.
//
//	route.Middleware(middleware.LogRequests{}).Group(func(route *routing.Router) {
//		route.Get("/api/users", users.Index)
//	})
//
// The middleware logs after the response is sent, so it captures the actual
// status code and can include response timing. Requests are logged using the
// application's logger via slog.InfoContext.
type LogRequests struct {
	// Level sets the log level. When empty, defaults to slog.LevelInfo.
	Level slog.Level
	// IncludeHeaders includes request and response headers in the log output.
	IncludeHeaders bool
	// IncludeQueryString includes the query string in the logged path.
	IncludeQueryString bool
	// IncludeIP includes the client IP address in the log output.
	IncludeIP bool
	// IncludeUserAgent includes the User-Agent header in the log output.
	IncludeUserAgent bool
	// ExceptPaths lists URL path patterns to skip logging, where "*" matches
	// any characters. Use this to exclude health checks or other noisy endpoints.
	ExceptPaths []string
	// MinDuration only logs requests that took longer than this duration.
	// Zero logs all requests.
	MinDuration time.Duration
}

// Handle logs the request and response, then calls next.
func (m LogRequests) Handle(r *web.Request, next web.Next) *web.Response {
	// Skip excluded paths
	if len(m.ExceptPaths) > 0 && r.Is(m.ExceptPaths...) {
		return next(r)
	}

	start := time.Now()
	res := next(r)
	duration := time.Since(start)

	// Skip if duration is below threshold
	if m.MinDuration > 0 && duration < m.MinDuration {
		return res
	}

	// Build log attributes
	attrs := []any{
		"method", r.Method,
		"status", res.Status,
		"duration_ms", float64(duration.Microseconds()) / 1000,
	}

	// Add path with optional query string
	path := r.URL.Path
	if m.IncludeQueryString && r.URL.RawQuery != "" {
		path = path + "?" + r.URL.RawQuery
	}
	attrs = append(attrs, "path", path)

	// Add optional fields
	if m.IncludeIP {
		attrs = append(attrs, "ip", r.IP())
	}
	if m.IncludeUserAgent {
		attrs = append(attrs, "user_agent", r.UserAgent())
	}
	if m.IncludeHeaders {
		attrs = append(attrs, "request_headers", r.Header)
		attrs = append(attrs, "response_headers", res.Header)
	}

	// Add request ID if available
	if id := r.ID(); id != "" {
		attrs = append(attrs, "request_id", id)
	}

	// Log at configured level
	level := m.Level
	if level == 0 {
		level = slog.LevelInfo
	}

	slog.Log(r.Context(), level, "HTTP request", attrs...)

	return res
}

// LogSlowRequests logs only requests that exceed a duration threshold. Its zero
// value logs requests slower than 1 second at WARN level.
type LogSlowRequests struct {
	// Threshold is the minimum duration to log. When zero, defaults to 1 second.
	Threshold time.Duration
	// Level sets the log level. When empty, defaults to slog.LevelWarn.
	Level slog.Level
	// IncludeHeaders includes request and response headers in the log output.
	IncludeHeaders bool
	// ExceptPaths lists URL path patterns to skip checking.
	ExceptPaths []string
}

// Handle logs slow requests, then calls next.
func (m LogSlowRequests) Handle(r *web.Request, next web.Next) *web.Response {
	// Skip excluded paths
	if len(m.ExceptPaths) > 0 && r.Is(m.ExceptPaths...) {
		return next(r)
	}

	threshold := m.Threshold
	if threshold == 0 {
		threshold = time.Second
	}

	start := time.Now()
	res := next(r)
	duration := time.Since(start)

	// Only log if duration exceeds threshold
	if duration < threshold {
		return res
	}

	attrs := []any{
		"method", r.Method,
		"path", r.URL.Path,
		"status", res.Status,
		"duration_ms", float64(duration.Microseconds()) / 1000,
		"threshold_ms", float64(threshold.Milliseconds()),
	}

	if id := r.ID(); id != "" {
		attrs = append(attrs, "request_id", id)
	}

	if m.IncludeHeaders {
		attrs = append(attrs, "request_headers", r.Header)
	}

	level := m.Level
	if level == 0 {
		level = slog.LevelWarn
	}

	slog.Log(r.Context(), level, "Slow HTTP request", attrs...)

	return res
}
