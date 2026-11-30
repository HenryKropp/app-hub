# Rodar skill no meu Claude — Entrega 1 (▶ com janela) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** On a skill's page, ▶ "Rodar no meu Claude" makes the Agente open Claude Code in a new console window on the person's PC, in the skill's folder, already asked to use the skill. When the window closes, the Agente sends the request, Claude's final answer and the new files to the Ziv. The run shows in Minhas execuções and on the skill's page.

**Architecture:** This adds a new agent job kind, `claude`, beside `run`/`test`. The server stores skill runs in a sister table `skill_runs`, whose ids come from `runs_id_seq`, so one id space and one `before` cursor serve both kinds in Minhas execuções. Result files live in `skill_run_files` (bytea, like test evidence), at most 10 MB per run. Content older than 90 days is cleared by the hourly cleanup. On the PC, the Agente writes the skill to `<pasta>\.claude\skills\ziv-<slug>\` and starts `claude --session-id <uuid> "<prompt>"` in a new console. Once that console closes, it reads Claude Code's own session file for the text and diffs the folder for files.

**Tech Stack:** Go (net/http, pgx/v5, sqlc), Postgres, Windows-only Agente (Go, `golang.org/x/sys/windows`), React + Vite + Vitest, Tailwind (DESIGN.md black and white).

**Spec:** `docs/superpowers/specs/2026-11-30-ziv-chama-claude-design.md` (this plan = §8 entrega 1).

## Global Constraints

- All user-facing text in Brazilian Portuguese, plain words, Ziv tone. Never "Alis" in tracked files; tests use `exemplo.com`.
- The Ziv server never calls an AI. Claude runs only on the person's PC with their own login.
- **Nothing the person typed ever goes on a command line.** The prompt passed to `claude` contains only `ziv-<slug>`, fixed Portuguese words and, when there is extra text, a relative file path. Extra text goes into `.ziv\pedido-<runID>.txt` inside the folder.
- Skill folder on the PC: `<pasta>\.claude\skills\ziv-<slug>\`. `slug` = `skillpack.Slug(name)` (lowercase ASCII, accents removed, `[a-z0-9-]`, max 60 characters, never empty: fallback `skill-<id>`). Only that folder is replaced. Other skills of the person are never touched.
- The `name:` line of SKILL.md is rewritten to `ziv-<slug>` on the PC copy only. The stored version is never changed.
- Prompt (exact): `Use a skill ziv-<slug>.`, plus ` O pedido está no arquivo .ziv/pedido-<runID>.txt.` when there is extra text.
- Upload ceiling per run: `agentproto.MaxSkillRunBytes = 10 << 20` and `MaxSkillRunFiles = 100`. Files over the ceiling are listed with `kept_on_pc = true` ("ficou no PC de <pessoa>").
- Retention: `skillRunFileKeep = 90 * 24 * time.Hour`. Past that, `content` becomes NULL and `deleted_at` is set. The text (`request`, `extra`, `final_text`) is kept.
- Agente version becomes `0.7.0` (`agentproto.Version`). A skill run needs `Computer.AgentVersion == agentproto.Version`, the same check as scripts.
- Only Claude Code installed on Windows (`exec.LookPath("claude")`). WSL doesn't count.
- Who sees a skill run in this delivery: the person who ran it; the skill's owner and backup; whoever has `Can.Audience` on the skill (area leader / manage_areas). Everyone else gets 404. The three access levels come in delivery 2.
- Each skill run writes one `skill_uses` row with channel `agente`.
- One run per folder at a time: a busy folder is refused 409 `folder_busy`, checked against both `runs` and `skill_runs` on the same computer.
- Go handler tests can't run in parallel: `go test -p 1 ./...`.
- Visual: DESIGN.md neutral black and white; the run dialog follows `components/RunDialog.tsx`.

## Review Focus

1. **Extra text with `"`, `&`, `%`, `|`, accents or newlines** must reach Claude unchanged and never break or inject into the launch. Covered by the Task 5 test `TestClaudeExtraNeverOnCommandLine`.
2. **The person closes the window at once, or Claude Code is not logged in,** so there is no session file or it is empty. The run ends `done` with `text_unreadable = true` and the message "Não consegui ler a conversa do Claude." It never ends as `error`. Task 4 test `TestTranscriptMissing` and Task 5 test `TestClaudeNoTranscript`.
3. **The chosen folder already has the person's own `.claude\skills\minha-skill`,** or files from earlier runs. Only `ziv-<slug>` is replaced, and only files new or changed during this run are sent. Task 5 test `TestClaudeKeepsOtherSkills`.
4. **Generated files over 10 MB in total, or a single file of 50 MB,** don't fail the run. The overflow is listed as `kept_on_pc`. Task 5 `TestClaudeUploadCeiling` and Task 7 `TestSkillFilesCeiling`.
5. **LGPD purge (`/api/security/purge`) and the 90-day cleanup** also remove or clear skill runs. Task 8 tests `TestPurgeIncludesSkillRuns` and `TestSkillRunFilesExpire`.

