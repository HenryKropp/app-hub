package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/HenryKropp/app-hub/backend/internal/access"
	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/egress"
	"github.com/HenryKropp/app-hub/backend/internal/governance"
	"github.com/HenryKropp/app-hub/backend/internal/risk"
	"github.com/HenryKropp/app-hub/backend/internal/shared/deploy"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// EgressControl is the server side of the site rules (the porteiro): it
// rewrites an app's rules (appID 0 = every app) and restarts the company's
// boxes when the block is switched. nil = no Podman here (tests, dev).
type EgressControl interface {
	RefreshRules(ctx context.Context, appID int64) error
	RestartCompany(ctx context.Context) error
}

// SetEgress plugs in the porteiro control.
func (h *Handler) SetEgress(e EgressControl) { h.egress = e }

func (h *Handler) refreshEgress(ctx context.Context, appID int64) {
	if h.egress == nil {
		return
	}
	if err := h.egress.RefreshRules(context.WithoutCancel(ctx), appID); err != nil {
		slog.Warn("egress refresh", "app", appID, "err", err)
	}
}

// siteUseDays is how far back the site pages look.
const siteUseDays = 30

func sinceDays(n int) pgtype.Date {
	return pgtype.Date{Time: time.Now().UTC().AddDate(0, 0, -n), Valid: true}
}

// managesSites: the admin, or TI while TI approval is on.
func managesSites(acc *access.Person) bool {
	return acc != nil && (acc.Has(access.ManageRoles) || (acc.ITOn && acc.Has(access.ApproveIT)))
}

func (h *Handler) requireSites(w http.ResponseWriter, r *http.Request) (sqlc.Person, bool) {
	me, ok := h.currentPerson(w, r)
	if !ok {
		return me, false
	}
	acc, err := h.loadAccess(r.Context(), me)
	if err != nil {
		internalError(w, "load access", err)
		return me, false
	}
	if !managesSites(acc) {
		writeError(w, http.StatusForbidden, "Você não tem permissão para isso.")
		return me, false
	}
	return me, true
}

// auditSites writes one named line in the security audit.
func (h *Handler) auditSites(ctx context.Context, actorID int64, action string) {
	if _, err := h.q.SecurityDB().Exec(ctx, `INSERT INTO security_audit (actor_id, action, route) VALUES ($1, $2, 'sites')`, optInt8(actorID), action); err != nil {
		slog.Error("sites audit failed", "action", action)
	}
}

// siteEntry reads a site as people type it: lower case, no "https://",
// path or port. ok is false when it is not a site.
func siteEntry(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	return s, egress.ValidEntry(s)
}

func (h *Handler) forbiddenList(ctx context.Context) ([]sqlc.ForbiddenSite, []string, error) {
	rows, err := h.q.ListForbiddenSites(ctx)
	hosts := make([]string, len(rows))
	for i, r := range rows {
		hosts[i] = r.Host
	}
	return rows, hosts, err
}

type undecidedJSON struct {
	AppID    int64     `json:"app_id"`
	AppName  string    `json:"app_name"`
	Host     string    `json:"host"`
	LastAt   time.Time `json:"last_at"`
	BytesOut int64     `json:"bytes_out"`
	BytesIn  int64     `json:"bytes_in"`
}

// getSites answers GET /api/governance/sites: the switch, the forbidden
// list and the sites apps used that no one decided yet.
func (h *Handler) getSites(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireSites(w, r); !ok {
		return
	}
	ctx := r.Context()
	s, err := h.q.GetEgressSettings(ctx)
	if err != nil {
		internalError(w, "egress settings", err)
		return
	}
	rows, forbidden, err := h.forbiddenList(ctx)
	if err != nil {
		internalError(w, "forbidden sites", err)
		return
	}
	type forbiddenJSON struct {
		Host    string    `json:"host"`
		Note    string    `json:"note"`
		AddedAt time.Time `json:"added_at"`
	}
	fl := make([]forbiddenJSON, len(rows))
	for i, f := range rows {
		fl[i] = forbiddenJSON{Host: f.Host, Note: f.Note, AddedAt: f.AddedAt.Time}
	}
	allowedRows, err := h.q.ListAllowedSitesByApp(ctx)
	if err != nil {
		internalError(w, "allowed sites", err)
		return
	}
	allowed := map[int64][]string{}
	for _, a := range allowedRows {
		allowed[a.AppID] = a.ExternalDomains
	}
	use, err := h.q.ListUndecidedSiteUse(ctx, sinceDays(siteUseDays))
	if err != nil {
		internalError(w, "site use", err)
		return
	}
	undecided := []undecidedJSON{}
	for _, u := range use {
		rules := egress.Rules{Allowed: allowed[u.AppID], Forbidden: forbidden, Block: true}
		if rules.Decide(u.Host) != egress.NotListed {
			continue // liberated by a wildcard, or forbidden
		}
		undecided = append(undecided, undecidedJSON{AppID: u.AppID, AppName: u.AppName, Host: u.Host,
			LastAt: u.LastAt.Time, BytesOut: u.BytesOut, BytesIn: u.BytesIn})
	}
	writeJSON(w, http.StatusOK, map[string]any{"block": s.EgressBlock, "test_new_sites": s.EgressTestNewSites,
		"forbidden": fl, "undecided": undecided})
}

