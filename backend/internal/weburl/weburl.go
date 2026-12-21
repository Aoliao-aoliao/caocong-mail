// Package weburl builds absolute links back to the web UI and to the API.
// They no longer share a prefix: the SPA is mounted under APP_BASE_PATH (for
// example /app) while the API stays at the site root, so a link
// meant for a browser and a callback URL meant for a gateway have to be built
// differently.
package weburl

import (
	"net/url"
	"os"
	"strings"
)

// Origin is the scheme://host the platform is served on, taken from
// FRONTEND_URL. Any path in that variable is ignored so an operator who sets it
// to the app URL still gets correct API callbacks.
func Origin() string {
	raw := strings.TrimSpace(os.Getenv("FRONTEND_URL"))
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return strings.TrimRight(raw, "/")
	}
	return parsed.Scheme + "://" + parsed.Host
}

// BasePath is the path the SPA is served under, "" or "/app" style.
func BasePath() string {
	p := strings.TrimSpace(os.Getenv("APP_BASE_PATH"))
	p = strings.TrimRight(p, "/")
	if p == "" || p == "/" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

// App builds a browser link into the SPA, e.g. App("/manage/plan").
func App(path string) string {
	origin := Origin()
	if origin == "" {
		return ""
	}
	return origin + BasePath() + normalize(path)
}

// API builds a link to a backend endpoint, e.g. API("/api/v1/payment/x/notify").
func API(path string) string {
	origin := Origin()
	if origin == "" {
		return ""
	}
	return origin + normalize(path)
}

func normalize(path string) string {
	if path == "" {
		return ""
	}
	if !strings.HasPrefix(path, "/") {
		return "/" + path
	}
	return path
}
