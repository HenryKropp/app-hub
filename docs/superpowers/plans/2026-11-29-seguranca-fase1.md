# Segurança Fase 1 (quem entra) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Microsoft/Google login (OIDC) per company domain, a 6-digit e-mail code on password login from a new browser, self-service password reset/change, a connected-devices list, sessions dropped on role change, and a quarterly access review.

**Architecture:** Everything lives in `backend/internal/handler` (one `Handler` per company, own schema). Cross-company lookups (which company owns a domain, forgot-password across companies) are callbacks on `WorkspaceOptions` that `workspace/portal.go` fills in, exactly like `FindLogins` today. When the callback is nil (handler tests, single company), the handler only looks at its own schema. OIDC protocol work is isolated in a new package `internal/sso` with a fake provider for tests. Per-company tables are new migrations. The SSO callback lives on the principal handler (root URL) and hands the verified identity to the owning company's handler.

**Tech Stack:** Go 1.27 + pgx/sqlc, `github.com/coreos/go-oidc/v3`, `golang.org/x/oauth2`, React + Vite + vitest.

**Spec:** `docs/superpowers/specs/2026-11-29-seguranca-fase1-design.md`

## Global Constraints

- All user-facing text in Brazilian Portuguese, plain words, no jargon. E-mails are plain text (`mail.Sender.Send(ctx,to,subject,text)`).
- Tokens/codes stored only as SHA-256 hex (same SQL idiom as `sessions`: `encode(sha256(convert_to(x::text,'UTF8')),'hex')` or `extlink.Hash`).
- Email code: 6 digits (`extlink.NewCode`), valid 10 min (`extlink.CodeTTL`), 5 wrong tries (`extlink.MaxWrongTries`), wrong try reserved before comparing; resend ≤5 per 15 min per person.
- Known browser: asked **once per browser, no expiry, no checkbox**. Cookie `hub_trusted`, HttpOnly, `Path=h.cookiePath()`, `Max-Age` 400 days, renewed on each login.
- Without a mail sender (`h.mail == nil`): no code is asked, forgot-password says "Peça ao administrador". Never lock people out.
- Reset link: 30 min, single use. Forgot: ≤3 per e-mail per hour; same response whether or not the account exists.
- Password rules unchanged: 8–72 bytes, bcrypt cost 12.
- `user_agent` cut to 300 chars; IP from `remoteHost(r)`.
- SSO: PKCE + state + nonce; pending request ≤10 min; redirect URI `<BASE_URL of principal>/api/sso/callback`. Env: `MICROSOFT_CLIENT_ID`, `MICROSOFT_CLIENT_SECRET`, `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`; a provider without keys is hidden.
- Microsoft: e-mail = lowercase `preferred_username`; issuer must equal `https://login.microsoftonline.com/{tid}/v2.0`; `tid` must equal the linked domain's `tenant_id`; subject = `microsoft:{tid}:{oid}`.
- Google: `email_verified=true` and `hd` == linked domain; subject = `google:{sub}`.
- SSO-required applies only in the company owning the domain; people with `manage_people` keep password + code; people whose e-mail is outside the domain keep password + code.
- Access review due 90 days after the last finished review (or company creation); nobody is disabled automatically.
- Migrations: new files `036_*`…`040_*` with distinct names (other branches may also add `036_*`; filenames are the key, so that is fine). Run sqlc with `~/go/bin/sqlc generate` in `backend/`.
- Tests: `cd backend && set -a && . ../.env.local && set +a && go test ./internal/<pkg>/ -run <Name>`; handler package needs `-timeout 40m` for the full run. Never run two suites at once.

## Review Focus

1. **E-mail with mixed case / spaces at every new entry point** (forgot, SSO e-mail, invite match): must be normalized like `credentials.normalize()`; test in Task 3 (`TestForgotPasswordNormalizesEmail`) and Task 6 (`TestSSOEmailCaseInsensitive`).
2. **Disabled person** at code confirmation, reset link use and SSO callback: must be refused even if the code/link was issued before disabling; tests in Tasks 2, 3, 6.
3. **Replay**: the same code, reset token or SSO `state` used twice must fail the second time; tests in Tasks 2, 3, 6.
4. **Open redirect** via `volta` on SSO start: only internal paths starting with `/` and not `//`; test in Task 6 (`TestSSOVoltaOnlyInternal`).
5. **Mail sender failing** (Resend down) on login: the code step must answer an error the user understands ("Não consegui enviar o código. Tente de novo.") and not open a session; test in Task 2.

