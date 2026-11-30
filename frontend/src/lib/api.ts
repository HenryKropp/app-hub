export type Person = {
  id: number; name: string; email: string
  role_id: number; role_name: string; permissions: string[]
  leads: number[]; areas: number[]; sees_others_runs: boolean
  /** false for people who only enter with Microsoft/Google (Configurações shows "Criar senha"). */
  has_password?: boolean
}
/** sso_linked: a Microsoft/Google account is tied to the person (Equipe shows "Soltar"). */
export type PersonRow = { id: number; name: string; email: string; role_id: number; role_name: string; area_ids: number[]; disabled?: boolean; sso_linked?: boolean }
/** The password was right but this browser is new: a 6-digit number went to the person's e-mail. */
export type LoginCodeStep = { needs_code: true; challenge: string; email_hint: string }
export const needsCode = (r: Person | LoginCodeStep): r is LoginCodeStep => (r as LoginCodeStep).needs_code === true
export type AuthStatus = { needs_setup: boolean; person: Person | null; mail_enabled?: boolean; sso_providers?: string[] }
/** A browser where the person is signed in (Configurações, Aparelhos conectados). */
export type Device = { id: number; ip: string; user_agent: string; method: string; created_at: string; last_used_at: string; current: boolean }
export type SsoDomain = { domain: string; provider: string; required: boolean; linked_at: string }
export type SsoSettings = { providers: string[]; domains: SsoDomain[] }
export type ReviewPerson = {
  id: number; name: string; email: string; role_name: string; login: "senha" | "microsoft" | "google"
  last_login_at: string | null; decision: "keep" | "remove" | null
}
export type AccessReview = {
  due: boolean; due_at: string; last_finished_at: string | null
  open: null | { id: number; started_at: string; people: ReviewPerson[] }
}
export type Can = { view: boolean; edit: boolean; restore: boolean; tech: boolean; runs: boolean; access: boolean; grants: boolean; audience?: boolean }
export type RoleInfo = { id: number; key: string; name: string; permissions: string[]; people_count: number }
export type NameRef = { id: number; name: string }
export type Area = { id: number; name: string; app_count: number; leaders: NameRef[]; members: NameRef[] }
export type Grant = { person_id: number; name: string; permissions: string[] }
export type AppAccess = { restricted: boolean; areas: NameRef[]; people: NameRef[]; grants: Grant[]; area_grants: Grant[] }
export type AppLink = { id: number; slug: string; name: string; visible: boolean }

export type Kind = "script" | "web" | "desktop" | "scheduled" | "executable" | "reference" | "system"

export type Input = {
  id: string
  label: string
  type: "file" | "folder" | "text" | "number" | "date" | "choice"
  source: "fixed_file" | "dialog" | "prompt" | "argument" | "window"
  path?: string
  options?: string[] | null
  multiple?: boolean
  required: boolean
  flag?: string
  /** Accepted file types for a file input, e.g. [".txt", ".csv"]. Empty: any file. */
  accept?: string[]
}

export type Output = { label: string; pattern: string }
export type SecretRef = { name: string; file: string; line: number; hint?: string }
export type PersonRef = { name: string; email: string }

export type EnvVar = { name: string; label: string; secret?: boolean; required?: boolean; default?: string }
export type SharedSpec = {
  enabled: boolean; port?: number; health_path?: string; database?: "" | "postgres"
  always_on?: boolean; idle_minutes?: number; memory_mb?: number; cpus?: number
  python?: string; node?: string; command?: string; env?: EnvVar[] | null; check_text?: string
}

/** A key the app reads from Configurações (Chaves e senhas): the name only, never the value. */
export type AppKey = { name: string; label?: string; required?: boolean }

/** One value of the app's Configurações (ADR 032): a secret (never sent back) or a plain value. */
export type SettingItem = {
  name: string
  label: string
  secret: boolean
  required: boolean
  has_value: boolean
  /** Only plain values, only for who manages the app. */
  value?: string
  default?: string
  updated_by: string
  updated_at: string | null
}

export type SettingsList = { items: SettingItem[]; can_manage: boolean; locked: boolean; missing: string[] }

export type Manifest = {
  manifest_version: number
  id: string
  name: string
  summary: string
  kind: Kind
  language: string
  entrypoint: string
  run: { command: string; url: string }
  runtime: { language: string; dependencies_file: string; dependencies: string[] | null }
  inputs: Input[] | null
  outputs: Output[] | null
  secrets: SecretRef[] | null
  schedule: string
  area: string
  owner: PersonRef | null
  backup: PersonRef | null
  tags: string[] | null
  depends_on?: string[] | null
  build?: { source: string; command: string } | null
  notes: string[] | null
  shared?: SharedSpec | null
  keys?: AppKey[]
}

export type Question = { field: string; text: string }

export type ScanItem = {
  folder_path: string
  folder_name: string
  folder_display: string
  manifest: Manifest
  findings: string[] | null
  questions: Question[] | null
  entrypoint_options: string[] | null
  secrets: SecretRef[] | null
  file_count: number
  truncated: boolean
  has_manifest: boolean
  suggest_skip: boolean
  registered_app_id: number
  // The folder belongs to an archived app (ADR 031): bring it back instead.
  archived_app_id?: number
  similar: { name: string; app_id?: number; folder_name?: string }[]
}

export type ScanResult = { root_display: string; items: ScanItem[] }

export type SharedStatus = "draft" | "starting" | "running" | "sleeping" | "stopped" | "crashed"
export type SharedBrief = { status: SharedStatus; url: string; slug: string }
export type SharedState = {
  status: SharedStatus; status_message: string; stopped_by: string; always_on: boolean; idle_minutes: number
  memory_mb: number; cpus: number; wants_db: boolean; url: string; acks: string[]; has_previous: boolean
}
export type Deployment = {
  id: number; kind: "test" | "live"; status: "building" | "ready" | "live" | "failed" | "retired"
  version_number: number | null; error_message: string; created_by_name: string
  created_at: string; finished_at: string | null; expires_at: string | null
  build_log?: string; port?: number // only for whoever sees the technical part
}
export type SharedInfo = {
  shared: SharedState | null; test_url?: string; test_open?: boolean
  live_version?: number; latest_version?: number; deployments?: Deployment[]
}
export type ReadinessItem = { key: string; status: "ok" | "auto" | "missing" | "warn"; title: string; detail: string; claude_text: string; acked: boolean }
export type Readiness = { ready: boolean; recipe: { kind: string; dockerfile: string; port: number; command: string; needs_confirm: boolean; requirements: string[] | null }; wants_db: boolean; suggest_env: EnvVar[] | null; items: ReadinessItem[] }
export type SharedSettings = {
  enabled: boolean; always_on: boolean; idle_minutes: number; memory_mb: number; cpus: number; port: number
  health_path: string; database: "" | "postgres"; command: string; env: EnvVar[]; check_text: string; acks: string[]; updated_at: string
}
export type SharedBackup = { id: number; kind: "daily" | "manual" | "pre_deploy" | "pre_restore"; size_bytes: number; created_at: string; expires_at: string | null; created_by_name: string; version_number: number | null }
export type UsagePoint = { at: string; mem_mb: number; cpu: number }
export type ServerApp = {
  app_id: number; name: string; slug: string; status: SharedStatus; always_on: boolean; memory_mb: number; cpus: number; idle_minutes: number
  hours_on: number; avg_mem_mb: number; max_mem_mb: number; avg_cpu: number; db_bytes: number; backup_bytes: number; cost_cents: number
}
/** A company other than the principal, and whether its screen apps are on. */
export type CompanyShared = { slug: string; name: string; shared_apps: boolean }

