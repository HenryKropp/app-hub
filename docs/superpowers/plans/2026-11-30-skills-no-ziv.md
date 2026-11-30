# Skills no Ziv Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Skills catalog in the Ziv: people store Claude skills (a folder with `SKILL.md`) with owner, versions and area, and use them from their Claude through the Ziv MCP.

**Architecture:** A new catalog kind modeled on artifacts (`016_artifacts.sql`, `handler/artifacts.go`, `access.ForArtifact`), minus the ADR 046 approval flow: a new skill is born **restricted to its own area** and visible at once; opening it wider is only possible for whoever has `Can.Audience` (area leader / manage_areas), and the owner can ask for it with an "open request" the leader decides. A pure package `internal/skillpack` validates and packs the folder. MCP tools call the HTTP API through `toolAPI`/`auditedAPI` like the artifact tools.

**Tech Stack:** Go (net/http, pgx/v5, sqlc, go-sdk mcp), Postgres, React + Vite + Vitest, Tailwind (DESIGN.md black and white).

**Spec:** `docs/superpowers/specs/2026-11-30-skills-no-ziv-design.md`

## Global Constraints

- All user-facing text in Brazilian Portuguese, Ziv words ("skill", "área", "versão", "dono"), no jargon.
- Never write "Alis", Alis e-mails or usernames in tracked files (tests use `exemplo.com`).
- Visual: DESIGN.md neutral black and white; follow `ArtifactsPage`/`ArtifactPage` look.
- Size: no skill-specific limit; only the existing code ceiling `bundle.SiteLimits` (12 MB zip, 100 files, 10 MB total).
- Only text files (valid UTF-8, no NUL byte). Binary → refused with the file name.
- Skill name unique per company, case-insensitive. New version whose `SKILL.md` name differs renames the skill if free; else refused.
- New skill: `restricted = true` + viewer = its own area. Never "Esperando aprovação". Only `Can.Audience` changes access or area.
- "Tem script" = any file with extension `.py .js .mjs .ts .ps1 .psm1 .sh .bash .bat .cmd .rb .go .r .vbs`.
- Company with "Só pelo Claude" on (`refuseOffChannel`): site upload refused **only** when the pack has a script.
- Secret check: `scanner.FindSecrets` on every file; same 409 confirm / 422 blocked contract as `prepareVersion` (codes `skill_secrets_confirmation_required`, `skill_secrets_blocked`).
- MCP inline sending up to 200 KB total (`maxSkillInline = 200 << 10`); above that, `preparar_envio` + `envio`.
- Every `usar_skill` writes one `skill_uses` row (channel `mcp`).
- Builder calls already made (do not reopen): SKILL.md shown as plain preformatted text (no Markdown lib, no raw HTML); no MCP *prompts* in this round (per-person prompt lists don't fit the shared server); no separate Admin page (the Skills tab with `see_all_apps` already shows everything).
- Go handler tests can't run in parallel: `go test -p 1 ./...`.

## Review Focus

1. A person outside the skill's area (no viewer entry, no grant) must get 404 on `GET /api/skills/{id}`, on `usar_skill` by name, and on file content — test in Task 3 and Task 4.
2. A zip made by Windows "Enviar para → Pasta compactada" has everything under one top folder (`minha-skill/SKILL.md`): must be accepted (top folder stripped) — test in Task 2.
3. `SKILL.md` without frontmatter, or frontmatter without `name`: refused with a sentence saying what to add — test in Task 2.
4. Owner editing the ficha must not be able to change `area_id` or `restricted` (only Audience) — test in Task 3.
5. Two creates with the same name differing only in case → second gets 409 "Já existe uma skill chamada …" — test in Task 3.

---

### Task 1: Data and access rules

**Files:**
- Create: `backend/internal/database/migrations/042_skills.sql`
- Create: `backend/internal/database/queries/skills.sql`
- Modify: `backend/internal/access/access.go` (add `ViewerSkills`, `SkillGrants`, `ForSkill`)
- Modify: `backend/internal/handler/access.go` (load the two maps in `loadAccess`)
- Test: `backend/internal/access/access_test.go`
- Regenerate: `backend/internal/database/sqlc/` (`mise x -- sqlc generate` in `backend/`)

**Interfaces:**
- Produces tables: `skills(id, name, description, tags TEXT[], area_id, owner_id, backup_id NULL, restricted BOOL DEFAULT true, origin 'manual'|'mcp', open_request_by BIGINT NULL REFERENCES people, open_request_at TIMESTAMPTZ NULL, created_by, created_at, updated_at)` with `UNIQUE INDEX skills_name_idx ON skills (lower(name))`; `skill_versions(id, skill_id, number, blob_sha256 REFERENCES code_blobs, size, file_count INT, has_script BOOL, note, restored_from INT NULL, author_id, channel TEXT, created_at, UNIQUE(skill_id, number))`; `skill_viewers` and `skill_grants` identical in shape to the artifact ones (grants `edit`|`restore`); `skill_uses(id, skill_id, version INT, person_id, channel TEXT, created_at)` with index `(skill_id, created_at DESC)`.
- Produces queries (sqlc names): `CreateSkill`, `GetSkill`, `GetSkillByName` (`lower(name)=lower($1)`), `ListSkills` (with `area_name`, `owner_name`, `current_version`, `has_script` of current, `users_30d` = count distinct person in `skill_uses` last 30 days), `UpdateSkillFicha` (name, description, tags, backup_id), `SetSkillArea`, `SetSkillRestricted`, `LockSkill`, `LatestSkillVersion`, `CreateSkillVersion`, `ListSkillVersions`, `GetSkillVersion`, `ClearSkillViewers`, `AddSkillViewerArea`, `AddSkillViewerPerson`, `ListSkillViewers`, `ListViewerSkillIDs(person)`, `ListPersonSkillGrants(person)`, `SetSkillGrants…` (mirror artifact grant queries), `InsertSkillUse`, `SetSkillOpenRequest(id, by NULL|person)`, `ListSkillOpenRequests`, `DeleteSkill`.
- Produces `func (p *Person) ForSkill(a App) Can` — same as `ForArtifact` but with `p.ViewerSkills`, `p.SkillGrants`, `ArtifactGrants` kinds and `pending=false`.

- [ ] **Step 1: Write failing test** `TestForSkillRestrictedToArea` in `access_test.go`: person member of area 1 with `ViewerSkills[7]=true` sees skill `{ID:7, AreaID:1, Restricted:true}`; person in area 2 without viewer gets `Can{}`; leader of area 1 gets `Audience: true`; owner (not leader) gets `Edit: true, Audience: false`; `SeeAllApps` sees it; disabled person gets `Can{}`.
- [ ] **Step 2: Run** `cd backend && mise x -- go test ./internal/access/ -run TestForSkill` → FAIL (undefined).
- [ ] **Step 3: Implement** migration, queries, `ForSkill`, the two maps in `Person` and in `loadAccess`; run `sqlc generate`.
- [ ] **Step 4: Run** `mise x -- go test ./internal/access/ && mise x -- go build ./...` → PASS.
- [ ] **Step 5: Commit** `feat(skills): tabelas e regra de acesso`.

### Task 2: `internal/skillpack` (validate and pack a folder)

**Files:**
- Create: `backend/internal/skillpack/skillpack.go`
- Test: `backend/internal/skillpack/skillpack_test.go`

**Interfaces:**
- Consumes: `bundle.Result` (`Files map[string][]byte`), `scanner.FindSecrets(name, content string)`.
- Produces:
  - `type File struct { Path string \`json:"path"\`; Content string \`json:"content"\` }`
  - `type Pack struct { Name, Description string; Files []File /* sorted by path, SKILL.md first */; HasScript bool; Size int64; SecretCount int }`
  - `func Build(files map[string][]byte) (Pack, error)` — strips a single common top folder; requires `SKILL.md` at root; parses YAML frontmatter (`---` … `---`, `gopkg.in/yaml.v3`) for `name` (required, trimmed, ≤ 80 chars) and `description` (optional); rejects non-UTF-8 / NUL files; drops `bundle.IsSecretFile` names; enforces `bundle.SiteLimits.MaxFiles` and `MaxTotal`. Errors are Portuguese sentences.
  - `func Encode(p Pack) []byte` / `func Decode(b []byte) (Pack, error)` — JSON of `{"name","description","files"}`, stored in `code_blobs`; HasScript/Size recomputed on Decode.
  - `func IsScript(path string) bool` (extension list from Global Constraints).

- [ ] **Step 1: Write failing tests:**
  - `TestBuildMinimal`: `{"SKILL.md": "---\nname: PDF em tabela\ndescription: Converte PDF\n---\nPasso 1"}` → `Name=="PDF em tabela"`, `Description=="Converte PDF"`, `len(Files)==1`, `!HasScript`.
  - `TestBuildStripsTopFolder`: `{"pdf/SKILL.md": …, "pdf/modelo.csv": "a,b"}` → paths `SKILL.md`, `modelo.csv`.
  - `TestBuildHasScript`: with `scripts/run.py` → `HasScript`.
  - `TestBuildRefusesBinary`: `{"SKILL.md": ok, "logo.png": "\x89PNG\x00"}` → error containing `logo.png`.
  - `TestBuildNeedsSkillMD`: no SKILL.md → error containing `SKILL.md`.
  - `TestBuildNeedsName`: SKILL.md without frontmatter → error containing `name:`.
  - `TestBuildCountsSecrets`: a file with `AKIAIOSFODNN7EXAMPLE`-style key → `SecretCount > 0`.
  - `TestEncodeDecodeRoundTrip`.
- [ ] **Step 2: Run** `mise x -- go test ./internal/skillpack/` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(skills): pacote da skill`.

### Task 3: HTTP API

**Files:**
- Create: `backend/internal/handler/skills.go`, `backend/internal/handler/skill_access.go`
- Modify: `backend/internal/handler/handler.go` (routes)
- Test: `backend/internal/handler/skills_test.go`

**Interfaces:**
- Consumes: Task 1 queries and `ForSkill`; Task 2 `skillpack`.
- Produces routes and JSON (field names fixed; frontend and MCP rely on them):
  - `GET /api/skills` → `[]skillSummaryJSON{id, name, description, tags, area_id, area, owner_name, restricted, version, has_script, users_30d, updated_at}` filtered by `ForSkill(...).View`, newest first.
  - `POST /api/skills` body `{zip_base64?: string, files?: [{path, content}], area_id, tags?, note?, confirm_secrets?}` (exactly one of `zip_base64`/`files`; zip goes through `bundle.Extract(…, bundle.SiteLimits)`). Needs `acc.CanRegister()`; if `pack.HasScript` call `h.refuseOffChannel`. Creates with `restricted=true` and viewer area = `area_id`, owner = me, origin = `originOf(ctx)`. 201 with `skillDetailJSON`. 409 `{"code":"skill_name_taken"}` "Já existe uma skill chamada X."
  - `GET /api/skills/{id}` → `skillDetailJSON{…summary, owner_id, backup_id, backup_name, origin, can, versions:[{number, size, file_count, has_script, note, author_name, restored_from, created_at}], current, files:[{path, size}], skill_md: string, open_request: {by_name, at}|null, leaders:[names of the area leaders]}`.
  - `PUT /api/skills/{id}` `{tags, backup_id}` (needs `Can.Edit`); `{area_id}` accepted only with `Can.Audience` (else 403 "Quem muda a área é o líder da área.").
  - `POST /api/skills/{id}/versions` same body as create minus `area_id`/`tags`; applies rename rule.
  - `POST /api/skills/{id}/versions/{n}/restore` (needs `Can.Restore`).
  - `GET /api/skills/{id}/files?path=…&version=…` → `{path, content}` (current version when `version` absent).
  - `POST /api/skills/{id}/uses` → 204, writes `skill_uses` (version = current, channel = `originOf(ctx)`); called by `usar_skill`.
  - `DELETE /api/skills/{id}` (needs `Can.Access`).
  - `GET|PUT /api/skills/{id}/access`, `PUT /api/skills/{id}/grants` — copy of `artifact_access.go` with skill queries; PUT access needs `Can.Audience`; when it opens (restricted → false) it clears `open_request_*`.
  - `POST /api/skills/{id}/open-request` (needs `Can.Edit`, skill restricted) sets the request; `DELETE` same path cancels. `GET /api/skills/open-requests` → those where me has `Can.Audience`.
  - All writes go through the existing audit middleware (no extra code) and `h.logAudience` for access changes.

- [ ] **Step 1: Write failing tests** (use `team(t)` and create a second area with a member, "Caio", for outsider checks):
  - `TestCreateSkillVisibleToAreaOnly`: Ana (Research) creates → Ana lists it; Caio (other area) gets empty list and 404 on GET and on `/files`.
  - `TestSkillNameUniqueIgnoringCase`: "PDF em tabela" then "pdf EM tabela" → 409 `skill_name_taken`.
  - `TestSkillZipWithTopFolder`: create via `zip_base64` of `x/SKILL.md` → 201, `files[0].path=="SKILL.md"`.
  - `TestSkillOwnerCannotWiden`: Ana (owner, not leader) `PUT /access {restricted:false}` → 403; `PUT /api/skills/{id} {area_id:2}` → 403; admin (manage_areas) → 200 and Caio now sees it.
  - `TestSkillOpenRequest`: Ana posts open-request → admin's `GET /api/skills/open-requests` lists it; admin opens via PUT access → request cleared.
  - `TestSkillScriptOffChannel`: company with "Só pelo Claude" on: site create with `scripts/a.py` → refused; without script → 201.
  - `TestSkillSecretsConfirm`: file with a key → 409 `skill_secrets_confirmation_required`; again with `confirm_secrets:true` → 201.
  - `TestSkillNewVersionRenames`: version with new free name → renamed; with a taken name → 409.
  - `TestSkillUseRecorded`: POST uses twice by Ana → `users_30d == 1` in list.
- [ ] **Step 2: Run** `cd backend && mise x -- go test -p 1 ./internal/handler/ -run Skill` → FAIL.
- [ ] **Step 3: Implement** following the shape of `artifacts.go` (`skillFor` mirrors `artifactFor`; secrets mirror `prepareVersion`; version numbering mirrors `addVersion` with `LockSkill`).
- [ ] **Step 4: Run** → PASS; then `mise x -- go test -p 1 ./internal/handler/` → PASS.
- [ ] **Step 5: Commit** `feat(skills): API`.

### Task 4: MCP tools

**Files:**
- Create: `backend/internal/handler/mcp_skills.go`
- Modify: `backend/internal/handler/mcp_tools.go` (register tools; `buscar` accepts `tipo: "skill"` and includes skills), `backend/internal/handler/mcp_server.go` (`mcpRoutes` + one instruction line)
- Test: `backend/internal/handler/mcp_skills_test.go` (use `toolSession`/`callTool` from `mcp_tools_test.go`)

**Interfaces:**
- Consumes: Task 3 routes; `h.envioFiles`, `q.UseMCPUpload`, `h.artifactArea` (area by name), `toolOK`/`toolFail`, `h.mcpLink`.
- Produces tools (Annotations: `readOnly` for the first three, `changes` for the last):
  - `skills {texto?}` → list `{id, nome, descricao, area, tem_script, link}`.
  - `usar_skill {skill_id? | nome?}` → text = full `SKILL.md` + list of other files; structured `{skill_id, nome, versao, skill_md, arquivos:[path]}`; calls `POST /api/skills/{id}/uses`. Name lookup = case-insensitive exact among `GET /api/skills` (only what the person sees).
  - `arquivo_skill {skill_id, caminho}` → the file content.
  - `guardar_skill {skill_id?, arquivos?: [{caminho, conteudo}], envio?: int, area?, etiquetas?, nota?, confirmar_segredos?}`: exactly one of `arquivos`/`envio`; `arquivos` refused above `maxSkillInline` with "Skill grande: use preparar_envio e mande com envio." ; `envio` consumed with `UseMCPUpload` after success. 409 secrets → same wording pattern as `toolPublicarArtifact`. Reply ends with link and "A skill já aparece para a área X. Para abrir para a empresa, peça ao líder (nomes)."
- Instruction line appended to `mcpInstructions` rules: `7. Antes de uma tarefa que pareça um processo repetido da empresa, veja em skills se já existe uma e use com usar_skill. Quando a pessoa pedir para guardar uma skill no Ziv, use guardar_skill.`

- [ ] **Step 1: Write failing tests:** `TestToolGuardarEUsarSkill` (guardar inline → usar by name returns the SKILL.md text and writes a `skill_uses` row); `TestToolUsarSkillHiddenFromOutsider` (Caio's session: `usar_skill {nome}` → fail "Não achei"); `TestToolGuardarSkillTooBigInline` (> 200 KB → fail mentioning `preparar_envio`); `TestBuscarFindsSkill`.
- [ ] **Step 2: Run** `mise x -- go test -p 1 ./internal/handler/ -run 'Skill|Buscar'` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(skills): ferramentas do Claude`.

### Task 5: Screens

**Files:**
- Create: `frontend/src/pages/SkillsPage.tsx`, `SkillPage.tsx`, `NewSkillPage.tsx` (+ `.test.tsx` each), `frontend/src/lib/skills.ts` (types matching Task 3 JSON)
- Modify: `frontend/src/App.tsx` (routes `skills`, `skills/nova`, `skills/:id`), `frontend/src/components/Layout.tsx` (nav item "Skills" after Artifacts), `frontend/src/pages/ApprovalsPage.tsx` (section "Skills pedindo para abrir" from `GET /api/skills/open-requests`, button "Abrir para a empresa" → PUT access `{restricted:false, area_ids:[], person_ids:[]}`)

**Interfaces:**
- Consumes: Task 3 routes only.
- Copy (exact):
  - Skills list empty state: "Nenhuma skill ainda. Guarde a primeira pelo seu Claude: peça \"guarda essa skill no Ziv\"."
  - Card badge: "tem script"; footer: "{owner} · {área} · usada por {n} pessoa(s) em 30 dias".
  - Skill page block "Como usar": "No seu Claude ligado ao Ziv, peça: use a skill {nome} do Ziv" + button "Copiar".
  - Restricted skill, viewer without Audience: "Só a área {área} vê esta skill. Para abrir para a empresa, peça a {líderes}." + button "Pedir para abrir" (→ "Pedido enviado ao líder").
- SKILL.md shown in `<pre className="whitespace-pre-wrap">` (text only). Files list opens each file in the same `<pre>`.
- New skill page: one file input accepting `.zip,.md`; `.md` sent as `files:[{path:"SKILL.md", content}]`; area select; handles 409 secrets with a confirm dialog like `NewArtifactPage`.

- [ ] **Step 1: Write failing Vitest tests:** list renders cards and the "tem script" badge; empty state text; SkillPage shows SKILL.md text and "Pedir para abrir" only when `can.audience` is false and `restricted`; NewSkillPage posts `files` for a `.md`.
- [ ] **Step 2: Run** `cd frontend && mise x -- npx vitest run src/pages/Skill` → FAIL.
- [ ] **Step 3: Implement** mirroring `ArtifactsPage`/`ArtifactPage`/`NewArtifactPage` structure and styles.
- [ ] **Step 4: Run** `mise x -- npx vitest run` → all PASS.
- [ ] **Step 5: Visual check:** start the dev servers (tech-stack skill), Playwright screenshots of Skills list, a skill page (light, dark, phone width); fix anything off.
- [ ] **Step 6: Commit** `feat(skills): telas`.

### Task 6: Docs and full gate

**Files:**
- Create: `docs/adr/052-skills-no-ziv.md` (decisions: MCP delivery, area-at-once + leader opens, no size limit beyond bundle ceiling, text only, unique name, no MCP prompts this round)
- Modify: `docs/PRD.md` (3.12 → "construído", pointing to the spec and ADR), `docs/TASKS.md` (new section "Skills no Ziv" with Henry's hands-on test pending), `docs/seguranca/01-documento-de-seguranca.md` section 9 (skills are read through MCP; uses are logged) marked [Existe hoje] only after deploy — leave a TASKS line for it.

- [ ] **Step 1:** `cd backend && mise x -- go test -p 1 ./...` → PASS (takes > 10 min).
- [ ] **Step 2:** `cd frontend && mise x -- npx vitest run` → PASS.
- [ ] **Step 3:** Write the docs above.
- [ ] **Step 4: Commit and push** `docs(skills): ADR 052, PRD e TASKS`.
