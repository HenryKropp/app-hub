package deploy

// Apps acessando fora (ADR 051): the porteiro's rules for each app network,
// the box's way out through it, and its log read back into app_site_use.

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/egress"
	"github.com/HenryKropp/app-hub/backend/internal/manifest"
	"github.com/HenryKropp/app-hub/backend/internal/risk"
	"github.com/HenryKropp/app-hub/backend/internal/shared/engine"
	"github.com/HenryKropp/app-hub/backend/internal/shared/porteiro"
)

// egressSettings is the company switch and the test boxes' choice. A
// company without the row is a new one: blocked, waiting.
func (s *Service) egressSettings(ctx context.Context) (block, pass bool, err error) {
	st, err := s.q.GetEgressSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return st.EgressBlock, st.EgressTestNewSites == "pass", nil
}

// siteLists are an app's allowed and the company's forbidden sites. A test
// box with "pass" also gets the sites its draft uses that are not forbidden.
func (s *Service) siteLists(ctx context.Context, appID int64, test, pass bool, m manifest.Manifest, folder string) ([]string, []string, error) {
	allowed, err := s.q.GetAppAllowedSites(ctx, appID)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.q.ListForbiddenSites(ctx)
	if err != nil {
		return nil, nil, err
	}
	forbidden := make([]string, 0, len(rows))
	for _, r := range rows {
		forbidden = append(forbidden, r.Host)
	}
	if test && pass {
		seen := map[string]bool{}
		for _, h := range allowed {
			seen[h] = true
		}
		for _, h := range risk.OfFolder(folder, m).Domains {
			if !seen[h] && !egress.IsForbidden(h, forbidden) {
				seen[h] = true
				allowed = append(allowed, h)
			}
		}
	}
	sort.Strings(allowed)
	return allowed, forbidden, nil
}

// writeRules writes the porteiro's rules for one app network.
func (s *Service) writeRules(ctx context.Context, network string, appID int64, test bool, eg engine.Egress, m manifest.Manifest, folder string) error {
	if s.opt.PorteiroDir == "" {
		return nil
	}
	_, pass, err := s.egressSettings(ctx)
	if err != nil {
		return err
	}
	allowed, forbidden, err := s.siteLists(ctx, appID, test, pass, m, folder)
	if err != nil {
		return err
	}
	return porteiro.WriteRules(s.opt.PorteiroDir, network, porteiro.RulesFile{Workspace: s.opt.Tenant.Key, AppID: appID, Test: test,
		Subnet: eg.Subnet, Block: eg.Block, Allowed: allowed, Forbidden: forbidden})
}

// prepareEgress readies the box's network and the porteiro. With the switch
// off a porteiro that does not work is not fatal: the box goes out directly,
// unrecorded (nil).
func (s *Service) prepareEgress(ctx context.Context, network string, labels map[string]string) (*engine.Egress, error) {
	block, _, err := s.egressSettings(ctx)
	if err != nil {
		return nil, err
	}
	eg, err := s.eng.PrepareEgress(ctx, network, labels, block)
	if err != nil {
		if block {
			return nil, err
		}
		slog.Warn("porteiro: app liga sem anotar os sites", "network", network, "err", err)
		return nil, nil
	}
	return &eg, nil
}

// proxyEnv points the box's programs at the porteiro; with the switch on the
// database is reached through it too.
func proxyEnv(env map[string]string, eg *engine.Egress) {
	if eg == nil || eg.PorteiroIP == "" {
		return
	}
	proxy := "http://" + net.JoinHostPort(eg.PorteiroIP, "3128")
	for _, k := range []string{"HTTPS_PROXY", "HTTP_PROXY", "https_proxy", "http_proxy"} {
		env[k] = proxy
	}
	no := eg.PorteiroIP + ",localhost,127.0.0.1"
	env["NO_PROXY"], env["no_proxy"] = no, no
	env["NODE_USE_ENV_PROXY"] = "1"
	if eg.Block && env["DATABASE_URL"] != "" {
		env["DATABASE_URL"] = viaPorteiro(env["DATABASE_URL"], eg.PorteiroIP)
	}
}

