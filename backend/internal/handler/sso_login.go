package handler

// Entrar com Microsoft ou Google (Segurança Fase 1, ADR 050). Any company
// starts the sign-in; the callback lands on the principal (one return
// address registered with each provider), finds the company by the e-mail
// domain and hands the verified identity to that company's handler. The
// browser goes back to the site with ?sso=<code>, which the site turns
// into a sentence.

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HenryKropp/app-hub/backend/internal/access"
	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/sso"
)

// Callback outcomes (the ?sso= codes; "ok" goes to volta or the company root).
const (
	ssoOK              = "ok"
	ssoRequested       = "pedido"
	ssoNoCompany       = "sem-empresa"
	ssoDisabled        = "desativado"
	ssoOtherIdentity   = "outra-identidade"
	ssoExpired         = "expirado"
	ssoFailed          = "erro"
	ssoLinked          = "ligado"
	ssoDomainTaken     = "dominio-ocupado"
	ssoDomainDifferent = "dominio-diferente"
	ssoCallbackRoute   = "GET /api/sso/callback"
)

func (h *Handler) registerSSOLogin(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sso/{provider}/start", h.ssoStart)
	mux.HandleFunc("GET /api/sso/callback", h.ssoCallback)
	mux.HandleFunc("POST /api/people/{id}/sso/release", h.ssoRelease)
}

func providerLabel(name string) string {
	switch name {
	case "microsoft":
		return "Microsoft"
	case "google":
		return "Google"
	}
	return name
}

// safeVolta keeps only an internal path ("/apps/3"), never another site.
func safeVolta(v string) string {
	if len(v) > 500 || !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") || strings.Contains(v, `\`) {
		return ""
	}
	for _, c := range v {
		if c < 0x20 || c == 0x7f {
			return ""
		}
	}
	return v
}

func redirectTo(w http.ResponseWriter, location string) {
	w.Header().Set("Location", location)
	w.WriteHeader(http.StatusFound)
}

// ssoBackPage is the page of this company that shows a sign-in result.
func (h *Handler) ssoBackPage(purpose string) string {
	base := h.basePath()
	switch {
	case purpose == "link":
		return base + "/admin"
	case base == "":
		return "/acesso"
	default:
		return base + "/entrar"
	}
}

// ssoBySlug is the handler of the company with this slug, or nil.
func (h *Handler) ssoBySlug(ctx context.Context, slug string) *Handler {
	if h.workspace != nil && h.workspace.SSOBySlug != nil {
		return h.workspace.SSOBySlug(ctx, slug)
	}
	if slug == h.slug() {
		return h
	}
	return nil
}

// auditSSO records one callback outcome (the callback is a GET, so the
// middleware does not record it).
func (h *Handler) auditSSO(ctx context.Context, actor *int64, outcome string) {
	id, err := h.auditStart(ctx, actor, "sso.started")
	if err != nil {
		slog.Error("sso audit", "err", err)
		return
	}
	h.auditFinish(ctx, id, "sso."+outcome, ssoCallbackRoute, http.StatusFound)
}

// ssoStart: GET /api/sso/{provider}/start?purpose=login|invite&volta=…&convite=…
func (h *Handler) ssoStart(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	purpose := q.Get("purpose")
	if purpose == "" {
		purpose = "login"
	}
	p := h.ssoProviders[r.PathValue("provider")]
	if p == nil || (purpose != "login" && purpose != "invite") {
		redirectTo(w, h.ssoBackPage("login")+"?sso="+ssoFailed)
		return
	}
	invite := ""
	if t := q.Get("convite"); purpose == "invite" && t != "" {
		invite = invitationHash(t)
	}
	url, err := h.beginSSO(r.Context(), w, p, ssoRequest{
		Provider: p.Name, Purpose: purpose, Company: h.slug(), InviteToken: invite, Volta: safeVolta(q.Get("volta")),
	})
	if err != nil {
		slog.Error("begin sso", "err", err)
		redirectTo(w, h.ssoBackPage(purpose)+"?sso="+ssoFailed)
		return
	}
	redirectTo(w, url)
}

