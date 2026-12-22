package api

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/OpenFactorioServerManager/factorio-server-manager/bootstrap"
	"github.com/golang-jwt/jwt/v5"
)

const (
	// Header Cloudflare Access adds to every request it lets through to the origin.
	cfAccessHeader = "Cf-Access-Jwt-Assertion"
	// Served by Cloudflare on the application's own hostname.
	cfAccessLogoutPath = "/cdn-cgi/access/logout"

	// Cloudflare rotates the keys every few weeks and keeps the old ones valid for days.
	cfAccessKeyTTL = time.Hour
	// Limits how often tokens with an unknown key ID can trigger a download.
	cfAccessMinRefresh = 10 * time.Second
)

// cfAccess is nil when the Cloudflare Access login is not configured.
var cfAccess *cfAccessVerifier

type cfAccessClaims struct {
	Email string `json:"email"`
	jwt.RegisteredClaims
}

// cfAccessVerifier checks Cloudflare Access tokens.
type cfAccessVerifier struct {
	issuer   string
	audience string
	client   *http.Client

	mu          sync.Mutex
	keys        map[string]*rsa.PublicKey
	fetchedAt   time.Time
	attemptedAt time.Time
}

// newCfAccessVerifier returns nil without an error when the feature is not configured.
func newCfAccessVerifier(teamDomain, audience string) (*cfAccessVerifier, error) {
	teamDomain = strings.TrimSpace(teamDomain)
	audience = strings.TrimSpace(audience)
	if teamDomain == "" && audience == "" {
		return nil, nil
	}
	if teamDomain == "" || audience == "" {
		return nil, errors.New("both the team domain and the application audience (AUD) tag are required")
	}

	host := strings.TrimSuffix(strings.TrimPrefix(teamDomain, "https://"), "/")
	if !strings.Contains(host, ".") {
		host += ".cloudflareaccess.com"
	}

	return &cfAccessVerifier{
		issuer:   "https://" + host,
		audience: audience,
		client:   &http.Client{Timeout: 10 * time.Second},
	}, nil
}

func setupCfAccess(config bootstrap.Config) {
	var err error
	cfAccess, err = newCfAccessVerifier(config.CfAccessTeamDomain, config.CfAccessAud)
	if err != nil {
		log.Printf("Cloudflare Access login disabled: %s", err)
		return
	}
	if cfAccess != nil {
		log.Printf("Cloudflare Access login enabled for %s", cfAccess.issuer)
	}
}

// verify returns the email in a valid token. Service tokens have no email.
func (v *cfAccessVerifier) verify(token string) (string, error) {
	var claims cfAccessClaims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(t *jwt.Token) (interface{}, error) {
			kid, _ := t.Header["kid"].(string)
			return v.key(kid)
		},
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience(v.audience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30*time.Second),
	)
	if err != nil {
		return "", err
	}
	return normalizeEmail(claims.Email), nil
}

// key returns the signing key with the given ID and downloads the keys when
// they are old or the ID is unknown.
func (v *cfAccessVerifier) key(kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	key := v.keys[kid]
	if (key == nil || time.Since(v.fetchedAt) > cfAccessKeyTTL) && time.Since(v.attemptedAt) > cfAccessMinRefresh {
		v.attemptedAt = time.Now()
		keys, err := v.fetchKeys()
		if err != nil {
			// keep using the known keys while Cloudflare is unreachable
			log.Printf("Error loading Cloudflare Access keys: %s", err)
		} else {
			v.keys = keys
			v.fetchedAt = time.Now()
			key = keys[kid]
		}
	}
	if key == nil {
		return nil, fmt.Errorf("unknown signing key %q", kid)
	}
	return key, nil
}

