package middleware

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/web"
)

// APIVersion extracts and validates API version from requests, making it
// available to handlers for version-specific logic. Its zero value extracts
// version from the URL path prefix (e.g., /v1/users, /v2/users).
//
//	route.Middleware(middleware.APIVersion{}).Group(func(route *routing.Router) {
//		route.Get("/v1/users", users.IndexV1)
//		route.Get("/v2/users", users.IndexV2)
//	})
//
// The middleware supports multiple version extraction strategies:
//   - URL path prefix: /v1/users, /api/v2/users
//   - Header: Accept: application/vnd.api.v1+json
//   - Custom header: X-API-Version: 1
//   - Query parameter: /users?version=1
//
// The extracted version is stored in the request context and can be retrieved
// with APIVersionFrom(r).
type APIVersion struct {
	// Strategy sets how to extract version. Options: "path" (default), "header",
	// "query", "accept-header", "custom-header".
	Strategy string
	// HeaderName specifies the header name when Strategy is "custom-header".
	// Defaults to "X-API-Version".
	HeaderName string
	// QueryParam specifies the query parameter name when Strategy is "query".
	// Defaults to "version".
	QueryParam string
	// Prefix specifies the URL prefix to strip when Strategy is "path".
	// For example, "/api" strips /api from /api/v1/users.
	Prefix string
	// MinVersion sets the minimum supported version. Requests for older
	// versions receive 400 Bad Request.
	MinVersion int
	// MaxVersion sets the maximum supported version. Requests for newer
	// versions receive 400 Bad Request.
	MaxVersion int
	// DefaultVersion is used when no version is specified. When zero,
	// missing version returns 400 Bad Request.
	DefaultVersion int
	// StripVersionFromPath removes the version prefix from the URL path
	// after extraction, so /v1/users becomes /users.
	StripVersionFromPath bool
}

// versionKey is the context key for the API version.
type versionKey struct{}

// Handle extracts the API version and calls next.
func (m APIVersion) Handle(r *web.Request, next web.Next) *web.Response {
	strategy := m.Strategy
	if strategy == "" {
		strategy = "path"
	}

	var version int
	var err error

	switch strategy {
	case "path":
		version = m.extractFromPath(r)
	case "header", "custom-header":
		version = m.extractFromHeader(r)
	case "query":
		version = m.extractFromQuery(r)
	case "accept-header":
		version = m.extractFromAcceptHeader(r)
	default:
		version = m.extractFromPath(r)
	}

	// Use default version if not specified
	if version == 0 && m.DefaultVersion > 0 {
		version = m.DefaultVersion
	}

	// Validate version
	if version == 0 {
		return &web.Response{
			Status: http.StatusBadRequest,
			Body:   []byte(`{"error":"API version is required"}`),
			Header: http.Header{"Content-Type": []string{"application/json"}},
		}
	}

	if m.MinVersion > 0 && version < m.MinVersion {
		return &web.Response{
			Status: http.StatusBadRequest,
			Body:   []byte(`{"error":"API version not supported (too old)"}`),
			Header: http.Header{"Content-Type": []string{"application/json"}},
		}
	}

	if m.MaxVersion > 0 && version > m.MaxVersion {
		return &web.Response{
			Status: http.StatusBadRequest,
			Body:   []byte(`{"error":"API version not supported (too new)"}`),
			Header: http.Header{"Content-Type": []string{"application/json"}},
		}
	}

	// Store version in context
	ctx := r.Context()
	ctx = web.WithValue(ctx, versionKey{}, version)
	r.Request = r.WithContext(ctx)

	return next(r)
}

// extractFromPath extracts version from URL path like /v1/users or /api/v1/users.
func (m APIVersion) extractFromPath(r *web.Request) int {
	path := r.URL.Path

	// Strip prefix if specified
	if m.Prefix != "" {
		path = strings.TrimPrefix(path, m.Prefix)
	}

	// Match /v{number}/ or /v{number}
	re := regexp.MustCompile(`^/v(\d+)(/|$)`)
	matches := re.FindStringSubmatch(path)
	if len(matches) < 2 {
		return 0
	}

	version, _ := strconv.Atoi(matches[1])

	// Strip version from path if requested
	if m.StripVersionFromPath && version > 0 {
		newPath := re.ReplaceAllString(path, "/")
		if m.Prefix != "" {
			newPath = m.Prefix + newPath
		}
		r.URL.Path = newPath
	}

	return version
}

// extractFromHeader extracts version from X-API-Version header or custom header.
func (m APIVersion) extractFromHeader(r *web.Request) int {
	headerName := m.HeaderName
	if headerName == "" {
		headerName = "X-API-Version"
	}

	versionStr := r.Header.Get(headerName)
	if versionStr == "" {
		return 0
	}

	version, _ := strconv.Atoi(versionStr)
	return version
}

// extractFromQuery extracts version from query parameter.
func (m APIVersion) extractFromQuery(r *web.Request) int {
	paramName := m.QueryParam
	if paramName == "" {
		paramName = "version"
	}

	versionStr := r.URL.Query().Get(paramName)
	if versionStr == "" {
		return 0
	}

	version, _ := strconv.Atoi(versionStr)
	return version
}

// extractFromAcceptHeader extracts version from Accept header like
// Accept: application/vnd.api.v1+json.
func (m APIVersion) extractFromAcceptHeader(r *web.Request) int {
	accept := r.Header.Get("Accept")
	if accept == "" {
		return 0
	}

	// Match patterns like vnd.api.v1 or vnd.myapi.v2
	re := regexp.MustCompile(`vnd\.[a-z]+\.v(\d+)`)
	matches := re.FindStringSubmatch(accept)
	if len(matches) < 2 {
		return 0
	}

	version, _ := strconv.Atoi(matches[1])
	return version
}

// APIVersionFrom retrieves the API version from the request context.
// Returns 0 if no version is set.
func APIVersionFrom(r *web.Request) int {
	if version, ok := r.Value(versionKey{}).(int); ok {
		return version
	}
	return 0
}

// RequireVersion returns a middleware that only allows the specified version.
// Useful for version-specific route groups.
func RequireVersion(version int) web.Middleware {
	return requireVersion{version}
}

type requireVersion struct {
	version int
}

func (m requireVersion) Handle(r *web.Request, next web.Next) *web.Response {
	if APIVersionFrom(r) != m.version {
		return &web.Response{
			Status: http.StatusNotFound,
			Body:   []byte(`{"error":"Endpoint not available in this API version"}`),
			Header: http.Header{"Content-Type": []string{"application/json"}},
		}
	}

	return next(r)
}