// ssoCallback: GET /api/sso/callback?state&code, on the principal only.
func (h *Handler) ssoCallback(w http.ResponseWriter, r *http.Request) {
	if h.ssoHome() != h {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	// The state cookie serves once, whatever happens next.
	http.SetCookie(w, &http.Cookie{Name: ssoStateCookie, Value: "", Path: "/api/sso/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: h.cfg.SecureCookies()})
	fail := func(on *Handler, back, outcome string) {
		on.auditSSO(ctx, nil, outcome)
		redirectTo(w, back+"?sso="+outcome)
	}
	state := r.URL.Query().Get("state")
	c, err := r.Cookie(ssoStateCookie)
	if state == "" || err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(state)) != 1 {
		// Not consumed: the browser that started it can still finish.
		fail(h, h.ssoBackPage("login"), ssoExpired)
		return
	}
	row, err := h.q.UseSSORequest(ctx, sso.Hash(state))
	if errors.Is(err, pgx.ErrNoRows) {
		fail(h, h.ssoBackPage("login"), ssoExpired)
		return
	}
	if err != nil {
		slog.Error("use sso request", "err", err)
		fail(h, h.ssoBackPage("login"), ssoFailed)
		return
	}
	req := ssoRequest{Provider: row.Provider, Purpose: row.Purpose, Company: row.Company, Domain: row.Domain,
		PersonID: row.PersonID.Int64, InviteToken: row.InviteToken, Volta: row.Volta}
	start := h.ssoBySlug(ctx, req.Company)
	if start == nil {
		fail(h, h.ssoBackPage("login"), ssoFailed)
		return
	}
	back := start.ssoBackPage(req.Purpose)
	p := h.ssoProviders[req.Provider]
	code := r.URL.Query().Get("code")
	if p == nil || code == "" { // code is missing when the person cancels at the provider
		fail(start, back, ssoFailed)
		return
	}
	id, err := p.Exchange(ctx, code, row.Verifier, row.Nonce)
	if err != nil {
		outcome := ssoFailed
		if errors.Is(err, sso.ErrNotWorkAccount) || errors.Is(err, sso.ErrUnverifiedEmail) {
			outcome = ssoNoCompany
			if req.Purpose == "link" {
				outcome = ssoDomainDifferent
			}
		} else {
			slog.Warn("sso exchange", "provider", req.Provider, "err", err)
		}
		fail(start, back, outcome)
		return
	}
	if req.Purpose == "link" {
		outcome := start.ssoLinkDomain(ctx, id, req)
		actor := req.PersonID
		start.auditSSO(ctx, &actor, outcome)
		redirectTo(w, back+"?sso="+outcome)
		return
	}
	company, err := h.ssoCompany(ctx, id.Domain, false)
	if err != nil {
		slog.Error("sso company", "err", err)
		fail(start, back, ssoFailed)
		return
	}
	if company == nil {
		fail(start, back, ssoNoCompany)
		return
	}
	linked, ok, err := company.LinkedDomain(ctx, id.Domain)
	if err != nil {
		slog.Error("sso domain", "err", err)
		fail(company, back, ssoFailed)
		return
	}
	if !ok || linked.Provider != id.Provider || (id.Provider == "microsoft" && linked.TenantID != id.TenantID) {
		fail(company, back, ssoNoCompany)
		return
	}
	if company != start {
		req.Volta = "" // a path of another company means nothing here
	}
	redirectTo(w, company.ssoSignIn(w, r, id, req, back))
}

// ssoSignIn runs on the company that owns the identity's domain and
// answers where to send the browser.
func (h *Handler) ssoSignIn(w http.ResponseWriter, r *http.Request, id sso.Identity, req ssoRequest, back string) string {
	outcome, actor := h.ssoSignInOutcome(w, r, id)
	h.auditSSO(r.Context(), actor, outcome)
	if outcome != ssoOK {
		return back + "?sso=" + outcome
	}
	if req.Volta != "" {
		return req.Volta
	}
	return h.cookiePath()
}

func (h *Handler) ssoSignInOutcome(w http.ResponseWriter, r *http.Request, id sso.Identity) (string, *int64) {
	ctx := r.Context()
	p, err := h.q.GetPersonByEmailFold(ctx, id.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return h.ssoNewPerson(w, r, id)
	}
	if err != nil {
		slog.Error("sso person", "err", err)
		return ssoFailed, nil
	}
	actor := p.ID
	if p.DisabledAt.Valid {
		return ssoDisabled, &actor
	}
	if !p.SsoSubject.Valid {
		_, err := h.q.BindPersonSSOSubject(ctx, sqlc.BindPersonSSOSubjectParams{ID: p.ID, Subject: id.Subject})
		if isUnique(err) {
			return ssoOtherIdentity, &actor // the identity is bound to someone else here
		}
		if err != nil {
			slog.Error("bind sso subject", "err", err)
			return ssoFailed, &actor
		}
		// Re-read: someone else may have bound it at the same moment.
		if p, err = h.q.GetPerson(ctx, p.ID); err != nil {
			slog.Error("sso person", "err", err)
			return ssoFailed, &actor
		}
	}
	if p.SsoSubject.String != id.Subject {
		return ssoOtherIdentity, &actor
	}
	if err := h.startSession(w, r, p.ID, id.Provider); err != nil {
		slog.Error("sso session", "err", err)
		return ssoFailed, &actor
	}
	return ssoOK, &actor
}

// ssoNewPerson: a pending invitation for the e-mail creates the person;
// otherwise a membership request (with the e-mail proven) waits for approval.
func (h *Handler) ssoNewPerson(w http.ResponseWriter, r *http.Request, id sso.Identity) (string, *int64) {
	ctx := r.Context()
	tx, err := h.membershipTx(ctx)
	if err != nil {
		slog.Error("sso membership tx", "err", err)
		return ssoFailed, nil
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(731940218)`); err != nil {
		slog.Error("lock invitations", "err", err)
		return ssoFailed, nil
	}
	name := strings.TrimSpace(id.Name)
	if name == "" {
		name = id.Email
	}
	if utf8.RuneCountInString(name) > 120 {
		name = string([]rune(name)[:120])
	}
	var invitationID, roleID int64
	var areas []int64
	err = tx.QueryRow(ctx, `SELECT id, role_id, area_ids FROM membership_invitations
        WHERE lower(email)=$1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at>now()
        ORDER BY id DESC LIMIT 1 FOR UPDATE`, id.Email).Scan(&invitationID, &roleID, &areas)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(731940217)`); err != nil {
			slog.Error("lock membership requests", "err", err)
			return ssoFailed, nil
		}
		var count int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM membership_requests WHERE status='pending'`).Scan(&count); err != nil {
			slog.Error("count membership requests", "err", err)
			return ssoFailed, nil
		}
		if count >= 200 {
			return ssoFailed, nil
		}
		// A pending request from the form becomes a proven one.
		if _, err = tx.Exec(ctx, `INSERT INTO membership_requests(name,email,via_sso) VALUES($1,$2,$3)
            ON CONFLICT (email) WHERE status='pending' DO UPDATE SET name=EXCLUDED.name, via_sso=EXCLUDED.via_sso`,
			name, id.Email, id.Provider); err != nil {
			slog.Error("sso membership request", "err", err)
			return ssoFailed, nil
		}
		if err = tx.Commit(ctx); err != nil {
			slog.Error("commit sso membership request", "err", err)
			return ssoFailed, nil
		}
		return ssoRequested, nil
	}
	if err != nil {
		slog.Error("sso invitation", "err", err)
		return ssoFailed, nil
	}
	qtx := h.q.WithTx(tx)
	person, err := qtx.CreatePerson(ctx, sqlc.CreatePersonParams{Name: name, Email: id.Email, RoleID: roleID})
	if err != nil {
		slog.Error("create sso person", "err", err)
		return ssoFailed, nil
	}
	if err = addAreaMembers(ctx, tx, person.ID, areas); err != nil {
		slog.Error("sso person areas", "err", err)
		return ssoFailed, nil
	}
	if _, err = qtx.BindPersonSSOSubject(ctx, sqlc.BindPersonSSOSubjectParams{ID: person.ID, Subject: id.Subject}); err != nil {
		if isUnique(err) {
			return ssoOtherIdentity, nil
		}
		slog.Error("bind sso subject", "err", err)
		return ssoFailed, nil
	}
	if _, err = tx.Exec(ctx, `UPDATE membership_invitations SET accepted_at=now() WHERE id=$1`, invitationID); err != nil {
		slog.Error("consume invitation", "err", err)
		return ssoFailed, nil
	}
	if err = tx.Commit(ctx); err != nil {
		slog.Error("commit sso person", "err", err)
		return ssoFailed, nil
	}
	actor := person.ID
	if err := h.startSession(w, r, person.ID, id.Provider); err != nil {
		slog.Error("sso session", "err", err)
		return ssoFailed, &actor
	}
	return ssoOK, &actor
}

// ssoLinkDomain finishes "Ligar com Microsoft/Google": the account must be
// of the domain asked for, and no other company may hold the domain.
func (h *Handler) ssoLinkDomain(ctx context.Context, id sso.Identity, req ssoRequest) string {
	p, err := h.q.GetPerson(ctx, req.PersonID)
	if err != nil || p.DisabledAt.Valid {
		return ssoFailed
	}
	role, err := h.q.GetRole(ctx, p.RoleID)
	if err != nil || !slices.Contains(role.Permissions, access.ManagePeople) {
		return ssoFailed
	}
	if id.Domain != req.Domain {
		return ssoDomainDifferent
	}
	// Each company keeps its sso_domains in its own schema, so no unique
	// index stops two companies linking the same domain at once (both would
	// pass the check below before either inserts). A transaction-scoped
	// advisory lock on the domain, taken in the principal's database (the SSO
	// home; advisory locks are per database, shared by every company schema),
	// serializes check + upsert: the second link waits until the first has
	// written, then sees the domain taken. The lock ends with the deferred
	// rollback, after the upsert (autocommit on the company pool) is done.
	lock, err := h.ssoHome().membershipTx(ctx)
	if err != nil {
		slog.Error("sso link lock tx", "err", err)
		return ssoFailed
	}
	defer lock.Rollback(ctx)
	if _, err := lock.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('sso_domain:'||$1))`, req.Domain); err != nil {
		slog.Error("sso link lock", "err", err)
		return ssoFailed
	}
	owner, err := h.ssoCompany(ctx, req.Domain, true)
	if err != nil {
		slog.Error("sso link owner", "err", err)
		return ssoFailed
	}
	if owner != nil && owner != h {
		return ssoDomainTaken
	}
	if err := h.q.UpsertSSODomain(ctx, sqlc.UpsertSSODomainParams{
		Domain: req.Domain, Provider: id.Provider, TenantID: id.TenantID, LinkedBy: pgtype.Int8{Int64: req.PersonID, Valid: true},
	}); err != nil {
		slog.Error("link sso domain", "err", err)
		return ssoFailed
	}
	return ssoLinked
}

// ssoRequiredProvider is the provider this company makes the person use
// instead of a password, or "". People who manage people, and people whose
// e-mail is outside the domain, keep the password.
func (h *Handler) ssoRequiredProvider(ctx context.Context, p sqlc.Person) (string, error) {
	return h.ssoRequiredForRole(ctx, p.Email, p.RoleID)
}

// ssoRequiredForRole is ssoRequiredProvider for an e-mail and role that may
// not be a person yet (an invitation being accepted).
func (h *Handler) ssoRequiredForRole(ctx context.Context, email string, roleID int64) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	at := strings.LastIndexByte(email, '@')
	if at < 0 {
		return "", nil
	}
	d, ok, err := h.LinkedDomain(ctx, email[at+1:])
	if err != nil || !ok || !d.Required {
		return "", err
	}
	role, err := h.q.GetRole(ctx, roleID)
	if err != nil {
		return "", err
	}
	if slices.Contains(role.Permissions, access.ManagePeople) {
		return "", nil
	}
	return d.Provider, nil
}

