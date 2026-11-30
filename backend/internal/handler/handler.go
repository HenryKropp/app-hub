package handler

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/HenryKropp/app-hub/backend/internal/mail"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/crypto/bcrypt"

	"github.com/HenryKropp/app-hub/backend/internal/access"
	"github.com/HenryKropp/app-hub/backend/internal/config"
	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/sso"
	"github.com/HenryKropp/app-hub/backend/internal/vault"
)

const (
	cookieName  = "hub_session"
	sessionTTL  = 30 * 24 * time.Hour
	maxBodySize = 1 << 20
)

type Handler struct {
	q         *sqlc.Queries
	cfg       config.Config
	workspace *WorkspaceOptions
	// credentialChecks allows one credential check at a time per company: a
	// check holds a database connection during an outside call of up to 10 s.
	credentialChecks chan struct{}
	setupMu          sync.Mutex

	// Waits used by the agent endpoints; tests shorten them.
	waitNext   time.Duration
	waitFile   time.Duration
	waitFolder time.Duration
	tick       time.Duration

	// Items per history page.
	historyPage int
	runsPage    int

	uploads *uploadHub

	// Test-plan boxes already shown in Claude Code (app:person:fingerprint).
	planBoxes sync.Map

	// One version check per app at a time.
	locksMu sync.Mutex
	locks   map[int64]*sync.Mutex

	// Last successful scan per app, so unchanged-content files with a new
	// mtime (OneDrive resync) are not re-read on every check.
	scansMu sync.Mutex
	scans   map[int64]scanCache

	// Shared apps (deploy service, supervisor, gateway codes); zero = off.
	shared         Shared
	credentialKeys *vault.Keyring
	// mail sends the external link codes; nil = e-mail is off (ADR 045).
	mail mail.Sender
	// mailSends counts e-mails still being sent in the background.
	mailSends sync.WaitGroup
	// linkLimiter counts code requests on the link address.
	linkLimiter securityLimiter
	// egress rewrites the porteiro's rules; nil = no Podman (Fase 2).
	egress EgressControl

	// Says whether a link artifact's site allows being shown in a frame;
	// tests replace it to stay off the network.
	// api is the whole route table, for the MCP endpoint to call internally.
	api http.Handler

	embedCheck func(ctx context.Context, url string, own func(string) bool) bool

	// ssoProviders are the sign-in providers with keys (microsoft, google);
	// a provider without keys is absent and hidden (ADR 050).
	ssoProviders map[string]*sso.Provider
}

// SetSSOProviders sets the Microsoft/Google providers built at startup.
func (h *Handler) SetSSOProviders(p map[string]*sso.Provider) { h.ssoProviders = p }

func (h *Handler) SetCredentialKeys(k *vault.Keyring) { h.credentialKeys = k }

func (h *Handler) SetMail(m mail.Sender) { h.mail = m }

// WaitMail waits for the e-mails still being sent in the background (tests,
// shutdown).
func (h *Handler) WaitMail() { h.mailSends.Wait() }

