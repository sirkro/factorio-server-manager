package api

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenFactorioServerManager/factorio-server-manager/factorio"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRejectsCrossSiteWrites(t *testing.T) {
	f := newAccessFixture(t)
	addTestUser(t, "boss", "admin@example.com")
	token := f.sign(t, f.claims())

	for name, tc := range map[string]struct {
		method, path string
		headers      map[string]string
		allowed      bool
	}{
		"other origin":         {"POST", "/api/user/add", map[string]string{"Origin": "https://evil.example"}, false},
		"null origin":          {"POST", "/api/user/add", map[string]string{"Origin": "null"}, false},
		"cross-site fetch":     {"POST", "/api/user/add", map[string]string{"Sec-Fetch-Site": "cross-site"}, false},
		"sibling subdomain":    {"POST", "/api/user/add", map[string]string{"Sec-Fetch-Site": "same-site"}, false},
		"login":                {"POST", "/api/login", map[string]string{"Origin": "https://evil.example"}, false},
		"own page, HTTPS":      {"POST", "/api/user/email", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "https://fsm.example"}, true},
		"own page, plain HTTP": {"POST", "/api/user/email", map[string]string{"Origin": "http://example.com"}, true},
		"no browser":           {"POST", "/api/user/email", nil, true},
		"link from elsewhere":  {"GET", "/api/user/status", map[string]string{"Sec-Fetch-Site": "cross-site"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"username":"boss","email":"admin@example.com"}`))
			r.Header.Set(cfAccessHeader, token)
			for k, v := range tc.headers {
				r.Header.Set(k, v)
			}
			w := httptest.NewRecorder()
			f.router.ServeHTTP(w, r)
			if tc.allowed {
				assert.Equal(t, http.StatusOK, w.Code)
			} else {
				assert.Equal(t, http.StatusForbidden, w.Code)
			}
			assert.Equal(t, "DENY", w.Header().Get("X-Frame-Options"))
		})
	}
}

func TestNoChangesThroughGet(t *testing.T) {
	for _, route := range apiRoutes {
		for _, part := range []string{"/rm/", "/create/", "/stop", "/kill", "logout"} {
			if strings.Contains(route.Pattern, part) {
				assert.Equal(t, "POST", route.Method, route.Pattern)
			}
		}
	}
}

func TestLoginLimits(t *testing.T) {
	old := loginLimit
	loginLimit = &loginLimiter{entries: map[string]*loginFailures{}}
	t.Cleanup(func() { loginLimit = old })
	f := newAccessFixture(t)
	addTestUser(t, "local", "")
	good := `{"username":"local","password":"secret"}`

	for i := 0; i < loginMaxFailures+5; i++ {
		require.Equal(t, http.StatusOK, f.do("POST", "/api/login", "", good).Code, "correct logins do not count")
	}
	for i := 0; i < loginMaxFailures; i++ {
		require.Equal(t, http.StatusUnauthorized, f.do("POST", "/api/login", "", `{"username":"local","password":"x"}`).Code)
	}
	assert.Equal(t, http.StatusTooManyRequests, f.do("POST", "/api/login", "", good).Code)
	assert.True(t, loginLimit.start("192.0.2.1", time.Now().Add(loginWindow+time.Second)))

	assert.Equal(t, http.StatusRequestEntityTooLarge,
		f.do("POST", "/api/login", "", `{"username":"`+strings.Repeat("a", maxLoginBody)+`"}`).Code)
}

func TestSessionCookieFlags(t *testing.T) {
	f := newAccessFixture(t)
	addTestUser(t, "local", "")
	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"username":"local","password":"secret"}`))
	r.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, r)
	require.Equal(t, http.StatusOK, w.Code)
	assert.True(t, w.Result().Cookies()[0].Secure)
}

func TestUserListHasNoHashes(t *testing.T) {
	f := newAccessFixture(t)
	addTestUser(t, "boss", "admin@example.com")
	w := f.do("GET", "/api/user/list", f.sign(t, f.claims()), "")
	assert.Contains(t, w.Body.String(), `"username":"boss"`)
	assert.Contains(t, w.Body.String(), `"password":""`)
}

func TestSettingsSecretsAreNotLogged(t *testing.T) {
	old := *factorio.GetFactorioServer()
	t.Cleanup(func() { factorio.SetFactorioServer(old) })
	dir := t.TempDir()
	factorio.SetFactorioServer(factorio.Server{Paths: factorio.InstancePaths{
		SettingsFile: filepath.Join(dir, "settings.json"),
		AdminFile:    filepath.Join(dir, "admins.json"),
	}})
	var out bytes.Buffer
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	r := httptest.NewRequest("POST", "/api/settings/update",
		strings.NewReader(`{"name":"visible","token":"s3cret-1","password":"s3cret-2","game_password":"s3cret-3"}`))
	UpdateServerSettings(httptest.NewRecorder(), r)
	assert.Contains(t, out.String(), "name = visible")
	assert.Contains(t, out.String(), "token (value hidden)")
	assert.NotContains(t, out.String(), "s3cret")
}
