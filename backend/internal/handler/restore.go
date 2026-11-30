package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/manifest"
	"github.com/HenryKropp/app-hub/backend/internal/versions"
)

type restoreJSON struct {
	Number int32              `json:"number"`
	Done   []string           `json:"done"`
	Failed []versions.Failure `json:"failed"`
	Error  string             `json:"error,omitempty"`
}

// prepareRestore runs the checks shared by preview and restore, with the app
// lock held by the caller: role, no active run, folder readable, not the
// current version. It records the current state as a version (safety copy).
func (h *Handler) prepareRestore(w http.ResponseWriter, r *http.Request, a sqlc.App, target sqlc.GetAppVersionRow) (sqlc.AppVersion, versions.Snapshot, bool) {
	ctx := r.Context()
	if err := h.q.ExpireStaleRuns(ctx); err != nil {
		internalError(w, "expire runs", err)
		return sqlc.AppVersion{}, nil, false
	}
	active, err := h.q.AppHasActiveRun(ctx, a.ID)
	if err != nil {
		internalError(w, "active run", err)
		return sqlc.AppVersion{}, nil, false
	}
	if active {
		writeError(w, http.StatusConflict, "Espere a execução terminar antes de voltar o código.")
		return sqlc.AppVersion{}, nil, false
	}
	if _, err := h.serverFolder(a); err != nil {
		writeNotOnServer(w)
		return sqlc.AppVersion{}, nil, false
	}
	cur, snap, readable, err := h.checkVersionLocked(ctx, a)
	if writeIfForbidden(w, err) {
		return cur, nil, false
	}
	if err != nil {
		internalError(w, "version check", err)
		return cur, nil, false
	}
	if !readable {
		writeError(w, http.StatusConflict, "Não consegui ler a pasta do app. Confira se ela existe e se o OneDrive está sincronizado.")
		return cur, nil, false
	}
	if cur.Number == target.Number {
		writeError(w, http.StatusBadRequest, "Esta já é a versão atual.")
		return cur, nil, false
	}
	return cur, snap, true
}

// planRestore looks at the folder too, so files with no copy in the Hub are
// listed for the trash before anything is written over them.
func (h *Handler) planRestore(w http.ResponseWriter, a sqlc.App, snap, targetSnap versions.Snapshot) (versions.RestorePlan, bool) {
	folder, err := h.serverFolder(a)
	if err != nil {
		writeNotOnServer(w)
		return versions.RestorePlan{}, false
	}
	plan, err := versions.PlanRestoreIn(folder, snap, targetSnap)
	if err != nil {
		slog.Error("plan restore", "app", a.ID, "err", err)
		writeError(w, http.StatusConflict, "Não consegui ler a pasta do app. Confira se ela existe e se o OneDrive está sincronizado.")
		return plan, false
	}
	return plan, true
}

// restoreTarget loads the app and version in the URL for a restore; the
// person needs the right to go back versions of this app.
func (h *Handler) restoreTarget(w http.ResponseWriter, r *http.Request) (sqlc.App, sqlc.GetAppVersionRow, versions.Snapshot, bool) {
	a, can, v, snap, ok := h.versionFromPath(w, r)
	if !ok {
		return a, v, snap, false
	}
	if !can.Restore {
		writeError(w, http.StatusForbidden, "Você não pode voltar versões deste app.")
		return sqlc.App{}, sqlc.GetAppVersionRow{}, nil, false
	}
	return a, v, snap, true
}

func (h *Handler) restorePreview(w http.ResponseWriter, r *http.Request) {
	a, target, targetSnap, ok := h.restoreTarget(w, r)
	if !ok {
		return
	}
	defer h.lockApp(a.ID)()
	cur, snap, ok := h.prepareRestore(w, r, a, target)
	if !ok {
		return
	}
	plan, ok := h.planRestore(w, a, snap, targetSnap)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plan": plan, "current": cur.Number})
}

