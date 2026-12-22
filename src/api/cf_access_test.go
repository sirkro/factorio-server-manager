package api

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/sessions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const testAud = "test-aud"

type accessFixture struct {
	key     *rsa.PrivateKey
	server  *httptest.Server
	fetches int
	router  http.Handler
}

// newAccessFixture serves signing keys like Cloudflare does and points the
// auth globals at them and at an empty user database.
func newAccessFixture(t *testing.T, admins string) *accessFixture {
	f := &accessFixture{}
	var err error
	f.key, err = rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cdn-cgi/access/certs" {
			http.NotFound(w, r)
			return
		}
		f.fetches++
		json.NewEncoder(w).Encode(map[string]interface{}{"keys": []map[string]string{{
			"kid": "k1",
			"kty": "RSA",
			"n":   base64.RawURLEncoding.EncodeToString(f.key.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(f.key.E)).Bytes()),
		}}})
	}))

	oldAccess, oldStore, oldDB := cfAccess, sessionStore, auth.db
	cfAccess, err = newCfAccessVerifier(f.server.URL, testAud, admins)
	require.NoError(t, err)
	cfAccess.client = f.server.Client()
	sessionStore = sessions.NewCookieStore([]byte("0123456789abcdef0123456789abcdef"))
	auth.db, err = gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, auth.db.AutoMigrate(&User{}))
	f.router = NewRouter()

	t.Cleanup(func() {
		f.server.Close()
		if db, err := auth.db.DB(); err == nil {
			db.Close()
		}
		cfAccess, sessionStore, auth.db = oldAccess, oldStore, oldDB
	})
	return f
}

func (f *accessFixture) claims() jwt.MapClaims {
	return jwt.MapClaims{
		"iss":   f.server.URL,
		"aud":   []string{testAud},
		"exp":   time.Now().Add(time.Hour).Unix(),
		"email": "Admin@Example.com",
	}
}

func (f *accessFixture) sign(t *testing.T, claims jwt.MapClaims) string {
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "k1"
	signed, err := token.SignedString(f.key)
	require.NoError(t, err)
	return signed
}

func (f *accessFixture) do(method, path, token, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set(cfAccessHeader, token)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, r)
	return w
}

func TestCfAccessLogsAdminIn(t *testing.T) {
	f := newAccessFixture(t, "other@example.com, admin@example.com")
	token := f.sign(t, f.claims())

	for i := 0; i < 2; i++ {
		w := f.do("GET", "/api/user/status", token, "")
		require.Equal(t, http.StatusOK, w.Code)
		var user User
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &user))
		assert.Equal(t, "admin@example.com", user.Username)
		assert.Equal(t, "admin", user.Role)
	}
	assert.Equal(t, 1, f.fetches, "keys are cached")

	w := f.do("GET", "/api/logout", token, "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"redirect":"/cdn-cgi/access/logout"}`, w.Body.String())

	w = f.do("POST", "/api/user/password", token, `{"old_password":"a","new_password":"b","new_password_confirmation":"b"}`)
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestCfAccessRejects(t *testing.T) {
	f := newAccessFixture(t, "admin@example.com")
	with := func(key string, value interface{}) string {
		c := f.claims()
		if value == nil {
			delete(c, key)
		} else {
			c[key] = value
		}
		return f.sign(t, c)
	}

	other, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	forged := jwt.NewWithClaims(jwt.SigningMethodRS256, f.claims())
	forged.Header["kid"] = "k1"
	forgedToken, err := forged.SignedString(other)
	require.NoError(t, err)

	hmac := jwt.NewWithClaims(jwt.SigningMethodHS256, f.claims())
	hmac.Header["kid"] = "k1"
	hmacToken, err := hmac.SignedString(f.key.N.Bytes())
	require.NoError(t, err)

	none := jwt.NewWithClaims(jwt.SigningMethodNone, f.claims())
	none.Header["kid"] = "k1"
	noneToken, err := none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	unknown := jwt.NewWithClaims(jwt.SigningMethodRS256, f.claims())
	unknown.Header["kid"] = "k2"
	unknownToken, err := unknown.SignedString(f.key)
	require.NoError(t, err)

	for name, token := range map[string]string{
		"no token":        "",
		"garbage":         "abc",
		"not an admin":    with("email", "player@example.com"),
		"service token":   with("email", nil),
		"wrong audience":  with("aud", []string{"other-app"}),
		"wrong issuer":    with("iss", "https://evil.cloudflareaccess.com"),
		"expired":         with("exp", time.Now().Add(-time.Hour).Unix()),
		"no expiry":       with("exp", nil),
		"other signature": forgedToken,
		"hmac":            hmacToken,
		"unsigned":        noneToken,
		"unknown key":     unknownToken,
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, http.StatusUnauthorized, f.do("GET", "/api/user/status", token, "").Code)
			assert.Equal(t, http.StatusSeeOther, f.do("GET", "/saves", token, "").Code)
		})
	}
}