/** company_only: a company other than the principal sees only its own apps
 * (no server memory, disk or cost: the server is shared). */
export type ServerInfo = {
  company_only?: boolean
  memory_total?: number; memory_used?: number; disk_total?: number; disk_used?: number; disk_warning?: boolean; engine_ok: boolean
  monthly_cost_cents: number; hub_cents: number; period_start: string; apps: ServerApp[]
}

// An app in Apps › Arquivados (ADR 031), deleted for good at purge_at.
export type ArchivedApp = {
  id: number
  name: string
  summary: string
  kind: Kind
  area: string
  owner_name: string
  archived_at: string
  archived_by_name: string
  purge_at: string
  days_left: number
}

export type AppSummary = {
  id: number
  slug: string
  name: string
  summary: string
  kind: Kind
  language: string
  area: string
  folder_path: string
  folder_display: string
  owner_id: number
  owner_name: string
  backup_id: number | null
  updated_at: string
  can_run: boolean
  remembered_folder: string
  area_id: number
  restricted: boolean
  can: Can
  shared: SharedBrief | null
  favorite: boolean
}

export type AppDetail = {
  id: number
  folder_path: string
  folder_display: string
  owner_id: number
  backup_id: number | null
  manifest: Manifest
  updated_at: string
  can_run: boolean
  version: { number: number; created_at: string } | null
  folder_readable: boolean
  remembered_folder: string
  area_id: number
  restricted: boolean
  can: Can
  shared: SharedBrief | null
  favorite: boolean
  /** Approval and suspension; null outside a company portal. */
  control?: AppControl | null
  /** Only in the answer of PUT /shared: the running app must start again for the change to count. */
  needs_restart?: boolean
  /** Only in the answer of PUT /shared: a new port counts only after a new publish. */
  needs_publish?: boolean
  depends_on_apps?: AppLink[]
  used_by?: AppLink[]
  /** Labels of the required values still empty in Configurações (ADR 032). */
  missing_settings?: string[]
  /** A new version under test (ADR 044); only for who can edit the app. */
  open_draft?: OpenDraft | null
  /** A new app that only shows up after its first test passes. */
  in_test?: boolean
}

export type OpenDraft = { id: number; stage: string; stage_label: string }

/** The plan confirmation screen (ADR 044). */
export type TestPlan = {
  plan: { acessa: string[]; pula: string; keys: string[]; place: string } | null
  fingerprint: string
  confirmed: { by: string; at: string; computer_id: number | null; via?: "site" | "claude_code" } | null
  matches: boolean
  computers: { id: number; name: string; connected: boolean; outdated: boolean }[]
  can_confirm: boolean
  confirm_text: string
}

export type Notice = { id: number; app_id: number; app_name: string; version: number; text: string; created_at: string; read_at: string | null }