---

### Task 1: Sessions with device data, connected devices, drop on role change

**Files:**
- Create: `backend/internal/database/migrations/036_session_devices.sql`
- Modify: `backend/internal/database/queries/people.sql`, `backend/internal/handler/handler.go` (`startSession`, `login`, `setup`, `devLogin`), `membership.go` (`acceptInvitation`), `team.go` (`setPersonRole`)
- Create: `backend/internal/handler/devices.go`
- Test: `backend/internal/handler/devices_test.go`

**Interfaces:**
- Produces: `func (h *Handler) startSession(w http.ResponseWriter, r *http.Request, personID int64, method string) error` — `method` ∈ `password|microsoft|google|invite|reset|setup|dev`; writes `ip`, `user_agent`, `method`, and sets `people.last_login_at = now()`.
- Produces: `func (h *Handler) endPersonSessions(ctx context.Context, q *sqlc.Queries, personID int64, keepToken string) error` — deletes sessions of the person except the one whose token hashes to `keepToken` (empty = all). Later tasks call it with a tx-bound `q`.
- Produces: `func currentSessionToken(r *http.Request) string` (cookie value or "").
- Routes: `GET /api/me/sessions` → `[{id, user_agent, ip, method, created_at, last_used_at, current}]`; `DELETE /api/me/sessions/{id}` (only own; 404 otherwise); `POST /api/me/sessions/others/end`; `POST /api/people/{id}/sessions/end` (needs `manage_people`, also deletes `trusted_browsers` once Task 2 exists — Task 2 adds that line).

Migration: `ALTER TABLE sessions ADD COLUMN id BIGSERIAL UNIQUE, ADD COLUMN ip TEXT NOT NULL DEFAULT '', ADD COLUMN user_agent TEXT NOT NULL DEFAULT '', ADD COLUMN method TEXT NOT NULL DEFAULT 'password'; ALTER TABLE people ADD COLUMN last_login_at TIMESTAMPTZ;`

- [ ] **Step 1: Write failing tests** in `devices_test.go`:
  - `TestMySessionsListsDevices`: login twice (c and `c.fresh()`, distinct `User-Agent`), `GET /api/me/sessions` returns 2 entries, exactly one `current:true`, `method=="password"`, user agent of each.
  - `TestEndOneOfMySessions`: second browser's id → `DELETE` → 204; second browser `GET /api/auth/status` has `person:null`; deleting another person's session id → 404.
  - `TestEndOtherSessionsKeepsCurrent`.
  - `TestAdminEndsPersonSessions`: admin ends a person's sessions → that person's browser loses session; a non-manager calling it → 403.
  - `TestRoleChangeDropsSessions`: admin changes person's role via `PUT /api/people/{id}` → person's browser logged out; admin changing own role (when allowed) keeps own session.
  - `TestLastLoginAtSet`: after login, `people.last_login_at` not null.
- [ ] **Step 2:** Run `go test ./internal/handler/ -run 'Sessions|RoleChangeDrops|LastLoginAt'` → FAIL (404 routes / compile).
- [ ] **Step 3:** Migration + queries (`CreateSession` gains `ip,user_agent,method`; `ListPersonSessions`, `DeletePersonSession(id, person_id) :execrows`, `DeletePersonSessionsExcept(person_id, keep_token)`, `SetLastLogin`), regenerate sqlc, implement `devices.go`, update every `startSession` caller with its method, call `endPersonSessions` inside `setPersonRole` (keep current token when target == me). Register routes in `handler.go` next to the people routes.
- [ ] **Step 4:** Run the tests → PASS; run `go test ./internal/handler/ -run 'Auth|People|Disable|Invitation'` → PASS.
- [ ] **Step 5:** Commit `segurança: aparelhos conectados e sessão cai ao trocar o cargo`.

### Task 2: E-mail code on password login from a new browser

**Files:**
- Create: `backend/internal/database/migrations/037_login_codes.sql`, `backend/internal/handler/login_code.go`
- Modify: `handler.go` (`login`, `authStatus`), `security_middleware.go` (rate-limit list), `people_disable.go`, `devices.go`
- Test: `backend/internal/handler/login_code_test.go`