func TestCfAccessAdminList(t *testing.T) {
	t.Run("empty list lets nobody in", func(t *testing.T) {
		f := newAccessFixture(t, "")
		assert.Equal(t, http.StatusUnauthorized, f.do("GET", "/api/user/status", f.sign(t, f.claims()), "").Code)
	})
	t.Run("star lets every email in, but no service token", func(t *testing.T) {
		f := newAccessFixture(t, "*")
		assert.Equal(t, http.StatusOK, f.do("GET", "/api/user/status", f.sign(t, f.claims()), "").Code)
		c := f.claims()
		delete(c, "email")
		assert.Equal(t, http.StatusUnauthorized, f.do("GET", "/api/user/status", f.sign(t, c), "").Code)
	})
}

func TestCfAccessAndPasswordLogin(t *testing.T) {
	f := newAccessFixture(t, "admin@example.com")
	require.NoError(t, auth.addUser(User{Username: "local", Password: "secret", Role: "admin"}))
	token := f.sign(t, f.claims())

	// the form still works, with and without Access in front
	w := f.do("POST", "/api/login", "", `{"username":"local","password":"secret"}`)
	require.Equal(t, http.StatusOK, w.Code)
	cookies := w.Result().Cookies()
	require.NotEmpty(t, cookies)
	for _, tok := range []string{"", token} {
		w = f.do("GET", "/api/user/status", tok, "", cookies...)
		require.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), `"username":"local"`)
	}
	w = f.do("GET", "/api/logout", "", "", cookies...)
	assert.Contains(t, w.Body.String(), "logged out")

	// an unreadable cookie, e.g. after the encryption key changed, does not block Access
	stale := &http.Cookie{Name: sessionCookieName, Value: "stale"}
	assert.Equal(t, http.StatusOK, f.do("GET", "/api/user/status", token, "", stale).Code)
	assert.Equal(t, http.StatusOK, f.do("GET", "/api/logout", token, "", stale).Code)
	assert.Equal(t, http.StatusUnauthorized, f.do("GET", "/api/user/status", "", "", stale).Code)
}

func TestNewCfAccessVerifier(t *testing.T) {
	v, err := newCfAccessVerifier("", "", "a@example.com")
	assert.NoError(t, err)
	assert.Nil(t, v)

	_, err = newCfAccessVerifier("myteam", "", "")
	assert.Error(t, err)
	_, err = newCfAccessVerifier("", "aud", "")
	assert.Error(t, err)

	for _, domain := range []string{"myteam", "myteam.cloudflareaccess.com", "https://myteam.cloudflareaccess.com/"} {
		v, err = newCfAccessVerifier(domain, "aud", "")
		require.NoError(t, err)
		assert.Equal(t, "https://myteam.cloudflareaccess.com", v.issuer)
	}
}
