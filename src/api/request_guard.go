package api

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/OpenFactorioServerManager/factorio-server-manager/bootstrap"
)

const (
	// The login is the only route that reads a body before the user is known.
	maxLoginBody = 64 << 10
	// JSON bodies. Uploads are multipart and not limited.
	maxJSONBody = 32 << 20

	loginMaxFailures = 10
	loginWindow      = time.Minute
)

// RequestGuardMiddleware rejects changes requested by other websites, limits
// the size of request bodies and forbids showing the UI inside another page.
func RequestGuardMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")

		if isCrossSiteWrite(r) {
			http.Error(w, "Cross-site request rejected", http.StatusForbidden)
			return
		}

		if r.Body != nil {
			switch {
			case strings.TrimSuffix(r.URL.Path, "/") == "/api/login":
				r.Body = http.MaxBytesReader(w, r.Body, maxLoginBody)
			case !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/"):
				r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// isCrossSiteWrite reports whether a browser sent this changing request on
// behalf of another site. Clients that are not browsers send neither header
// and carry no login of someone else, so they are let through.
func isCrossSiteWrite(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	// Browsers only send this over HTTPS and to localhost.
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site != "same-origin" && site != "none"
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	return err != nil || !strings.EqualFold(u.Host, r.Host)
}

// isHTTPS also covers TLS that ends in a proxy such as cloudflared.
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func secureCookie(r *http.Request) bool {
	return bootstrap.GetConfig().Secure || isHTTPS(r)
}

// loginLimiter counts failed logins per client address in a fixed window.
type loginLimiter struct {
	mu      sync.Mutex
	entries map[string]*loginFailures
}

type loginFailures struct {
	count int
	reset time.Time
}

var loginLimit = &loginLimiter{entries: map[string]*loginFailures{}}

// start reserves an attempt, so that parallel requests cannot pass the limit.
func (l *loginLimiter) start(client string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, e := range l.entries {
		if !now.Before(e.reset) {
			delete(l.entries, key)
		}
	}
	e := l.entries[client]
	if e == nil {
		e = &loginFailures{reset: now.Add(loginWindow)}
		l.entries[client] = e
	}
	if e.count >= loginMaxFailures {
		return false
	}
	e.count++
	return true
}

// succeeded gives the attempt back.
func (l *loginLimiter) succeeded(client string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := l.entries[client]; e != nil && e.count > 0 {
		e.count--
	}
}

func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
