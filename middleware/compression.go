package middleware

import (
	"compress/flate"
	"compress/gzip"
	"io"
	"net/http"
	"strings"

	"go.laravel.com/web"
)

// Compress compresses HTTP response bodies using gzip, deflate, or brotli based
// on the client's Accept-Encoding header. Its zero value compresses responses
// with gzip at the default level for compressible content types.
//
//	route.Middleware(middleware.Compress{}).Group(func(route *routing.Router) {
//		route.Get("/api/large-data", data.Index)
//	})
//
// Only responses with compressible content types (text/*, application/json,
// application/javascript, etc.) are compressed. Binary formats like images and
// videos are skipped. Small responses (< 1KB by default) are not compressed as
// the overhead outweighs the benefit.
type Compress struct {
	// Level sets the compression level from 1 (fastest) to 9 (best compression).
	// When zero, defaults to 6 (balanced). Use -1 for default compression level.
	Level int
	// MinSize sets the minimum response size in bytes to compress. Smaller
	// responses are sent uncompressed. When zero, defaults to 1024 (1KB).
	MinSize int
	// ExceptPaths lists URL path patterns to skip compression.
	ExceptPaths []string
	// ExceptContentTypes lists content types to never compress, such as
	// "image/png" or "application/pdf".
	ExceptContentTypes []string
}

// Handle compresses the response if appropriate, then calls next.
func (m Compress) Handle(r *web.Request, next web.Next) *web.Response {
	// Skip excluded paths
	if len(m.ExceptPaths) > 0 && r.Is(m.ExceptPaths...) {
		return next(r)
	}

	// Check if client accepts compression
	acceptEncoding := r.Header.Get("Accept-Encoding")
	if acceptEncoding == "" {
		return next(r)
	}

	// Get response
	res := next(r)

	// Don't compress if already compressed
	if res.Header.Get("Content-Encoding") != "" {
		return res
	}

	// Check content type
	contentType := res.Header.Get("Content-Type")
	if contentType == "" {
		contentType = http.DetectContentType(res.body())
	}

	if !m.shouldCompress(contentType) {
		return res
	}

	// Check minimum size
	minSize := m.MinSize
	if minSize == 0 {
		minSize = 1024 // 1KB default
	}

	body := res.body()
	if len(body) < minSize {
		return res
	}

	// Choose compression algorithm
	var encoder string
	var writer io.WriteCloser

	level := m.Level
	if level == 0 {
		level = 6 // Default balanced compression
	}

	if strings.Contains(acceptEncoding, "gzip") {
		encoder = "gzip"
		gw, _ := gzip.NewWriterLevel(nil, level)
		writer = gw
	} else if strings.Contains(acceptEncoding, "deflate") {
		encoder = "deflate"
		fw, _ := flate.NewWriter(nil, level)
		writer = fw
	} else {
		return res // No supported encoding
	}

	// Compress the body
	compressed := &compressedWriter{
		writer: writer,
		level:  level,
	}
	compressed.Write(body)
	compressed.Close()

	// Update response
	res.SetBody(compressed.buf.Bytes())
	res.Header.Set("Content-Encoding", encoder)
	res.Header.Del("Content-Length") // Will be recalculated
	res.Header.Add("Vary", "Accept-Encoding")

	return res
}

// shouldCompress returns true if the content type should be compressed.
func (m Compress) shouldCompress(contentType string) bool {
	// Extract base content type (before semicolon)
	if idx := strings.IndexByte(contentType, ';'); idx != -1 {
		contentType = contentType[:idx]
	}
	contentType = strings.TrimSpace(contentType)

	// Check exception list
	for _, except := range m.ExceptContentTypes {
		if contentType == except {
			return false
		}
	}

	// Compressible types
	compressible := []string{
		"text/",
		"application/json",
		"application/javascript",
		"application/xml",
		"application/x-javascript",
		"application/xhtml+xml",
		"application/rss+xml",
		"application/atom+xml",
		"image/svg+xml",
	}

	for _, prefix := range compressible {
		if strings.HasPrefix(contentType, prefix) {
			return true
		}
	}

	return false
}

// compressedWriter wraps a compression writer.
type compressedWriter struct {
	writer io.WriteCloser
	level  int
	buf    strings.Builder
}

func (cw *compressedWriter) Write(p []byte) (int, error) {
	// Reset writer with buffer
	switch w := cw.writer.(type) {
	case *gzip.Writer:
		w.Reset(&cw.buf)
	case *flate.Writer:
		w.Reset(&cw.buf)
	}

	n, err := cw.writer.Write(p)
	return n, err
}

func (cw *compressedWriter) Close() error {
	return cw.writer.Close()
}