---

### Task 1: Database: skill runs

**Files:**
- Create: `backend/internal/database/migrations/043_skill_runs.sql`
- Create: `backend/internal/database/queries/skill_runs.sql`
- Regenerate: `backend/internal/database/sqlc/`
- Test: `backend/internal/handler/skill_runs_test.go`

**Interfaces:**
- Produces tables:
  - `skill_runs(id BIGINT PK DEFAULT nextval('runs_id_seq'), skill_id → skills ON DELETE CASCADE, version INT, person_id, computer_id, folder TEXT, mode TEXT CHECK IN ('window'), status TEXT CHECK IN ('waiting','running','done','error','interrupted') DEFAULT 'waiting', extra TEXT DEFAULT '', request TEXT DEFAULT '', final_text TEXT DEFAULT '', text_unreadable BOOL DEFAULT false, error_message TEXT DEFAULT '', created_at, started_at, finished_at, dismissed_at)`. `mode` widens in delivery 3.
  - `skill_run_files(id BIGSERIAL, skill_run_id → skill_runs ON DELETE CASCADE, rel_path TEXT, size BIGINT, change TEXT CHECK IN ('new','changed'), kept_on_pc BOOL DEFAULT false, content BYTEA, deleted_at TIMESTAMPTZ)`.
  - `skill_run_folders(person_id, skill_id, folder, updated_at, PK(person_id, skill_id))`.
  - `agent_jobs.skill_run_id BIGINT REFERENCES skill_runs ON DELETE CASCADE`; the `agent_jobs_kind_check` gains `'claude'`.
- Produces queries (sqlc names):
  - `CreateSkillRun`, `GetSkillRun` (joins skill name, person name, computer name), `StartSkillRun`, `FinishSkillRun(id, status, request, final_text, text_unreadable, error_message)`;
  - `AddSkillRunFile`, `ListSkillRunFiles` (without content), `GetSkillRunFileContent`;
  - `ListSkillRuns(skill_id, before, lim)`;
  - `GetSkillRunFolder`, `SetSkillRunFolder`;
  - `SkillFolderBusy(computer_id, folder) bool` (status waiting/running);
  - `ExpireStaleSkillRuns` and `InterruptTakenSkillRuns(computer_id)`, which mirror `ExpireStaleRuns` and `InterruptTakenRuns` with kind `claude`;
  - `ClearOldSkillRunFiles(cutoff) int64`.
  - `ListRuns` becomes a `UNION ALL` of app runs and skill runs, with a new column `kind` ('app'|'skill'). Skill rows carry `skill_id` in `app_id` and the skill name in `app_name`, `output_folder = folder`, `origin = 'manual'`. Skill rows match `person_id = me OR skill_id = ANY(skill_ids)`, and the query gains `skill_ids bigint[]`.