// ssoRelease lets the person's e-mail be bound to a new company account
// (e.g. the account was recreated) and ends the person's sessions.
func (h *Handler) ssoRelease(w http.ResponseWriter, r *http.Request) {
	_, acc, ok := h.requirePerm(w, r, access.ManagePeople)
	if !ok {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "Pessoa não encontrada.")
		return
	}
	if !h.mayActOnPerson(w, r.Context(), acc, id, "Você não pode liberar a conta de quem tem mais permissões que você.") {
		return
	}
	errNotFound := errors.New("not found")
	err := h.q.InTx(r.Context(), func(q *sqlc.Queries) error {
		n, err := q.ReleasePersonSSOSubject(r.Context(), id)
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound
		}
		return endPersonSessions(r.Context(), q, id, "")
	})
	if errors.Is(err, errNotFound) {
		writeError(w, http.StatusNotFound, "Pessoa não encontrada.")
		return
	}
	if err != nil {
		internalError(w, "release sso", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// addAreaMembers puts the person in the areas (those that still exist).
func addAreaMembers(ctx context.Context, tx pgx.Tx, personID int64, areas []int64) error {
	if len(areas) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO area_members(area_id, person_id) SELECT id, $2 FROM areas WHERE id = ANY($1) ON CONFLICT DO NOTHING`, areas, personID)
	return err
}

// cleanAreaIDs drops repeats and says whether every id names an area.
func cleanAreaIDs(ctx context.Context, tx pgx.Tx, ids []int64) ([]int64, bool, error) {
	out := []int64{}
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return out, true, nil
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM areas WHERE id = ANY($1)`, out).Scan(&n); err != nil {
		return nil, false, err
	}
	return out, n == len(out), nil
}
