package auth

import "testing"

// TestIsSafeRedirectURL tests the URL validation logic to prevent open redirects
func TestIsSafeRedirectURL(t *testing.T) {
	requestHost := "example.com"

	tests := []struct {
		name      string
		targetURL string
		wantSafe  bool
	}{
		// Safe URLs - should be allowed
		{
			name:      "relative path",
			targetURL: "/dashboard",
			wantSafe:  true,
		},
		{
			name:      "relative path with query",
			targetURL: "/admin?tab=settings",
			wantSafe:  true,
		},
		{
			name:      "relative path with fragment",
			targetURL: "/page#section",
			wantSafe:  true,
		},
		{
			name:      "relative path with complex query",
			targetURL: "/search?q=test&page=1&sort=asc",
			wantSafe:  true,
		},
		{
			name:      "same host absolute URL",
			targetURL: "https://example.com/dashboard",
			wantSafe:  true,
		},
		{
			name:      "same host with path and query",
			targetURL: "https://example.com/admin?tab=users",
			wantSafe:  true,
		},
		{
			name:      "empty URL",
			targetURL: "",
			wantSafe:  true,
		},

		// Unsafe URLs - open redirect attempts (should be blocked)
		{
			name:      "protocol relative external",
			targetURL: "//evil.com/phishing",
			wantSafe:  false,
		},
		{
			name:      "absolute external URL https",
			targetURL: "https://evil.com/steal-credentials",
			wantSafe:  false,
		},
		{
			name:      "absolute external URL http",
			targetURL: "http://attacker.com",
			wantSafe:  false,
		},
		{
			name:      "subdomain attempt",
			targetURL: "https://evil.example.com/phishing",
			wantSafe:  false,
		},
		{
			name:      "subdomain with same TLD",
			targetURL: "https://phishing.example.com/fake",
			wantSafe:  false,
		},
		{
			name:      "different port",
			targetURL: "https://example.com:8080/admin",
			wantSafe:  false,
		},
		{
			name:      "javascript protocol",
			targetURL: "javascript:alert(document.cookie)",
			wantSafe:  false,
		},
		{
			name:      "data protocol",
			targetURL: "data:text/html,<script>alert('XSS')</script>",
			wantSafe:  false,
		},
		{
			name:      "malformed URL",
			targetURL: "ht!tp://malformed",
			wantSafe:  false,
		},
		{
			name:      "URL with @ symbol",
			targetURL: "https://example.com@evil.com/",
			wantSafe:  false,
		},
		{
			name:      "protocol relative with subdomain",
			targetURL: "//sub.evil.com/attack",
			wantSafe:  false,
		},

		// Edge cases
		{
			name:      "backslash in path",
			targetURL: "/admin\\evil.com",
			wantSafe:  true,
		},
		{
			name:      "url encoded slashes",
			targetURL: "/%2Fadmin",
			wantSafe:  true,
		},
		{
			name:      "query with external URL",
			targetURL: "/redirect?url=https://evil.com",
			wantSafe:  true,
		},
		{
			name:      "fragment with external URL appearance",
			targetURL: "/page#https://evil.com",
			wantSafe:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isSafeRedirectURL(tt.targetURL, requestHost)
			if got != tt.wantSafe {
				t.Errorf("isSafeRedirectURL(%q, %q) = %v, want %v",
					tt.targetURL, requestHost, got, tt.wantSafe)
			}
		})
	}
}

// TestIsSafeRedirectURLWithDifferentHosts tests various host configurations
func TestIsSafeRedirectURLWithDifferentHosts(t *testing.T) {
	tests := []struct {
		name        string
		requestHost string
		targetURL   string
		wantSafe    bool
	}{
		{
			name:        "localhost - same host",
			requestHost: "localhost",
			targetURL:   "http://localhost/admin",
			wantSafe:    true,
		},
		{
			name:        "localhost - different host",
			requestHost: "localhost",
			targetURL:   "http://external.com/admin",
			wantSafe:    false,
		},
		{
			name:        "IP address - same",
			requestHost: "192.168.1.1",
			targetURL:   "http://192.168.1.1/admin",
			wantSafe:    true,
		},
		{
			name:        "IP address - different",
			requestHost: "192.168.1.1",
			targetURL:   "http://192.168.1.2/admin",
			wantSafe:    false,
		},
		{
			name:        "subdomain as request host - same",
			requestHost: "api.example.com",
			targetURL:   "https://api.example.com/v1/users",
			wantSafe:    true,
		},
		{
			name:        "subdomain as request host - different subdomain",
			requestHost: "api.example.com",
			targetURL:   "https://admin.example.com/users",
			wantSafe:    false,
		},
		{
			name:        "port in request host",
			requestHost: "example.com:8080",
			targetURL:   "https://example.com:8080/admin",
			wantSafe:    true,
		},
		{
			name:        "port mismatch",
			requestHost: "example.com:8080",
			targetURL:   "https://example.com:9090/admin",
			wantSafe:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isSafeRedirectURL(tt.targetURL, tt.requestHost)
			if got != tt.wantSafe {
				t.Errorf("isSafeRedirectURL(%q, %q) = %v, want %v",
					tt.targetURL, tt.requestHost, got, tt.wantSafe)
			}
		})
	}
}