func New(q *sqlc.Queries, cfg config.Config) *Handler {
	return &Handler{
		q: q, cfg: cfg,
		waitNext: 25 * time.Second, waitFile: 60 * time.Second, waitFolder: 5 * time.Minute, tick: 300 * time.Millisecond,
		historyPage: 50,
		runsPage:    50,
		uploads:     newUploadHub(),
		locks:       map[int64]*sync.Mutex{}, scans: map[int64]scanCache{},
		credentialChecks: make(chan struct{}, 1),
		embedCheck:       checkLinkEmbeddable,
	}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /up", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /api/workspace", h.workspaceInfo)
	mux.HandleFunc("POST /api/workspaces", h.createWorkspace)
	h.registerEntry(mux)
	mux.HandleFunc("GET /api/security", h.securityOverview)
	mux.HandleFunc("GET /api/admin/overview", h.adminOverview)
	mux.HandleFunc("GET /api/admin/companies", h.adminCompanies)
	mux.HandleFunc("PUT /api/admin/companies/{slug}/shared", h.setCompanyShared)
	mux.HandleFunc("PUT /api/apps/{id}/control", h.setAppControl)
	mux.HandleFunc("PUT /api/security/settings", h.updateSecuritySettings)
	mux.HandleFunc("PUT /api/security/apps/{id}", h.updateSecurityApp)
	mux.HandleFunc("GET /api/security/audit", h.securityAudit)
	mux.HandleFunc("GET /api/security/export", h.securityExport)
	mux.HandleFunc("POST /api/security/purge", h.securityPurge)
	h.registerSSODomains(mux)
	h.registerSSOLogin(mux)
	h.registerCredentials(mux)
	h.registerKeys(mux)
	h.registerSettings(mux)
	h.registerExternalLinks(mux)

	mux.HandleFunc("GET /api/auth/status", h.authStatus)
	mux.HandleFunc("POST /api/auth/setup", h.setup)
	mux.HandleFunc("POST /api/auth/login", h.login)
	mux.HandleFunc("POST /api/auth/logout", h.logout)
	mux.HandleFunc("POST /api/auth/login/code", h.confirmLoginCode)
	mux.HandleFunc("POST /api/auth/login/code/resend", h.resendLoginCode)
	mux.HandleFunc("POST /api/auth/password/forgot", h.forgotPassword)
	mux.HandleFunc("POST /api/auth/password/reset", h.resetPassword)
	mux.HandleFunc("POST /api/me/password", h.changePassword)
	mux.HandleFunc("GET /api/onboarding", h.onboarding)
	mux.HandleFunc("PUT /api/onboarding", h.updateOnboarding)
	mux.HandleFunc("GET /api/shared/authorize", h.sharedAuthorize)
	if h.cfg.DevMode {
		mux.HandleFunc("POST /api/dev/login", h.devLogin)
	}

	mux.HandleFunc("GET /api/people", h.listPeople)
	mux.HandleFunc("POST /api/people", h.createPerson)
	mux.HandleFunc("PUT /api/people/{id}", h.setPersonRole)
	mux.HandleFunc("POST /api/people/{id}/disable", h.disablePerson)
	mux.HandleFunc("POST /api/people/{id}/enable", h.enablePerson)
	mux.HandleFunc("POST /api/people/{id}/sessions/end", h.endPersonSessionsRoute)
	mux.HandleFunc("GET /api/access-review", h.getAccessReview)
	mux.HandleFunc("POST /api/access-review", h.startAccessReview)
	mux.HandleFunc("PUT /api/access-review/{id}/people/{person_id}", h.decideAccessReview)
	mux.HandleFunc("POST /api/access-review/{id}/finish", h.finishAccessReview)
	mux.HandleFunc("GET /api/access-review/{id}/export", h.exportAccessReview)
	mux.HandleFunc("GET /api/me/sessions", h.mySessions)
	mux.HandleFunc("DELETE /api/me/sessions/{id}", h.endMySession)
	mux.HandleFunc("POST /api/me/sessions/others/end", h.endMyOtherSessions)
	mux.HandleFunc("GET /api/roles", h.listRoles)
	mux.HandleFunc("POST /api/roles", h.createRole)
	mux.HandleFunc("PUT /api/roles/{id}", h.updateRole)
	mux.HandleFunc("DELETE /api/roles/{id}", h.deleteRole)
	mux.HandleFunc("GET /api/areas", h.listAreas)
	mux.HandleFunc("POST /api/areas", h.createArea)
	mux.HandleFunc("PUT /api/areas/{id}", h.renameArea)
	mux.HandleFunc("DELETE /api/areas/{id}", h.deleteArea)
	mux.HandleFunc("PUT /api/areas/{id}/leaders", h.setAreaLeaders)
	mux.HandleFunc("PUT /api/areas/{id}/members", h.setAreaMembers)

	mux.HandleFunc("POST /api/scan", h.scan)
	mux.HandleFunc("GET /api/apps", h.listApps)
	mux.HandleFunc("GET /api/apps/archived", h.listArchivedApps)
	mux.HandleFunc("POST /api/apps/{id}/archive", h.archiveApp)
	mux.HandleFunc("POST /api/apps/{id}/unarchive", h.restoreArchivedApp)
	mux.HandleFunc("GET /api/apps/{id}", h.getApp)
	mux.HandleFunc("PUT /api/apps/{id}", h.updateApp)
	mux.HandleFunc("POST /api/apps/{id}/check", h.checkApp)
	mux.HandleFunc("GET /api/apps/{id}/history", h.appHistory)
	mux.HandleFunc("GET /api/approvals", h.listApprovals)
	mux.HandleFunc("GET /api/approvals/count", h.countApprovals)
	mux.HandleFunc("GET /api/admin/mcp-connections", h.listCompanyMCP)
	mux.HandleFunc("GET /api/governance/settings", h.getGovernanceSettings)
	mux.HandleFunc("PUT /api/governance/settings", h.updateGovernanceSettings)
	mux.HandleFunc("GET /api/governance/sites", h.getSites)
	mux.HandleFunc("PUT /api/governance/sites/settings", h.updateSitesSettings)
	mux.HandleFunc("POST /api/governance/sites/forbidden", h.forbidSite)
	mux.HandleFunc("DELETE /api/governance/sites/forbidden/{host}", h.unforbidSite)
	mux.HandleFunc("GET /api/apps/{id}/sites", h.appSites)
	mux.HandleFunc("POST /api/apps/{id}/sites/allow", h.allowSite)
	mux.HandleFunc("GET /api/governance/history", h.governanceHistory)
	mux.HandleFunc("DELETE /api/admin/mcp-connections/{id}", h.revokeCompanyMCP)
	mux.HandleFunc("POST /api/approvals/{id}/approve", h.approveRequest)
	mux.HandleFunc("POST /api/approvals/{id}/reject", h.rejectRequest)
	mux.HandleFunc("GET /api/apps/{id}/governance", h.getAppGovernance)
	mux.HandleFunc("PUT /api/apps/{id}/governance/rule", h.setAppRule)
	mux.HandleFunc("GET /api/artifacts/{id}/governance", h.getArtifactGovernance)
	mux.HandleFunc("PUT /api/artifacts/{id}/governance/rule", h.setArtifactRule)
	mux.HandleFunc("GET /api/apps/{id}/access", h.getAppAccess)
	mux.HandleFunc("PUT /api/apps/{id}/access", h.setAppAccess)
	mux.HandleFunc("PUT /api/apps/{id}/grants", h.setAppGrants)
	mux.HandleFunc("GET /api/apps/{id}/versions/{n}", h.getVersion)
	mux.HandleFunc("PATCH /api/apps/{id}/versions/{n}", h.describeVersion)
	mux.HandleFunc("GET /api/apps/{id}/versions/{n}/changes", h.versionChanges)
	mux.HandleFunc("GET /api/apps/{id}/versions/{n}/files", h.versionFiles)
	mux.HandleFunc("GET /api/apps/{id}/versions/{n}/content", h.versionContent)
	mux.HandleFunc("GET /api/apps/{id}/versions/{n}/restore-preview", h.restorePreview)
	mux.HandleFunc("POST /api/apps/{id}/versions/{n}/restore", h.restoreVersion)
	mux.HandleFunc("POST /api/apps", h.saveApp)
	mux.HandleFunc("POST /api/scripts/import", h.importScript)
	mux.HandleFunc("POST /api/apps/{id}/sources", h.sendSources)
	mux.HandleFunc("POST /api/apps/{id}/drafts", h.createDraft)
	mux.HandleFunc("GET /api/apps/{id}/drafts/{d}", h.getDraft)
	mux.HandleFunc("POST /api/apps/{id}/drafts/{d}/publish", h.publishDraftRoute)
	// Etapa 2 (ADR 044): test before publishing; the plan is confirmed only here, never by MCP.
	mux.HandleFunc("POST /api/apps/{id}/drafts/{d}/test", h.startDraftTest)
	mux.HandleFunc("GET /api/apps/{id}/drafts/{d}/files", h.draftFile)
	mux.HandleFunc("GET /api/apps/{id}/test-plan", h.getTestPlan)
	mux.HandleFunc("POST /api/apps/{id}/test-plan/confirm", h.confirmTestPlan)
	mux.HandleFunc("PUT /api/apps/{id}/test-plan/computer", h.setTestComputer)
	mux.HandleFunc("GET /api/notices", h.listNotices)
	mux.HandleFunc("POST /api/notices/{id}/read", h.readNotice)
	mux.HandleFunc("PUT /api/favorites/{kind}/{id}", h.putFavorite)
	mux.HandleFunc("DELETE /api/favorites/{kind}/{id}", h.deleteFavorite)
	mux.HandleFunc("GET /api/artifacts", h.listArtifacts)
	mux.HandleFunc("POST /api/artifacts", h.createArtifact)
	mux.HandleFunc("GET /api/artifacts/{id}", h.getArtifact)
	mux.HandleFunc("PUT /api/artifacts/{id}", h.updateArtifact)
	mux.HandleFunc("DELETE /api/artifacts/{id}", h.deleteArtifact)
	mux.HandleFunc("POST /api/artifacts/{id}/versions", h.addArtifactVersion)
	mux.HandleFunc("POST /api/artifacts/{id}/versions/{n}/restore", h.restoreArtifactVersion)
	mux.HandleFunc("GET /api/artifacts/{id}/content", h.artifactContent)
	mux.HandleFunc("GET /api/artifacts/{id}/access", h.getArtifactAccess)
	mux.HandleFunc("PUT /api/artifacts/{id}/access", h.setArtifactAccess)
	mux.HandleFunc("PUT /api/artifacts/{id}/grants", h.setArtifactGrants)
	// Skills do Claude (ADR 052).
	mux.HandleFunc("GET /api/skills", h.listSkills)
	mux.HandleFunc("POST /api/skills", h.createSkill)
	mux.HandleFunc("GET /api/skills/open-requests", h.listSkillOpenRequests)
	mux.HandleFunc("GET /api/skills/{id}", h.getSkill)
	mux.HandleFunc("PUT /api/skills/{id}", h.updateSkill)
	mux.HandleFunc("DELETE /api/skills/{id}", h.deleteSkill)
	mux.HandleFunc("POST /api/skills/{id}/versions", h.addSkillVersionRoute)
	mux.HandleFunc("POST /api/skills/{id}/versions/{n}/restore", h.restoreSkillVersion)
	mux.HandleFunc("GET /api/skills/{id}/files", h.skillFile)
	mux.HandleFunc("POST /api/skills/{id}/uses", h.recordSkillUse)
	mux.HandleFunc("GET /api/skills/{id}/run-folder", h.getSkillRunFolder)
	mux.HandleFunc("POST /api/skills/{id}/runs", h.startSkillRun)
	mux.HandleFunc("GET /api/skills/{id}/runs", h.listSkillRuns)
	mux.HandleFunc("GET /api/skill-runs/{id}", h.getSkillRun)
	mux.HandleFunc("GET /api/skill-runs/{id}/files/{fileId}", h.downloadSkillRunFile)
	mux.HandleFunc("POST /api/skills/{id}/open-request", h.requestSkillOpen)
	mux.HandleFunc("DELETE /api/skills/{id}/open-request", h.cancelSkillOpen)
	mux.HandleFunc("GET /api/skills/{id}/access", h.getSkillAccess)
	mux.HandleFunc("PUT /api/skills/{id}/access", h.setSkillAccess)
	mux.HandleFunc("PUT /api/skills/{id}/grants", h.setSkillGrants)
	mux.HandleFunc("GET /api/server", h.getServer)
	mux.HandleFunc("PUT /api/server/cost", h.putServerCost)
	mux.HandleFunc("PUT /api/server/apps/{id}", h.putServerApp)
	mux.HandleFunc("POST /api/server/apps/{id}/stop", h.stopServerApp)
	mux.HandleFunc("POST /api/server/apps/{id}/start", h.startServerApp)
	mux.HandleFunc("GET /api/apps/{id}/shared", h.getShared)
	mux.HandleFunc("PUT /api/apps/{id}/shared", h.putShared)
	mux.HandleFunc("GET /api/apps/{id}/shared/check", h.checkShared)
	mux.HandleFunc("POST /api/apps/{id}/shared/test", func(w http.ResponseWriter, r *http.Request) { h.startShared(w, r, true) })
	mux.HandleFunc("POST /api/apps/{id}/shared/publish", func(w http.ResponseWriter, r *http.Request) { h.startShared(w, r, false) })
	mux.HandleFunc("GET /api/apps/{id}/shared/deployments/{dep}", h.getSharedDeployment)
	mux.HandleFunc("POST /api/apps/{id}/shared/rollback", h.rollbackShared)
	mux.HandleFunc("POST /api/apps/{id}/shared/stop", h.stopShared)
	mux.HandleFunc("POST /api/apps/{id}/shared/start", h.startSharedApp)
	mux.HandleFunc("POST /api/apps/{id}/shared/unshare", h.unshareShared)
	mux.HandleFunc("GET /api/apps/{id}/shared/logs", h.sharedLogs)
	mux.HandleFunc("GET /api/apps/{id}/shared/usage", h.sharedUsage)
	mux.HandleFunc("GET /api/apps/{id}/shared/config", h.getSharedConfig)
	mux.HandleFunc("PUT /api/apps/{id}/shared/config", h.putSharedConfig)
	mux.HandleFunc("GET /api/apps/{id}/shared/backups", h.listSharedBackups)
	mux.HandleFunc("POST /api/apps/{id}/shared/backups", h.createSharedBackup)
	mux.HandleFunc("POST /api/apps/{id}/shared/backups/{bid}/restore", h.restoreSharedBackup)
	mux.HandleFunc("GET /api/apps/{id}/shared/backups/{bid}/download", h.downloadSharedBackup)
	mux.HandleFunc("POST /api/apps/{id}/runs", h.startRun)
	mux.HandleFunc("GET /api/apps/{id}/runs", h.listAppRuns)
	mux.HandleFunc("GET /api/apps/{id}/schedules", h.listAppSchedules)
	mux.HandleFunc("POST /api/apps/{id}/schedules", h.createSchedule)
	mux.HandleFunc("GET /api/me/schedules", h.listMySchedules)
	mux.HandleFunc("GET /api/schedules/{sid}", h.getSchedule)
	mux.HandleFunc("PUT /api/schedules/{sid}", h.updateSchedule)
	mux.HandleFunc("POST /api/schedules/{sid}/pause", h.pauseSchedule)
	mux.HandleFunc("POST /api/schedules/{sid}/resume", h.resumeSchedule)
	mux.HandleFunc("DELETE /api/schedules/{sid}", h.deleteSchedule)
	mux.HandleFunc("GET /api/home", h.home)
	mux.HandleFunc("GET /api/home/team", h.homeTeam)
	mux.HandleFunc("GET /api/runs", h.listRuns)
	mux.HandleFunc("GET /api/runs/active", h.activeRuns)
	mux.HandleFunc("POST /api/runs/{id}/dismiss", h.dismissRun)
	mux.HandleFunc("POST /api/runs/{id}/stop", h.stopRun)
	mux.HandleFunc("GET /api/runs/{id}", h.getRun)
	mux.HandleFunc("POST /api/choose-folder", h.chooseFolder)
	mux.HandleFunc("GET /api/runs/{id}/files/{fileId}", h.downloadFile)
	mux.HandleFunc("GET /api/runs/{id}/groups/{index}/zip", h.downloadGroup)
	mux.HandleFunc("GET /api/runs/{id}/selected", h.downloadSelected)
	mux.HandleFunc("GET /api/runs/{id}/download", h.downloadAll)
	mux.HandleFunc("POST /api/agent/jobs/{id}/upload", h.agentUpload)

	mux.HandleFunc("POST /api/agent/pair/start", h.pairStart)
	mux.HandleFunc("POST /api/agent/pair/poll", h.pairPoll)
	mux.HandleFunc("GET /api/pairings/{code}", h.getPairing)
	mux.HandleFunc("POST /api/pairings/{code}/approve", h.approvePairing)
	mux.HandleFunc("GET /api/computers/me", h.myComputers)
	mux.HandleFunc("DELETE /api/computers/{id}", h.revokeComputer)
	mux.HandleFunc("POST /api/agent/hello", h.agentHello)
	mux.HandleFunc("POST /api/agent/goodbye", h.agentGoodbye)
	mux.HandleFunc("GET /api/agent/download", h.agentDownload)
	mux.HandleFunc("GET /api/agent/binary", h.agentBinary)
	mux.HandleFunc("GET /api/agent/next", h.agentNext)
	mux.HandleFunc("POST /api/agent/jobs/{id}/result", h.agentResult)
	mux.HandleFunc("POST /api/agent/jobs/{id}/evidence", h.agentEvidence)
	mux.HandleFunc("POST /api/agent/jobs/{id}/skill-files", h.agentSkillFiles)
	mux.HandleFunc("PUT /api/mcp/envios/{token}", h.receiveUpload)
	mux.HandleFunc("PUT /api/mcp/chaves/{token}", h.receiveKeys)
	h.registerMCPAuth(mux)
	h.registerMCPOAuth(mux)
	mux.Handle("/mcp", h.mcpHTTP())
	h.api = mux
}

