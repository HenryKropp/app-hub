// Package agentproto holds the messages exchanged between the Hub and the
// Agent do Ziv running on people's Windows computers.
package agentproto

import (
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/HenryKropp/app-hub/backend/internal/egress"
	"github.com/HenryKropp/app-hub/backend/internal/manifest"
)

// Version is the agent version this Hub expects.
const Version = "0.7.0"

// Job kinds.
const (
	KindRun          = "run"
	KindChooseFolder = "choose_folder"
	KindSendFile     = "send_file"
	KindUpdate       = "update"
	KindStop         = "stop"
	// KindTest runs a draft in test mode (0.4.0+).
	KindTest = "test"
	// KindClaude opens Claude Code on the person's PC with a skill (0.7.0+).
	KindClaude = "claude"
)

// Result events.
const (
	EventStarted  = "started"  // run: app is about to open
	EventFinished = "finished" // run: window closed, files listed
	EventFailed   = "failed"   // any job: could not do it
	EventMissing  = "missing"  // send_file: file no longer in the folder
	EventDone     = "done"     // choose_folder: answered (folder or canceled); stop: app closed
)

// Job is what GET /api/agent/next returns.
type Job struct {
	ID      int64           `json:"id"`
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
}

// RunPayload opens AppFolder\Exe with OutputFolder as the place results go.
// Paths are Windows paths ("C:\...").
type RunPayload struct {
	RunID        int64          `json:"run_id"`
	AppFolder    string         `json:"app_folder"`
	Exe          string         `json:"exe"`
	OutputFolder string         `json:"output_folder"`
	Script       *ScriptPayload `json:"script,omitempty"`
	// Web starts a screen app on this computer and opens the browser (0.3.5+).
	Web *WebPayload `json:"web,omitempty"`
	// AppName names the app when another run needs this folder (0.3.2+).
	AppName string `json:"app_name,omitempty"`
	// Keys: the app has a vault; fetch the values once from
	// GET /api/agent/jobs/{id}/keys and give them only to the app: the script (0.3.4+) or the program it opens (0.3.5+).
	Keys bool `json:"keys,omitempty"`
	// KeyValues holds the fetched keys in the Agente's memory only. Never
	// serialized, logged or written to disk.
	KeyValues map[string]string `json:"-"`
	// ForbiddenSites: the company's forbidden sites. The Agente runs the app
	// through a local proxy that refuses them and notes every site (ADR 051).
	ForbiddenSites []string `json:"forbidden_sites,omitempty"`
	// SiteEnv points the app (not the library installs) at that proxy.
	// Built on the PC, never serialized.
	SiteEnv []string `json:"-"`
}

type ScriptPayload struct {
	Sources  map[string]manifest.InputFile `json:"sources,omitempty"`
	Manifest manifest.Manifest             `json:"manifest"`
	Inputs   map[string][]string           `json:"inputs,omitempty"`
	Files    map[string]manifest.InputFile `json:"files,omitempty"`
}

// WebPayload starts a screen app on the computer. The Hub works out how to
// start it (the same recipe as the 24h version) and sends the code it keeps.
type WebPayload struct {
	AppID int64 `json:"app_id"`
	// Runtime is "python" or "node". Args follow the Python interpreter
	// ("-m", "streamlit", …) or npm ("start"); "{PORT}" becomes the port.
	Runtime string   `json:"runtime"`
	Args    []string `json:"args"`
	// DepsFile is the app's requirements.txt; Requirements are the libraries
	// to install besides it (detected imports or the local web server).
	DepsFile     string                        `json:"deps_file,omitempty"`
	Requirements []string                      `json:"requirements,omitempty"`
	Sources      map[string]manifest.InputFile `json:"sources"`
}

// PortPlaceholder in WebPayload.Args is replaced by the port the app gets.
const PortPlaceholder = "{PORT}"

// StopPayload closes the app opened for RunID, with everything it opened.
type StopPayload struct {
	RunID int64 `json:"run_id"`
}

// TestPayload runs a draft's script in test mode: ZIV_TESTE=1 and its own
// folder under the Agente's state folder, never the official output folder.
type TestPayload struct {
	DraftID    int64         `json:"draft_id"`
	AppID      int64         `json:"app_id"`
	AppName    string        `json:"app_name"`
	Script     ScriptPayload `json:"script"`
	Keys       bool          `json:"keys,omitempty"`
	TimeoutMin int           `json:"timeout_min"`
	// KeyValues: memory only, like RunPayload.KeyValues.
	KeyValues      map[string]string `json:"-"`
	ForbiddenSites []string          `json:"forbidden_sites,omitempty"`
}