// viaPorteiro sends a database address to the porteiro's relay (port 5433).
func viaPorteiro(dbURL, ip string) string {
	u, err := url.Parse(dbURL)
	if err != nil {
		return dbURL
	}
	u.Host = net.JoinHostPort(ip, "5433")
	return u.String()
}

// RefreshRules writes again the lists of an app's networks (0 = every app
// network of the company), after TI allows or forbids a site.
func (s *Service) RefreshRules(ctx context.Context, appID int64) error {
	if s.opt.PorteiroDir == "" {
		return nil
	}
	block, _, err := s.egressSettings(ctx)
	if err != nil {
		return err
	}
	all, err := porteiro.LoadRules(s.opt.PorteiroDir)
	if err != nil {
		return err
	}
	var first error
	for network, f := range all {
		ws, id, test, ok := porteiro.ParseNetwork(network)
		if !ok || ws != s.opt.Tenant.Key || (appID != 0 && id != appID) {
			continue
		}
		app, err := s.q.GetApp(ctx, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				_ = porteiro.RemoveRules(s.opt.PorteiroDir, network)
				continue
			}
			first = errors.Join(first, err)
			continue
		}
		eg := engine.Egress{Block: block, Subnet: f.Subnet}
		first = errors.Join(first, s.writeRules(ctx, network, id, test, eg, manifestOf(app), app.FolderPath))
	}
	return first
}

// RestartCompany turns the company's running apps off and on again, so they
// come back with the switch as it is now (their network changes kind).
func (s *Service) RestartCompany(ctx context.Context) error {
	apps, err := s.q.ListSharedApps(ctx)
	if err != nil {
		return err
	}
	for _, a := range apps {
		if a.Status != "running" {
			continue
		}
		if err := s.Sleep(ctx, a.AppID); err != nil {
			slog.Warn("trava de sites: app não reiniciado", "app", a.AppID, "err", err)
			continue
		}
		s.Wake(a.AppID)
	}
	return nil
}

// day is the date of t on the server's clock.
func day(t time.Time) pgtype.Date {
	l := t.Local()
	return pgtype.Date{Time: time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
}

// RecordSiteUse adds connections to app_site_use, summed by site, port, day
// and decision. A forbidden site leaves one audit line per app, site and day.
func RecordSiteUse(ctx context.Context, q *sqlc.Queries, appID int64, origin string, runID int64, entries []egress.Entry) error {
	type key struct {
		host     string
		port     int
		day      pgtype.Date
		decision egress.Decision
	}
	sums := map[key]*sqlc.UpsertSiteUseParams{}
	var order []key
	for _, e := range entries {
		if e.Host == "" {
			continue
		}
		start, end := e.Start, e.End
		if start.IsZero() {
			start = time.Now()
		}
		if end.Before(start) {
			end = start
		}
		k := key{e.Host, e.Port, day(start), e.Decision}
		p, ok := sums[k]
		if !ok {
			p = &sqlc.UpsertSiteUseParams{AppID: appID, Host: e.Host, Port: int32(e.Port), Origin: origin, Day: k.day,
				Decision: string(e.Decision), FirstAt: pgtype.Timestamptz{Time: start, Valid: true},
				LastAt: pgtype.Timestamptz{Time: end, Valid: true}, RunID: pgtype.Int8{Int64: runID, Valid: runID != 0}}
			sums[k] = p
			order = append(order, k)
		}
		if e.Count > 0 { // the Agente's sums
			p.Connections += int32(e.Count)
		} else {
			p.Connections++
		}
		p.BytesOut += e.BytesOut
		p.BytesIn += e.BytesIn
		if start.Before(p.FirstAt.Time) {
			p.FirstAt.Time = start
		}
		if end.After(p.LastAt.Time) {
			p.LastAt.Time = end
		}
	}
	name := ""
	var first error
	for _, k := range order {
		if err := q.UpsertSiteUse(ctx, *sums[k]); err != nil {
			first = errors.Join(first, err)
			continue
		}
		if k.decision != egress.Forbidden {
			continue
		}
		if name == "" {
			name = "app " + strconv.FormatInt(appID, 10)
			if a, err := q.GetApp(ctx, appID); err == nil {
				name = a.Name
			}
		}
		action := name + " tentou acessar site proibido: " + k.host
		if _, err := q.SecurityDB().Exec(ctx, `INSERT INTO security_audit (action, route) SELECT $1::text, 'sites'
			WHERE NOT EXISTS (SELECT 1 FROM security_audit WHERE action = $1::text AND created_at >= current_date)`, action); err != nil {
			first = errors.Join(first, err)
		}
	}
	return first
}

// SiteLog reads the porteiro's log for every company and records it.
type SiteLog struct {
	r porteiro.LogReader

	mu        sync.Mutex
	companies map[string]*sqlc.Queries
	cleaned   string // the day the old rows were last deleted
	// pending holds lines already read whose recording failed (the reader
	// moved past them): they go in again on the next round.
	pending []egress.Entry
}

// maxPending bounds the lines kept while the database is down.
const maxPending = 50000

// NewSiteLog reads dir/registro, keeping how far it read in dir/estado.json.
func NewSiteLog(dir string) *SiteLog {
	return &SiteLog{r: porteiro.LogReader{Dir: dir, State: filepath.Join(dir, "estado.json")}, companies: map[string]*sqlc.Queries{}}
}

// Add registers a company (key "" = principal).
func (l *SiteLog) Add(key string, q *sqlc.Queries) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.companies[key] = q
}