export type UpdateState = "" | "updating" | "updated" | "gave_up"
export type Computer = {
  id: number; name: string; agent_version: string; last_seen_at: string | null; connected: boolean; outdated: boolean
  update_state: UpdateState; update_version?: string; updated_at?: string
}
export type ComputersInfo = { computers: Computer[]; expected_version: string; agent_available: boolean }
export type Pairing = { code: string; computer_name: string; expired: boolean; approved: boolean }
export type RunStatus = "waiting" | "running" | "done" | "no_files" | "error" | "interrupted" | "stopped" | "missed"
export type RunFile = { id: number; path: string; size: number; modified: string; change: "new" | "changed" }
export type RunGroup = { index: number; label: string; files: RunFile[] }
export type Run = {
  id: number; app_id: number; app_name: string; person_name: string; computer_name: string; output_folder: string
  status: RunStatus; exit_code: number | null; error_message: string; app_version: string; version_number: number | null
  created_at: string; started_at: string | null; finished_at: string | null; groups: RunGroup[]
  // Only for the person who ran it, while it is open and their Agente can stop it.
  can_stop: boolean
  /** "mcp" when Claude started it through the Ziv connector; "schedule" when a schedule did. */
  origin?: "manual" | "mcp" | "schedule"
  /** What was filled in the form (ADR 033), in the order of the ficha. */
  inputs?: RunInput[]
  /** False for runs older than the record of the form. */
  inputs_recorded?: boolean
  /** The file with what a script printed, when the run kept one. */
  console?: { file_id: number; size: number } | null
}
/** One filled input of a run. A file shows only its name; a password-like input comes masked, without the value. */
export type RunInput = { id: string; label: string; type: string; values: string[]; file?: string; masked: boolean }
export type ActiveRun = {
  id: number; app_id: number; app_name: string; app_folder_display: string; status: RunStatus; error_message: string
  output_folder: string; file_count: number; created_at: string; finished_at: string | null; can_stop: boolean
  started_at?: string | null; computer_name?: string
  /** Files the Baixar button brings: the console log is left out when the app made files of its own. */
  result_count?: number
}
export type RunListItem = {
  id: number; app_id: number; app_name: string; status: RunStatus; output_folder: string; person_id: number; person_name: string
  created_at: string; started_at: string | null; finished_at: string | null; file_count: number
  /** "skill" rows carry the skill id in app_id and its name in app_name. Missing means an app run. */
  kind?: "app" | "skill"
}
export type SkillRunFile = { id: number; path: string; size: number; change: string; kept_on_pc: boolean; deleted_at: string | null }
export type SkillRun = {
  id: number; skill_id: number; version: number; status: "waiting" | "running" | "done" | "error" | "interrupted"
  folder: string; mode: string; extra: string; created_at: string; skill_name: string; person_name: string; computer_name: string
  request: string; final_text: string; text_unreadable: boolean; error_message: string
  started_at: string | null; finished_at: string | null; files: SkillRunFile[]
  /** Files left on the PC beyond those listed in files. */
  kept_on_pc_more?: number
}
/** How often a schedule runs (ADR 024). days: 0 = domingo .. 6 = sábado. */
export type Frequency = { kind: "minutes" | "hours" | "daily" | "weekdays" | "monthly"; every?: number; at?: string; days?: number[]; day?: number }
export type Schedule = {
  id: number; app_id: number; app_name: string; person_id: number; person_name: string
  /** Only the person who made it edits it and sees its values. */
  mine: boolean; name: string; frequency: Frequency; describe: string
  computer_id: number; computer_name: string; active: boolean; paused_reason: string; situation: string
  next_run_at: string | null; last_run_at: string | null; last_run_id: number | null; last_run_status: RunStatus | ""
  upcoming: string[]
  output_folder?: string; inputs?: Record<string, string[]>; files?: Record<string, { name: string }>
}
export type ScheduleForm = {
  name: string; frequency: Frequency; computer_id: number; output_folder: string
  inputs: Record<string, string | string[]>; files: Record<string, { name: string; content_base64: string }>
}
export type RunList = { items: RunListItem[]; more: boolean }
export type AppCheck = { folder_readable: boolean; version: { number: number; created_at: string } | null }
export type Onboarding = {
  company_name: string
  can_manage: boolean
  agent_available: boolean
  computer_connected: boolean
  has_apps: boolean
  has_successful_run: boolean
  has_team: boolean
  claude_connected: boolean
  has_artifacts: boolean
}
export type Workspace = { slug: string; name: string; base_path: string; can_manage: boolean; local_execution_is_sandboxed: false; filesystem_registration_enabled?: boolean }
export type WorkspaceCreated = { slug: string; name: string; url: string }
export type EntryCompany = { name: string; slug: string; base_path: string }
export type EntryCompanyCreated = { url: string; name: string; slug: string }
/** sso_provider: the company linked the invited e-mail's domain; sso_required: only that way in. */
export type EntryInvitationPreview = { email: string; company_name: string; sso_provider?: string; sso_required?: boolean }
export type MembershipInvitation = { id: number; email: string; role_id: number; role_name: string; expires_at: string; created_at: string }
export type MembershipRequest = { id: number; name: string; email: string; created_at: string }
export type Membership = { invitations: MembershipInvitation[]; requests: MembershipRequest[] }
export type AppControl = { approved: boolean; suspended: boolean; require_approval: boolean; can_manage: boolean }
export type AdminApp = { id: number; name: string; area: string; owner: string; approved: boolean; suspended: boolean; runs_30d: number; errors_30d: number; last_run_at: string | null }
export type AdminComputer = { id: number; name: string; person: string; agent_version: string; last_seen_at: string | null; connected: boolean; outdated: boolean }
export type AdminEvent = { kind: "app_registered" | "app_updated" | "app_approved" | "app_suspended" | "app_unapproved" | "person_joined"; name: string; actor: string; at: string; app_id: number | null }
export type AdminOverview = { settings: SecuritySettings; apps: AdminApp[]; top_people: { name: string; runs_30d: number }[]; computers: AdminComputer[]; activity: AdminEvent[] }
export type ApprovalStep = { step: "leader" | "it"; decision: string; decided_by: string; decided_at?: string | null; reason: string; on_behalf: "" | "admin_no_leader" | "self" }
export type ApprovalRequest = {
  id: number; kind: "app" | "artifact"; item_id: number; item_name: string; area: string; area_id: number
  reason: "new" | "version" | "ficha" | "area"; risk_added: string[]; channel: string; tested: boolean
  status: "open" | "approved" | "rejected" | "auto" | "superseded" | string; requested_by: string; created_at: string
  steps: ApprovalStep[]; waiting?: string; my_steps: string[]
  /** Every site the version uses, and (open requests) the sites the app reached with no decision yet (ADR 051). */
  sites?: string[]; sites_in_use?: string[]
}
export type ApprovalAudience = { mode: "area" | "company" | "custom"; area_ids: number[]; person_ids: number[] }
export type VersionRule = "every" | "risk" | "first"
export type ItemGovernance = {
  rule_company: VersionRule; rule_item: VersionRule | ""; rule_effective: VersionRule; it_on: boolean
  open_request: ApprovalRequest | null; history: ApprovalRequest[]; can_loosen: boolean; can_change: boolean
}
export type GovernanceSettings = { it_approval: boolean; version_rule: VersionRule; code_channel: "any" | "mcp"; mcp_restricted: boolean }
export type GovernanceEvent = { id: number; kind: string; item_kind: string; item_id: number; actor: string; detail: unknown; created_at: string }
export type GovernanceEntry = { type: "request" | "event"; at: string; request?: ApprovalRequest; event?: GovernanceEvent }
export type CompanyMCP = { id: number; kind: string; name: string; person_id: number; person_name: string; created_at: string; last_used_at: string | null; revoked: boolean; expires_at?: string | null }
export type SiteStatus = "liberado" | "proibido" | "sem_decisao"
export type SiteOrigin = "servidor" | "teste" | "pc"
export type AppSite = { host: string; status: SiteStatus; origins: SiteOrigin[]; last_at: string | null; bytes_out: number; bytes_in: number; blocked: number }
/** pc_note: why a PC did not note this app's sites (latest in 30 days). */
export type AppSitesPage = { sites: AppSite[]; pc_note: string; pc_note_at: string | null }
export type ForbiddenSite = { host: string; note: string; added_at: string }
export type UndecidedSite = { app_id: number; app_name: string; host: string; last_at: string; bytes_out: number; bytes_in: number }
export type SitesSettings = { block: boolean; test_new_sites: "wait" | "pass" }
export type SitesInfo = SitesSettings & { forbidden: ForbiddenSite[]; undecided: UndecidedSite[] }
export type SecuritySettings = { retention_days: number; require_app_approval: boolean; block_embedded_secrets: boolean; local_execution_enabled: boolean }
export type SecurityApp = { id: number; name: string; classification: string; purpose: string; external_domains: string[]; approved: boolean; suspended: boolean }
export type SecurityInfo = {
  can_manage: boolean
  settings: SecuritySettings
  limits: { sandboxed: false; vault_available: false; external_marketplace_enabled: false }
  apps: SecurityApp[]
}
export type AuditInfo = { events: { id: number; actor_id: number | null; action: string; route: string; status: number; created_at: string }[] }
export type RunSummary = { id: number; status: RunStatus; person_name: string; created_at: string; started_at: string | null; finished_at: string | null; file_count: number }

export type VersionSummary = { added: number; removed: number; modified: number; binaries: string[] | null }
export type VersionInfo = {
  number: number; origin: "original" | "folder" | "restore" | "upload"; channel: "manual" | "mcp"; restored_from: number | null
  author_name: string; author_probable: boolean; description: string; summary: VersionSummary
  /** null: older than the mark; false: went live without a test. */
  tested?: boolean | null
  files_changed_at: string | null; created_at: string; current: boolean
}
export type FichaChange = { field: string; label: string; before?: string; after?: string; long?: boolean }
export type HistoryItem = {
  type: "version" | "run" | "ficha"; at: string
  version?: VersionInfo
  run?: { id: number; status: RunStatus; person_name: string; version_number: number | null }
  ficha?: { person_name: string; changes: FichaChange[] }
}
export type HistoryFilter = "all" | "code" | "runs" | "ficha"
export type History = { items: HistoryItem[]; more: boolean; next_before: string }
export type DiffLine = { op: " " | "-" | "+"; text: string; old: number; new: number }
export type FileChange = { path: string; status: "added" | "removed" | "modified"; kind: "code" | "binary"; old_size: number | null; new_size: number | null; hunks: { lines: DiffLine[] }[] }
export type VersionFile = { path: string; size: number; kind: "code" | "binary"; modified: string }
export type RestorePlan = { rewrite: string[]; recreate: string[]; to_trash: string[]; binaries: string[] }
export type RestoreResult = { number: number; done: string[]; failed: { path: string; error: string }[]; error?: string }