// ClaudePayload opens Claude Code in Folder with the skill copied to
// .claude/skills/ziv-<Slug>/. Files maps relative path to text.
type ClaudePayload struct {
	SkillRunID int64             `json:"skill_run_id"`
	Slug       string            `json:"slug"`
	Files      map[string]string `json:"files"`
	Folder     string            `json:"folder"`
	Extra      string            `json:"extra,omitempty"`
	Mode       string            `json:"mode,omitempty"`
}

// Skill run limits: what one run uploads back.
const (
	MaxSkillRunBytes = 10 << 20
	MaxSkillRunFiles = 100
	// MaxKeptOnPC files are listed one by one; the rest only counted.
	MaxKeptOnPC = 1000
	// MaxSkillRunText bytes of Request and of FinalText reach the Hub.
	MaxSkillRunText = 256 << 10
)

// CapText cuts s to at most max bytes on a character boundary, ending with
// "…" when anything was cut.
func CapText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	const more = "…"
	cut := max - len(more)
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + more
}

// CapKept keeps the first MaxKeptOnPC entries and counts the rest.
func CapKept(kept []FileEntry, more int) ([]FileEntry, int) {
	if len(kept) <= MaxKeptOnPC {
		return kept, more
	}
	return kept[:MaxKeptOnPC], more + len(kept) - MaxKeptOnPC
}

// Evidence limits: what the test sends back besides the log.
const (
	MaxEvidenceBytes = 20 << 20
	MaxEvidenceFiles = 200
)

type ChooseFolderPayload struct {
	Initial string `json:"initial"`
}

// SendFilePayload asks for one file, or several zipped, from a run's results.
// Paths are relative to the run's output folder, with forward slashes.
type SendFilePayload struct {
	RunID int64    `json:"run_id"`
	Paths []string `json:"paths"`
	Zip   bool     `json:"zip"`
}

// FileEntry is a new or changed file found after a run.
type FileEntry struct {
	Path     string    `json:"path"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Change   string    `json:"change"` // "new" or "changed"
}

// Result is posted to POST /api/agent/jobs/{id}/result.
type Result struct {
	Event      string      `json:"event"`
	Error      string      `json:"error,omitempty"`
	ExitCode   int         `json:"exit_code,omitempty"`
	AppVersion string      `json:"app_version,omitempty"`
	Files      []FileEntry `json:"files,omitempty"`
	Folder     string      `json:"folder,omitempty"`
	Canceled   bool        `json:"canceled,omitempty"`
	Stopped    bool        `json:"stopped,omitempty"` // run: closed by a stop job
	// Log is the test's console, already masked (test jobs only).
	Log string `json:"log,omitempty"`
	// Sites the app reached through the Agente's proxy, one line per site,
	// port and decision (Count connections, Start = first, End = last).
	Sites []egress.Entry `json:"sites,omitempty"`
	// SitesNote says why sites were not noted on this PC.
	SitesNote string `json:"sites_note,omitempty"`
	// Skill runs (0.7.0+): what was asked, Claude's last answer, whether the
	// conversation could not be read, and files left on the PC (over the ceiling).
	Request        string      `json:"request,omitempty"`
	FinalText      string      `json:"final_text,omitempty"`
	TextUnreadable bool        `json:"text_unreadable,omitempty"`
	KeptOnPC       []FileEntry `json:"kept_on_pc,omitempty"`
	// KeptOnPCMore counts the files left on the PC beyond MaxKeptOnPC.
	KeptOnPCMore int `json:"kept_on_pc_more,omitempty"`
}

// UpdatePayload asks the agent to replace itself with the Hub's agent binary.
type UpdatePayload struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	// Signature (base64 ed25519, SignUpdate) is checked by the Agente with
	// its built-in public key before it installs the update.
	Signature string `json:"signature"`
}

type Hello struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	CanUpdate bool   `json:"can_update,omitempty"` // 0.2.0+: understands update jobs
	CanStop   bool   `json:"can_stop,omitempty"`   // 0.3.1+: understands stop jobs
}

type PairStartRequest struct {
	ComputerName string `json:"computer_name"`
}

type PairStartResponse struct {
	Code       string `json:"code"`
	Secret     string `json:"secret"`
	ApproveURL string `json:"approve_url"`
}

type PairPollRequest struct {
	Secret string `json:"secret"`
}

// PairPollResponse.Status is "pending" or "approved" (with Token).
type PairPollResponse struct {
	Status string `json:"status"`
	Token  string `json:"token,omitempty"`
}