**Interfaces:**
- Consumes: `startSession(..., "password")`, `endPersonSessions`.
- Produces: `func (h *Handler) knownBrowser(r *http.Request, personID int64) bool`; `func (h *Handler) rememberBrowser(w http.ResponseWriter, r *http.Request, q *sqlc.Queries, personID int64) error`; `func forgetBrowsers(ctx context.Context, q *sqlc.Queries, personID int64) error`.
- Login response when a code is needed: `200 {"needs_code": true, "challenge": "<random 32B base64url>", "email_hint": "h***@exemplo.com"}`, no cookie.
- Routes: `POST /api/auth/login/code {challenge, code}` → person JSON + session + `hub_trusted`; `POST /api/auth/login/code/resend {challenge}` → 204.
- `GET /api/auth/status` gains `"mail_enabled": bool`.

Migration:
```sql
CREATE TABLE login_challenges (id TEXT PRIMARY KEY /* sha256 of challenge */, person_id BIGINT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  code_hash TEXT NOT NULL, wrong_tries INT NOT NULL DEFAULT 0, sends INT NOT NULL DEFAULT 1,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(), expires_at TIMESTAMPTZ NOT NULL, used_at TIMESTAMPTZ);
CREATE TABLE trusted_browsers (token TEXT PRIMARY KEY /* sha256 */, person_id BIGINT NOT NULL REFERENCES people(id) ON DELETE CASCADE,
  user_agent TEXT NOT NULL DEFAULT '', created_at TIMESTAMPTZ NOT NULL DEFAULT now(), last_used_at TIMESTAMPTZ NOT NULL DEFAULT now());
```

- [ ] **Step 1: Write failing tests** (set `h.mail = &fakeMail{}` like `external_page_test.go`):
  - `TestLoginAsksCodeOnNewBrowser`: password ok → `needs_code:true`, no `hub_session` cookie, one e-mail to the person whose text contains the 6-digit code.
  - `TestLoginCodeOpensSessionAndRemembersBrowser`: confirm code → session works; logout; login again in the same jar → session opens directly (no `needs_code`), no new e-mail.
  - `TestLoginCodeWrongFiveTimesBlocks`: 5 wrong → 6th even with right code fails (401/429 with message).
  - `TestLoginCodeExpires` (set `expires_at` in the past via SQL) and `TestLoginCodeSingleUse` (second confirm → 401).
  - `TestLoginCodeRefusedWhenDisabledMeanwhile`.
  - `TestLoginWithoutMailSkipsCode`: `h.mail = nil` → session opens directly (existing behavior).
  - `TestLoginMailFailureNoSession`: fake sender returns error → 502 `"Não consegui enviar o código. Tente de novo."`, no session.
  - `TestResendCodeLimit`: 5 resends ok, 6th → 429; resend invalidates previous code.
  - `TestForgetBrowsersOnDisable`: disable person → `trusted_browsers` empty; admin `sessions/end` also empties it.
  - `TestAuthStatusMailEnabled`.
- [ ] **Step 2:** Run `go test ./internal/handler/ -run 'LoginCode|LoginAsks|LoginWithout|LoginMail|ResendCode|ForgetBrowsers|AuthStatusMail'` → FAIL.
- [ ] **Step 3:** Implement. In `login`, after the password check: if `h.mail == nil || h.knownBrowser(r, p.ID)` → session (and `rememberBrowser` renews cookie if known); else create challenge and send e-mail subject `"Seu código de acesso ao Ziv"`, text with the code, the company name and "Se não foi você, troque sua senha.". Confirm: reserve a wrong try in SQL (`UPDATE … SET wrong_tries=wrong_tries+1 WHERE id=$1 AND used_at IS NULL AND expires_at>now() AND wrong_tries<5 RETURNING code_hash, person_id`), compare with `subtle.ConstantTimeCompare`, on success mark `used_at`, `wrong_tries=wrong_tries-1`, check person not disabled, `startSession`, `rememberBrowser`. Add `/api/auth/login/code` and `/resend` to the limited set (`addressAttempts`). `disablePerson` and `POST /api/people/{id}/sessions/end` call `forgetBrowsers`.
- [ ] **Step 4:** Run the tests → PASS; also `-run 'Auth|People|Disable|Invitation|Entry'` → PASS.
- [ ] **Step 5:** Commit `segurança: número por e-mail ao entrar com senha em navegador novo`.

### Task 3: Forgot / reset / change password

