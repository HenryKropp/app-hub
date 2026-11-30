package handler

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/HenryKropp/app-hub/backend/internal/bundle"
	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/governance"
	"github.com/HenryKropp/app-hub/backend/internal/manifest"
	"github.com/HenryKropp/app-hub/backend/internal/risk"
	"github.com/HenryKropp/app-hub/backend/internal/scanner"
	"github.com/HenryKropp/app-hub/backend/internal/versions"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// checkSentFiles validates code sent to the Ziv (site import, Claude upload)
// for a manifest whose Entrypoint and Runtime.DependenciesFile are final, and
// decodes it. On refusal it has answered.
func (h *Handler) checkSentFiles(w http.ResponseWriter, r *http.Request, m manifest.Manifest,
	files map[string]manifest.InputFile, confirm bool) (map[string][]byte, bool) {
	if len(files) == 0 || len(files) > 100 {
		writeError(w, http.StatusBadRequest, "Envie de 1 a 100 arquivos do script.")
		return nil, false
	}
	if _, ok := files[m.Entrypoint]; !ok {
		writeError(w, http.StatusBadRequest, "Inclua o arquivo que inicia o script.")
		return nil, false
	}
	if m.Runtime.DependenciesFile != "" {
		if _, ok := files[m.Runtime.DependenciesFile]; !ok {
			writeError(w, http.StatusBadRequest, "Inclua o arquivo de dependências escolhido.")
			return nil, false
		}
	}
	total := 0
	seen := map[string]bool{}
	decoded := map[string][]byte{}
	for name, f := range files {
		key := strings.ToLower(strings.ReplaceAll(name, `\`, "/"))
		base := strings.ToLower(filepath.Base(name))
		if bundle.IsSecretFile(base) {
			writeError(w, http.StatusBadRequest, "Não envie arquivos de credenciais (.env, .pem, .key). Retire as senhas do pacote antes de importar.")
			return nil, false
		}
		if !manifest.SafeRelative(name) || manifest.IsManifestName(base) || name == manifest.FichaName || strings.HasPrefix(base, ".apphub-") || seen[key] || strings.Contains(name, `\`) {
			writeError(w, http.StatusBadRequest, "Use nomes de arquivos relativos, sem repetições ou caminhos externos.")
			return nil, false
		}
		seen[key] = true
		data, err := base64.StdEncoding.DecodeString(f.ContentBase64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Um arquivo enviado está inválido.")
			return nil, false
		}
		total += len(data)
		if total > manifest.MaxInputBytes {
			writeError(w, http.StatusBadRequest, "Os arquivos podem somar no máximo 10 MB.")
			return nil, false
		}
		decoded[name] = data
	}
	// A site the company forbade, in the code or the ficha, stops it here.
	if h.refuseForbidden(w, r.Context(), risk.Of(m, decoded)) {
		return nil, false
	}
	// Scan every file before any filesystem or database persistence. Only where
	// each probable secret sits leaves this handler (file, line, variable name),
	// so the person can fix it; values and source text never do. Confirmation
	// never changes the executable sources.
	var found []scanner.SecretFinding
	for name, data := range decoded {
		found = append(found, scanner.FindSecrets(name, string(data))...)
	}
	secretCount := len(found)
	spots := secretSpots(found)
	if secretCount > 0 && h.workspace != nil {
		settings, err := h.securityConfig(r.Context())
		if err != nil {
			internalError(w, "script security policy", err)
			return nil, false
		}
		if settings.BlockSecrets {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "script_secrets_blocked", "error": "Possíveis senhas ou chaves no código. Retire as credenciais antes de importar; a política da empresa não permite ignorar este bloqueio.", "secret_count": secretCount, "findings": spots})
			return nil, false
		}
	}
	if secretCount > 0 && !confirm {
		writeJSON(w, http.StatusConflict, map[string]any{
			"code":         "script_secrets_confirmation_required",
			"error":        "Possíveis senhas ou chaves no código. Revise os arquivos ou confirme o envio sem alterações.",
			"secret_count": secretCount,
			"findings":     spots,
		})
		return nil, false
	}
	return decoded, true
}

// recordSentVersion scans the app's stored-code folder and records it:
// "original" when the app has no version yet, else "upload"; channel "mcp"
// when ctx is Claude's. changed is false (v is the latest) when nothing
// changed; tested is the version's test mark. The caller holds lockApp.
func (h *Handler) recordSentVersion(ctx context.Context, a sqlc.App, by int64, note string, tested pgtype.Bool) (sqlc.AppVersion, bool, error) {
	var m manifest.Manifest
	if err := json.Unmarshal(a.Manifest, &m); err != nil {
		return sqlc.AppVersion{}, false, err
	}
	folder, err := h.serverFolder(a)
	if err != nil {
		return sqlc.AppVersion{}, false, err
	}
	latest, err := h.q.LatestAppVersion(ctx, a.ID)
	hasLatest := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return sqlc.AppVersion{}, false, err
	}
	var stored versions.Snapshot
	if hasLatest {
		if err := json.Unmarshal(latest.Files, &stored); err != nil {
			return latest, false, err
		}
	}
	snap, contents, err := versions.Scan(folder, m.Outputs, stored)
	if err != nil {
		return latest, false, err
	}
	if hasLatest && versions.Same(stored, snap) {
		h.storeScan(a.ID, latest.Number, snap)
		return latest, false, nil
	}
	origin := "upload"
	if !hasLatest {
		origin = "original"
	}
	v, err := h.insertVersion(ctx, a, stored, snap, contents, origin, pgtype.Int4{}, pgtype.Int8{Int64: by, Valid: true}, false, originOf(ctx), note, tested)
	if err != nil {
		return v, false, err
	}
	h.storeScan(a.ID, v.Number, snap)
	h.governVersion(ctx, a, v, by, tested.Bool, false)
	return v, true, nil
}

const noStoredCodeMsg = "Este app foi registrado a partir de uma pasta do computador, e o Ziv não guarda o código dele. Para mandar versões pelo Claude, suba o app de novo como app novo (registrar_app sem app_id)."

// fichaUpdate holds the only ficha fields a code upload may change. Name,
// area, owner and access change only on the site.
type fichaUpdate struct {
	Summary    *string            `json:"summary"`
	Inputs     *[]manifest.Input  `json:"inputs"`
	Outputs    *[]manifest.Output `json:"outputs"`
	Entrypoint *string            `json:"entrypoint"` // scripts only; ignored for web
	Runtime    *manifest.Runtime  `json:"runtime"`    // scripts only; ignored for web
	Keys       *[]manifest.Key    `json:"keys"`       // scripts only: the vault's key names
	Teste      *manifest.Teste    `json:"teste"`      // the version's test plan (Etapa 2)
	Sites      *[]string          `json:"sites"`      // sites the app talks to (ADR 051)
}

// applyFicha returns m with f's set fields; nil fields keep m's value.
func applyFicha(m manifest.Manifest, f *fichaUpdate) manifest.Manifest {
	if f == nil {
		return m
	}
	if f.Summary != nil {
		m.Summary = strings.TrimSpace(*f.Summary)
	}
	if f.Inputs != nil {
		m.Inputs = *f.Inputs
	}
	if f.Outputs != nil {
		m.Outputs = *f.Outputs
	}
	if m.Kind != manifest.KindWeb {
		if f.Entrypoint != nil {
			m.Entrypoint = *f.Entrypoint
		}
		if f.Runtime != nil {
			m.Runtime = *f.Runtime
		}
	}
	if f.Sites != nil {
		m.Sites = *f.Sites
	}
	if f.Keys != nil { // every kind with a vault (MCP F2)
		m.Keys = *f.Keys
	}
	if f.Teste != nil {
		t := *f.Teste
		m.Teste = &t
	}
	return m
}

// sendSources stores a new version of an app whose code the Ziv keeps
// (POST /api/apps/{id}/sources), optionally with ficha changes.
func (h *Handler) sendSources(w http.ResponseWriter, r *http.Request) {
	a, me, _, can, ok := h.appFor(w, r)
	if !ok {
		return
	}
	if !can.Edit {
		writeError(w, http.StatusForbidden, "Você não pode mudar este app.")
		return
	}
	if h.refuseOffChannel(w, r) {
		return
	}
	var b struct {
		Files          map[string]manifest.InputFile `json:"files"`
		ConfirmSecrets bool                          `json:"confirm_secrets"`
		Note           string                        `json:"note"`
		Ficha          *fichaUpdate                  `json:"ficha"`
		UpdatedAt      time.Time                     `json:"updated_at"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 15<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&b) != nil || dec.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "Não consegui ler os arquivos. Envie até 10 MB, só com files, confirm_secrets, note, ficha e updated_at.")
		return
	}
	b.Note = strings.TrimSpace(b.Note)
	if utf8.RuneCountInString(b.Note) > 2000 {
		writeError(w, http.StatusBadRequest, "A nota da versão pode ter até 2.000 caracteres.")
		return
	}
	if !h.keepsCode(w, r, a) {
		return
	}
	var current manifest.Manifest
	if err := json.Unmarshal(a.Manifest, &current); err != nil {
		internalError(w, "decode manifest", err)
		return
	}
	m := current
	if b.Ficha != nil {
		// Checked again under the lock by applySources, which applies the
		// ficha over the app as it is then.
		if !b.UpdatedAt.Equal(a.UpdatedAt.Time) {
			writeError(w, http.StatusConflict, "Alguém mudou esta ficha agora há pouco. Recarregue para ver a versão nova.")
			return
		}
		var ok bool
		if m, ok = validFicha(w, current, b.Ficha); !ok {
			return
		}
	}
	decoded, ok := h.checkSentFiles(w, r, m, b.Files, b.ConfirmSecrets)
	if !ok {
		return
	}
	if h.governed(r.Context()) {
		// Governança (ADR 046): when the rule asks, the version waits as a
		// draft and the approved one keeps running.
		rs := risk.Of(m, decoded)
		need, ever, added, err := h.versionNeed(r.Context(), a.ID, rs, governance.ReasonVersion)
		if err != nil {
			internalError(w, "version need", err)
			return
		}
		if need.Required && ever {
			h.holdSources(w, r, a, me, b.Files, b.Ficha, b.Note, rs, added)
			return
		}
	}
	// A version put live by hand replaces any draft still waiting.
	saved, v, changed, ok := h.applySources(w, r, a, me, b.Files, b.Ficha, b.Note, pgtype.Bool{Bool: false, Valid: true}, &applyHooks{
		applied: func(ctx context.Context, _ sqlc.AppVersion, _ bool) error {
			return h.q.CancelOpenDrafts(ctx, sqlc.CancelOpenDraftsParams{AppID: a.ID, Reason: msgReplaced})
		},
	})
	if !ok {
		return
	}
	blocked, err := h.executionBlock(r.Context(), saved.ID)
	if err != nil {
		internalError(w, "approval", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": saved.ID, "version": v.Number, "changed": changed, "blocked_reason": blocked, "updated_at": saved.UpdatedAt.Time})
}

// keepsCode answers no_stored_code (and returns false) when the Ziv does not
// keep the app's code: its versions come from the folder on the PC.
func (h *Handler) keepsCode(w http.ResponseWriter, r *http.Request, a sqlc.App) bool {
	if _, err := h.q.ScriptSources(r.Context(), a.ID); errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusConflict, map[string]string{"code": "no_stored_code", "error": noStoredCodeMsg})
		return false
	} else if err != nil {
		internalError(w, "script sources", err)
		return false
	}
	return true
}