- [ ] **Step 1:** Write `TestSkillRunSharesRunIDs`. Create one app run and one skill run in the test DB. Assert the ids differ and that `ListRuns` returns both, newest first, with `kind` "app" and "skill".
- [ ] **Step 2:** Run `cd backend && mise x -- go test -p 1 ./internal/handler -run TestSkillRunSharesRunIDs`. Expected: FAIL (no table).
- [ ] **Step 3:** Write the migration and queries, then run `mise x -- sqlc generate`. Read the generated structs before going on.
- [ ] **Step 4:** Fix the `ListRuns` callers (`listRuns`, `home.go`) for the new `SkillIds` param (pass `[]int64{}` for now) and the `Kind` column. Run the test again. Expected: PASS. Run the full `go test -p 1 ./...` to catch other callers.
- [ ] **Step 5:** Commit `feat(skill-runs): tabelas e consultas`.

### Task 2: Protocol and the PC copy of the skill

**Files:**
- Modify: `backend/internal/agentproto/proto.go`
- Modify: `backend/internal/skillpack/` (new file `claude.go`)
- Test: `backend/internal/skillpack/claude_test.go`

**Interfaces:**
- Produces in `agentproto`:
  - `KindClaude = "claude"`, `Version = "0.7.0"`, `MaxSkillRunBytes = 10 << 20`, `MaxSkillRunFiles = 100`.
  - `type ClaudePayload struct { SkillRunID int64; Slug string; Files map[string]string /* rel path → text */; Folder string; Extra string; Mode string }`, with json tags in snake_case.
  - `Result` gains `Request string json:"request,omitempty"`, `FinalText string json:"final_text,omitempty"`, `TextUnreadable bool json:"text_unreadable,omitempty"` and `KeptOnPC []FileEntry json:"kept_on_pc,omitempty"`. Uploaded files stay in the existing `Files`.
- Produces in `skillpack`:
  - `Slug(name string) string` (rule in Global Constraints; returns "" when nothing is left, and the caller applies the fallback).
  - `ForClaudeCode(p Pack, slug string) map[string]string`: all files as text, with SKILL.md's frontmatter `name:` line replaced by `name: ziv-<slug>`.

- [ ] **Step 1:** Write `TestSlug` with cases: `"Relatório diário Power BI"` → `"relatorio-diario-power-bi"`; `"  --A__b  "` → `"a-b"`; `"日本"` → `""`; 100 × `"a"` → 60 characters.
- [ ] **Step 2:** Write `TestForClaudeCodeRenames`. A pack with `SKILL.md` = `"---\nname: Relatório diário\ndescription: x\n---\nCorpo"` and `scripts/a.py`. The output SKILL.md contains `name: ziv-relatorio-diario`, the body is unchanged, and `scripts/a.py` is untouched.
- [ ] **Step 3:** Run `go test ./internal/skillpack`. Expected: FAIL.
- [ ] **Step 4:** Implement both (accents via `golang.org/x/text/unicode/norm` NFD plus dropping marks; the module is already in go.sum if `norm` is used elsewhere, otherwise add it). Add the proto types.
- [ ] **Step 5:** Run the tests. Expected: PASS. Commit `feat(skill-runs): protocolo e cópia da skill para o PC`.

### Task 3: Server: start a skill run

**Files:**
- Create: `backend/internal/handler/skill_runs.go`
- Modify: `backend/internal/handler/handler.go` (routes)
- Test: `backend/internal/handler/skill_runs_test.go`

**Interfaces:**
- Consumes: Task 1 queries, Task 2 `ClaudePayload` and `skillpack.Slug/ForClaudeCode`, the existing `skillFor`, `skillPack`, `enqueue`, `folderInUse`, `ConnectedComputerForPerson` and `security_audit` helper used by skills.
- Produces routes:
  - `GET /api/skills/{id}/run-folder` → `{folder: string}` ("" when none).
  - `POST /api/skills/{id}/runs`, body `{folder: string, extra: string}` → 201 `skillRunJSON`.
  - Refusals (existing `writeError` + code shape): 409 `no_computer` "Seu computador não está conectado.", 409 `agent_outdated` "Atualize o Agente em Configurações › Meu computador para rodar skills no Claude.", 409 `folder_busy` "Esta pasta já está em uso por outra execução. Espere terminar ou escolha outra pasta.", 400 `no_folder` "Escolha a pasta onde o Claude vai trabalhar.", 400 `extra_too_long` (over 4000 characters) "O texto para o Claude passou de 4.000 caracteres.".
