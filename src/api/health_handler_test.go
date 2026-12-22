package api

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthNeedsNoLogin(t *testing.T) {
	f := newAccessFixture(t)
	addTestUser(t, "boss", "admin@example.com")

	for name, token := range map[string]string{
		"without Access":              "",
		"Access service token":        f.signEmail(t, ""),
		"Access email without a user": f.signEmail(t, "stranger@example.com"),
	} {
		t.Run(name, func(t *testing.T) {
			w := f.do("GET", "/health", token, "")
			require.Equal(t, http.StatusOK, w.Code)
			assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
			assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
			assert.JSONEq(t, `{"status":"ok","servers":"0/0","running":0,"total":0}`, w.Body.String())
		})
	}

	assert.Equal(t, http.StatusOK, f.do("HEAD", "/health", "", "").Code)
	assert.Equal(t, http.StatusForbidden, f.do("GET", "/api/servers", f.signEmail(t, ""), "").Code)
}