// validFicha applies f over current and checks the result, answering w when
// it is not valid.
func validFicha(w http.ResponseWriter, current manifest.Manifest, f *fichaUpdate) (manifest.Manifest, bool) {
	m := applyFicha(current, f)
	if len(m.Summary) > 2000 {
		writeError(w, http.StatusBadRequest, "Informe um nome de até 120 caracteres e uma descrição de até 2.000.")
		return m, false
	}
	if issues := m.Validate(); len(issues) > 0 {
		writeError(w, http.StatusBadRequest, strings.Join(issues, " "))
		return m, false
	}
	return m, true
}

// applyHooks run inside applySources while it holds the app lock: check may
// refuse (code, message) before anything changes; applied runs right after
// the version is recorded.
type applyHooks struct {
	check   func(ctx context.Context) (code, msg string, err error)
	applied func(ctx context.Context, v sqlc.AppVersion, changed bool) error
}

// applySources puts files live as the app's code: it replaces the stored
// code, rebuilds the folder, records the version (with its test mark) and
// saves the ficha changes over the app as it is now. It refuses apps whose
// code the Ziv does not keep and apps with a run going on. The caller has
// already checked the files (checkSentFiles). ok is false when w was answered.
func (h *Handler) applySources(w http.ResponseWriter, r *http.Request, a sqlc.App, me sqlc.Person,
	files map[string]manifest.InputFile, ficha *fichaUpdate, note string, tested pgtype.Bool, hooks *applyHooks) (sqlc.App, sqlc.AppVersion, bool, bool) {
	ctx := r.Context()
	if h.shared.Svc != nil { // a test or publish reads the folder: none starts while it is rewritten
		release, err := h.shared.Svc.Hold(a.ID)
		if err != nil {
			writeError(w, http.StatusConflict, busyMsg)
			return a, sqlc.AppVersion{}, false, false
		}
		defer release()
	}
	if !h.keepsCode(w, r, a) {
		return a, sqlc.AppVersion{}, false, false
	}
	// The lock is held while the code changes and its version is recorded;
	// it is released before the ficha is saved, because writeApp checks the
	// version under the same lock (and finds nothing new by then).
	unlock := h.lockApp(a.ID)
	locked := true
	defer func() {
		if locked {
			unlock()
		}
	}()
	// The app may have changed while waiting for the lock.
	a, err := h.q.GetApp(ctx, a.ID)
	if err != nil {
		internalError(w, "get app", err)
		return a, sqlc.AppVersion{}, false, false
	}
	if hooks != nil && hooks.check != nil {
		if code, msg, err := hooks.check(ctx); err != nil {
			internalError(w, "apply check", err)
			return a, sqlc.AppVersion{}, false, false
		} else if msg != "" {
			writeJSON(w, http.StatusConflict, map[string]string{"code": code, "error": msg})
			return a, sqlc.AppVersion{}, false, false
		}
	}
	if err := h.q.ExpireStaleRuns(ctx); err != nil {
		internalError(w, "expire runs", err)
		return a, sqlc.AppVersion{}, false, false
	}
	if active, err := h.q.AppHasActiveRun(ctx, a.ID); err != nil {
		internalError(w, "active run", err)
		return a, sqlc.AppVersion{}, false, false
	} else if active {
		writeError(w, http.StatusConflict, "Espere a execução terminar antes de mandar uma versão nova.")
		return a, sqlc.AppVersion{}, false, false
	}
	var current manifest.Manifest
	if err := json.Unmarshal(a.Manifest, &current); err != nil {
		internalError(w, "decode manifest", err)
		return a, sqlc.AppVersion{}, false, false
	}
	m := current
	if ficha != nil {
		var ok bool
		if m, ok = validFicha(w, current, ficha); !ok {
			return a, sqlc.AppVersion{}, false, false
		}
	}
	// Checked again against the ficha and the company policy as they are now:
	// a draft may have waited days. The sender's secrets confirmation stands.
	if _, ok := h.checkSentFiles(w, r, m, files, true); !ok {
		return a, sqlc.AppVersion{}, false, false
	}
	data, _ := json.Marshal(files)
	if err := h.q.ReplaceScriptSources(ctx, a.ID, data); err != nil {
		internalError(w, "replace sources", err)
		return a, sqlc.AppVersion{}, false, false
	}
	if err := os.RemoveAll(a.FolderPath); err != nil {
		internalError(w, "clear folder", err)
		return a, sqlc.AppVersion{}, false, false
	}
	if err := h.hydrateImportedScript(ctx, a, current); err != nil {
		internalError(w, "rebuild folder", err)
		return a, sqlc.AppVersion{}, false, false
	}
	v, changed, err := h.recordSentVersion(ctx, a, me.ID, note, tested)
	if err != nil {
		internalError(w, "record version", err)
		return a, sqlc.AppVersion{}, false, false
	}
	if hooks != nil && hooks.applied != nil {
		if err := hooks.applied(ctx, v, changed); err != nil {
			internalError(w, "apply hook", err)
			return a, v, changed, false
		}
	}
	unlock()
	locked = false
	if ficha != nil {
		var backup *int64
		if a.BackupID.Valid {
			backup = &a.BackupID.Int64
		}
		saved, ok := h.writeApp(w, r, me, a.FolderPath, appBody{FolderPath: a.FolderPath, OwnerID: a.OwnerID, BackupID: backup, Manifest: m}, &a)
		if !ok {
			return a, v, changed, false
		}
		a = saved
	}
	return a, v, changed, true
}

