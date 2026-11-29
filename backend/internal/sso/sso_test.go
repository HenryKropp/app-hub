package sso_test

import (
	"context"
	"errors"
	"testing"

	"github.com/HenryKropp/app-hub/backend/internal/sso"
	"github.com/HenryKropp/app-hub/backend/internal/sso/ssotest"
)

func setup(t *testing.T, kind string) (*ssotest.Server, *sso.Provider) {
	t.Helper()
	srv := ssotest.New(kind, "cliente-ziv")
	t.Cleanup(srv.Close)
	p, err := sso.NewForTest(context.Background(), kind, srv.URL, "cliente-ziv", "segredo", "https://ziv.test/api/sso/callback")
	if err != nil {
		t.Fatal(err)
	}
	return srv, p
}

func login(t *testing.T, srv *ssotest.Server, p *sso.Provider, claims map[string]any, verifier, nonce string) (sso.Identity, error) {
	t.Helper()
	code, err := srv.Authorize(p.AuthURL("estado", "nonce-certo", "verificador-certo-com-43-caracteres-no-minimo-xx"), claims)
	if err != nil {
		t.Fatal(err)
	}
	return p.Exchange(context.Background(), code, verifier, nonce)
}

const goodVerifier = "verificador-certo-com-43-caracteres-no-minimo-xx"

func TestGoogleExchange(t *testing.T) {
	srv, p := setup(t, "google")
	id, err := login(t, srv, p, map[string]any{"sub": "123", "email": "Ana@Acme.com.br", "email_verified": true, "hd": "acme.com.br", "name": "Ana"}, goodVerifier, "nonce-certo")
	if err != nil {
		t.Fatal(err)
	}
	want := sso.Identity{Provider: "google", Subject: "google:123", Email: "ana@acme.com.br", Name: "Ana", Domain: "acme.com.br"}
	if id != want {
		t.Fatalf("got %+v, want %+v", id, want)
	}
}

func TestGoogleRejectsUnverified(t *testing.T) {
	srv, p := setup(t, "google")
	_, err := login(t, srv, p, map[string]any{"sub": "1", "email": "a@acme.com", "email_verified": false, "hd": "acme.com"}, goodVerifier, "nonce-certo")
	if !errors.Is(err, sso.ErrUnverifiedEmail) {
		t.Fatalf("err = %v", err)
	}
}

func TestGoogleRejectsNoHD(t *testing.T) {
	srv, p := setup(t, "google")
	_, err := login(t, srv, p, map[string]any{"sub": "1", "email": "a@gmail.com", "email_verified": true}, goodVerifier, "nonce-certo")
	if !errors.Is(err, sso.ErrNotWorkAccount) {
		t.Fatalf("err = %v", err)
	}
}

func TestMicrosoftExchange(t *testing.T) {
	srv, p := setup(t, "microsoft")
	id, err := login(t, srv, p, map[string]any{"sub": "s", "oid": "o-1", "tid": "t-1", "preferred_username": "Bia@Acme.COM", "name": "Bia"}, goodVerifier, "nonce-certo")
	if err != nil {
		t.Fatal(err)
	}
	want := sso.Identity{Provider: "microsoft", Subject: "microsoft:t-1:o-1", Email: "bia@acme.com", Name: "Bia", TenantID: "t-1", Domain: "acme.com"}
	if id != want {
		t.Fatalf("got %+v, want %+v", id, want)
	}
}

func TestMicrosoftRejectsIssuerTidMismatch(t *testing.T) {
	srv, p := setup(t, "microsoft")
	_, err := login(t, srv, p, map[string]any{"sub": "s", "oid": "o", "tid": "t-1", "iss": srv.URL + "/t-2/v2.0", "preferred_username": "a@acme.com"}, goodVerifier, "nonce-certo")
	if err == nil {
		t.Fatal("token from another tenant's issuer was accepted")
	}
}

func TestMicrosoftRejectsMissingClaims(t *testing.T) {
	srv, p := setup(t, "microsoft")
	_, err := login(t, srv, p, map[string]any{"sub": "s", "tid": "t-1", "preferred_username": "a@acme.com"}, goodVerifier, "nonce-certo")
	if err == nil {
		t.Fatal("token without oid was accepted")
	}
}

func TestRejectsWrongNonce(t *testing.T) {
	srv, p := setup(t, "google")
	_, err := login(t, srv, p, map[string]any{"sub": "1", "email": "a@acme.com", "email_verified": true, "hd": "acme.com"}, goodVerifier, "outro-nonce")
	if err == nil {
		t.Fatal("wrong nonce accepted")
	}
}

func TestRejectsBadPKCE(t *testing.T) {
	srv, p := setup(t, "google")
	_, err := login(t, srv, p, map[string]any{"sub": "1", "email": "a@acme.com", "email_verified": true, "hd": "acme.com"}, "verificador-errado-com-43-caracteres-no-minimo", "nonce-certo")
	if err == nil {
		t.Fatal("wrong PKCE verifier accepted")
	}
}

func TestRejectsWrongAudience(t *testing.T) {
	srv, p := setup(t, "google")
	_, err := login(t, srv, p, map[string]any{"aud": "outro-app", "sub": "1", "email": "a@acme.com", "email_verified": true, "hd": "acme.com"}, goodVerifier, "nonce-certo")
	if err == nil {
		t.Fatal("token for another app accepted")
	}
}
