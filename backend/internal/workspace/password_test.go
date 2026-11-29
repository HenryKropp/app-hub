package workspace

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"golang.org/x/crypto/bcrypt"
)

type sentMail struct{ to, subject, text string }

type fakeSender struct {
	mu   sync.Mutex
	sent []sentMail
}

func (f *fakeSender) Send(_ context.Context, to, subject, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sentMail{to, subject, text})
	return nil
}

// The main entry's "Esqueci minha senha" sends one e-mail with a link for
// every company where the e-mail has an account.
func TestEntryForgotListsAllCompanies(t *testing.T) {
	p, _, srv := testPortal(t)
	ctx := context.Background()
	b := browser(t, srv.URL)
	b.want("POST", "/api/auth/setup", map[string]any{"name": "Chefe", "email": "chefe@x.com", "password": "senha-chefe-123"}, 201)
	hash, err := bcrypt.GenerateFromPassword([]byte("senha-ana-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, slug string }{{"Alfa", "alfa"}, {"Bravo", "bravo"}} {
		if _, err := p.create(ctx, c.name, c.slug, sqlc.Person{Name: "Ana", Email: "ana@x.com", PasswordHash: string(hash)}, false); err != nil {
			t.Fatal(err)
		}
	}
	fm := &fakeSender{}
	p.mu.RLock()
	for _, e := range p.entries {
		e.h.SetMail(fm)
	}
	p.mu.RUnlock()
	// The e-mail goes out in the background; wait for it before looking.
	ask := func(method, path string, body any, status int) []byte {
		t.Helper()
		raw := b.want(method, path, body, status)
		p.mu.RLock()
		for _, e := range p.entries {
			e.h.WaitMail()
		}
		p.mu.RUnlock()
		return raw
	}

	raw := ask("POST", "/api/entry/password/forgot", map[string]string{"email": " Ana@X.com "}, 200)
	if !strings.Contains(string(raw), "Se houver uma conta com esse e-mail") {
		t.Fatalf("answer %s", raw)
	}
	if len(fm.sent) != 1 || fm.sent[0].to != "ana@x.com" {
		t.Fatalf("mail %+v", fm.sent)
	}
	text := fm.sent[0].text
	for _, want := range []string{"Alfa", "Bravo", "http://localhost/w/alfa/redefinir-senha#token=", "http://localhost/w/bravo/redefinir-senha#token="} {
		if !strings.Contains(text, want) {
			t.Fatalf("mail lacks %q: %s", want, text)
		}
	}
	// Unknown e-mail: same answer, no e-mail.
	raw2 := ask("POST", "/api/entry/password/forgot", map[string]string{"email": "ninguem@x.com"}, 200)
	if string(raw2) != string(raw) || len(fm.sent) != 1 {
		t.Fatalf("unknown answered %s, mails %d", raw2, len(fm.sent))
	}
	// The principal itself is included.
	ask("POST", "/api/entry/password/forgot", map[string]string{"email": "chefe@x.com"}, 200)
	if len(fm.sent) != 2 || !strings.Contains(fm.sent[1].text, "http://localhost/redefinir-senha#token=") {
		t.Fatalf("principal mail %+v", fm.sent)
	}
	// A company's own route answers only for that company.
	ask("POST", "/w/alfa/api/auth/password/forgot", map[string]string{"email": "ana@x.com"}, 200)
	last := fm.sent[len(fm.sent)-1].text
	if !strings.Contains(last, "/w/alfa/redefinir-senha") || strings.Contains(last, "/w/bravo/") {
		t.Fatalf("company mail %s", last)
	}
	ask("POST", "/w/alfa/api/entry/password/forgot", map[string]string{"email": "ana@x.com"}, 403)
}
