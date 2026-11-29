package handler

// SSO domains (Segurança Fase 1, ADR 050): a company links its e-mail
// domain to Microsoft or Google, may require it, and may unlink it. The
// first company to link a domain keeps it (no DNS proof, Henry's decision).

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HenryKropp/app-hub/backend/internal/access"
	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/sso"
)

const (
	ssoStateCookie  = "hub_sso_state"
	ssoRequestTTL   = 10 * time.Minute
	msgDomainTaken  = "Esse domínio já está ligado a outra empresa no Ziv. Fale com o suporte da Ziv."
	msgDomainBad    = "Digite só o domínio da empresa, por exemplo empresa.com.br."
	msgDomainPublic = "Use o domínio da sua empresa, não o de um e-mail pessoal (como gmail.com)."
)

// personalDomains are free e-mail services: nobody may link them.
var personalDomains = map[string]bool{
	"gmail.com": true, "googlemail.com": true, "outlook.com": true, "outlook.com.br": true,
	"hotmail.com": true, "hotmail.com.br": true, "live.com": true, "msn.com": true,
	"yahoo.com": true, "yahoo.com.br": true, "icloud.com": true, "me.com": true, "mac.com": true,
	"uol.com.br": true, "bol.com.br": true, "terra.com.br": true, "proton.me": true, "protonmail.com": true,
}

// normalizeDomain lowercases and trims a domain, dropping one leading "@".
// msg is non-empty when the domain cannot be linked.
func normalizeDomain(raw string) (domain, msg string) {
	d := strings.ToLower(strings.TrimSpace(raw))
	d = strings.TrimPrefix(d, "@")
	if d == "" || len(d) > 253 || !strings.Contains(d, ".") || strings.HasPrefix(d, ".") || strings.HasSuffix(d, ".") || strings.Contains(d, "..") {
		return "", msgDomainBad
	}
	for _, c := range d {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '-') {
			return "", msgDomainBad
		}
	}
	if personalDomains[d] {
		return "", msgDomainPublic
	}
	return d, ""
}

// ssoRequest is one sign-in in progress (a row of sso_requests in the SSO
// home). Raw state, nonce and verifier exist only here and in the browser.
type ssoRequest struct {
	Provider    string
	Purpose     string // login | link | invite
	Company     string // slug of the company that started it
	Domain      string // link: the domain being linked
	PersonID    int64  // link: the manager linking
	InviteToken string
	Volta       string
}

// ssoHome is the handler whose root URL receives the callback (the principal).
func (h *Handler) ssoHome() *Handler {
	if h.workspace != nil && h.workspace.SSOHome != nil {
		if home := h.workspace.SSOHome(); home != nil {
			return home
		}
	}
	return h
}

func (h *Handler) slug() string {
	if h.workspace != nil && h.workspace.Slug != "" {
		return h.workspace.Slug
	}
	return "principal"
}

// ssoCompany is the company handler that linked domain, or nil. strict is
// for linking (see WorkspaceOptions.SSOCompany).
func (h *Handler) ssoCompany(ctx context.Context, domain string, strict bool) (*Handler, error) {
	if h.workspace != nil && h.workspace.SSOCompany != nil {
		return h.workspace.SSOCompany(ctx, domain, strict)
	}
	_, ok, err := h.LinkedDomain(ctx, domain)
	if err != nil || !ok {
		return nil, err
	}
	return h, nil
}

// LinkedDomain is this company's row for domain, if it linked it.
func (h *Handler) LinkedDomain(ctx context.Context, domain string) (sqlc.SsoDomain, bool, error) {
	d, err := h.q.GetSSODomain(ctx, domain)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.SsoDomain{}, false, nil
	}
	if err != nil {
		return sqlc.SsoDomain{}, false, err
	}
	return d, true, nil
}

// beginSSO stores the request in the SSO home, sets the state cookie and
// answers the provider address the browser goes to.
func (h *Handler) beginSSO(ctx context.Context, w http.ResponseWriter, p *sso.Provider, req ssoRequest) (string, error) {
	state, err := sso.NewSecret(32)
	if err != nil {
		return "", err
	}
	nonce, err := sso.NewSecret(32)
	if err != nil {
		return "", err
	}
	verifier, err := sso.NewSecret(48)
	if err != nil {
		return "", err
	}
	home := h.ssoHome()
	if err := home.q.CreateSSORequest(ctx, sqlc.CreateSSORequestParams{
		State: sso.Hash(state), Provider: p.Name, Nonce: nonce, Verifier: verifier, Purpose: req.Purpose,
		Company: req.Company, Domain: req.Domain, PersonID: pgtype.Int8{Int64: req.PersonID, Valid: req.PersonID != 0},
		InviteToken: req.InviteToken, Volta: req.Volta,
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(ssoRequestTTL), Valid: true},
	}); err != nil {
		return "", err
	}
	http.SetCookie(w, &http.Cookie{
		Name: ssoStateCookie, Value: state, Path: "/api/sso/", MaxAge: int(ssoRequestTTL / time.Second),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: h.cfg.SecureCookies(),
	})
	return p.AuthURL(state, nonce, verifier), nil
}

