package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// The pass: what an addon checks on a call portal-api makes for what the addon
// adds to the apps — a read, an action, a picture. Such a call carries no
// token of the person's. It carries a pass portal-api signs for that one call
// (chapter 19 of the specification, 19.4.2): a JSON Web Token, ES256, that
// names
//
//	iss   the platform's public origin, then /api/portal
//	aud   this addon's key
//	sub   the person's subject, the one a notice is posted to
//	role  user or admin
//	iat   when it was made
//	exp   60 seconds later
//
// and nothing else. An addon checks four things, and this file is all of it:
//
//  1. the signature, ES256 alone, against the JWK Set portal-api publishes at
//     /api/portal/pass/keys, read from the portal-api of its own platform —
//     and read again when a pass names a key the set doesn't hold, as after
//     portal-api's key is replaced;
//  2. that aud is its own key: a pass for another addon is not one for it;
//  3. that exp has not passed;
//  4. where it is told its platform's address (PLATFORM_URL), that iss is that
//     address followed by /api/portal.
//
// The pass is good for the addon's own API and nothing else: no service of
// the platform takes one.

// passKeysPath is where portal-api answers the keys it signs passes with.
const passKeysPath = "/api/portal/pass/keys"

// passLeeway is how far the platform's clock and this addon's may differ.
const passLeeway = 5 * time.Second

// passRefetch is how soon after reading the keys an unknown key reads them
// again: a stream of passes with keys nobody holds costs portal-api one read
// in this long.
const passRefetch = 10 * time.Second

// Pass is what a pass names that an addon acts on.
type Pass struct {
	Subject string `json:"sub"`
	Role    string `json:"role"`
}

// passChecker checks passes for one addon.
type passChecker struct {
	keysURL string // portal-api's keys
	aud     string // this addon's key
	iss     string // "" where the addon is not told its platform's address
	client  *http.Client
	now     func() time.Time

	mu      sync.Mutex
	keys    jose.JSONWebKeySet
	fetched time.Time
}

func newPassChecker(cfg Config) *passChecker {
	iss := ""
	if cfg.PlatformURL != "" {
		iss = strings.TrimRight(cfg.PlatformURL, "/") + "/api/portal"
	}
	return &passChecker{
		keysURL: strings.TrimRight(cfg.PortalAPIURL, "/") + passKeysPath,
		aud:     cfg.AddonKey,
		iss:     iss,
		client:  &http.Client{Timeout: 5 * time.Second},
		now:     time.Now,
	}
}

var (
	errNoPass     = errors.New("no pass: a call for the apps carries a pass portal-api signs")
	errUnknownKey = errors.New("the pass names a key portal-api doesn't publish")
)

// check checks a pass, and answers what it names.
func (c *passChecker) check(ctx context.Context, raw string) (Pass, error) {
	tok, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		return Pass{}, fmt.Errorf("no pass: %w", err)
	}
	if len(tok.Headers) != 1 || tok.Headers[0].KeyID == "" {
		return Pass{}, errors.New("a pass names the key it is signed with")
	}
	key, err := c.key(ctx, tok.Headers[0].KeyID)
	if err != nil {
		return Pass{}, err
	}
	var (
		std jwt.Claims
		p   Pass
	)
	if err := tok.Claims(key.Key, &std, &p); err != nil {
		return Pass{}, err
	}
	want := jwt.Expected{AnyAudience: jwt.Audience{c.aud}, Issuer: c.iss, Time: c.now()}
	if err := std.ValidateWithLeeway(want, passLeeway); err != nil {
		return Pass{}, err
	}
	if std.Expiry == nil {
		return Pass{}, errors.New("a pass names when it ends")
	}
	if p.Subject == "" || (p.Role != "user" && p.Role != "admin") {
		return Pass{}, errors.New("a pass names a person and their role, user or admin")
	}
	return p, nil
}

// key is the public key kid names: from the set as last read, else from the
// set read again, at most once in passRefetch.
func (c *passChecker) key(ctx context.Context, kid string) (jose.JSONWebKey, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if k := c.keys.Key(kid); len(k) > 0 {
		return k[0], nil
	}
	if !c.fetched.IsZero() && c.now().Sub(c.fetched) < passRefetch {
		return jose.JSONWebKey{}, errUnknownKey
	}
	keys, err := c.fetch(ctx)
	c.fetched = c.now()
	if err != nil {
		return jose.JSONWebKey{}, fmt.Errorf("portal-api's keys can't be read: %w", err)
	}
	c.keys = keys
	if k := c.keys.Key(kid); len(k) > 0 {
		return k[0], nil
	}
	return jose.JSONWebKey{}, errUnknownKey
}

// fetch reads the keys from portal-api, and keeps the public ES256 ones.
func (c *passChecker) fetch(ctx context.Context) (jose.JSONWebKeySet, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.keysURL, nil)
	if err != nil {
		return jose.JSONWebKeySet{}, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return jose.JSONWebKeySet{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return jose.JSONWebKeySet{}, fmt.Errorf("%s answered %d", c.keysURL, resp.StatusCode)
	}
	var all jose.JSONWebKeySet
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&all); err != nil {
		return jose.JSONWebKeySet{}, err
	}
	var out jose.JSONWebKeySet
	for _, k := range all.Keys {
		if k.IsPublic() && k.Algorithm == string(jose.ES256) && k.KeyID != "" {
			out.Keys = append(out.Keys, k)
		}
	}
	return out, nil
}

type passKey struct{}

// requirePass lets a call through that carries a pass for this addon, and
// puts what it names on the request's context (passFrom).
func (s *Server) requirePass(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || raw == "" {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, errNoPass.Error(), http.StatusUnauthorized)
			return
		}
		p, err := s.pass.check(r.Context(), raw)
		if err != nil {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "the pass is refused: "+err.Error(), http.StatusUnauthorized)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), passKey{}, p)))
	}
}

// passFrom is what the call's pass names.
func passFrom(ctx context.Context) Pass {
	p, _ := ctx.Value(passKey{}).(Pass)
	return p
}

// appsHello is a read a contribution names: portal-api calls it with a pass,
// never the person's token, and it answers whom the pass names.
func (s *Server) appsHello(w http.ResponseWriter, r *http.Request) {
	p := passFrom(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"hello": "from the sample addon", "subject": p.Subject, "role": p.Role})
}
