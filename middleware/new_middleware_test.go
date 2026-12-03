package middleware

import (
	"compress/gzip"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.laravel.com/web"
)

func TestLogRequests(t *testing.T) {
	t.Run("logs basic request info", func(t *testing.T) {
		m := LogRequests{}
		r := httptest.NewRequest("GET", "/test", nil)
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusOK {
			t.Errorf("expected status 200, got %d", handler.Status)
		}
	})

	t.Run("skips excluded paths", func(t *testing.T) {
		m := LogRequests{ExceptPaths: []string{"/health"}}
		r := httptest.NewRequest("GET", "/health", nil)
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusOK {
			t.Errorf("expected status 200, got %d", handler.Status)
		}
	})

	t.Run("respects minimum duration", func(t *testing.T) {
		m := LogRequests{MinDuration: time.Hour} // Very high threshold
		r := httptest.NewRequest("GET", "/test", nil)
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusOK {
			t.Errorf("expected status 200, got %d", handler.Status)
		}
	})
}

func TestLogSlowRequests(t *testing.T) {
	t.Run("logs slow requests", func(t *testing.T) {
		m := LogSlowRequests{Threshold: time.Microsecond} // Very low threshold
		r := httptest.NewRequest("GET", "/test", nil)
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			time.Sleep(time.Millisecond)
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusOK {
			t.Errorf("expected status 200, got %d", handler.Status)
		}
	})

	t.Run("uses default threshold", func(t *testing.T) {
		m := LogSlowRequests{} // Default 1 second
		r := httptest.NewRequest("GET", "/test", nil)
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusOK {
			t.Errorf("expected status 200, got %d", handler.Status)
		}
	})
}

func TestCompress(t *testing.T) {
	t.Run("compresses response with gzip", func(t *testing.T) {
		m := Compress{}
		r := httptest.NewRequest("GET", "/test", nil)
		r.Header.Set("Accept-Encoding", "gzip")
		req := &web.Request{Request: r}

		body := strings.Repeat("test data ", 200) // > 1KB
		handler := m.Handle(req, func(r *web.Request) *web.Response {
			return &web.Response{
				Status: http.StatusOK,
				Header: http.Header{"Content-Type": []string{"text/plain"}},
			}.WithBody([]byte(body))
		})

		if handler.Status != http.StatusOK {
			t.Errorf("expected status 200, got %d", handler.Status)
		}

		// Should have compression headers
		if handler.Header.Get("Content-Encoding") != "gzip" {
			t.Errorf("expected gzip encoding, got %s", handler.Header.Get("Content-Encoding"))
		}
	})

	t.Run("skips small responses", func(t *testing.T) {
		m := Compress{MinSize: 1024}
		r := httptest.NewRequest("GET", "/test", nil)
		r.Header.Set("Accept-Encoding", "gzip")
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			return &web.Response{
				Status: http.StatusOK,
				Header: http.Header{"Content-Type": []string{"text/plain"}},
			}.WithBody([]byte("small"))
		})

		// Should not be compressed
		if handler.Header.Get("Content-Encoding") != "" {
			t.Error("small response should not be compressed")
		}
	})

	t.Run("skips non-compressible content types", func(t *testing.T) {
		m := Compress{}
		r := httptest.NewRequest("GET", "/test", nil)
		r.Header.Set("Accept-Encoding", "gzip")
		req := &web.Request{Request: r}

		body := strings.Repeat("x", 2000)
		handler := m.Handle(req, func(r *web.Request) *web.Response {
			return &web.Response{
				Status: http.StatusOK,
				Header: http.Header{"Content-Type": []string{"image/png"}},
			}.WithBody([]byte(body))
		})

		// Should not be compressed
		if handler.Header.Get("Content-Encoding") != "" {
			t.Error("image should not be compressed")
		}
	})

	t.Run("supports deflate encoding", func(t *testing.T) {
		m := Compress{}
		r := httptest.NewRequest("GET", "/test", nil)
		r.Header.Set("Accept-Encoding", "deflate")
		req := &web.Request{Request: r}

		body := strings.Repeat("test data ", 200)
		handler := m.Handle(req, func(r *web.Request) *web.Response {
			return &web.Response{
				Status: http.StatusOK,
				Header: http.Header{"Content-Type": []string{"text/plain"}},
			}.WithBody([]byte(body))
		})

		if handler.Header.Get("Content-Encoding") != "deflate" {
			t.Errorf("expected deflate encoding, got %s", handler.Header.Get("Content-Encoding"))
		}
	})
}