func (h *Handler) registerSSODomains(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/security/sso", h.ssoSettings)
	mux.HandleFunc("POST /api/security/sso/link", h.ssoLink)
	mux.HandleFunc("PUT /api/security/sso/domains/{domain}", h.ssoSetRequired)
	mux.HandleFunc("DELETE /api/security/sso/domains/{domain}", h.ssoUnlink)
}

// configuredSSOProviders are the names of the providers with keys, sorted
// (never nil, so the site always gets a list).
func (h *Handler) configuredSSOProviders() []string {
	providers := make([]string, 0, len(h.ssoProviders))
	for name, p := range h.ssoProviders {
		if p != nil {
			providers = append(providers, name)
		}
	}
	slices.Sort(providers)
	return providers
}

// inviteSSO is the provider this company linked for the e-mail's domain
// (when that provider has keys here) and whether the domain is required.
func (h *Handler) inviteSSO(ctx context.Context, email string) (provider string, required bool) {
	at := strings.LastIndexByte(email, '@')
	if at < 0 {
		return "", false
	}
	d, ok, err := h.LinkedDomain(ctx, strings.ToLower(email[at+1:]))
	if err != nil || !ok || h.ssoProviders[d.Provider] == nil {
		return "", false
	}
	return d.Provider, d.Required
}

type ssoDomainOut struct {
	Domain   string    `json:"domain"`
	Provider string    `json:"provider"`
	Required bool      `json:"required"`
	LinkedAt time.Time `json:"linked_at"`
}

func (h *Handler) ssoSettings(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := h.requirePerm(w, r, access.ManagePeople); !ok {
		return
	}
	providers := h.configuredSSOProviders()
	rows, err := h.q.ListSSODomains(r.Context())
	if err != nil {
		internalError(w, "list sso domains", err)
		return
	}
	domains := make([]ssoDomainOut, 0, len(rows))
	for _, d := range rows {
		domains = append(domains, ssoDomainOut{Domain: d.Domain, Provider: d.Provider, Required: d.Required, LinkedAt: d.LinkedAt.Time})
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": providers, "domains": domains})
}

// ssoLink starts a link flow: the manager signs in with the provider, and
// the callback (on the principal) links the domain if the account proves it.
func (h *Handler) ssoLink(w http.ResponseWriter, r *http.Request) {
	me, _, ok := h.requirePerm(w, r, access.ManagePeople)
	if !ok {
		return
	}
	var b struct {
		Domain   string `json:"domain"`
		Provider string `json:"provider"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	p := h.ssoProviders[b.Provider]
	if p == nil {
		writeError(w, http.StatusBadRequest, "Esse jeito de entrar não está disponível no Ziv.")
		return
	}
	domain, msg := normalizeDomain(b.Domain)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	owner, err := h.ssoCompany(r.Context(), domain, true)
	if err != nil {
		internalError(w, "sso company", err)
		return
	}
	if owner != nil && owner != h {
		writeError(w, http.StatusConflict, msgDomainTaken)
		return
	}
	url, err := h.beginSSO(r.Context(), w, p, ssoRequest{Provider: p.Name, Purpose: "link", Company: h.slug(), Domain: domain, PersonID: me.ID})
	if err != nil {
		internalError(w, "begin sso link", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": url})
}

// ssoSetRequired turns "exigir a conta da empresa" on or off. Turning it on
// ends, in the same transaction, the sessions not opened with Microsoft or
// Google of people with an e-mail in the domain who do not manage people.
func (h *Handler) ssoSetRequired(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := h.requirePerm(w, r, access.ManagePeople); !ok {
		return
	}
	var b struct {
		Required bool `json:"required"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	domain, _ := normalizeDomain(r.PathValue("domain"))
	errNotLinked := errors.New("not linked")
	err := h.q.InTx(r.Context(), func(q *sqlc.Queries) error {
		n, err := q.SetSSODomainRequired(r.Context(), sqlc.SetSSODomainRequiredParams{Domain: domain, Required: b.Required})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotLinked
		}
		if b.Required {
			_, err = q.DropRequiredPasswordSessions(r.Context(), domain)
		}
		return err
	})
	if errors.Is(err, errNotLinked) {
		writeError(w, http.StatusNotFound, "Domínio não encontrado.")
		return
	}
	if err != nil {
		internalError(w, "sso required", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ssoUnlink(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := h.requirePerm(w, r, access.ManagePeople); !ok {
		return
	}
	domain, _ := normalizeDomain(r.PathValue("domain"))
	n, err := h.q.DeleteSSODomain(r.Context(), domain)
	if err != nil {
		internalError(w, "sso unlink", err)
		return
	}
	if n == 0 {
		writeError(w, http.StatusNotFound, "Domínio não encontrado.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