- Produces `func (h *Handler) launchSkillRun(ctx, s sqlc.Skill, me sqlc.Person, comp sqlc.Computer, folder, extra string) (sqlc.SkillRun, *launchError, error)`, which delivery 3's clock reuses. It saves the folder (`SetSkillRunFolder`), writes `skill_uses` (channel `agente`), creates the run with the current version number, enqueues `KindClaude` with `skill_run_id`, and audits `skill_run_start`.
- Visibility: anyone who can view the skill (`skillFor` → `can.View`) may run it.

- [ ] **Step 1:** Write the tests:
  - `TestStartSkillRunQueuesJob`: the job kind is `claude`; the payload Slug is `relatorio-diario`; `Files["SKILL.md"]` has `name: ziv-relatorio-diario`; Extra is preserved; one `skill_uses` row has channel `agente`; the folder is remembered by `GET run-folder`.
  - `TestStartSkillRunRefusals`: no computer → `no_computer`; old agent → `agent_outdated`; folder in use by a running app run → `folder_busy`; empty folder → `no_folder`; extra of 4001 characters → `extra_too_long`.
  - `TestStartSkillRunHiddenSkill`: a person who can't view the skill → 404.
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement the handlers and routes.
- [ ] **Step 4:** Run them. Expected: PASS. Commit `feat(skill-runs): botão rodar no servidor`.

### Task 4: Agente: read Claude Code's conversation

**Files:**
- Create: `backend/internal/agent/claude_transcript.go`
- Test: `backend/internal/agent/claude_transcript_test.go` (+ `testdata/claude_session.jsonl`)

**Interfaces:**
- Produces `func FindTranscript(home, sessionID string) (string, error)`. It globs `<home>/.claude/projects/*/<sessionID>.jsonl`, and honors `CLAUDE_CONFIG_DIR` in place of `<home>/.claude` when that variable is set.
- Produces `func ParseTranscript(r io.Reader) (request string, final string, err error)`:
  - `request` = the text of every `type:"user"` line whose `message.content` is a string, or the `text` parts of an array (never `tool_result`), joined with `"\n\n"`;
  - `final` = the text parts of the last `type:"assistant"` line that has any text;
  - unknown line types and bad JSON lines are skipped.
- Before writing the fixture, the implementer confirms the current line shape in the Claude Code docs or a real session file on a Windows PC, and records the source in a comment at the top of the test.

- [ ] **Step 1:** Write the tests:
  - `TestParseTranscript`: the fixture has 2 user texts, one user `tool_result`, 2 assistant lines with text and one with only `tool_use`. Assert the exact `request` and `final`.
  - `TestTranscriptMissing`: `FindTranscript` on an empty home returns `os.ErrNotExist`.
  - `TestTranscriptBadLines`: garbage lines in the middle are ignored.
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement with `bufio.Scanner`, buffer up to 16 MB per line.
- [ ] **Step 4:** Run them. Expected: PASS. Commit `feat(agente): ler a conversa do Claude Code`.

### Task 5: Agente: run the claude job

**Files:**
- Create: `backend/internal/agent/claude.go`, `claude_windows.go`, `claude_other.go`
- Modify: `backend/internal/agent/agent.go` (`handle` case `KindClaude`), `client.go` (`UploadSkillFiles`)
- Modify: `backend/cmd/agent/main.go` (wire `ClaudeLauncher`)
- Test: `backend/internal/agent/claude_test.go`

**Interfaces:**
- Produces:

  ```go
  // ClaudeLauncher finds Claude Code and runs it in a new visible console,
  // waiting until that console closes.
  type ClaudeLauncher interface {
      Find() (path string, err error)
      Launch(ctx context.Context, path, dir string, args []string) (exitCode int, err error)
  }
  ```

  - **Windows (`claude_windows.go`):** `Find` = `exec.LookPath("claude")`. `Launch` runs the path directly when it ends in `.exe`. For `.cmd` or `.bat` it runs `cmd.exe /c <path> <args>`; that is safe because the args hold only the slug, fixed words and a relative path. It uses `SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}` and `runTree`.
  - **`claude_other.go`:** a stub that returns an error, for non-Windows builds. Tests inject a fake.