**Files:**
- Create: `backend/internal/database/migrations/038_password_resets.sql`, `backend/internal/handler/password.go`
- Modify: `handler/security.go` (`WorkspaceOptions`), `entry.go` (route), `workspace/portal.go` (callback), `security_middleware.go`
- Test: `backend/internal/handler/password_test.go`, `backend/internal/workspace/password_test.go`

**Interfaces:**
- Consumes: `endPersonSessions`, `forgetBrowsers`, `startSession(..., "reset")`.
- Produces on `Handler`: `func (h *Handler) IssuePasswordReset(ctx context.Context, email string) (link string, ok bool, err error)` — exported for the portal; returns `"/w/<slug>/redefinir-senha#token=…"` (or `"/redefinir-senha#token=…"` for principal) when the e-mail has an active account here and SSO is not required for it (Task 6 adds that check through `h.ssoRequiredFor(ctx, person)`; until then always allowed). Accounts without password are allowed (that is how SSO-only people create one).
- `WorkspaceOptions.ForgotPassword func(ctx context.Context, email string) ([]ResetLink, error)`; `type ResetLink struct{ CompanyName, URL string }`. Portal implements it by calling `IssuePasswordReset` on every ready company (including principal).
- Routes: `POST /api/entry/password/forgot {email}` (principal only; uses `ForgotPassword`, or own `IssuePasswordReset` when nil) and `POST /api/auth/password/forgot {email}` (this company only). Both: always `200 {"message":"Se houver uma conta com esse e-mail, enviamos um link para criar uma senha nova."}`; one e-mail listing every link; when `h.mail == nil` → `503 {"error":"O envio de e-mail não está ligado. Peça ao administrador da sua empresa."}`.
- `POST /api/auth/password/reset {token, password}` → person JSON + session (no code; browser remembered).
- `POST /api/me/password {current, password}` → 204; person without password → 400 `"Você ainda não tem senha. Use \"Esqueci minha senha\" para criar uma."`

Migration: `CREATE TABLE password_resets (token TEXT PRIMARY KEY, person_id BIGINT NOT NULL REFERENCES people(id) ON DELETE CASCADE, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), expires_at TIMESTAMPTZ NOT NULL, used_at TIMESTAMPTZ);`

- [ ] **Step 1: Write failing tests**:
  - `TestForgotPasswordSendsLink`, `TestForgotPasswordUnknownEmailSameAnswer` (same status/body, no e-mail), `TestForgotPasswordNormalizesEmail` (`"  Henry@Exemplo.com "`).
  - `TestResetPasswordSetsAndEndsSessions`: other browser logged in → after reset its session is gone, `trusted_browsers` empty, old password fails, new works, and a "sua senha foi trocada" e-mail was sent.
  - `TestResetTokenSingleUseAndExpires`, `TestResetRefusedForDisabled`.
  - `TestForgotLimitPerEmail`: 4th request in an hour → still 200 but no 4th e-mail.
  - `TestForgotWithoutMail` → 503 message.
  - `TestChangePassword`: wrong current → 400; right → 204, other sessions dropped, current kept.
  - `TestSSOOnlyPersonCreatesPasswordByReset`: person with `password_hash=''` gets a link and can set a password.
  - workspace: `TestEntryForgotListsAllCompanies`: same e-mail in two companies → one e-mail with two links.
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Implement `password.go` + portal callback. Per-e-mail limit: count `password_resets` of that person in the last hour (≥3 → skip silently). Add the forgot/reset routes to the limited set (`signupAttempts`).
- [ ] **Step 4:** Run handler + workspace tests → PASS.
- [ ] **Step 5:** Commit `segurança: esqueci e trocar a senha`.

### Task 4: `internal/sso` package (OIDC providers + fake)

**Files:**
- Create: `backend/internal/sso/sso.go`, `backend/internal/sso/ssotest/fake.go`
- Test: `backend/internal/sso/sso_test.go`
- Modify: `backend/go.mod` (`go get github.com/coreos/go-oidc/v3@latest`; `golang.org/x/oauth2` becomes direct), `backend/internal/config/config.go` (four env vars), `.env.example`

