// Package sso signs people in with Microsoft (Entra, work accounts) or Google
// (Workspace) using OpenID Connect with PKCE, state and nonce (ADR 050).
// It only proves who the person is; which company they belong to is the
// handler's job (the e-mail domain linked by that company).
package sso

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Identity is a verified person from the provider.
type Identity struct {
	Provider string // "microsoft" | "google"
	Subject  string // "microsoft:{tid}:{oid}" | "google:{sub}"
	Email    string // lowercase
	Name     string
	TenantID string // Microsoft tid
	Domain   string // Google hd; Microsoft: part after @ of Email
}

var (
	ErrUnverifiedEmail = errors.New("sso: e-mail not verified by the provider")
	ErrNotWorkAccount  = errors.New("sso: not a company (work) account")
)

type Provider struct {
	Name         string
	issuerPrefix string // Microsoft: issuer is issuerPrefix + "/" + tid + "/v2.0"
	oauth        oauth2.Config
	verifier     *oidc.IDTokenVerifier
}

const microsoftHost = "https://login.microsoftonline.com"

// Microsoft accepts work or school accounts from any Entra tenant.
func Microsoft(ctx context.Context, clientID, secret, redirectURL string) (*Provider, error) {
	return build(ctx, "microsoft", microsoftHost+"/organizations/v2.0", microsoftHost, clientID, secret, redirectURL)
}

// Google accepts Google accounts; Exchange refuses those without a Workspace domain.
func Google(ctx context.Context, clientID, secret, redirectURL string) (*Provider, error) {
	return build(ctx, "google", "https://accounts.google.com", "", clientID, secret, redirectURL)
}

// NewForTest builds a provider of kind name against a fake issuer (ssotest).
func NewForTest(ctx context.Context, name, issuerURL, clientID, secret, redirectURL string) (*Provider, error) {
	prefix := ""
	if name == "microsoft" {
		prefix = issuerURL
	}
	return build(ctx, name, issuerURL, prefix, clientID, secret, redirectURL)
}

func build(ctx context.Context, name, discovery, issuerPrefix, clientID, secret, redirectURL string) (*Provider, error) {
	if name != "microsoft" && name != "google" {
		return nil, fmt.Errorf("sso: unknown provider %q", name)
	}
	if name == "microsoft" {
		// The discovery document names "{tenantid}" as issuer; each token
		// carries its own tenant, checked in Exchange.
		ctx = oidc.InsecureIssuerURLContext(ctx, issuerPrefix+"/{tenantid}/v2.0")
	}
	op, err := oidc.NewProvider(ctx, discovery)
	if err != nil {
		return nil, fmt.Errorf("sso: discovery for %s: %w", name, err)
	}
	return &Provider{
		Name:         name,
		issuerPrefix: issuerPrefix,
		oauth: oauth2.Config{
			ClientID: clientID, ClientSecret: secret, RedirectURL: redirectURL,
			Endpoint: op.Endpoint(), Scopes: []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verifier: op.Verifier(&oidc.Config{ClientID: clientID, SkipIssuerCheck: name == "microsoft"}),
	}, nil
}

// AuthURL is where the browser goes to sign in. verifier is the PKCE secret
// kept on the server; only its S256 hash leaves.
func (p *Provider) AuthURL(state, nonce, verifier string) string {
	// select_account: someone signed in to several accounts picks the work one.
	return p.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("prompt", "select_account"))
}

// Exchange trades the code for a verified identity.
func (p *Provider) Exchange(ctx context.Context, code, verifier, nonce string) (Identity, error) {
	tok, err := p.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("sso: exchange: %w", err)
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return Identity{}, errors.New("sso: no id_token")
	}
	idt, err := p.verifier.Verify(ctx, raw)
	if err != nil {
		return Identity{}, fmt.Errorf("sso: verify: %w", err)
	}
	if idt.Nonce == "" || idt.Nonce != nonce {
		return Identity{}, errors.New("sso: nonce mismatch")
	}
	var c struct {
		Sub               string `json:"sub"`
		Email             string `json:"email"`
		EmailVerified     *bool  `json:"email_verified"`
		HD                string `json:"hd"`
		Name              string `json:"name"`
		OID               string `json:"oid"`
		TID               string `json:"tid"`
		PreferredUsername string `json:"preferred_username"`
	}
	if err := idt.Claims(&c); err != nil {
		return Identity{}, fmt.Errorf("sso: claims: %w", err)
	}
	id := Identity{Provider: p.Name, Name: strings.TrimSpace(c.Name)}
	switch p.Name {
	case "microsoft":
		if c.TID == "" || c.OID == "" || c.PreferredUsername == "" {
			return Identity{}, errors.New("sso: microsoft token without tid, oid or preferred_username")
		}
		if idt.Issuer != p.issuerPrefix+"/"+c.TID+"/v2.0" {
			return Identity{}, errors.New("sso: microsoft issuer does not match the token's tenant")
		}
		id.Subject = "microsoft:" + c.TID + ":" + c.OID
		id.TenantID = c.TID
		id.Email = strings.ToLower(strings.TrimSpace(c.PreferredUsername))
		at := strings.LastIndexByte(id.Email, '@')
		if at < 1 || at == len(id.Email)-1 {
			return Identity{}, ErrNotWorkAccount
		}
		id.Domain = id.Email[at+1:]
	case "google":
		if c.EmailVerified == nil || !*c.EmailVerified {
			return Identity{}, ErrUnverifiedEmail
		}
		if c.HD == "" {
			return Identity{}, ErrNotWorkAccount
		}
		id.Subject = "google:" + c.Sub
		id.Email = strings.ToLower(strings.TrimSpace(c.Email))
		id.Domain = strings.ToLower(c.HD)
		if !strings.HasSuffix(id.Email, "@"+id.Domain) {
			return Identity{}, ErrNotWorkAccount
		}
	}
	if id.Name == "" {
		id.Name = id.Email
	}
	return id, nil
}

// NewSecret returns n random bytes as base64url, for state, nonce and verifier.
func NewSecret(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// Hash is the SHA-256 hex of s, used to store state without the raw value.
func Hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return fmt.Sprintf("%x", sum[:])
}
