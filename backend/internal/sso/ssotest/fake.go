// Package ssotest is a fake OpenID Connect provider for tests. It imitates
// Google (issuer = server URL) or Microsoft (issuer = <URL>/{tid}/v2.0).
package ssotest

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

type Server struct {
	*httptest.Server
	Kind     string // "google" | "microsoft"
	ClientID string
	key      *rsa.PrivateKey

	mu    sync.Mutex
	codes map[string]grant
}

type grant struct {
	challenge string
	claims    map[string]any
}

// New starts a fake provider of the given kind. Close it with t.Cleanup(srv.Close).
func New(kind, clientID string) *Server {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	s := &Server{Kind: kind, ClientID: clientID, key: key, codes: map[string]grant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", s.discovery)
	mux.HandleFunc("/keys", s.keys)
	mux.HandleFunc("/token", s.token)
	s.Server = httptest.NewServer(mux)
	return s
}

func (s *Server) issuerFor(claims map[string]any) string {
	if s.Kind == "microsoft" {
		tid, _ := claims["tid"].(string)
		return s.URL + "/" + tid + "/v2.0"
	}
	return s.URL
}

func (s *Server) discovery(w http.ResponseWriter, r *http.Request) {
	issuer := s.URL
	if s.Kind == "microsoft" {
		issuer = s.URL + "/{tenantid}/v2.0"
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"issuer":                                issuer,
		"authorization_endpoint":                s.URL + "/authorize",
		"token_endpoint":                        s.URL + "/token",
		"jwks_uri":                              s.URL + "/keys",
		"id_token_signing_alg_values_supported": []string{"RS256"},
	})
}

func (s *Server) keys(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &s.key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
}

// Authorize plays the browser + provider login: it reads the PKCE challenge
// and nonce from authURL and returns a code that yields an ID token with
// claims. "nonce", "iss", "aud", "exp" and "iat" are filled in unless set.
func (s *Server) Authorize(authURL string, claims map[string]any) (string, error) {
	u, err := url.Parse(authURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		return "", fmt.Errorf("no PKCE challenge in %s", authURL)
	}
	c := map[string]any{}
	for k, v := range claims {
		c[k] = v
	}
	if _, ok := c["nonce"]; !ok {
		c["nonce"] = q.Get("nonce")
	}
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	code := base64.RawURLEncoding.EncodeToString(buf)
	s.mu.Lock()
	s.codes[code] = grant{challenge: q.Get("code_challenge"), claims: c}
	s.mu.Unlock()
	return code, nil
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	code := r.PostForm.Get("code")
	s.mu.Lock()
	g, ok := s.codes[code]
	delete(s.codes, code)
	s.mu.Unlock()
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if !ok || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
		return
	}
	claims := map[string]any{"iss": s.issuerFor(g.claims), "aud": s.ClientID, "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()}
	for k, v := range g.claims {
		claims[k] = v
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: s.key}, (&jose.SignerOptions{}).WithHeader("kid", "k1").WithType("JWT"))
	if err != nil {
		w.WriteHeader(500)
		return
	}
	raw, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 3600, "id_token": raw})
}