func (v *cfAccessVerifier) fetchKeys() (map[string]*rsa.PublicKey, error) {
	resp, err := v.client.Get(v.issuer + "/cdn-cgi/access/certs")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}

	var set struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set); err != nil {
		return nil, err
	}

	keys := map[string]*rsa.PublicKey{}
	for _, k := range set.Keys {
		if k.Kty != "RSA" || k.Kid == "" {
			continue
		}
		n, errN := base64.RawURLEncoding.DecodeString(k.N)
		e, errE := base64.RawURLEncoding.DecodeString(k.E)
		if errN != nil || errE != nil || len(n) == 0 || len(e) == 0 || len(e) > 4 {
			return nil, fmt.Errorf("malformed key %q", k.Kid)
		}
		keys[k.Kid] = &rsa.PublicKey{
			N: new(big.Int).SetBytes(n),
			E: int(new(big.Int).SetBytes(e).Int64()),
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("no RSA keys in the response")
	}
	return keys, nil
}

// identity is the logged in user of a request.
type identity struct {
	username string
	// true when logged in through Cloudflare Access instead of the login form
	cfAccess bool
}

type identityKey struct{}

func withIdentity(r *http.Request, id identity) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), identityKey{}, id))
}

func currentIdentity(r *http.Request) identity {
	id, _ := r.Context().Value(identityKey{}).(identity)
	return id
}

// CfAccessMiddleware runs for every route, also the ones without login.
// A request with a valid Cloudflare Access token is logged in as the user with
// the same email. Without such a user it is denied, except when
//   - it has a session from the login form, or
//   - no user has an email yet, so that the first one can be registered.
//
// Requests without a valid token are left to the login form.
func CfAccessMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get(cfAccessHeader)
		if cfAccess == nil || token == "" || r.URL.Path == healthPath || strings.HasPrefix(r.URL.Path, "/share/") {
			next.ServeHTTP(w, r)
			return
		}

		email, err := cfAccess.verify(token)
		if err != nil {
			log.Printf("Rejected Cloudflare Access token: %s", err)
			next.ServeHTTP(w, r)
			return
		}

		username, err := auth.usernameByEmail(email)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if username != "" {
			next.ServeHTTP(w, withIdentity(r, identity{username: username, cfAccess: true}))
			return
		}

		allowed, err := mayUseLoginForm(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if allowed {
			next.ServeHTTP(w, r)
			return
		}

		log.Printf("Cloudflare Access: no user with email %q, denied %s %s", email, r.Method, r.URL.Path)
		denyCfAccess(w, r, email)
	})
}

func mayUseLoginForm(r *http.Request) (bool, error) {
	if session, err := sessionStore.Get(r, sessionCookieName); err == nil {
		if username, _ := session.Values["username"].(string); username != "" {
			ok, err := auth.hasUser(username)
			if ok || err != nil {
				return ok, err
			}
		}
	}
	registered, err := auth.hasAnyEmail()
	return !registered, err
}

func denyCfAccess(w http.ResponseWriter, r *http.Request, email string) {
	w.Header().Set("Cache-Control", "no-store")
	if strings.HasPrefix(r.URL.Path, "/api/") {
		http.Error(w, "Access denied: no user with this email", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	err := cfAccessDeniedPage.Execute(w, map[string]string{"Email": email, "Logout": cfAccessLogoutPath})
	if err != nil {
		log.Printf("Error writing access denied page: %s", err)
	}
}

var cfAccessDeniedPage = template.Must(template.New("denied").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Access denied</title>
<style>
body { margin: 0; min-height: 100vh; display: flex; align-items: center; justify-content: center; background: #000; color: #e5e5e5; font-family: sans-serif; }
main { max-width: 26rem; margin: 1rem; padding: 1.5rem 2rem; background: #313031; border: 2px solid #1c1c1c; }
h1 { margin: 0 0 1rem; font-size: 1.4rem; color: #ffe6c0; }
p { line-height: 1.5; overflow-wrap: anywhere; }
a { display: inline-block; margin-top: .5rem; padding: .5rem 1rem; background: #e39827; color: #000; font-weight: bold; text-decoration: none; }
</style>
</head>
<body>
<main>
<h1>Access denied</h1>
{{if .Email}}<p>You are signed in to Cloudflare Access as <strong>{{.Email}}</strong>, but no Factorio Server Manager user has this email.</p>
<p>Ask an administrator to add it to your user.</p>
{{else}}<p>Your Cloudflare Access sign-in has no email, so it does not match a Factorio Server Manager user.</p>
{{end}}<a href="{{.Logout}}">Sign in with another account</a>
</main>
</body>
</html>
`))