export type ArtifactSummary = {
  id: number; name: string; summary: string; kind: "link" | "file"; tags: string[]
  area_id: number; area: string; owner_name: string; restricted: boolean; version: number; updated_at: string
  favorite: boolean
}
export type HomeItem = { kind: "app" | "artifact"; id: number; name: string; summary: string; area: string; used_at?: string }
export type HomeWarning = {
  kind: "run_error" | "run_waiting" | "run_interrupted" | "computer_offline" | "agent_outdated" | "shared_crashed" | "app_errors" | "approval_pending" | "schedule_paused"
  at?: string // when it happened (run created, last seen, last error); absent when unknown
  app_id?: number; app_name?: string; run_id?: number
  computer_name?: string; count?: number
  reason?: string // schedule_paused: why the schedule stopped
}
export type Home = { attention: HomeWarning[]; favorites: HomeItem[]; recent: HomeItem[]; runs: RunListItem[] }
export type TeamHome = {
  scope: "company" | "areas"; areas: string[] // names of led areas when scope = "areas"
  usage: { person_id: number; name: string; runs_7d: number; opens_7d: number }[]
  never_used: { person_id: number; name: string }[]
  creating: { kind: "app" | "artifact"; id: number; name: string; person_name: string; event: "created" | "new_version"; version: number; at: string }[]
  pending: null | {
    invitations: { id: number; email: string; created_at: string; expired: boolean }[]
    requests: { id: number; name: string; email: string; created_at: string }[]
    without_area: { id: number; name: string }[]
  }
}
export type ArtifactVersion = {
  number: number; kind: "link" | "file"; url: string; file_name: string; size: number; note: string
  author_name: string; restored_from: number | null; created_at: string
  approved?: boolean // false = waits for approval; only who cares for it sees such versions (ADR 046)
  embeddable?: boolean // a link whose site lets the Ziv show it inside the page
}
export type ArtifactDetail = ArtifactSummary & {
  owner_id: number; backup_id: number | null; backup_name: string; origin: string
  can: Can; versions: ArtifactVersion[]; current: number
}
/** A way Claude reaches the Ziv as this person: claude.ai (OAuth) or a Claude Code code. */
export type McpConnection = { id: number; kind: "oauth" | "code"; name: string; created_at: string; last_used_at: string | null; expires_at?: string | null }
export type McpCode = { id: number; name: string; code: string; command: string }
export type OAuthRequest = { client_name: string; redirect_host: string }

export type ArtifactInput = {
  name: string; summary: string; tags: string[]; area_id: number; kind: "link" | "file"
  url?: string; file_name?: string; content_base64?: string; note?: string; confirm_secrets?: boolean
}

export type SkillSummary = {
  id: number; name: string; description: string; tags: string[]; area_id: number; area: string; owner_name: string
  restricted: boolean; version: number; has_script: boolean; users_30d: number; updated_at: string
}
export type SkillVersion = {
  number: number; size: number; file_count: number; has_script: boolean; note: string
  author_name: string; restored_from: number | null; created_at: string
}
export type SkillDetail = SkillSummary & {
  owner_id: number; backup_id: number | null; backup_name: string; origin: string; can: Can
  versions: SkillVersion[]; current: number; files: { path: string; size: number }[]; skill_md: string
  open_request: { by_name: string; at: string } | null; leaders: string[]
}
export type SkillFile = { path: string; content: string }
/** One version of a skill: a zip in base64, or the files themselves (ADR 052). */
export type SkillInput = { zip_base64?: string; files?: SkillFile[]; note?: string; confirm_secrets?: boolean }
export type SkillOpenRequest = { id: number; name: string; area: string; requested_by: string; at: string }

export class ApiError extends Error {
  status: number
  body?: unknown
  constructor(status: number, message: string, body?: unknown) {
    super(message)
    this.status = status
    this.body = body
  }
}

// The browser's own errors ("Failed to fetch") are English and say nothing; these say what to do.
export const OFFLINE = "Não consegui falar com o Ziv. Confira se esta página ainda está aberta no endereço certo e tente novamente."
const DOWN = "O Ziv não respondeu. Espere um pouco e tente de novo."

export const workspaceBasePath = (pathname = window.location.pathname) =>
  pathname.match(/^\/w\/[a-z0-9-]+(?=\/|$)/)?.[0] ?? ""
export const workspaceUrl = (path: string) => `${workspaceBasePath()}${path.startsWith("/") ? path : `/${path}`}`

async function requestAt<T>(method: string, url: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch(url, {
      method,
      credentials: "same-origin",
      headers: body !== undefined ? { "Content-Type": "application/json" } : undefined,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    })
  } catch {
    throw new ApiError(0, OFFLINE)
  }
  if (res.status === 204) return undefined as T
  const text = await res.text().catch(() => "")
  if (res.ok && text === "") return undefined as T
  const data = (() => { try { return text ? JSON.parse(text) : {} } catch { return {} } })()
  if (!res.ok) throw new ApiError(res.status, data?.error || (res.status >= 500 ? DOWN : "Algo deu errado. Tente de novo; se continuar, avise quem administra o Ziv."), data)
  return data as T
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  return requestAt<T>(method, workspaceUrl(path), body)
}

export type CredentialMeta = {
  id: string; app_id: number; environment: "development" | "staging" | "production"
  role_id: number; revision: number; revoked: boolean; updated_at: string
}
export type CredentialInput = {
  app_id: number; environment: CredentialMeta["environment"]; role_id: number; endpoint: string; value: string
}
export type CredentialEvent = {
  id: number; credential_id: string; actor_id: number; revision: number; action: string; created_at: string
}

export type ExternalLink = {
  id: number
  url: string
  kind: "open" | "email"
  recipient: string
  content: "latest" | "version"
  version_number: number
  created_by_name: string
  created_at: string
  expires_at: string
  status: "ativo" | "vencido" | "cancelado" | "fechado"
  opens: number
  last_opened_at: string | null
  artifact_id: number
  artifact_name?: string
}
export type ArtifactLinks = { email_available: boolean; can_share: boolean; links: ExternalLink[] }
export type ExternalLinkInput = { kind: "open" | "email"; email: string; content: "latest" | "version"; version: number; expires_days: number }

