package api

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// portal is a stand-in for the platform's portal-api: it publishes the keys
// it signs passes with, and counts how often they are read; down, it answers
// 503.
type portal struct {
	mu    sync.Mutex
	keys  []*ecdsa.PrivateKey
	reads int
	down  bool
	srv   *httptest.Server
}

func newPortal(t *testing.T) *portal {
	t.Helper()
	p := &portal{}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != passKeysPath || r.Header.Get("Authorization") != "" {
			http.NotFound(w, r)
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.reads++
		if p.down {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		var set jose.JSONWebKeySet
		for _, k := range p.keys {
			set.Keys = append(set.Keys, jose.JSONWebKey{Key: &k.PublicKey, KeyID: kid(k), Algorithm: "ES256", Use: "sig"})
		}
		_ = json.NewEncoder(w).Encode(set)
	}))
	t.Cleanup(p.srv.Close)
	p.replace(t)
	return p
}

// replace makes a new key, and keeps the one before in the set.
func (p *portal) replace(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	p.keys = append([]*ecdsa.PrivateKey{k}, p.keys...)
	p.mu.Unlock()
	return k
}

func (p *portal) readCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.reads
}

// kid is a key's id as portal-api names it: its RFC 7638 thumbprint.
func kid(k *ecdsa.PrivateKey) string {
	b, _ := (&jose.JSONWebKey{Key: &k.PublicKey}).Thumbprint(crypto.SHA256)
	return base64.RawURLEncoding.EncodeToString(b)
}