**Interfaces:**
```go
package sso
type Identity struct {
    Provider string // "microsoft" | "google"
    Subject  string // "microsoft:{tid}:{oid}" | "google:{sub}"
    Email    string // lowercase
    Name     string
    TenantID string // Microsoft tid
    Domain   string // part after @ of Email
}
type Provider struct{ Name string /* unexported fields */ }
func Microsoft(ctx context.Context, clientID, secret, redirectURL string) (*Provider, error)
func Google(ctx context.Context, clientID, secret, redirectURL string) (*Provider, error)
// NewForTest builds a provider of kind name ("microsoft"|"google") against a fake issuer.
func NewForTest(ctx context.Context, name, issuerURL, clientID, secret, redirectURL string) (*Provider, error)
func (p *Provider) AuthURL(state, nonce, verifier string) string // PKCE S256
func (p *Provider) Exchange(ctx context.Context, code, verifier, nonce string) (Identity, error)
var ErrUnverifiedEmail, ErrNotWorkAccount error
```
- Microsoft: discovery `https://login.microsoftonline.com/organizations/v2.0`, `oidc.InsecureIssuerURLContext` with `https://login.microsoftonline.com/{tenantid}/v2.0`, verifier `SkipIssuerCheck:true`, then check `iss == "https://login.microsoftonline.com/"+tid+"/v2.0"`; missing `preferred_username`/`tid`/`oid` → error. For the fake, issuer template is `<issuerURL>/{tenantid}/v2.0`.
- Google: `https://accounts.google.com`; `email_verified` false → `ErrUnverifiedEmail`; empty `hd` → `ErrNotWorkAccount`; `Domain` = `hd`.
- `ssotest.Server`: `httptest` server with discovery, JWKS (RSA key generated at start), `/token` that returns an ID token with claims set by `srv.Next(claims map[string]any)`; checks the PKCE verifier against the challenge it saw at `/authorize` (test helper hits `AuthURL` to record it).

- [ ] **Step 1: Failing tests**: `TestGoogleExchange` (happy path → Identity fields), `TestGoogleRejectsUnverified`, `TestGoogleRejectsNoHD`, `TestMicrosoftExchange` (tid/oid/preferred_username uppercase → lowercase email), `TestMicrosoftRejectsIssuerTidMismatch`, `TestRejectsWrongNonce`, `TestRejectsBadPKCE`.
- [ ] **Step 2:** `go test ./internal/sso/...` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** PASS; `go vet ./...`.
- [ ] **Step 5:** Commit `segurança: pacote sso (Microsoft e Google)`.

### Task 5: SSO domains (link, unlink, require)

**Files:**
- Create: `backend/internal/database/migrations/039_sso.sql`, `backend/internal/handler/sso_domains.go`
- Modify: `handler/security.go` (`WorkspaceOptions`), `handler.go` (Handler fields `ssoProviders map[string]*sso.Provider`, setter `SetSSOProviders`), `workspace/portal.go`, `cmd/.../main.go` wiring (wherever `workspace.New` is called)
- Test: `backend/internal/handler/sso_domains_test.go`, `backend/internal/workspace/sso_test.go`

**Interfaces:**
- Migration:
```sql
CREATE TABLE sso_domains (domain TEXT PRIMARY KEY, provider TEXT NOT NULL CHECK (provider IN ('microsoft','google')),
  tenant_id TEXT NOT NULL DEFAULT '', required BOOLEAN NOT NULL DEFAULT FALSE,
  linked_by BIGINT REFERENCES people(id) ON DELETE SET NULL, linked_at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE sso_requests (state TEXT PRIMARY KEY /* sha256 */, provider TEXT NOT NULL, nonce TEXT NOT NULL, verifier TEXT NOT NULL,
  purpose TEXT NOT NULL CHECK (purpose IN ('login','link','invite')), company TEXT NOT NULL DEFAULT '', domain TEXT NOT NULL DEFAULT '',
  person_id BIGINT, invite_token TEXT NOT NULL DEFAULT '', volta TEXT NOT NULL DEFAULT '',
  expires_at TIMESTAMPTZ NOT NULL, used_at TIMESTAMPTZ);
ALTER TABLE people ADD COLUMN sso_subject TEXT;
CREATE UNIQUE INDEX people_sso_subject ON people(sso_subject) WHERE sso_subject IS NOT NULL;
ALTER TABLE membership_invitations ADD COLUMN area_ids BIGINT[] NOT NULL DEFAULT '{}';
ALTER TABLE membership_requests ADD COLUMN via_sso TEXT NOT NULL DEFAULT ''; -- provider name when the e-mail was proven
```
  (`sso_requests` is only used in the principal schema.)