- Produces `func (r *Runner) RunClaude(ctx context.Context, p agentproto.ClaudePayload, home string, report func(agentproto.Result), upload func(io.Reader) error) agentproto.Result`:
  1. Claim the folder with the existing `claim`/`release` (name = slug), so a stop job and folder-busy work as for apps.
  2. Run `Find()`. On failure, return `failed("Instale o Claude Code neste computador e entre com sua conta. Depois tente de novo.")`.
  3. `TakeSnapshot(folder, ".claude", ".ziv")`.
  4. Remove and rewrite `<folder>\.claude\skills\ziv-<slug>\` from `p.Files`, refusing any path that is not `manifest.SafeRelative`. Write `.ziv\pedido-<id>.txt` when Extra is not empty.
  5. Report `EventStarted`. `Launch` with args `--session-id <new uuid v4>` and the prompt from Global Constraints.
  6. After it returns: `Diff` (with the same skips). Zip the new or changed files, in path order, until `MaxSkillRunBytes` or `MaxSkillRunFiles` is reached; the rest go to `KeptOnPC`. `upload(zip)`.
  7. Run `FindTranscript` and `ParseTranscript`. On any error, set `TextUnreadable = true`.
  8. Return `EventFinished` with Request, FinalText and Files. The exit code is ignored, because closing the window is a normal end.
- `agent.handle` `KindClaude`: unmarshal and validate (`SkillRunID > 0`, slug matches `^[a-z0-9-]{1,60}$`, Folder is absolute). Call `RunClaude` with `os.UserHomeDir()` and `a.Client.UploadSkillFiles(ctx, job.ID, r)` (POST `/api/agent/jobs/{id}/skill-files`, zip body, like `UploadEvidence`).

- [ ] **Step 1:** Write the tests with a fake launcher that writes a session file into a temp home and creates files in the dir:
  - `TestClaudeRunsAndCollects`: the args are exactly `["--session-id", <uuid>, "Use a skill ziv-relatorio."]`; the result has FinalText from the fake transcript; the uploaded zip has `relatorio.xlsx`.
  - `TestClaudeExtraNeverOnCommandLine`: Extra = `"a\" & del %x% | b\nção"`. The args contain no part of it; the prompt ends with `O pedido está no arquivo .ziv/pedido-<id>.txt.`; the file holds Extra byte for byte.
  - `TestClaudeKeepsOtherSkills`: `.claude\skills\minha-skill\SKILL.md` exists before and after, and is unchanged.
  - `TestClaudeNoTranscript`: the fake writes no session file. The result is `EventFinished` with TextUnreadable = true.
  - `TestClaudeUploadCeiling`: the fake creates 3 files of 4 MB. The zip has 2 and KeptOnPC has 1.
  - `TestClaudeNotInstalled`: Find fails, and the result is failed with the exact message.
  - `TestClaudeBadPayload`: slug `"../x"`, so the job is refused and nothing is written.
- [ ] **Step 2:** Run `go test ./internal/agent -run Claude`. Expected: FAIL.
- [ ] **Step 3:** Implement. Wire it in `cmd/agent/main.go`.
- [ ] **Step 4:** Run the tests, plus `GOOS=windows mise x -- go build ./cmd/agent`. Expected: PASS and a build without errors. Commit `feat(agente): abrir o Claude Code com a skill (0.7.0)`.

### Task 6: Server: receive the result

**Files:**
- Modify: `backend/internal/handler/skill_runs.go`, `agents.go` (`agentResult` switch: `KindClaude` → `onSkillRunResult`), `handler.go` (route `POST /api/agent/jobs/{id}/skill-files`), plus the call sites of `ExpireStaleRuns` and `InterruptTakenRuns`, which also call the skill versions.
- Test: `backend/internal/handler/skill_runs_test.go`

**Interfaces:**
- Produces `agentSkillFiles` (same guards as `agentEvidence`: the computer owns the job, kind `claude`, status `taken`; body ≤ `MaxSkillRunBytes + 1 MB`; zip entries must be `SafeRelative`, and the declared sizes are not trusted). It inserts `skill_run_files` with `content`.
- Produces `onSkillRunResult(ctx, j, res)`:
  - Started → `StartSkillRun`.
  - Finished → `FinishSkillRun` (status `done`, request/final/unreadable) plus `KeptOnPC` rows (`kept_on_pc = true`, no content).
  - Failed → status `error` with `res.Error`.
  - Every path calls `finishJob`, and every path audits `skill_run_finish`.

- [ ] **Step 1:** Write the tests:
  - `TestSkillRunFinish`: started then finished. GET shows done, final text and 1 file plus 1 kept_on_pc.
  - `TestSkillFilesCeiling`: a zip over the limit gives 413 and nothing stored.
  - `TestSkillFilesWrongComputer`: another computer's token gives 404.
  - `TestSkillRunInterrupted`: a taken job and agent hello again give `interrupted`.
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run them. Expected: PASS. Commit `feat(skill-runs): receber resultado do Agente`.

### Task 7: Server: see skill runs, Minhas execuções, cleanup

**Files:**
- Modify: `backend/internal/handler/skill_runs.go`, `runs.go` (`listRuns` fills `SkillIds` and `kind`), `security.go` (purge), `archive.go` (hourly cleanup also calls `h.clearOldSkillRunFiles(ctx, now)`)
- Test: `backend/internal/handler/skill_runs_test.go`, `runs_list_test.go`

**Interfaces:**
- Produces `func canSeeSkillRuns(me sqlc.Person, s sqlc.Skill, can access.Can) bool` = owner || backup || `can.Audience`.
- Routes:
  - `GET /api/skill-runs/{id}` → `skillRunJSON{id, skill_id, skill_name, person_name, computer_name, folder, status, extra, request, final_text, text_unreadable, error_message, created_at, started_at, finished_at, files: [{id, path, size, change, kept_on_pc, deleted_at}]}`. Visible to its person or `canSeeSkillRuns`, else 404.
  - `GET /api/skill-runs/{id}/files/{fileId}` → the download, with `Content-Disposition: attachment`. 410 with "Este arquivo foi apagado depois de 90 dias." when deleted_at is set; 404 "Este arquivo ficou no computador de <pessoa>." when kept_on_pc. Audit `skill_run_download`.
  - `GET /api/skills/{id}/runs?before=` → page of `runListItemJSON` (only when `canSeeSkillRuns`; otherwise only the person's own).
- `runListItemJSON` gains `Kind string json:"kind"`. With `scope=all`, `listRuns` adds the ids of the skills where `canSeeSkillRuns`.
- The purge deletes skill runs finished before the retention, in the same statement style. `clearOldSkillRunFiles` uses `ClearOldSkillRunFiles(now - skillRunFileKeep)`.

- [ ] **Step 1:** Write the tests:
  - `TestSkillRunVisibility`: the runner, owner, backup and leader see the run; a plain area member gets 404.
  - `TestMyRunsMixesSkillRuns`: one page with both kinds, and the `before` cursor crosses kinds.
  - `TestSkillRunFilesExpire`: the cleanup at now + 91 days sets the content to NULL, the download gives 410, and final_text stays.
  - `TestPurgeIncludesSkillRuns`.
  - `TestKeptOnPCDownload`: 404 with the person's name.
- [ ] **Step 2:** Run them. Expected: FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run them. Expected: PASS. Run the full `go test -p 1 ./...`. Commit `feat(skill-runs): ver execuções, Minhas execuções e limpeza`.

### Task 8: Screens

**Files:**
- Modify: `frontend/src/lib/api.ts` (types `SkillRun`, `RunListItem.kind`; calls `skillRunFolder`, `startSkillRun`, `skillRun`, `skillRuns`; reuse `chooseFolder`)
- Create: `frontend/src/components/SkillRunDialog.tsx`, `frontend/src/pages/SkillRunPage.tsx`
- Modify: `frontend/src/pages/SkillPage.tsx` (▶ button in the header and an "Execuções" block), `MyRunsPage.tsx` (skill rows link to `/skills/execucoes/:id` and show a "Skill" tag), router file (route `/skills/execucoes/:id`)
- Test: `SkillRunDialog.test.tsx`, `SkillRunPage.test.tsx`, `MyRunsPage.test.tsx`, `SkillPage.test.tsx`

**Interfaces:**
- **Dialog** (sketch in spec §2; this delivery shows only the window mode, with no mode choice):
  - Title: `Rodar "<nome>" no meu Claude`.
  - **Computador:** the connected computer's name.
  - **Pasta:** the remembered folder, plus a "Trocar" button that calls `chooseFolder`; with no folder yet, the button reads "Escolher pasta".
  - **Algo a mais para o Claude (opcional):** textarea, max 4000 characters, with a counter.
  - Note under the button: "O Claude Code abre numa janela no seu computador. Você vê e aprova cada passo."
  - Button **Rodar**.
  - Errors: the server message shown as is.
- **SkillRunPage** shows, in order: situação; quem, quando, computador, pasta; **Pedido** (`request`, or `extra` when request is empty); **Resposta do Claude** (`final_text` as preformatted text, no Markdown; when `text_unreadable`, "Não consegui ler a conversa do Claude."); **Arquivos** (download link, or "ficou no PC de X", or "apagado em dd/mm").
- **SkillPage:** when the skill shows `can.view` and the person has a computer, ▶ "Rodar no meu Claude". Without a computer, the button is disabled with "Conecte seu computador em Configurações › Meu computador.".

- [ ] **Step 1:** Write the Vitest tests:
  - The dialog posts `{folder, extra}` and closes on 201.
  - The dialog shows the `folder_busy` message.
  - The run page renders final text as text (an HTML string stays escaped) and the three file states.
  - The MyRuns skill row links to `/skills/execucoes/:id`.
- [ ] **Step 2:** Run `cd frontend && mise x -- npx vitest run` and `npx tsc -b`. Expected: FAIL.
- [ ] **Step 3:** Implement (use the frontend-design guidance and DESIGN.md).
- [ ] **Step 4:** Run them. Expected: PASS. Commit `feat(skill-runs): telas do ▶ e da execução`.

### Task 9: Full flow, visual check, docs

**Files:**
- Create: `e2e/skill-run.mjs`
- Create: `docs/adr/053-rodar-skill-no-meu-claude.md`
- Modify: `docs/PRD.md`, `docs/TASKS.md`, the security doc section 9 (skills line), `docs/INFRASTRUCTURE.md` (no new service, so no change unless missing)

- [ ] **Step 1:** Write `e2e/skill-run.mjs`. With dev login in the Teste company, a fake agent (the e2e helper already used by `governanca.mjs`, or direct agent API calls with a paired token) takes the `claude` job and posts started, the skill-files zip and finished. Screenshots: the skill page with ▶, the dialog, the run page, and Minhas execuções.
- [ ] **Step 2:** Run it against the local servers and read the screenshots. Fix spacing and contrast issues.
- [ ] **Step 3:** **Real test on Windows before asking Henry** (memory "testar inteiro antes de pedir"). Build `GOOS=windows` Agente 0.7.0 and run it against the local Ziv. Press ▶ on a real skill and confirm:
  - the console opens in the folder;
  - Claude uses `ziv-<slug>`;
  - after closing, the run page shows the final text and a generated file.
  
  Record what the session file looked like, and adjust Task 4 if the format differs.
- [ ] **Step 4:** Write ADR 053 (decisions: sister table with a shared id sequence; bytea with 90 days; prompt-on-file; `ziv-` prefix; reading the session file is unofficial and fails soft). Mark delivery 1 done in TASKS, and leave deliveries 2 and 3 pending.
- [ ] **Step 5:** Commit `docs: ADR 053 e TASKS da entrega 1`, then push.