// passOf signs a pass as portal-api does: ES256, the key's id in its header,
// and iss, aud, sub, role, iat and exp.
func passOf(t *testing.T, k any, keyID string, alg jose.SignatureAlgorithm, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: alg, Key: jose.JSONWebKey{Key: k, KeyID: keyID}},
		(&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func claimsAt(now time.Time, over map[string]any) map[string]any {
	c := map[string]any{"iss": "https://media.example.org/api/portal", "aud": "sample", "sub": "user-mia",
		"role": "user", "iat": now.Unix(), "exp": now.Add(60 * time.Second).Unix()}
	for k, v := range over {
		if v == nil {
			delete(c, k)
			continue
		}
		c[k] = v
	}
	return c
}

// call asks the sample's read for the apps with bearer ("" for none).
func call(t *testing.T, h http.Handler, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/apps/hello", nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// 19.C5: the sample addon checks the pass a call for the apps carries: its
// signature, ES256, against the keys its platform's portal-api publishes;
// that aud is its own key — a pass for another addon is refused; that exp
// has not passed; and, told its platform's address, that iss is it. It takes
// nothing else for one: no pass, a token of another kind, a pass of a key
// portal-api doesn't publish.
func TestRC19C5TheSampleChecksThePass(t *testing.T) {
	p := newPortal(t)
	s := New(Config{AddonKey: "sample", PortalAPIURL: p.srv.URL, PlatformURL: "https://media.example.org/"})
	now := time.Unix(1_800_000_000, 0)
	s.pass.now = func() time.Time { return now }
	h := s.Handler()
	key := p.keys[0]

	rec := call(t, h, passOf(t, key, kid(key), jose.ES256, claimsAt(now, nil)))
	if rec.Code != http.StatusOK {
		t.Fatalf("a pass for the sample: %d %s", rec.Code, rec.Body)
	}
	var got map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got["subject"] != "user-mia" || got["role"] != "user" {
		t.Errorf("the read answered %v", got)
	}

	rsaKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	stranger, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	for name, bearer := range map[string]string{
		"no pass":                        "",
		"a pass for another addon":       passOf(t, key, kid(key), jose.ES256, claimsAt(now, map[string]any{"aud": "requests"})),
		"a pass that ended":              passOf(t, key, kid(key), jose.ES256, claimsAt(now.Add(-2*time.Minute), nil)),
		"a pass with no end":             passOf(t, key, kid(key), jose.ES256, claimsAt(now, map[string]any{"exp": nil})),
		"a pass of another platform":     passOf(t, key, kid(key), jose.ES256, claimsAt(now, map[string]any{"iss": "https://elsewhere.example.org/api/portal"})),
		"a pass that names no person":    passOf(t, key, kid(key), jose.ES256, claimsAt(now, map[string]any{"sub": ""})),
		"a pass of another role":         passOf(t, key, kid(key), jose.ES256, claimsAt(now, map[string]any{"role": "owner"})),
		"a key portal-api doesn't hold":  passOf(t, stranger, kid(stranger), jose.ES256, claimsAt(now, nil)),
		"a key's id with another's sig":  passOf(t, stranger, kid(key), jose.ES256, claimsAt(now, nil)),
		"a token of the identity server": passOf(t, rsaKey, kid(key), jose.RS256, claimsAt(now, nil)),
		"not a token":                    "not-a-token",
	} {
		if rec := call(t, h, bearer); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if rec := call(t, h, passOf(t, key, kid(key), jose.ES256, claimsAt(now.Add(-55*time.Second), nil))); rec.Code != http.StatusOK {
		t.Errorf("a pass 55 seconds old: %d %s", rec.Code, rec.Body)
	}

	// Not told its platform's address, it checks no issuer.
	loose := New(Config{AddonKey: "sample", PortalAPIURL: p.srv.URL})
	loose.pass.now = s.pass.now
	if rec := call(t, loose.Handler(), passOf(t, key, kid(key), jose.ES256, claimsAt(now, map[string]any{"iss": "http://10.0.0.1/api/portal"}))); rec.Code != http.StatusOK {
		t.Errorf("without its platform's address: %d %s", rec.Code, rec.Body)
	}
}

// 19.C5: portal-api's key is replaced. A pass of the new key names a key the
// addon hasn't read: it reads the set again, and takes the pass; a pass of
// the key before is still taken while the set holds it. A stream of passes
// of keys nobody holds reads the set at most once in ten seconds.
func TestRC19C5TheSampleReadsTheKeysAgainForANewKey(t *testing.T) {
	p := newPortal(t)
	s := New(Config{AddonKey: "sample", PortalAPIURL: p.srv.URL})
	now := time.Unix(1_800_000_000, 0)
	s.pass.now = func() time.Time { return now }
	h := s.Handler()
	before := p.keys[0]
	if rec := call(t, h, passOf(t, before, kid(before), jose.ES256, claimsAt(now, nil))); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if p.readCount() != 1 {
		t.Fatalf("the set was read %d times", p.readCount())
	}

	now = now.Add(time.Minute)
	after := p.replace(t)
	if rec := call(t, h, passOf(t, after, kid(after), jose.ES256, claimsAt(now, nil))); rec.Code != http.StatusOK {
		t.Errorf("a pass of the new key: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, passOf(t, before, kid(before), jose.ES256, claimsAt(now, nil))); rec.Code != http.StatusOK {
		t.Errorf("a pass of the key before: %d %s", rec.Code, rec.Body)
	}
	if p.readCount() != 2 {
		t.Errorf("the set was read %d times: once more, for the new key", p.readCount())
	}

	stranger, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	for i := 0; i < 20; i++ {
		_ = call(t, h, passOf(t, stranger, kid(stranger), jose.ES256, claimsAt(now, nil)))
	}
	if p.readCount() != 2 {
		t.Errorf("passes of an unknown key read the set %d times within ten seconds of the last", p.readCount()-2)
	}
	now = now.Add(11 * time.Second)
	_ = call(t, h, passOf(t, stranger, kid(stranger), jose.ES256, claimsAt(now, nil)))
	if p.readCount() != 3 {
		t.Errorf("after ten seconds the set is read again: %d", p.readCount())
	}
}

// publish makes the set exactly keys.
func (p *portal) publish(keys ...*ecdsa.PrivateKey) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.keys = keys
}

func (p *portal) setDown(down bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down = down
}

// 19.C5, after the security review: a key portal-api no longer publishes is
// not trusted for longer than five minutes — the set is read again then, and
// exactly what that read answers is kept — and at once where a pass names a
// key the set doesn't hold. The reviewer's case: K1 is dropped, K2 is
// published alone, and an admin's pass is forged with K1.
func TestRC19C5TheSampleTrustsNoKeyPortalAPIDropped(t *testing.T) {
	p := newPortal(t)
	s := New(Config{AddonKey: "sample", PortalAPIURL: p.srv.URL})
	now := time.Unix(1_800_000_000, 0)
	s.pass.now = func() time.Time { return now }
	h := s.Handler()
	k1 := p.keys[0]
	forged := func() string {
		return passOf(t, k1, kid(k1), jose.ES256, claimsAt(now, map[string]any{"role": "admin", "sub": "someone-else"}))
	}
	if rec := call(t, h, passOf(t, k1, kid(k1), jose.ES256, claimsAt(now, nil))); rec.Code != http.StatusOK {
		t.Fatalf("K1 published: %d", rec.Code)
	}
	k2, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	p.publish(k2)

	// Without a pass of K2, the set read with K1 holds until it is five
	// minutes old, and not after.
	now = now.Add(4*time.Minute + 59*time.Second)
	if rec := call(t, h, forged()); rec.Code != http.StatusOK {
		t.Errorf("within five minutes of the read: %d", rec.Code)
	}
	now = now.Add(2 * time.Second)
	if rec := call(t, h, forged()); rec.Code != http.StatusUnauthorized {
		t.Errorf("K1 dropped, five minutes on: %d", rec.Code)
	}

	// A pass of a key the set doesn't hold reads it again at once, and what
	// that read answers is all that is trusted.
	p2 := newPortal(t)
	s2 := New(Config{AddonKey: "sample", PortalAPIURL: p2.srv.URL})
	now2 := time.Unix(1_800_000_000, 0)
	s2.pass.now = func() time.Time { return now2 }
	h2 := s2.Handler()
	k1 = p2.keys[0]
	_ = call(t, h2, passOf(t, k1, kid(k1), jose.ES256, claimsAt(now2, nil)))
	p2.publish(k2)
	now2 = now2.Add(time.Minute)
	if rec := call(t, h2, passOf(t, k2, kid(k2), jose.ES256, claimsAt(now2, nil))); rec.Code != http.StatusOK {
		t.Fatalf("K2: %d", rec.Code)
	}
	if rec := call(t, h2, passOf(t, k1, kid(k1), jose.ES256, claimsAt(now2, map[string]any{"role": "admin"}))); rec.Code != http.StatusUnauthorized {
		t.Errorf("K1 after a read that answered K2 alone: %d", rec.Code)
	}
}

// 19.C5, after the security review: a read of the keys that fails is no read.
// A set too old to trust is not trusted for it, and the keys are asked for
// again ten seconds on; the read is made apart from the call that asked — a
// call that went away doesn't stop it — and a refused call is told one fixed
// sentence, never why.
func TestRC19C5TheSampleTrustsNoSetItCouldNotRead(t *testing.T) {
	p := newPortal(t)
	s := New(Config{AddonKey: "sample", PortalAPIURL: p.srv.URL})
	now := time.Unix(1_800_000_000, 0)
	s.pass.now = func() time.Time { return now }
	h := s.Handler()
	k := p.keys[0]
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/apps/hello", nil).WithContext(gone)
	req.Header.Set("Authorization", "Bearer "+passOf(t, k, kid(k), jose.ES256, claimsAt(now, nil)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("a call that went away still has the keys read: %d %s", rec.Code, rec.Body)
	}

	p.setDown(true)
	now = now.Add(6 * time.Minute)
	for i := 0; i < 3; i++ {
		rec := call(t, h, passOf(t, k, kid(k), jose.ES256, claimsAt(now, nil)))
		if rec.Code != http.StatusUnauthorized || strings.TrimSpace(rec.Body.String()) != passRefused {
			t.Errorf("portal-api down, the set six minutes old: %d %q", rec.Code, rec.Body)
		}
	}
	if p.readCount() != 2 {
		t.Errorf("the keys were asked for %d times: once more, then not within ten seconds", p.readCount())
	}
	p.setDown(false)
	now = now.Add(11 * time.Second)
	if rec := call(t, h, passOf(t, k, kid(k), jose.ES256, claimsAt(now, nil))); rec.Code != http.StatusOK {
		t.Errorf("portal-api back, ten seconds on: %d", rec.Code)
	}
	for _, bearer := range []string{"", "not-a-token", passOf(t, k, kid(k), jose.ES256, claimsAt(now, map[string]any{"aud": "requests"}))} {
		if rec := call(t, h, bearer); strings.TrimSpace(rec.Body.String()) != passRefused {
			t.Errorf("a refusal says %q", rec.Body)
		}
	}
}