- `WorkspaceOptions.SSOCompany func(ctx context.Context, domain string) (*Handler, error)` — returns the company handler whose `sso_domains` holds `domain`, or `(nil, nil)`; portal scans every ready company. nil → look in own schema and return `h`.
- `WorkspaceOptions.SSOHome func() *Handler` — principal handler, used by company handlers to start a flow (the callback must land on the root URL). nil → `h` itself.
- `func (h *Handler) LinkedDomain(ctx context.Context, domain string) (sqlc.SsoDomain, bool, error)` (exported for portal).
- Routes (all `manage_people`): `GET /api/security/sso` → `{providers:["microsoft",...], domains:[{domain,provider,required,linked_at}]}`; `POST /api/security/sso/link {domain, provider}` → `{url}` (start URL of a `purpose=link` flow on the principal); `PUT /api/security/sso/domains/{domain} {required}`; `DELETE /api/security/sso/domains/{domain}`.
- Link completes in Task 6's callback: identity domain must equal requested domain, the Microsoft `TenantID` is stored, and `SSOCompany(domain)` returning another company → refused `"Esse domínio já está ligado a outra empresa no Ziv. Fale com o suporte da Ziv."`.
- Turning `required` on: in one tx, delete `sessions` with `method='password'` of people whose e-mail ends with `@domain` and who lack `manage_people`.

- [ ] **Step 1: Failing tests**: `TestSSOSettingsNeedManagePeople`, `TestSSOListsConfiguredProvidersOnly`, `TestSSOLinkReturnsStartURL` (+ row in `sso_requests` with `purpose=link`), `TestSSORequireDropsPasswordSessions` (manager's session stays, ordinary person's password session gone), `TestSSOUnlinkDomain`, workspace `TestSSOCompanyFindsOwner`.
- [ ] **Step 2:** FAIL.
- [ ] **Step 3:** Implement; normalize domain (lowercase, trim, no `@`, must contain a dot, reject `gmail.com`, `outlook.com`, `hotmail.com`, `live.com`, `yahoo.com`, `icloud.com`). Build providers in `main` from config (skip when keys empty, log once). Redirect URL = principal `BASE_URL` + `/api/sso/callback`.
- [ ] **Step 4:** PASS.
- [ ] **Step 5:** Commit `segurança: empresa liga o domínio para entrar com Microsoft ou Google`.

### Task 6: SSO login, invite, request, identity binding, enforcement

**Files:**
- Create: `backend/internal/handler/sso_login.go`
- Modify: `handler.go` (`login`), `password.go` (`ssoRequiredFor`), `membership.go` (invite with `area_ids`, SSO approval creates person, e-mails), `team.go` (release identity), `security_middleware.go` (rate limit `/api/sso/`)
- Test: `backend/internal/handler/sso_login_test.go` (uses `ssotest.Server` + `NewForTest`; `h.SetSSOProviders`)

**Interfaces:**
- Routes: `GET /api/sso/{provider}/start?purpose=login|invite&volta=…&convite=…` (any company; stores the request in the SSO home and redirects 302 to the provider; sets cookie `hub_sso_state` Path=`/api/sso/`, HttpOnly, Max-Age 600). `GET /api/sso/callback?state&code` (principal only). `POST /api/people/{id}/sso/release` (`manage_people`).
- `func (h *Handler) ssoSignIn(w http.ResponseWriter, r *http.Request, id sso.Identity, req ssoRequest) (redirect string)` — runs on the owning company's handler; returns where to send the browser.
- `func (h *Handler) ssoRequiredFor(ctx context.Context, p sqlc.Person) (bool, error)` — true when the person's e-mail domain is linked here with `required` and the person lacks `manage_people`.
- Callback outcomes (302 to SPA with `?sso=` codes the frontend turns into text): `ok` (to `volta` or company root), `pedido` (request created), `sem-empresa` ("Sua empresa ainda não ligou o login com Microsoft/Google no Ziv."), `desativado`, `outra-identidade` ("Esta conta da empresa não é a que está ligada à sua pessoa no Ziv. Peça ao administrador."), `expirado`, `erro`, and for link: `ligado`, `dominio-ocupado`, `dominio-diferente`.