// Ingest records what was written since the last call.
func (l *SiteLog) Ingest(ctx context.Context) error {
	entries, err := l.r.Next()
	l.mu.Lock()
	entries = append(l.pending, entries...)
	l.pending = nil
	l.mu.Unlock()
	type target struct {
		ws     string
		app    int64
		origin string
	}
	groups := map[target][]egress.Entry{}
	for _, e := range entries {
		ws, id, test, ok := porteiro.ParseNetwork(e.Scope)
		if !ok {
			continue
		}
		origin := "servidor"
		if test {
			origin = "teste"
		}
		t := target{ws, id, origin}
		groups[t] = append(groups[t], e)
	}
	l.mu.Lock()
	companies := make(map[string]*sqlc.Queries, len(l.companies))
	for k, q := range l.companies {
		companies[k] = q
	}
	l.mu.Unlock()
	for t, es := range groups {
		q, ok := companies[t.ws]
		if !ok {
			continue
		}
		if rerr := RecordSiteUse(ctx, q, t.app, t.origin, 0, es); rerr != nil {
			err = errors.Join(err, rerr)
			l.mu.Lock()
			if len(l.pending)+len(es) <= maxPending {
				l.pending = append(l.pending, es...)
			}
			l.mu.Unlock()
		}
	}
	return err
}

// cleanup deletes rows older than each company's retention, once a day.
func (l *SiteLog) cleanup(ctx context.Context) {
	today := time.Now().Format("2006-01-02")
	l.mu.Lock()
	if l.cleaned == today {
		l.mu.Unlock()
		return
	}
	l.cleaned = today
	companies := make([]*sqlc.Queries, 0, len(l.companies))
	for _, q := range l.companies {
		companies = append(companies, q)
	}
	l.mu.Unlock()
	for _, q := range companies {
		days := 30
		_ = q.SecurityDB().QueryRow(ctx, `SELECT retention_days FROM security_settings LIMIT 1`).Scan(&days)
		if _, err := q.DeleteSiteUseBefore(ctx, day(time.Now().AddDate(0, 0, -days))); err != nil {
			slog.Warn("sites: limpeza", "err", err)
		}
	}
}

// Run reads the log every 30 seconds until ctx ends.
func (l *SiteLog) Run(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		if err := l.Ingest(ctx); err != nil {
			slog.Warn("sites: registro do porteiro", "err", err)
		}
		l.cleanup(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// dropNetwork removes an app's network (the test one when test) and its rules.
func (s *Service) dropNetwork(ctx context.Context, appID int64, test bool) {
	network := engine.AppNetwork(s.opt.Tenant.Key, appID)
	if test {
		network = engine.AppTestNetwork(s.opt.Tenant.Key, appID)
	}
	logErr(s.eng.RemoveNetwork(ctx, network), "remove network", "network", network)
	if s.opt.PorteiroDir != "" {
		logErr(porteiro.RemoveRules(s.opt.PorteiroDir, network), "remove rules", "network", network)
	}
}