func (h *Handler) restoreVersion(w http.ResponseWriter, r *http.Request) {
	a, target, targetSnap, ok := h.restoreTarget(w, r)
	if !ok {
		return
	}
	me, ok := h.currentPerson(w, r)
	if !ok {
		return
	}
	// "Só pelo Claude": a version that came from the PC folder and was never
	// approved can't come back through a restore (ADR 046).
	if target.Origin == "folder" {
		if open, err := h.channelAllowed(r.Context()); err != nil {
			internalError(w, "code channel", err)
			return
		} else if !open {
			was, err := h.q.VersionWasApproved(r.Context(), sqlc.VersionWasApprovedParams{AppID: pgInt8(a.ID), AppVersion: pgInt4(target.Number)})
			if err != nil {
				internalError(w, "version approved", err)
				return
			}
			if !was {
				writeError(w, http.StatusForbidden, msgOnlyClaude)
				return
			}
		}
	}
	defer h.lockApp(a.ID)()
	_, snap, ok := h.prepareRestore(w, r, a, target)
	if !ok {
		return
	}
	var m manifest.Manifest
	if err := json.Unmarshal(a.Manifest, &m); err != nil {
		internalError(w, "decode manifest", err)
		return
	}
	if rs, err := h.riskOfSnapshot(r.Context(), m, targetSnap); err != nil {
		internalError(w, "restore risk", err)
		return
	} else if h.refuseForbidden(w, r.Context(), rs) {
		return
	}
	// From here files change on disk: finish and record even if the client leaves.
	ctx := context.WithoutCancel(r.Context())
	plan, ok := h.planRestore(w, a, snap, targetSnap)
	if !ok {
		return
	}
	blob := func(sha string) ([]byte, error) { return h.q.GetCodeBlob(ctx, sha) }
	folder, err := h.serverFolder(a)
	if err != nil {
		writeNotOnServer(w)
		return
	}
	done, failed := versions.ApplyRestore(folder, plan, targetSnap, blob, versions.TrashFolder(time.Now()))
	if done == nil {
		done = []string{}
	}
	if failed == nil {
		failed = []versions.Failure{}
	}

	after, contents, err := versions.Scan(folder, m.Outputs, snap)
	if err != nil {
		slog.Error("scan after restore", "app", a.ID, "err", err)
		writeJSON(w, http.StatusConflict, restoreJSON{Done: done, Failed: failed,
			Error: "Voltei parte do código, mas não consegui conferir a pasta depois. Abra a ficha de novo para registrar como ela ficou."})
		return
	}
	v, err := h.insertVersion(ctx, a, snap, after, contents, "restore",
		pgtype.Int4{Int32: target.Number, Valid: true}, pgtype.Int8{Int64: me.ID, Valid: true}, false, "manual", "", pgtype.Bool{}) // going back is not a new test
	if err != nil {
		internalError(w, "insert restore version", err)
		return
	}
	h.storeScan(a.ID, v.Number, after) // new number bypasses the old cache entry; keep it fresh anyway
	if h.governed(ctx) {
		// Going back to a version approved before asks nothing; to one never
		// approved, the rule decides (ADR 046).
		pre, err := h.q.VersionWasApproved(ctx, sqlc.VersionWasApprovedParams{AppID: pgInt8(a.ID), AppVersion: pgInt4(target.Number)})
		if err != nil {
			slog.Error("restore approval", "app", a.ID, "err", err)
		}
		if g, err := h.q.GetAppGovernance(ctx, a.ID); err == nil && g.ApprovedVersion.Valid && g.ApprovedVersion.Int32 == target.Number {
			pre = true
		}
		h.governVersion(ctx, a, v, me.ID, false, pre)
	}
	if err := h.q.CancelOpenDrafts(ctx, sqlc.CancelOpenDraftsParams{AppID: a.ID, Reason: msgReplaced}); err != nil {
		slog.Error("cancel drafts after restore", "app", a.ID, "err", err)
	}
	if err := h.syncSourcesFromFolder(ctx, a, after); err != nil {
		// The restore happened; the next run will say code_changed, as before.
		slog.Error("sync stored code after restore", "app", a.ID, "err", err)
	}
	writeJSON(w, http.StatusOK, restoreJSON{Number: v.Number, Done: done, Failed: failed})
}