Rules (each one a test below):
- state must exist, be unused, unexpired, and equal the `hub_sso_state` cookie; marked used before exchanging.
- company = `SSOCompany(identity.Domain)`; Microsoft `TenantID` must equal the row's `tenant_id`; provider must equal the row's provider.
- person found by lowercase e-mail: disabled → `desativado`; `sso_subject` set and ≠ identity subject → `outra-identidade`; empty → store it. Session method = provider.
- no person: pending unexpired invitation for that e-mail → create person (no password, invite role, `area_members` from `area_ids`, `sso_subject`), mark invitation accepted, session; else insert `membership_requests(name,email,via_sso)` → `pedido`.
- approve of a request with `via_sso<>''` → create person directly (role + areas from body), no invitation; e-mail "Seu acesso ao Ziv foi aprovado" if mail on. Invites: body gains `area_ids []int64`; when mail on, the invite link is e-mailed too.
- enforcement: `login` and `IssuePasswordReset` and `POST /api/me/password` refuse when `ssoRequiredFor` (login: 403 `"Sua empresa pede para entrar com Microsoft."` / Google).
- release: clears `sso_subject` and ends sessions.
- `createWorkspace` for a person with empty `password_hash` → 400 `"Para criar outra empresa, crie uma senha antes (Esqueci minha senha) ou use o cadastro na entrada principal."` (test `TestCreateWorkspaceWithoutPassword`).
- each callback outcome writes `security_audit` via `auditStart`/`auditFinish` with action `sso.<outcome>` (the callback is a GET, so the middleware does not record it).

- [ ] **Step 1: Failing tests**: `TestSSOLoginExistingPerson`, `TestSSOEmailCaseInsensitive`, `TestSSOStateReplayRefused`, `TestSSOStateCookieMismatchRefused`, `TestSSOUnknownDomain`, `TestSSOWrongTenantRefused`, `TestSSOWrongProviderRefused`, `TestSSODisabledPersonRefused`, `TestSSOSubjectBinding` (second identity with same e-mail → refused; after release → accepted), `TestSSOInviteCreatesPersonWithRoleAndAreas`, `TestSSOWithoutInviteCreatesRequest`, `TestApproveSSORequestCreatesPerson`, `TestSSORequiredBlocksPasswordLogin` (+ manager still allowed, + outsider e-mail still allowed), `TestSSORequiredBlocksReset`, `TestSSOVoltaOnlyInternal` (`//evil.com`, `https://evil.com` → company root), `TestSSOLinkFlow` (link ok stores tenant; domain mismatch; domain owned elsewhere), `TestSSOCallbackAudited`.
- [ ] **Step 2:** FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** PASS; also `-run 'Invitation|Membership|Entry|Auth|LoginCode|Password'`.
- [ ] **Step 5:** Commit `segurança: entrar com Microsoft ou Google, convite e pedido de entrada`.

### Task 7: Access review

**Files:**
- Create: `backend/internal/database/migrations/040_access_reviews.sql`, `backend/internal/handler/access_review.go`
- Modify: `scheduler.go` (daily reminder), `handler.go` (routes)
- Test: `backend/internal/handler/access_review_test.go`

**Interfaces:**
- Migration: `access_reviews(id BIGSERIAL PK, started_at, started_by → people, finished_at, finished_by, reminded_at TIMESTAMPTZ)`, `access_review_items(review_id → access_reviews ON DELETE CASCADE, person_id → people ON DELETE CASCADE, decision TEXT CHECK IN ('keep','remove'), decided_by, decided_at, PRIMARY KEY(review_id, person_id))`.
- Routes (`manage_people`): `GET /api/access-review` → `{due: bool, due_at, last_finished_at, open: {id, people:[{id,name,email,role_name,login:"senha"|"microsoft"|"google", last_login_at, decision}]} | null}`; `POST /api/access-review` (start; 409 if one is open); `PUT /api/access-review/{id}/people/{person_id} {decision}` (`remove` calls the same code as `disablePerson`, refusing to remove oneself or the last manager); `POST /api/access-review/{id}/finish` (400 `"Falta decidir sobre N pessoas."` if any active person has no decision); `GET /api/access-review/{id}/export` → CSV `nome,email,cargo,decisao,decidido_por,decidido_em`.
- `func (h *Handler) remindAccessReview(ctx context.Context, now time.Time)` — called from the scheduler once a day; when due and `reminded_at` is null for this due date, e-mails every active `manage_people` person ("Está na hora da revisão de acessos do Ziv") and stores `reminded_at`.