// updateSitesSettings answers PUT /api/governance/sites/settings.
func (h *Handler) updateSitesSettings(w http.ResponseWriter, r *http.Request) {
	me, ok := h.requireSites(w, r)
	if !ok {
		return
	}
	var b struct {
		Block        bool   `json:"block"`
		TestNewSites string `json:"test_new_sites"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if b.TestNewSites != "wait" && b.TestNewSites != "pass" {
		writeError(w, http.StatusBadRequest, "Escolha o que acontece com site novo em teste.")
		return
	}
	ctx := r.Context()
	before, err := h.q.GetEgressSettings(ctx)
	if err != nil {
		internalError(w, "egress settings", err)
		return
	}
	if err := h.q.SetEgressSettings(ctx, sqlc.SetEgressSettingsParams{EgressBlock: b.Block, EgressTestNewSites: b.TestNewSites}); err != nil {
		internalError(w, "set egress settings", err)
		return
	}
	if b.TestNewSites != before.EgressTestNewSites {
		h.auditSites(ctx, me.ID, map[string]string{"wait": "site novo em teste: espera a TI", "pass": "site novo em teste: passa e fica anotado"}[b.TestNewSites])
	}
	if b.Block != before.EgressBlock {
		h.auditSites(ctx, me.ID, map[bool]string{true: "trava de sites ligada", false: "trava de sites desligada"}[b.Block])
		// The block changes how each box is started: restart them.
		if h.egress != nil {
			if err := h.egress.RestartCompany(context.WithoutCancel(ctx)); err != nil {
				slog.Warn("egress restart", "err", err)
			}
		}
	}
	writeJSON(w, http.StatusOK, b)
}

// forbidSite answers POST /api/governance/sites/forbidden.
func (h *Handler) forbidSite(w http.ResponseWriter, r *http.Request) {
	me, ok := h.requireSites(w, r)
	if !ok {
		return
	}
	var b struct {
		Host string `json:"host"`
		Note string `json:"note"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	host, ok := siteEntry(b.Host)
	host = strings.TrimPrefix(host, "*.") // forbidding a domain forbids what is under it
	b.Note = strings.TrimSpace(b.Note)
	if !ok || utf8.RuneCountInString(b.Note) > 200 {
		writeError(w, http.StatusBadRequest, "Informe o site sem https://, caminho ou porta (ex.: wetransfer.com), e uma nota de até 200 caracteres.")
		return
	}
	ctx := r.Context()
	if err := h.q.AddForbiddenSite(ctx, sqlc.AddForbiddenSiteParams{Host: host, Note: b.Note, AddedBy: optInt8(me.ID)}); err != nil {
		internalError(w, "forbid site", err)
		return
	}
	h.auditSites(ctx, me.ID, "site proibido: "+host)
	h.refreshEgress(ctx, 0)
	writeJSON(w, http.StatusOK, map[string]string{"host": host})
}

// unforbidSite answers DELETE /api/governance/sites/forbidden/{host}.
func (h *Handler) unforbidSite(w http.ResponseWriter, r *http.Request) {
	me, ok := h.requireSites(w, r)
	if !ok {
		return
	}
	host := strings.ToLower(strings.TrimSpace(r.PathValue("host")))
	ctx := r.Context()
	n, err := h.q.RemoveForbiddenSite(ctx, host)
	if err != nil {
		internalError(w, "unforbid site", err)
		return
	}
	if n == 0 {
		writeError(w, http.StatusNotFound, "Este site não está na lista de proibidos.")
		return
	}
	h.auditSites(ctx, me.ID, "site não é mais proibido: "+host)
	h.refreshEgress(ctx, 0)
	writeJSON(w, http.StatusOK, map[string]string{"host": host})
}

// allowSite answers POST /api/apps/{id}/sites/allow.
func (h *Handler) allowSite(w http.ResponseWriter, r *http.Request) {
	me, ok := h.requireSites(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "App inválido.")
		return
	}
	ctx := r.Context()
	a, err := h.q.GetApp(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "App não encontrado.")
		return
	} else if err != nil {
		internalError(w, "get app", err)
		return
	}
	var b struct {
		Host string `json:"host"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	host, ok := siteEntry(b.Host)
	if !ok {
		writeError(w, http.StatusBadRequest, manifestSitesHint)
		return
	}
	_, forbidden, err := h.forbiddenList(ctx)
	if err != nil {
		internalError(w, "forbidden sites", err)
		return
	}
	if egress.IsForbidden(host, forbidden) {
		writeForbiddenSites(w, []string{host})
		return
	}
	if err := h.q.AddAppAllowedSites(ctx, sqlc.AddAppAllowedSitesParams{AppID: a.ID, Hosts: []string{host}}); err != nil {
		internalError(w, "allow site", err)
		return
	}
	h.auditSites(ctx, me.ID, "site liberado para "+a.Name+": "+host)
	h.refreshEgress(ctx, a.ID)
	writeJSON(w, http.StatusOK, map[string]string{"host": host})
}

const manifestSitesHint = "Informe o site sem https://, caminho ou porta; curinga só no começo (*.exemplo.com)."

type appSiteJSON struct {
	Host     string     `json:"host"`
	Status   string     `json:"status"` // liberado | proibido | sem_decisao
	Origins  []string   `json:"origins"`
	LastAt   *time.Time `json:"last_at"`
	BytesOut int64      `json:"bytes_out"`
	BytesIn  int64      `json:"bytes_in"`
	Blocked  int64      `json:"blocked"`
}

// appSites answers GET /api/apps/{id}/sites: each site the app used in 30
// days, and each liberated one, with where, when and how much.
func (h *Handler) appSites(w http.ResponseWriter, r *http.Request) {
	a, _, acc, can, ok := h.appFor(w, r)
	if !ok {
		return
	}
	if !can.Tech && !can.Access && !managesSites(acc) {
		writeError(w, http.StatusForbidden, "Você não pode ver os sites deste app.")
		return
	}
	ctx := r.Context()
	allowed, err := h.q.GetAppAllowedSites(ctx, a.ID)
	if err != nil {
		internalError(w, "allowed sites", err)
		return
	}
	_, forbidden, err := h.forbiddenList(ctx)
	if err != nil {
		internalError(w, "forbidden sites", err)
		return
	}
	use, err := h.q.ListAppSiteUse(ctx, sqlc.ListAppSiteUseParams{AppID: a.ID, Since: sinceDays(siteUseDays)})
	if err != nil {
		internalError(w, "site use", err)
		return
	}
	rules := egress.Rules{Allowed: allowed, Forbidden: forbidden, Block: true}
	status := func(host string) string {
		switch rules.Decide(host) {
		case egress.Forbidden:
			return "proibido"
		case egress.Passed:
			return "liberado"
		}
		return "sem_decisao"
	}
	by := map[string]*appSiteJSON{}
	var order []string
	for _, u := range use {
		s := by[u.Host]
		if s == nil {
			s = &appSiteJSON{Host: u.Host, Status: status(u.Host), Origins: []string{}}
			by[u.Host] = s
			order = append(order, u.Host)
		}
		if !containsStr(s.Origins, u.Origin) {
			s.Origins = append(s.Origins, u.Origin)
		}
		if t := u.LastAt.Time; s.LastAt == nil || t.After(*s.LastAt) {
			s.LastAt = &t
		}
		if u.Decision == string(egress.Passed) {
			s.BytesOut += u.BytesOut
			s.BytesIn += u.BytesIn
		} else {
			s.Blocked += u.Connections
		}
	}
	for _, host := range allowed {
		if by[host] == nil {
			by[host] = &appSiteJSON{Host: host, Status: status(host), Origins: []string{}}
			order = append(order, host)
		}
	}
	out := appSitesJSON{Sites: make([]appSiteJSON, 0, len(order))}
	for _, host := range order {
		sort.Strings(by[host].Origins)
		out.Sites = append(out.Sites, *by[host])
	}
	var at *time.Time
	if err := h.q.SecurityDB().QueryRow(ctx, `SELECT pc_sites_note, pc_sites_note_at FROM apps WHERE id = $1`, a.ID).Scan(&out.PCNote, &at); err == nil &&
		at != nil && at.After(time.Now().AddDate(0, 0, -siteUseDays)) {
		out.PCNoteAt = at
	} else {
		out.PCNote = ""
	}
	writeJSON(w, http.StatusOK, out)
}

type appSitesJSON struct {
	Sites []appSiteJSON `json:"sites"`
	// PCNote is why a PC did not note this app's sites (the latest, within
	// the days the page shows): what the table lacks.
	PCNote   string     `json:"pc_note"`
	PCNoteAt *time.Time `json:"pc_note_at"`
}

// recordPCSitesNote keeps why a PC did not note sites (review I-4).
func (h *Handler) recordPCSitesNote(ctx context.Context, appID int64, note string) {
	note = strings.TrimSpace(note)
	if note == "" {
		return
	}
	if len(note) > 300 {
		note = note[:300]
	}
	if _, err := h.q.SecurityDB().Exec(context.WithoutCancel(ctx), `UPDATE apps SET pc_sites_note = $2, pc_sites_note_at = now() WHERE id = $1`, appID, note); err != nil {
		slog.Warn("sites: nota do PC", "app", appID, "err", err)
	}
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// allowRequestSites: a request a person approved liberates the sites it
// showed. "auto" requests (no one looked) liberate nothing.
func (h *Handler) allowRequestSites(ctx context.Context, req sqlc.ApprovalRequest) error {
	if req.ItemKind != "app" || req.Status == "auto" || req.Reason == governance.ReasonArea || !req.AppID.Valid {
		return nil
	}
	var rs risk.Set
	if err := json.Unmarshal(nonEmptyJSON(req.Risk), &rs); err != nil {
		return err
	}
	var hosts []string
	for _, d := range rs.Domains {
		if egress.ValidEntry(d) {
			hosts = append(hosts, d)
		}
	}
	if len(hosts) == 0 {
		return nil
	}
	if err := h.q.AddAppAllowedSites(ctx, sqlc.AddAppAllowedSitesParams{AppID: req.AppID.Int64, Hosts: hosts}); err != nil {
		return err
	}
	h.refreshEgress(ctx, req.AppID.Int64)
	return nil
}

// forbiddenHosts is the company's forbidden list for the Agente; a read
// error sends none (the PC still notes every site).
func (h *Handler) forbiddenHosts(ctx context.Context) []string {
	_, hosts, err := h.forbiddenList(ctx)
	if err != nil {
		slog.Warn("forbidden sites for the agent", "err", err)
		return nil
	}
	return hosts
}

// pcSiteDecisions are the decisions a PC may report.
var pcSiteDecisions = map[egress.Decision]bool{egress.Passed: true, egress.Forbidden: true, egress.NotListed: true, egress.Internal: true}

// recordPCSites records what the Agente noted on the PC (origin "pc"). The
// lines come from a person's computer: odd ones are dropped, never trusted.
func (h *Handler) recordPCSites(ctx context.Context, appID, runID int64, sites []egress.Entry) {
	if len(sites) == 0 {
		return
	}
	if len(sites) > 500 {
		sites = sites[:500]
	}
	now := time.Now()
	clean := make([]egress.Entry, 0, len(sites))
	for _, s := range sites {
		host, ok := egress.Normalize(s.Host)
		if !ok || s.Port < 1 || s.Port > 65535 || !pcSiteDecisions[s.Decision] {
			continue
		}
		e := egress.Entry{Host: host, Port: s.Port, Decision: s.Decision, Count: min(max(s.Count, 1), 1_000_000),
			BytesOut: max(s.BytesOut, 0), BytesIn: max(s.BytesIn, 0), Start: s.Start, End: s.End}
		// The PC's clock is not the Ziv's: a time far off becomes now.
		if e.Start.Before(now.Add(-48*time.Hour)) || e.Start.After(now.Add(time.Hour)) {
			e.Start = now
		}
		if e.End.Before(e.Start) || e.End.After(now.Add(time.Hour)) {
			e.End = e.Start
		}
		clean = append(clean, e)
	}
	if err := deploy.RecordSiteUse(context.WithoutCancel(ctx), h.q, appID, "pc", runID, clean); err != nil {
		slog.Warn("record pc sites", "app", appID, "err", err)
	}
}

// requestSites fills a request's sites: every site in the version, and, while
// it is open, the sites the app reached in 30 days that are neither liberated,
// forbidden nor in this request.
func (h *Handler) requestSites(ctx context.Context, req sqlc.ApprovalRequest, out *requestJSON) error {
	var rs risk.Set
	_ = json.Unmarshal(nonEmptyJSON(req.Risk), &rs)
	for _, d := range rs.Domains {
		if egress.ValidEntry(d) && !containsStr(out.Sites, d) {
			out.Sites = append(out.Sites, d)
		}
	}
	sort.Strings(out.Sites)
	if req.Status != "open" {
		return nil
	}
	allowed, err := h.q.GetAppAllowedSites(ctx, req.AppID.Int64)
	if err != nil {
		return err
	}
	_, forbidden, err := h.forbiddenList(ctx)
	if err != nil {
		return err
	}
	use, err := h.q.ListAppSiteUse(ctx, sqlc.ListAppSiteUseParams{AppID: req.AppID.Int64, Since: sinceDays(siteUseDays)})
	if err != nil {
		return err
	}
	rules := egress.Rules{Allowed: append(append([]string{}, allowed...), out.Sites...), Forbidden: forbidden, Block: true}
	for _, u := range use {
		if rules.Decide(u.Host) == egress.NotListed && !containsStr(out.SitesInUse, u.Host) {
			out.SitesInUse = append(out.SitesInUse, u.Host)
		}
	}
	sort.Strings(out.SitesInUse)
	return nil
}