func TestAPIVersion(t *testing.T) {
	t.Run("extracts version from path", func(t *testing.T) {
		m := APIVersion{Strategy: "path"}
		r := httptest.NewRequest("GET", "/v1/users", nil)
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			version := APIVersionFrom(r)
			if version != 1 {
				t.Errorf("expected version 1, got %d", version)
			}
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusOK {
			t.Errorf("expected status 200, got %d", handler.Status)
		}
	})

	t.Run("extracts version from header", func(t *testing.T) {
		m := APIVersion{Strategy: "custom-header", HeaderName: "X-API-Version"}
		r := httptest.NewRequest("GET", "/users", nil)
		r.Header.Set("X-API-Version", "2")
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			version := APIVersionFrom(r)
			if version != 2 {
				t.Errorf("expected version 2, got %d", version)
			}
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusOK {
			t.Errorf("expected status 200, got %d", handler.Status)
		}
	})

	t.Run("extracts version from query", func(t *testing.T) {
		m := APIVersion{Strategy: "query", QueryParam: "version"}
		r := httptest.NewRequest("GET", "/users?version=3", nil)
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			version := APIVersionFrom(r)
			if version != 3 {
				t.Errorf("expected version 3, got %d", version)
			}
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusOK {
			t.Errorf("expected status 200, got %d", handler.Status)
		}
	})

	t.Run("extracts version from accept header", func(t *testing.T) {
		m := APIVersion{Strategy: "accept-header"}
		r := httptest.NewRequest("GET", "/users", nil)
		r.Header.Set("Accept", "application/vnd.api.v2+json")
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			version := APIVersionFrom(r)
			if version != 2 {
				t.Errorf("expected version 2, got %d", version)
			}
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusOK {
			t.Errorf("expected status 200, got %d", handler.Status)
		}
	})

	t.Run("validates minimum version", func(t *testing.T) {
		m := APIVersion{Strategy: "path", MinVersion: 2}
		r := httptest.NewRequest("GET", "/v1/users", nil)
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusBadRequest {
			t.Errorf("expected status 400, got %d", handler.Status)
		}
	})

	t.Run("validates maximum version", func(t *testing.T) {
		m := APIVersion{Strategy: "path", MaxVersion: 2}
		r := httptest.NewRequest("GET", "/v3/users", nil)
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusBadRequest {
			t.Errorf("expected status 400, got %d", handler.Status)
		}
	})

	t.Run("uses default version", func(t *testing.T) {
		m := APIVersion{DefaultVersion: 1}
		r := httptest.NewRequest("GET", "/users", nil)
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			version := APIVersionFrom(r)
			if version != 1 {
				t.Errorf("expected default version 1, got %d", version)
			}
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusOK {
			t.Errorf("expected status 200, got %d", handler.Status)
		}
	})

	t.Run("strips version from path", func(t *testing.T) {
		m := APIVersion{Strategy: "path", StripVersionFromPath: true}
		r := httptest.NewRequest("GET", "/v1/users", nil)
		req := &web.Request{Request: r}

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			if r.URL.Path != "/users" {
				t.Errorf("expected path /users, got %s", r.URL.Path)
			}
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusOK {
			t.Errorf("expected status 200, got %d", handler.Status)
		}
	})
}

func TestRequireVersion(t *testing.T) {
	t.Run("allows matching version", func(t *testing.T) {
		m := RequireVersion(2)
		r := httptest.NewRequest("GET", "/users", nil)
		req := &web.Request{Request: r}
		req.Request = req.WithContext(web.WithValue(req.Context(), versionKey{}, 2))

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusOK {
			t.Errorf("expected status 200, got %d", handler.Status)
		}
	})

	t.Run("rejects non-matching version", func(t *testing.T) {
		m := RequireVersion(2)
		r := httptest.NewRequest("GET", "/users", nil)
		req := &web.Request{Request: r}
		req.Request = req.WithContext(web.WithValue(req.Context(), versionKey{}, 1))

		handler := m.Handle(req, func(r *web.Request) *web.Response {
			return &web.Response{Status: http.StatusOK}
		})

		if handler.Status != http.StatusNotFound {
			t.Errorf("expected status 404, got %d", handler.Status)
		}
	})
}