// syncSourcesFromFolder makes the stored code match the app folder after a
// restore rewrote it (snap is the folder as scanned after the restore). It
// does nothing for apps whose code the Ziv does not keep.
func (h *Handler) syncSourcesFromFolder(ctx context.Context, a sqlc.App, snap versions.Snapshot) error {
	if _, err := h.q.ScriptSources(ctx, a.ID); errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	files := map[string]manifest.InputFile{}
	for _, f := range snap {
		base := filepath.Base(f.Path)
		if manifest.IsManifestName(base) || strings.EqualFold(base, manifest.FichaName) || strings.HasPrefix(strings.ToLower(base), ".apphub-") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(a.FolderPath, filepath.FromSlash(f.Path)))
		if err != nil {
			return err
		}
		files[f.Path] = manifest.InputFile{Name: base, ContentBase64: base64.StdEncoding.EncodeToString(data)}
	}
	raw, err := json.Marshal(files)
	if err != nil {
		return err
	}
	return h.q.ReplaceScriptSources(ctx, a.ID, raw)
}

// secretSpot is where a probable secret sits: the file, the line and the
// variable (or kind) name. The value never leaves the handler; the person's
// own Claude has the code and needs the place to fix it.
type secretSpot struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Name string `json:"name"`
}

func secretSpots(found []scanner.SecretFinding) []secretSpot {
	slices.SortFunc(found, func(a, b scanner.SecretFinding) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	out := []secretSpot{}
	for _, f := range found {
		if len(out) == 20 {
			break
		}
		out = append(out, secretSpot{File: f.File, Line: f.Line, Name: f.Name})
	}
	return out
}