// --- helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write json", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "Não entendi os dados enviados.")
		return false
	}
	return true
}

func internalError(w http.ResponseWriter, msg string, err error) {
	slog.Error(msg, "err", err)
	writeError(w, http.StatusInternalServerError, "Algo deu errado do nosso lado. Tente de novo.")
}

// currentPerson returns the logged-in person, or writes 401 and returns false.
func (h *Handler) currentPerson(w http.ResponseWriter, r *http.Request) (sqlc.Person, bool) {
	if id, ok := mcpPersonID(r.Context()); ok {
		p, err := h.q.GetPerson(r.Context(), id)
		if err == nil && p.DisabledAt.Valid {
			err = pgx.ErrNoRows // a disabled person is treated as gone
		}
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				writeError(w, http.StatusUnauthorized, "Entre no Ziv para continuar.")
			} else {
				internalError(w, "get mcp person", err)
			}
			return sqlc.Person{}, false
		}
		return p, true
	}
	c, err := r.Cookie(cookieName)
	if err == nil && c.Value != "" {
		p, err := h.q.GetSessionPerson(r.Context(), c.Value)
		if err == nil {
			if err := h.q.TouchSession(r.Context(), c.Value); err != nil {
				slog.Warn("touch session", "err", err)
			}
			return p, true
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			internalError(w, "get session", err)
			return sqlc.Person{}, false
		}
	}
	writeError(w, http.StatusUnauthorized, "Entre no Ziv para continuar.")
	return sqlc.Person{}, false
}

