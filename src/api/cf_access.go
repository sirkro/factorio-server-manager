package api

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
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

// cfAccessVerifier checks Cloudflare Access tokens and decides who is an admin.
type cfAccessVerifier struct {
	issuer   string
	audience string
	admins   map[string]bool
	allowAll bool
	client   *http.Client

	mu          sync.Mutex
	keys        map[string]*rsa.PublicKey
	fetchedAt   time.Time
	attemptedAt time.Time
}

// newCfAccessVerifier returns nil without an error when the feature is not configured.
func newCfAccessVerifier(teamDomain, audience, admins string) (*cfAccessVerifier, error) {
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

	v := &cfAccessVerifier{
		issuer:   "https://" + host,
		audience: audience,
		admins:   map[string]bool{},
		client:   &http.Client{Timeout: 10 * time.Second},
	}
	for _, email := range strings.Split(admins, ",") {
		email = strings.ToLower(strings.TrimSpace(email))
		switch email {
		case "":
		case "*":
			v.allowAll = true
		default:
			v.admins[email] = true
		}
	}
	return v, nil
}

func setupCfAccess(config bootstrap.Config) {
	var err error
	cfAccess, err = newCfAccessVerifier(config.CfAccessTeamDomain, config.CfAccessAud, config.CfAccessAdmins)
	if err != nil {
		log.Printf("Cloudflare Access login disabled: %s", err)
		return
	}
	if cfAccess == nil {
		return
	}
	switch {
	case cfAccess.allowAll:
		log.Printf("Cloudflare Access login enabled for %s: everyone the Access policy lets through is an admin", cfAccess.issuer)
	case len(cfAccess.admins) == 0:
		log.Printf("Cloudflare Access login has no admins: set FSM_CF_ACCESS_ADMINS to a list of emails, or to * for everyone")
	default:
		log.Printf("Cloudflare Access login enabled for %s: %d admin(s)", cfAccess.issuer, len(cfAccess.admins))
	}
}

// adminEmail returns the email of the admin who sent the request through
// Cloudflare Access, or "" when the request carries no valid admin token.
func (v *cfAccessVerifier) adminEmail(r *http.Request) string {
	if v == nil {
		return ""
	}
	token := r.Header.Get(cfAccessHeader)
	if token == "" {
		return ""
	}

	email, err := v.verify(token)
	if err != nil {
		log.Printf("Rejected Cloudflare Access token: %s", err)
		return ""
	}
	// service tokens have no email
	if email == "" || !(v.allowAll || v.admins[email]) {
		return ""
	}
	return email
}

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
	return strings.ToLower(strings.TrimSpace(claims.Email)), nil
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

// identity is the logged in user of a request, set by AuthMiddleware.
type identity struct {
	username string
	// true when logged in through Cloudflare Access: there is no user in the database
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