export const api = {
  credentials: () => request<{ available: boolean; credentials: CredentialMeta[] }>("GET", "/api/security/credentials"),
  createCredential: (b: CredentialInput) => request<CredentialMeta>("POST", "/api/security/credentials", b),
  replaceCredential: (id: string, b: CredentialInput) => request<CredentialMeta>("PUT", `/api/security/credentials/${id}`, b),
  revokeCredential: (id: string) => request<{ revoked: true }>("DELETE", `/api/security/credentials/${id}`),
  rewrapCredentials: () => request<{ rewrapped: number }>("POST", "/api/security/credentials/rewrap"),
  credentialAudit: () => request<CredentialEvent[]>("GET", "/api/security/credentials/audit"),
  checkCredential: (c: CredentialMeta) => request<{ upstream_status: number; credential_revision: number }>("POST", `/api/apps/${c.app_id}/credentials/${c.id}/check`, { environment: c.environment }),
  workspace: () => request<Workspace>("GET", "/api/workspace"),
  mcpConnections: () => request<McpConnection[]>("GET", "/api/mcp/connections"),
  createMcpCode: (name: string) => request<McpCode>("POST", "/api/mcp/codes", { name }),
  revokeMcpConnection: (id: number) => request<void>("DELETE", `/api/mcp/connections/${id}`),
  oauthRequest: (id: string) => request<OAuthRequest>("GET", `/api/oauth/requests/${encodeURIComponent(id)}`),
  approveOauth: (id: string) => request<{ redirect: string }>("POST", `/api/oauth/requests/${encodeURIComponent(id)}/approve`),
  denyOauth: (id: string) => request<{ redirect: string }>("POST", `/api/oauth/requests/${encodeURIComponent(id)}/deny`),
  entryCompany: () => request<EntryCompany>("GET", "/api/entry/company"),
  findLogins: (b: { email: string; password: string }) =>
    requestAt<{ companies: { slug: string; name: string; url: string }[] }>("POST", "/api/entry/login", b),
  createEntryCompany: (b: { company_name: string; name: string; email: string; password: string; start?: "strict" | "open" }) =>
    requestAt<EntryCompanyCreated>("POST", "/api/entry/companies", b),
  requestCompanyAccess: (b: { name: string; email: string }) =>
    request<{ message: string }>("POST", "/api/entry/requests", b),
  previewInvitation: (token: string) =>
    request<EntryInvitationPreview>("POST", "/api/entry/invitations/preview", { token }),
  acceptInvitation: (b: { token: string; name: string; password: string }) =>
    request<{ url: string }>("POST", "/api/entry/invitations/accept", b),
  membership: () => request<Membership>("GET", "/api/membership"),
  createMembershipInvitation: (b: { email: string; role_id: number; area_ids?: number[] }) =>
    request<{ url: string }>("POST", "/api/membership/invitations", b),
  revokeMembershipInvitation: (id: number) =>
    request<{ ok: true }>("POST", `/api/membership/invitations/${id}/revoke`),
  /** A request made with Microsoft/Google creates the person right away ({created}); others make an invitation ({url}). */
  approveMembershipRequest: (id: number, role_id: number, area_ids?: number[]) =>
    request<{ url?: string; created?: boolean; id?: number }>("POST", `/api/membership/requests/${id}/approve`, area_ids ? { role_id, area_ids } : { role_id }),
  rejectMembershipRequest: (id: number) =>
    request<{ ok: true }>("POST", `/api/membership/requests/${id}/reject`, {}),
  createWorkspace: (b: { name: string; slug: string; password: string }) =>
    request<WorkspaceCreated>("POST", "/api/workspaces", b),
  security: () => request<SecurityInfo>("GET", "/api/security"),
  adminOverview: () => request<AdminOverview>("GET", "/api/admin/overview"),
  /** Only in the principal company (404 elsewhere). */
  adminCompanies: () => request<CompanyShared[]>("GET", "/api/admin/companies"),
  setCompanyShared: (slug: string, on: boolean) => request<CompanyShared>("PUT", `/api/admin/companies/${encodeURIComponent(slug)}/shared`, { on }),
  setAppControl: (id: number, b: { approved: boolean; suspended: boolean }) => request<AppControl>("PUT", `/api/apps/${id}/control`, b),
  saveSecuritySettings: (b: SecuritySettings) => request<SecuritySettings>("PUT", "/api/security/settings", b),
  saveSecurityApp: (id: number, b: { classification: "internal" | "confidential" | "restricted"; purpose: string; external_domains: string[]; approved: boolean; suspended: boolean }) =>
    request<SecurityApp>("PUT", `/api/security/apps/${id}`, b),
  securityAudit: () => request<AuditInfo>("GET", "/api/security/audit"),
  securityExport: () => request<unknown>("GET", "/api/security/export"),
  purgeRuns: () => request<{ deleted_runs: number }>("POST", "/api/security/purge", { confirm: true }),
  status: () => request<AuthStatus>("GET", "/api/auth/status"),
  onboarding: () => request<Onboarding>("GET", "/api/onboarding"),
  onboardingAt: (basePath: string) => requestAt<Onboarding>("GET", `${basePath}/api/onboarding`),
  saveCompanyName: (company_name: string) => request<Onboarding>("PUT", "/api/onboarding", { company_name }),
  setup: (b: { name: string; email: string; password: string; setup_code?: string }) => request<Person>("POST", "/api/auth/setup", b),
  login: (b: { email: string; password: string }) => request<Person | LoginCodeStep>("POST", "/api/auth/login", b),
  // Signs in to a company other than the current page's (e.g. right after creating it).
  loginAt: (basePath: string, b: { email: string; password: string }) =>
    requestAt<Person | LoginCodeStep>("POST", `${basePath}/api/auth/login`, b),
  /** basePath: the company that asked for the number (the main entry signs in to another company). */
  confirmLoginCode: (b: { challenge: string; code: string }, basePath = workspaceBasePath()) =>
    requestAt<Person>("POST", `${basePath}/api/auth/login/code`, b),
  resendLoginCode: (challenge: string, basePath = workspaceBasePath()) =>
    requestAt<void>("POST", `${basePath}/api/auth/login/code/resend`, { challenge }),
  /** entry: the main entry, one e-mail with a link for each company; company: only this company. */
  forgotPassword: (email: string, scope: "entry" | "company") =>
    scope === "entry"
      ? requestAt<{ message: string }>("POST", "/api/entry/password/forgot", { email })
      : request<{ message: string }>("POST", "/api/auth/password/forgot", { email }),
  resetPassword: (b: { token: string; password: string }) => request<Person>("POST", "/api/auth/password/reset", b),
  changePassword: (b: { current: string; password: string }) => request<void>("POST", "/api/me/password", b),
  mySessions: () => request<Device[]>("GET", "/api/me/sessions"),
  endMySession: (id: number) => request<void>("DELETE", `/api/me/sessions/${id}`),
  endOtherSessions: () => request<void>("POST", "/api/me/sessions/others/end"),
  endPersonSessions: (id: number) => request<void>("POST", `/api/people/${id}/sessions/end`),
  releaseSSO: (id: number) => request<void>("POST", `/api/people/${id}/sso/release`),
  ssoSettings: () => request<SsoSettings>("GET", "/api/security/sso"),
  /** Answers the provider address: the manager signs in there to prove the domain. */
  linkSSO: (domain: string, provider: string) => request<{ url: string }>("POST", "/api/security/sso/link", { domain, provider }),
  setSSORequired: (domain: string, required: boolean) => request<void>("PUT", `/api/security/sso/domains/${encodeURIComponent(domain)}`, { required }),
  unlinkSSO: (domain: string) => request<void>("DELETE", `/api/security/sso/domains/${encodeURIComponent(domain)}`),
  accessReview: () => request<AccessReview>("GET", "/api/access-review"),
  startAccessReview: () => request<{ id: number; started_at: string }>("POST", "/api/access-review"),
  decideAccessReview: (reviewId: number, personId: number, decision: "keep" | "remove") =>
    request<{ id: number; decision: string }>("PUT", `/api/access-review/${reviewId}/people/${personId}`, { decision }),
  finishAccessReview: (reviewId: number) => request<{ id: number; finished: boolean }>("POST", `/api/access-review/${reviewId}/finish`),
  logout: () => request<void>("POST", "/api/auth/logout"),
  // all = also the disabled people (the team page shows them with Reativar).
  people: (all = false) => request<PersonRow[]>("GET", all ? "/api/people?todas=1" : "/api/people"),
  createPerson: (b: { name: string; email: string; password: string; role_id: number }) => request<PersonRow>("POST", "/api/people", b),
  scan: (path: string, mode: "batch" | "single") => request<ScanResult>("POST", "/api/scan", { path, mode }),
  apps: () => request<AppSummary[]>("GET", "/api/apps"),
  app: (id: number | string) => request<AppDetail>("GET", `/api/apps/${id}`),
  archivedApps: () => request<ArchivedApp[]>("GET", "/api/apps/archived"),
  archiveApp: (id: number) => request<ArchivedApp>("POST", `/api/apps/${id}/archive`),
  unarchiveApp: (id: number) => request<{ id: number; name: string }>("POST", `/api/apps/${id}/unarchive`),
  saveApp: (b: { folder_path: string; owner_id: number; backup_id: number | null; manifest: Manifest }) =>
    request<AppDetail>("POST", "/api/apps", b),
  importScript: (b: { manifest: Manifest; files: Record<string, { name: string; content_base64: string }>; confirm_secrets?: boolean }) =>
    request<{ id: number }>("POST", "/api/scripts/import", b),
  updateApp: (id: number, b: { owner_id: number; backup_id: number | null; manifest: Manifest; updated_at: string }) =>
    request<AppDetail>("PUT", `/api/apps/${id}`, b),
  setPersonRole: (id: number, role_id: number) => request<PersonRow>("PUT", `/api/people/${id}`, { role_id }),
  disablePerson: (id: number) => request<{ id: number; disabled: boolean }>("POST", `/api/people/${id}/disable`),
  enablePerson: (id: number) => request<{ id: number; disabled: boolean }>("POST", `/api/people/${id}/enable`),
  roles: () => request<RoleInfo[]>("GET", "/api/roles"),
  createRole: (b: { name: string; permissions: string[] }) => request<RoleInfo>("POST", "/api/roles", b),
  updateRole: (id: number, b: { name: string; permissions: string[] }) => request<RoleInfo>("PUT", `/api/roles/${id}`, b),
  deleteRole: (id: number) => request<void>("DELETE", `/api/roles/${id}`),
  areas: () => request<Area[]>("GET", "/api/areas"),
  createArea: (name: string) => request<Area>("POST", "/api/areas", { name }),
  renameArea: (id: number, name: string) => request<Area>("PUT", `/api/areas/${id}`, { name }),
  deleteArea: (id: number) => request<void>("DELETE", `/api/areas/${id}`),
  setAreaLeaders: (id: number, person_ids: number[]) => request<void>("PUT", `/api/areas/${id}/leaders`, { person_ids }),
  setAreaMembers: (id: number, person_ids: number[]) => request<void>("PUT", `/api/areas/${id}/members`, { person_ids }),
  appAccess: (id: number) => request<AppAccess>("GET", `/api/apps/${id}/access`),
  setAppAccess: (id: number, b: { restricted: boolean; area_ids: number[]; person_ids: number[] }) =>
    request<AppAccess>("PUT", `/api/apps/${id}/access`, b),
  setGrants: (id: number, b: { person_id: number; permissions: string[]; whole_area: boolean }) =>
    request<AppAccess>("PUT", `/api/apps/${id}/grants`, b),
  home: () => request<Home>("GET", "/api/home"),
  appGovernance: (id: number) => request<ItemGovernance>("GET", `/api/apps/${id}/governance`),
  artifactGovernance: (id: number) => request<ItemGovernance>("GET", `/api/artifacts/${id}/governance`),
  setAppRule: (id: number, rule: VersionRule | null) => request<ItemGovernance>("PUT", `/api/apps/${id}/governance/rule`, { rule }),
  setArtifactRule: (id: number, rule: VersionRule | null) => request<ItemGovernance>("PUT", `/api/artifacts/${id}/governance/rule`, { rule }),
  appSites: (id: number) => request<AppSitesPage>("GET", `/api/apps/${id}/sites`),
  allowAppSite: (id: number, host: string) => request<{ host: string }>("POST", `/api/apps/${id}/sites/allow`, { host }),
  sites: () => request<SitesInfo>("GET", "/api/governance/sites"),
  saveSitesSettings: (b: SitesSettings) => request<SitesSettings>("PUT", "/api/governance/sites/settings", b),
  forbidSite: (host: string, note: string) => request<{ host: string }>("POST", "/api/governance/sites/forbidden", { host, note }),
  unforbidSite: (host: string) => request<{ host: string }>("DELETE", `/api/governance/sites/forbidden/${encodeURIComponent(host)}`),
  governanceSettings: () => request<GovernanceSettings>("GET", "/api/governance/settings"),
  saveGovernanceSettings: (b: GovernanceSettings) => request<GovernanceSettings>("PUT", "/api/governance/settings", b),
  governanceHistory: (item?: string) => request<GovernanceEntry[]>("GET", `/api/governance/history${item ? `?item=${encodeURIComponent(item)}` : ""}`),
  companyMCP: () => request<CompanyMCP[]>("GET", "/api/admin/mcp-connections"),
  revokeCompanyMCP: (id: number) => request<void>("DELETE", `/api/admin/mcp-connections/${id}`),
  approvals: () => request<ApprovalRequest[]>("GET", "/api/approvals"),
  approvalsCount: () => request<{ count: number }>("GET", "/api/approvals/count"),
  approveRequest: (id: number, audience?: ApprovalAudience) => request<{ status: string; waiting: string }>("POST", `/api/approvals/${id}/approve`, audience ? { audience } : {}),
  rejectRequest: (id: number, reason: string) => request<{ status: string }>("POST", `/api/approvals/${id}/reject`, { reason }),
  notices: () => request<Notice[]>("GET", "/api/notices"),
  readNotice: (id: number) => request<void>("POST", `/api/notices/${id}/read`),
  testPlan: {
    get: (id: number | string) => request<TestPlan>("GET", `/api/apps/${id}/test-plan`),
    confirm: (id: number | string, fingerprint: string, computerId: number) =>
      request<TestPlan>("POST", `/api/apps/${id}/test-plan/confirm`, { fingerprint, computer_id: computerId }),
    setComputer: (id: number | string, computerId: number) =>
      request<TestPlan>("PUT", `/api/apps/${id}/test-plan/computer`, { computer_id: computerId }),
  },
  homeTeam: () => request<TeamHome>("GET", "/api/home/team"),
  setFavorite: (kind: "app" | "artifact", id: number, on: boolean) =>
    request<void>(on ? "PUT" : "DELETE", `/api/favorites/${kind}/${id}`),
  artifacts: () => request<ArtifactSummary[]>("GET", "/api/artifacts"),
  skills: () => request<SkillSummary[]>("GET", "/api/skills"),
  skill: (id: number) => request<SkillDetail>("GET", `/api/skills/${id}`),
  createSkill: (b: SkillInput & { area_id: number; tags: string[] }) => request<SkillDetail>("POST", "/api/skills", b),
  skillVersion: (id: number, b: SkillInput) => request<SkillDetail>("POST", `/api/skills/${id}/versions`, b),
  restoreSkill: (id: number, n: number) => request<SkillDetail>("POST", `/api/skills/${id}/versions/${n}/restore`),
  deleteSkill: (id: number) => request<void>("DELETE", `/api/skills/${id}`),
  skillFile: (id: number, path: string) => request<SkillFile>("GET", `/api/skills/${id}/files?path=${encodeURIComponent(path)}`),
  requestSkillOpen: (id: number) => request<SkillDetail>("POST", `/api/skills/${id}/open-request`),
  cancelSkillOpen: (id: number) => request<SkillDetail>("DELETE", `/api/skills/${id}/open-request`),
  skillOpenRequests: () => request<SkillOpenRequest[]>("GET", "/api/skills/open-requests"),
  setSkillAccess: (id: number, b: { restricted: boolean; area_ids: number[]; person_ids: number[] }) =>
    request<AppAccess>("PUT", `/api/skills/${id}/access`, b),
  artifact: (id: number) => request<ArtifactDetail>("GET", `/api/artifacts/${id}`),
  createArtifact: (b: ArtifactInput) => request<ArtifactDetail>("POST", "/api/artifacts", b),
  // name, summary and tags are always sent (they are replaced); owner_id,
  // backup_id (0 = no backup) and area_id only when they change.
  updateArtifact: (id: number, b: { name: string; summary: string; tags: string[]; owner_id?: number; backup_id?: number; area_id?: number }) =>
    request<ArtifactDetail>("PUT", `/api/artifacts/${id}`, b),
  artifactVersion: (id: number, b: Omit<ArtifactInput, "name" | "summary" | "tags" | "area_id">) =>
    request<ArtifactDetail>("POST", `/api/artifacts/${id}/versions`, b),
  restoreArtifact: (id: number, n: number) => request<ArtifactDetail>("POST", `/api/artifacts/${id}/versions/${n}/restore`),
  deleteArtifact: (id: number) => request<void>("DELETE", `/api/artifacts/${id}`),
  artifactLinks: (id: number) => request<ArtifactLinks>("GET", `/api/artifacts/${id}/links`),
  createArtifactLink: (id: number, b: ExternalLinkInput) => request<ExternalLink>("POST", `/api/artifacts/${id}/links`, b),
  cancelLink: (id: number) => request<void>("POST", `/api/links/${id}/cancel`),
  companyLinks: () => request<{ links: ExternalLink[] }>("GET", "/api/links"),
  artifactAccess: (id: number) => request<AppAccess>("GET", `/api/artifacts/${id}/access`),
  setArtifactAccess: (id: number, b: { restricted: boolean; area_ids: number[]; person_ids: number[] }) =>
    request<AppAccess>("PUT", `/api/artifacts/${id}/access`, b),
  setArtifactGrants: (id: number, b: { person_id: number; permissions: string[]; whole_area: boolean }) =>
    request<AppAccess>("PUT", `/api/artifacts/${id}/grants`, b),
  computers: () => request<ComputersInfo>("GET", "/api/computers/me"),
  disconnect: (id: number) => request<void>("DELETE", `/api/computers/${id}`),
  pairing: (code: string) => request<Pairing>("GET", `/api/pairings/${encodeURIComponent(code)}`),
  approvePairing: (code: string) => request<void>("POST", `/api/pairings/${encodeURIComponent(code)}/approve`),
  chooseFolder: (initial: string) => request<{ folder: string; canceled: boolean }>("POST", "/api/choose-folder", { initial }),
  startRun: (
    appId: number,
    output_folder: string,
    remember?: boolean,
    inputs?: Record<string, string | string[]>,
    files?: Record<string, { name: string; content_base64: string }>,
  ) => {
    const body: { output_folder: string; remember?: boolean; inputs?: Record<string, string | string[]>; files?: Record<string, { name: string; content_base64: string }> } = { output_folder }
    if (remember !== undefined) body.remember = remember
    if (inputs && Object.keys(inputs).length) body.inputs = inputs
    if (files && Object.keys(files).length) body.files = files
    return request<ActiveRun>("POST", `/api/apps/${appId}/runs`, body)
  },
  checkApp: (id: number | string) => request<AppCheck>("POST", `/api/apps/${id}/check`),
  activeRuns: () => request<ActiveRun[]>("GET", "/api/runs/active"),
  dismissRun: (id: number) => request<void>("POST", `/api/runs/${id}/dismiss`),
  stopRun: (id: number) => request<void>("POST", `/api/runs/${id}/stop`),
  runs: (scope: "mine" | "all", before?: number) =>
    request<RunList>("GET", `/api/runs?scope=${scope}${before ? `&before=${before}` : ""}`),
  skillRunFolder: (id: number) => request<{ folder: string }>("GET", `/api/skills/${id}/run-folder`),
  startSkillRun: (id: number, b: { folder: string; extra: string }) => request<SkillRun>("POST", `/api/skills/${id}/runs`, b),
  skillRun: (id: number | string) => request<SkillRun>("GET", `/api/skill-runs/${id}`),
  skillRuns: (id: number, before?: number) => request<RunList>("GET", `/api/skills/${id}/runs${before ? `?before=${before}` : ""}`),
  appRuns: (appId: number | string) => request<RunSummary[]>("GET", `/api/apps/${appId}/runs`),
  appSchedules: (appId: number | string) => request<Schedule[]>("GET", `/api/apps/${appId}/schedules`),
  mySchedules: () => request<Schedule[]>("GET", "/api/me/schedules"),
  createSchedule: (appId: number | string, form: ScheduleForm) => request<Schedule>("POST", `/api/apps/${appId}/schedules`, form),
  updateSchedule: (id: number, form: ScheduleForm) => request<Schedule>("PUT", `/api/schedules/${id}`, form),
  pauseSchedule: (id: number) => request<Schedule>("POST", `/api/schedules/${id}/pause`),
  resumeSchedule: (id: number) => request<Schedule>("POST", `/api/schedules/${id}/resume`),
  deleteSchedule: (id: number) => request<void>("DELETE", `/api/schedules/${id}`),
  history: (appId: number | string, filter: HistoryFilter, before?: string) =>
    request<History>("GET", `/api/apps/${appId}/history?type=${filter}${before ? `&before=${encodeURIComponent(before)}` : ""}`),
  version: (appId: number | string, n: number | string) => request<VersionInfo>("GET", `/api/apps/${appId}/versions/${n}`),
  versionChanges: (appId: number | string, n: number | string) =>
    request<{ version: VersionInfo; files: FileChange[] }>("GET", `/api/apps/${appId}/versions/${n}/changes`),
  versionFiles: (appId: number | string, n: number | string) => request<VersionFile[]>("GET", `/api/apps/${appId}/versions/${n}/files`),
  versionContent: (appId: number | string, n: number | string, path: string) =>
    request<{ path: string; text: string }>("GET", `/api/apps/${appId}/versions/${n}/content?path=${encodeURIComponent(path)}`),
  describeVersion: (appId: number, n: number, b: { description: string; author_id: number | null }) =>
    request<VersionInfo>("PATCH", `/api/apps/${appId}/versions/${n}`, b),
  restorePreview: (appId: number, n: number) => request<{ plan: RestorePlan; current: number }>("GET", `/api/apps/${appId}/versions/${n}/restore-preview`),
  restore: (appId: number, n: number) => request<RestoreResult>("POST", `/api/apps/${appId}/versions/${n}/restore`),
  run: (id: number | string) => request<Run>("GET", `/api/runs/${id}`),
  settings: {
    list: (id: number) => request<SettingsList>("GET", `/api/apps/${id}/settings`),
    set: (id: number, name: string, value: string) => request<{ ok: boolean; needs_restart?: boolean }>("PUT", `/api/apps/${id}/settings/${encodeURIComponent(name)}`, { value }),
    remove: (id: number, name: string) => request<{ ok: boolean; needs_restart?: boolean }>("DELETE", `/api/apps/${id}/settings/${encodeURIComponent(name)}`),
    makeSecret: (id: number, name: string) => request<{ ok: boolean; needs_restart?: boolean }>("POST", `/api/apps/${id}/settings/${encodeURIComponent(name)}/secret`),
  },
  /** The text of one file of a run (the console log), brought from the computer where it ran. */
  runFileText: async (runId: number, fileId: number): Promise<string> => {
    let res: Response
    try {
      res = await fetch(fileUrl(runId, fileId), { credentials: "same-origin" })
    } catch {
      throw new ApiError(0, OFFLINE)
    }
    const text = await res.text().catch(() => "")
    if (!res.ok) {
      const data = (() => { try { return JSON.parse(text) } catch { return {} } })()
      throw new ApiError(res.status, data?.error || (res.status >= 500 ? DOWN : "Não consegui trazer o registro."), data)
    }
    return text
  },
  keys: {
    set: (id: number, name: string, value: string) => request<{ ok: boolean; needs_restart?: boolean }>("PUT", `/api/apps/${id}/keys/${encodeURIComponent(name)}`, { value }),
    remove: (id: number, name: string) => request<{ ok: boolean; needs_restart?: boolean }>("DELETE", `/api/apps/${id}/keys/${encodeURIComponent(name)}`),
    reveal: (id: number, name: string) => request<{ value: string }>("POST", `/api/apps/${id}/keys/${encodeURIComponent(name)}/reveal`),
  },
  shared: {
    get: (id: number) => request<SharedInfo>("GET", `/api/apps/${id}/shared`),
    check: (id: number) => request<Readiness>("GET", `/api/apps/${id}/shared/check`),
    save: (id: number, s: SharedSettings) => request<AppDetail>("PUT", `/api/apps/${id}/shared`, s),
    test: (id: number) => request<Deployment>("POST", `/api/apps/${id}/shared/test`),
    publish: (id: number) => request<Deployment>("POST", `/api/apps/${id}/shared/publish`),
    deployment: (id: number, dep: number) => request<Deployment>("GET", `/api/apps/${id}/shared/deployments/${dep}`),
    rollback: (id: number, withData: boolean) => request<object>("POST", `/api/apps/${id}/shared/rollback`, { with_data: withData }),
    stop: (id: number) => request<object>("POST", `/api/apps/${id}/shared/stop`),
    start: (id: number) => request<object>("POST", `/api/apps/${id}/shared/start`),
    unshare: (id: number) => request<object>("POST", `/api/apps/${id}/shared/unshare`),
    logs: (id: number) => request<{ text: string }>("GET", `/api/apps/${id}/shared/logs`),
    usage: (id: number) => request<UsagePoint[]>("GET", `/api/apps/${id}/shared/usage`),
    backups: (id: number) => request<SharedBackup[]>("GET", `/api/apps/${id}/shared/backups`),
    backup: (id: number) => request<SharedBackup>("POST", `/api/apps/${id}/shared/backups`),
    restore: (id: number, bid: number) => request<object>("POST", `/api/apps/${id}/shared/backups/${bid}/restore`),
  },
  server: {
    get: () => request<ServerInfo>("GET", "/api/server"),
    setCost: (cents: number) => request<object>("PUT", "/api/server/cost", { monthly_cost_cents: cents }),
    setApp: (id: number, l: { memory_mb: number; cpus: number; always_on: boolean; idle_minutes: number }) =>
      request<{ needs_restart: boolean }>("PUT", `/api/server/apps/${id}`, l),
    stop: (id: number) => request<object>("POST", `/api/server/apps/${id}/stop`),
    start: (id: number) => request<object>("POST", `/api/server/apps/${id}/start`),
  },
}