- [ ] **Step 1: Failing tests**: `TestAccessReviewDueAfter90Days` (company created 91 days ago via SQL → due), `TestAccessReviewFlow` (start → decide keep/remove → finish → not due; removed person is disabled), `TestAccessReviewFinishNeedsAllDecisions`, `TestAccessReviewCannotRemoveSelf`, `TestAccessReviewExportCSV`, `TestAccessReviewNeedsManagePeople`, `TestRemindAccessReviewOnce` (fake mail; two calls → one e-mail per manager).
- [ ] **Step 2:** FAIL.
- [ ] **Step 3:** Implement. Company creation date: `min(created_at) FROM people`.
- [ ] **Step 4:** PASS.
- [ ] **Step 5:** Commit `segurança: revisão de acessos a cada 3 meses`.

### Task 8: Frontend

**Files:**
- Modify: `frontend/src/lib/api.ts` (+ `api.test.ts`), `pages/LoginPage.tsx`, `pages/CompanyEntryPage.tsx`, `pages/InvitationPage.tsx`, `pages/SettingsPage.tsx`, `pages/TeamPage.tsx`, `pages/AdminPage.tsx`, `App.tsx`
- Create: `pages/ResetPasswordPage.tsx` (`/redefinir-senha`), `components/settings/PasswordSection.tsx`, `components/settings/DevicesSection.tsx`, `components/admin/SsoSection.tsx`, `components/admin/AccessReviewSection.tsx`, `lib/sso.ts` (+ `sso.test.ts`)

**Interfaces:**
- `api.login` returns `Person | {needs_code: true, challenge: string, email_hint: string}`; `api.confirmLoginCode`, `api.resendLoginCode`, `api.forgotPassword(email, scope: "entry"|"company")`, `api.resetPassword`, `api.changePassword`, `api.mySessions`, `api.endMySession`, `api.endOtherSessions`, `api.endPersonSessions`, `api.releaseSSO`, `api.ssoSettings`, `api.linkSSO`, `api.setSSORequired`, `api.unlinkSSO`, `api.accessReview*`.
- `lib/sso.ts`: `ssoMessage(code: string, provider?: string): string` maps the callback `?sso=` codes to the Portuguese texts in Task 6; `ssoStartUrl(provider, purpose, volta?, convite?)`.

Screens (text sketches):
```
Login: [E-mail] [Senha] [Entrar]  ── ou ──  [Entrar com Microsoft] [Entrar com Google]   Esqueci minha senha
Code:  "Mandamos um número de 6 dígitos para h***@exemplo.com"  [______] [Confirmar]  Reenviar número
Configurações → Senha (Trocar senha | Criar senha) · Aparelhos conectados (lista, Sair, Sair de todos os outros)
Admin → Entrar com a conta da empresa (domínios, Ligar com Microsoft/Google, Exigir ☐, Desligar) · aviso vermelho se !mail_enabled
Admin → Revisão de acessos (aviso quando vencida, Começar, Continua/Remover por pessoa, Concluir, Baixar CSV)
Equipe → pessoa: Desconectar de todos os aparelhos · Soltar conta Microsoft/Google (só se ligada) · convite/aprovação com áreas
```

- [ ] **Step 1:** Failing vitest: `sso.test.ts` (every code → expected text; `ssoStartUrl` builds the path with `workspaceBasePath()` and encodes `volta`), `api.test.ts` (login with `needs_code` returns the challenge shape).
- [ ] **Step 2:** `cd frontend && npm test` → FAIL.
- [ ] **Step 3:** Implement screens; SSO buttons only for providers in `GET /api/auth/status` → add `"sso_providers": [...]` there (backend one-liner + test `TestAuthStatusListsSSOProviders` in `sso_domains_test.go`).
- [ ] **Step 4:** `npm test && npm run lint && npm run build` → pass. Open the dev server with `preview_start` and click through login → code (DEV_MODE prints it in the log), forgot → reset, Settings devices, Admin SSO (no keys → section says "Login com Microsoft/Google ainda não configurado no servidor").
- [ ] **Step 5:** Commit `site: telas da Fase 1 de segurança`.

### Task 9: Docs

- [ ] `docs/adr/049-seguranca-fase1.md` (Context/Decision/Rationale/Consequences like ADR 048), `docs/TASKS.md` Fase 1 block under "Roteiro de segurança", `.env.example` (4 SSO vars), `docs/INFRASTRUCTURE.md` (Microsoft/Google app registration steps). Commit `docs: ADR 050 e TASKS da Fase 1 de segurança`.