// startSession opens a browser session. method says how the person proved
// who they are (password, microsoft, google, invite, reset, setup, dev); it
// shows in the connected-devices list.
func (h *Handler) startSession(w http.ResponseWriter, r *http.Request, personID int64, method string) error {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	expires := time.Now().Add(sessionTTL)
	ip, ua := auditOrigin(r)
	if err := h.q.CreateSession(r.Context(), sqlc.CreateSessionParams{
		Token: token, PersonID: personID, ExpiresAt: pgtype.Timestamptz{Time: expires, Valid: true},
		Ip: ip, UserAgent: ua, Method: method,
	}); err != nil {
		return err
	}
	if err := h.q.SetLastLogin(r.Context(), personID); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: h.cookiePath(), Expires: expires,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: h.cfg.SecureCookies(),
	})
	return nil
}

// --- auth ---

func (h *Handler) authStatus(w http.ResponseWriter, r *http.Request) {
	count, err := h.q.CountPeople(r.Context())
	if err != nil {
		internalError(w, "count people", err)
		return
	}
	resp := map[string]any{"needs_setup": count == 0, "person": nil, "mail_enabled": h.mail != nil, "sso_providers": h.configuredSSOProviders()}
	if id, ok := mcpPersonID(r.Context()); ok {
		if p, err := h.q.GetPerson(r.Context(), id); err == nil {
			if out, err := h.personOut(r.Context(), p); err == nil {
				resp["person"] = out
			}
		}
	} else if c, err := r.Cookie(cookieName); err == nil {
		if p, err := h.q.GetSessionPerson(r.Context(), c.Value); err == nil {
			if out, err := h.personOut(r.Context(), p); err == nil {
				resp["person"] = out
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

type credentials struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"`
	RoleID   int64  `json:"role_id"`
	// SetupCode is read only by setup.
	SetupCode string `json:"setup_code"`
}

func (c *credentials) normalize() {
	c.Name = strings.TrimSpace(c.Name)
	c.Email = strings.ToLower(strings.TrimSpace(c.Email))
}

func validatePerson(c credentials) string {
	switch {
	case c.Name == "":
		return "Informe o nome."
	case !strings.Contains(c.Email, "@"):
		return "Informe um e-mail válido."
	case len(c.Password) < 8:
		return "A senha precisa ter pelo menos 8 caracteres."
	case len(c.Password) > 72:
		return "A senha pode ter no máximo 72 bytes."
	}
	return ""
}

// setup creates the first person (administrator). Only works while nobody exists.
func (h *Handler) setup(w http.ResponseWriter, r *http.Request) {
	h.setupMu.Lock()
	defer h.setupMu.Unlock()
	var c credentials
	if !readJSON(w, r, &c) {
		return
	}
	c.normalize()
	if msg := validatePerson(c); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if (h.workspace == nil || h.workspace.BasePath == "") && !h.cfg.DevMode {
		if h.cfg.SetupCode == "" {
			writeError(w, http.StatusForbidden, "Defina SETUP_CODE no servidor para o primeiro acesso.")
			return
		}
		if subtle.ConstantTimeCompare([]byte(c.SetupCode), []byte(h.cfg.SetupCode)) != 1 {
			writeError(w, http.StatusForbidden, "Código de instalação inválido.")
			return
		}
	}
	count, err := h.q.CountPeople(r.Context())
	if err != nil {
		internalError(w, "count people", err)
		return
	}
	if count > 0 {
		writeError(w, http.StatusConflict, "O Ziv já foi configurado. Entre com seu e-mail e senha.")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), 12)
	if err != nil {
		internalError(w, "hash", err)
		return
	}
	admin, err := h.q.GetRoleByKey(r.Context(), pgtype.Text{String: "admin", Valid: true})
	if err != nil {
		internalError(w, "admin role", err)
		return
	}
	p, err := h.q.CreatePerson(r.Context(), sqlc.CreatePersonParams{Name: c.Name, Email: c.Email, PasswordHash: string(hash), RoleID: admin.ID})
	if err != nil {
		internalError(w, "create person", err)
		return
	}
	if err := h.startSession(w, r, p.ID, "setup"); err != nil {
		internalError(w, "session", err)
		return
	}
	out, err := h.personOut(r.Context(), p)
	if err != nil {
		internalError(w, "person", err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if !readJSON(w, r, &c) {
		return
	}
	c.normalize()
	p, err := h.q.GetPersonByEmail(r.Context(), c.Email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		internalError(w, "get person", err)
		return
	}
	if err != nil || p.PasswordHash == "" || bcrypt.CompareHashAndPassword([]byte(p.PasswordHash), []byte(c.Password)) != nil || p.DisabledAt.Valid {
		writeError(w, http.StatusUnauthorized, "E-mail ou senha não conferem.")
		return
	}
	if provider, err := h.ssoRequiredProvider(r.Context(), p); err != nil {
		internalError(w, "sso required", err)
		return
	} else if provider != "" {
		writeError(w, http.StatusForbidden, "Sua empresa pede para entrar com "+providerLabel(provider)+".")
		return
	}
	// Second step (Fase 1): a browser never confirmed gets a code by e-mail.
	if h.mail != nil && !h.knownBrowser(w, r, p.ID) {
		h.askLoginCode(w, r, p)
		return
	}
	h.finishLogin(w, r, p, "password")
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		if err := h.q.DeleteSession(r.Context(), c.Value); err != nil {
			slog.Warn("delete session", "err", err)
		}
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: h.cookiePath(), MaxAge: -1, HttpOnly: true, Secure: h.cfg.SecureCookies(), SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}

// devLogin is registered only with DEV_MODE; it signs in a test administrator.
func (h *Handler) devLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodySize)).Decode(&body)
	if body.Email == "" {
		body.Email = "dev@apphub.local"
	}
	p, err := h.q.UpsertDevPerson(r.Context(), sqlc.UpsertDevPersonParams{Name: "Pessoa de teste", Email: strings.ToLower(body.Email)})
	if err != nil {
		internalError(w, "dev person", err)
		return
	}
	if err := h.startSession(w, r, p.ID, "dev"); err != nil {
		internalError(w, "session", err)
		return
	}
	out, err := h.personOut(r.Context(), p)
	if err != nil {
		internalError(w, "person", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// --- people ---

type personRow struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Email    string  `json:"email"`
	RoleID   int64   `json:"role_id"`
	RoleName string  `json:"role_name"`
	AreaIDs  []int64 `json:"area_ids"`
	Disabled bool    `json:"disabled"`
	// SSOLinked: a Microsoft/Google account is bound (Equipe shows "Soltar").
	SSOLinked bool `json:"sso_linked"`
}

func nonNil(v []int64) []int64 {
	if v == nil {
		return []int64{}
	}
	return v
}

func (h *Handler) listPeople(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.currentPerson(w, r); !ok {
		return
	}
	people, err := h.q.ListPeople(r.Context())
	if err != nil {
		internalError(w, "list people", err)
		return
	}
	// Disabled people leave every choice of access; the team page asks for
	// everyone (?todas=1) to show them with "Reativar".
	all := r.URL.Query().Get("todas") == "1"
	out := make([]personRow, 0, len(people))
	for _, p := range people {
		if p.DisabledAt.Valid && !all {
			continue
		}
		out = append(out, personRow{ID: p.ID, Name: p.Name, Email: p.Email, RoleID: p.RoleID, RoleName: p.RoleName, AreaIDs: nonNil(p.AreaIds), Disabled: p.DisabledAt.Valid, SSOLinked: p.SsoLinked})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) createPerson(w http.ResponseWriter, r *http.Request) {
	_, acc, ok := h.requirePerm(w, r, access.ManagePeople)
	if !ok {
		return
	}
	var c credentials
	if !readJSON(w, r, &c) {
		return
	}
	c.normalize()
	if msg := validatePerson(c); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	roleID := c.RoleID
	if roleID == 0 && c.Role != "" {
		role, err := h.q.GetRoleByKey(r.Context(), pgtype.Text{String: c.Role, Valid: true})
		if err == nil {
			roleID = role.ID
		}
	}
	role, err := h.q.GetRole(r.Context(), roleID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusBadRequest, "Escolha o cargo da pessoa.")
		return
	}
	if err != nil {
		internalError(w, "get role", err)
		return
	}
	if !holdsAll(acc, role.Permissions) {
		writeError(w, http.StatusForbidden, biggerRole)
		return
	}
	if _, err := h.q.GetPersonByEmail(r.Context(), c.Email); err == nil {
		writeError(w, http.StatusConflict, "Já existe uma pessoa com esse e-mail.")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), 12)
	if err != nil {
		internalError(w, "hash", err)
		return
	}
	p, err := h.q.CreatePerson(r.Context(), sqlc.CreatePersonParams{Name: c.Name, Email: c.Email, PasswordHash: string(hash), RoleID: roleID})
	if err != nil {
		internalError(w, "create person", err)
		return
	}
	writeJSON(w, http.StatusCreated, personRow{ID: p.ID, Name: p.Name, Email: p.Email, RoleID: p.RoleID, RoleName: role.Name, AreaIDs: []int64{}})
}