export const accessReviewExportUrl = (reviewId: number) => workspaceUrl(`/api/access-review/${reviewId}/export`)
export const AGENT_DOWNLOAD_URL = workspaceUrl("/api/agent/download")
export const fileUrl = (runId: number, fileId: number) => workspaceUrl(`/api/runs/${runId}/files/${fileId}`)
export const skillRunFileUrl = (runId: number, fileId: number) => workspaceUrl(`/api/skill-runs/${runId}/files/${fileId}`)
export const groupZipUrl = (runId: number, index: number) => workspaceUrl(`/api/runs/${runId}/groups/${index}/zip`)
export const runDownloadUrl = (runId: number) => workspaceUrl(`/api/runs/${runId}/download`)
export const selectedUrl = (runId: number, fileIds: number[]) => workspaceUrl(`/api/runs/${runId}/selected?files=${fileIds.join(",")}`)
export const backupDownloadUrl = (id: number, bid: number) => workspaceUrl(`/api/apps/${id}/shared/backups/${bid}/download`)
export const openSharedUrl = (slug: string, test = false) =>
  workspaceUrl(`/api/shared/authorize?app=${encodeURIComponent(slug)}${test ? "&teste=1" : ""}&volta=%2F`)
export const artifactContentUrl = (id: number, v?: number, download = false) => {
  const q = [v ? `v=${v}` : "", download ? "download=1" : ""].filter(Boolean).join("&")
  return workspaceUrl(`/api/artifacts/${id}/content${q ? `?${q}` : ""}`)
}
