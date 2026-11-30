package handler

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HenryKropp/app-hub/backend/internal/access"
	"github.com/HenryKropp/app-hub/backend/internal/agentproto"
	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/manifest"
	"github.com/HenryKropp/app-hub/backend/internal/skillpack"
)

const maxSkillRunExtra = 4000

// skillRunJSON is one skill run as the site shows it.
type skillRunJSON struct {
	ID        int64     `json:"id"`
	SkillID   int64     `json:"skill_id"`
	Version   int32     `json:"version"`
	Status    string    `json:"status"`
	Folder    string    `json:"folder"`
	Mode      string    `json:"mode"`
	Extra     string    `json:"extra"`
	CreatedAt time.Time `json:"created_at"`

	SkillName      string             `json:"skill_name"`
	PersonName     string             `json:"person_name"`
	ComputerName   string             `json:"computer_name"`
	Request        string             `json:"request"`
	FinalText      string             `json:"final_text"`
	TextUnreadable bool               `json:"text_unreadable"`
	ErrorMessage   string             `json:"error_message"`
	StartedAt      *time.Time         `json:"started_at"`
	FinishedAt     *time.Time         `json:"finished_at"`
	Files          []skillRunFileJSON `json:"files"`
	// KeptOnPCMore counts files left on the PC beyond those listed in Files.
	KeptOnPCMore int32 `json:"kept_on_pc_more"`
}

type skillRunFileJSON struct {
	ID        int64      `json:"id"`
	Path      string     `json:"path"`
	Size      int64      `json:"size"`
	Change    string     `json:"change"`
	KeptOnPC  bool       `json:"kept_on_pc"`
	DeletedAt *time.Time `json:"deleted_at"`
}

func toSkillRunJSON(r sqlc.SkillRun) skillRunJSON {
	return skillRunJSON{ID: r.ID, SkillID: r.SkillID, Version: r.Version, Status: r.Status, Folder: r.Folder, Mode: r.Mode,
		Extra: r.Extra, CreatedAt: r.CreatedAt.Time, Files: []skillRunFileJSON{}}
}

// skillRunFileKeep is how long the Ziv keeps the files of a skill run.
const skillRunFileKeep = 90 * 24 * time.Hour

// canSeeSkillRuns: besides their own runs, the skill's owner, its backup and
// whoever chooses its audience (area leader, manage_areas) see everyone's.
func canSeeSkillRuns(me sqlc.Person, s sqlc.Skill, can access.Can) bool {
	return s.OwnerID == me.ID || (s.BackupID.Valid && s.BackupID.Int64 == me.ID) || can.Audience
}

// skillRunFor loads the run in the path: visible to its person and to whoever
// canSeeSkillRuns; any other case answers the same 404.
func (h *Handler) skillRunFor(w http.ResponseWriter, r *http.Request) (sqlc.GetSkillRunRow, sqlc.Person, bool) {
	me, ok := h.currentPerson(w, r)
	if !ok {
		return sqlc.GetSkillRunRow{}, me, false
	}
	ctx := r.Context()
	if id, err := strconv.ParseInt(r.PathValue("id"), 10, 64); err == nil {
		if err := h.expireStaleRuns(ctx); err != nil {
			internalError(w, "expire runs", err)
			return sqlc.GetSkillRunRow{}, me, false
		}
		row, err := h.q.GetSkillRun(ctx, id)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			internalError(w, "get skill run", err)
			return row, me, false
		case row.PersonID == me.ID:
			return row, me, true
		default:
			s, serr := h.q.GetSkill(ctx, row.SkillID)
			acc, aerr := h.loadAccess(ctx, me)
			if serr != nil || aerr != nil {
				internalError(w, "skill run access", errors.Join(serr, aerr))
				return row, me, false
			}
			if can := acc.ForSkill(skillRef(s)); can.View && canSeeSkillRuns(me, s, can) {
				return row, me, true
			}
		}
	}
	writeError(w, http.StatusNotFound, "Execução não encontrada.")
	return sqlc.GetSkillRunRow{}, me, false
}

// getSkillRun is GET /api/skill-runs/{id}.
func (h *Handler) getSkillRun(w http.ResponseWriter, r *http.Request) {
	row, _, ok := h.skillRunFor(w, r)
	if !ok {
		return
	}
	files, err := h.q.ListSkillRunFiles(r.Context(), row.ID)
	if err != nil {
		internalError(w, "list skill run files", err)
		return
	}
	j := skillRunJSON{ID: row.ID, SkillID: row.SkillID, Version: row.Version, Status: row.Status, Folder: row.Folder, Mode: row.Mode,
		Extra: row.Extra, CreatedAt: row.CreatedAt.Time, SkillName: row.SkillName, PersonName: row.PersonName, ComputerName: row.ComputerName,
		Request: row.Request, FinalText: row.FinalText, TextUnreadable: row.TextUnreadable, ErrorMessage: row.ErrorMessage,
		StartedAt: tsPtr(row.StartedAt), FinishedAt: tsPtr(row.FinishedAt), Files: make([]skillRunFileJSON, 0, len(files)), KeptOnPCMore: row.KeptOnPcMore}
	for _, f := range files {
		j.Files = append(j.Files, skillRunFileJSON{ID: f.ID, Path: f.RelPath, Size: f.Size, Change: f.Change, KeptOnPC: f.KeptOnPc, DeletedAt: tsPtr(f.DeletedAt)})
	}
	writeJSON(w, http.StatusOK, j)
}

// downloadSkillRunFile is GET /api/skill-runs/{id}/files/{fileId}. The bytes
// came from a computer, so they are only ever offered as a download.
func (h *Handler) downloadSkillRunFile(w http.ResponseWriter, r *http.Request) {
	row, me, ok := h.skillRunFor(w, r)
	if !ok {
		return
	}
	fileID, err := strconv.ParseInt(r.PathValue("fileId"), 10, 64)
	if err != nil {
		downloadError(w, r, http.StatusNotFound, "Arquivo não encontrado.")
		return
	}
	ctx := r.Context()
	f, err := h.q.GetSkillRunFileContent(ctx, sqlc.GetSkillRunFileContentParams{ID: fileID, SkillRunID: row.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		downloadError(w, r, http.StatusNotFound, "Arquivo não encontrado.")
		return
	}
	if err != nil {
		internalError(w, "get skill run file", err)
		return
	}
	files, err := h.q.ListSkillRunFiles(ctx, row.ID)
	if err != nil {
		internalError(w, "list skill run files", err)
		return
	}
	for _, x := range files {
		if x.ID == f.ID && x.KeptOnPc {
			downloadError(w, r, http.StatusNotFound, "Este arquivo ficou no computador de "+row.PersonName+".")
			return
		}
	}
	if f.DeletedAt.Valid || f.Content == nil {
		downloadError(w, r, http.StatusGone, "Este arquivo foi apagado depois de 90 dias.")
		return
	}
	h.keyAudit(ctx, me.ID, "skill_run_download", "GET /api/skill-runs/{id}/files/{fileId}")
	name := f.RelPath[strings.LastIndex(f.RelPath, "/")+1:]
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", attachmentHeader(name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(f.Content)))
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(f.Content)
}

// attachmentHeader is a Content-Disposition that always downloads: a plain
// ASCII fallback name plus the exact name percent-encoded (RFC 8187).
func attachmentHeader(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	if name == "" {
		name = "arquivo"
	}
	fallback := strings.Map(func(r rune) rune {
		if r > 0x7e || r == '"' || r == '%' {
			return '_'
		}
		return r
	}, name)
	return `attachment; filename="` + fallback + `"; filename*=UTF-8''` + strings.ReplaceAll(url.QueryEscape(name), "+", "%20")
}

// listSkillRuns is GET /api/skills/{id}/runs: everyone's runs of the skill for
// whoever canSeeSkillRuns, otherwise only the person's own.
func (h *Handler) listSkillRuns(w http.ResponseWriter, r *http.Request) {
	s, me, _, can, ok := h.skillFor(w, r)
	if !ok {
		return
	}
	var before int64
	if q := r.URL.Query().Get("before"); q != "" {
		var err error
		if before, err = strconv.ParseInt(q, 10, 64); err != nil {
			writeError(w, http.StatusBadRequest, "Não entendi de onde carregar mais.")
			return
		}
	}
	if err := h.expireStaleRuns(r.Context()); err != nil {
		internalError(w, "expire runs", err)
		return
	}
	rows, err := h.q.ListSkillRuns(r.Context(), sqlc.ListSkillRunsParams{SkillID: s.ID, SeeAll: canSeeSkillRuns(me, s, can), PersonID: me.ID, Before: before, Lim: int32(h.runsPage + 1)})
	if err != nil {
		internalError(w, "list skill runs", err)
		return
	}
	out := runListJSON{Items: []runListItemJSON{}}
	for i, x := range rows {
		if i == h.runsPage {
			out.More = true
			break
		}
		out.Items = append(out.Items, runListItemJSON{ID: x.ID, AppID: s.ID, AppName: s.Name, Kind: "skill", Status: x.Status, Origin: "manual",
			OutputFolder: x.Folder, PersonID: x.PersonID, PersonName: x.PersonName, CreatedAt: x.CreatedAt.Time,
			StartedAt: tsPtr(x.StartedAt), FinishedAt: tsPtr(x.FinishedAt), FileCount: x.FileCount})
	}
	writeJSON(w, http.StatusOK, out)
}

// clearOldSkillRunFiles drops the content of files kept longer than 90 days.
func (h *Handler) clearOldSkillRunFiles(ctx context.Context, now time.Time) {
	n, err := h.q.ClearOldSkillRunFiles(ctx, pgtype.Timestamptz{Time: now.Add(-skillRunFileKeep), Valid: true})
	if err != nil {
		slog.Error("skill run files cleanup", "err", err)
		return
	}
	if n > 0 {
		slog.Info("skill run files cleanup", "files", n)
	}
}

// getSkillRunFolder answers the folder the person used last for this skill.
func (h *Handler) getSkillRunFolder(w http.ResponseWriter, r *http.Request) {
	s, me, _, _, ok := h.skillFor(w, r)
	if !ok {
		return
	}
	folder, err := h.q.GetSkillRunFolder(r.Context(), sqlc.GetSkillRunFolderParams{PersonID: me.ID, SkillID: s.ID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		internalError(w, "skill run folder", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"folder": folder})
}

// startSkillRun queues Claude Code on the person's computer with the skill.
func (h *Handler) startSkillRun(w http.ResponseWriter, r *http.Request) {
	s, me, _, _, ok := h.skillFor(w, r)
	if !ok {
		return
	}
	var body struct {
		Folder string `json:"folder"`
		Extra  string `json:"extra"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "O pedido é inválido.")
		return
	}
	folder := strings.TrimSpace(body.Folder)
	if folder == "" {
		writeCoded(w, http.StatusBadRequest, "no_folder", "Escolha a pasta onde o Claude vai trabalhar.")
		return
	}
	if !windowsAbs.MatchString(folder) {
		writeCoded(w, http.StatusBadRequest, "no_folder", `Informe a pasta completa, começando pela letra do disco (ex.: C:\Users\voce\Documentos).`)
		return
	}
	if skillpack.InClaudeFolder(folder) {
		writeCoded(w, http.StatusBadRequest, "no_folder", "Escolha uma pasta de trabalho fora da pasta .claude: ali o Claude Code guarda o seu login e as suas conversas.")
		return
	}
	if utf8.RuneCountInString(body.Extra) > maxSkillRunExtra {
		writeCoded(w, http.StatusBadRequest, "extra_too_long", "O texto para o Claude passou de 4.000 caracteres.")
		return
	}
	ctx := r.Context()
	comp, err := h.q.ConnectedComputerForPerson(ctx, me.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeCoded(w, http.StatusConflict, "no_computer", "Seu computador não está conectado.")
		return
	}
	if err != nil {
		internalError(w, "connected computer", err)
		return
	}
	run, refusal, err := h.launchSkillRun(ctx, s, me, comp, folder, body.Extra)
	if err != nil {
		internalError(w, "launch skill run", err)
		return
	}
	if refusal != nil {
		writeCoded(w, refusal.Status, refusal.Code, refusal.Msg)
		return
	}
	writeJSON(w, http.StatusCreated, toSkillRunJSON(run))
}

// launchSkillRun checks that the run may happen, records it and queues the
// claude job on comp. err is an internal failure; *launchError a refusal.
func (h *Handler) launchSkillRun(ctx context.Context, s sqlc.Skill, me sqlc.Person, comp sqlc.Computer, folder, extra string) (sqlc.SkillRun, *launchError, error) {
	if comp.AgentVersion != agentproto.Version {
		return sqlc.SkillRun{}, refuse(409, "agent_outdated", "Atualize o Agente em Configurações › Meu computador para rodar skills no Claude."), nil
	}
	const busy = "Esta pasta já está em uso por outra execução. Espere terminar ou escolha outra pasta."
	if msg, err := h.folderInUse(ctx, comp.ID, folder, false); err != nil {
		return sqlc.SkillRun{}, nil, err
	} else if msg != "" {
		return sqlc.SkillRun{}, refuse(409, "folder_busy", busy), nil
	}
	v, pack, err := h.skillPack(ctx, s.ID, 0)
	if err != nil {
		return sqlc.SkillRun{}, nil, err
	}
	slug := skillpack.Slug(s.Name)
	if slug == "" {
		slug = "skill-" + strconv.FormatInt(s.ID, 10)
	}
	// The use, the run and its job go in together: a run without a job would
	// stay waiting forever and hold the folder.
	tx, err := h.membershipTx(ctx)
	if err != nil {
		return sqlc.SkillRun{}, nil, err
	}
	defer tx.Rollback(ctx)
	qtx := h.q.WithTx(tx)
	if err := qtx.InsertSkillUse(ctx, sqlc.InsertSkillUseParams{SkillID: s.ID, Version: v.Number, PersonID: me.ID, Channel: "agente"}); err != nil {
		return sqlc.SkillRun{}, nil, err
	}
	run, err := qtx.CreateSkillRun(ctx, sqlc.CreateSkillRunParams{SkillID: s.ID, Version: v.Number, PersonID: me.ID, ComputerID: comp.ID,
		Folder: folder, Mode: "window", Extra: extra})
	if err != nil {
		return sqlc.SkillRun{}, nil, err
	}
	raw, err := json.Marshal(agentproto.ClaudePayload{SkillRunID: run.ID, Slug: slug, Files: skillpack.ForClaudeCode(pack, slug),
		Folder: folder, Extra: extra, Mode: "window"})
	if err != nil {
		return sqlc.SkillRun{}, nil, err
	}
	if _, err := qtx.CreateClaudeJob(ctx, sqlc.CreateClaudeJobParams{ComputerID: comp.ID, SkillRunID: pgtype.Int8{Int64: run.ID, Valid: true}, Payload: raw}); err != nil {
		return sqlc.SkillRun{}, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return sqlc.SkillRun{}, nil, err
	}
	if err := h.q.SetSkillRunFolder(ctx, sqlc.SetSkillRunFolderParams{PersonID: me.ID, SkillID: s.ID, Folder: folder}); err != nil {
		slog.Error("remember skill folder", "skill", s.ID, "err", err) // the run is already queued
	}
	h.keyAudit(ctx, me.ID, "skill_run_start", "POST /api/skills/{id}/runs")
	return run, nil, nil
}

// expireStaleRuns closes app runs and skill runs whose job never started.
func (h *Handler) expireStaleRuns(ctx context.Context) error {
	if err := h.q.ExpireStaleRuns(ctx); err != nil {
		return err
	}
	return h.q.ExpireStaleSkillRuns(ctx)
}

// interruptTakenRuns closes the runs a computer had open when its Agente restarted.
func (h *Handler) interruptTakenRuns(ctx context.Context, computerID int64) error {
	if err := h.q.InterruptTakenRuns(ctx, computerID); err != nil {
		return err
	}
	return h.q.InterruptTakenSkillRuns(ctx, computerID)
}

// agentSkillFiles stores the files a skill run made (POST
// /api/agent/jobs/{id}/skill-files): one zip, once per job, sent before the
// Finished result.
func (h *Handler) agentSkillFiles(w http.ResponseWriter, r *http.Request) {
	c, ok := h.currentComputer(w, r)
	if !ok {
		return
	}
	j, ok := h.jobForComputer(w, r, c)
	if !ok {
		return
	}
	if j.Kind != agentproto.KindClaude || !j.SkillRunID.Valid {
		writeError(w, http.StatusBadRequest, "Esse pedido não é de skill.")
		return
	}
	if j.Status != "taken" {
		writeError(w, http.StatusConflict, "Esta execução já terminou.")
		return
	}
	ctx := r.Context()
	runID := j.SkillRunID.Int64
	existing, err := h.q.ListSkillRunFiles(ctx, runID)
	if err != nil {
		internalError(w, "list skill files", err)
		return
	}
	for _, f := range existing {
		if !f.KeptOnPc {
			writeError(w, http.StatusConflict, "Os arquivos desta execução já foram enviados.")
			return
		}
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, agentproto.MaxSkillRunBytes+1<<20))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "Os arquivos passaram de 10 MB.")
		return
	}
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Não consegui ler os arquivos.")
		return
	}
	type entry struct {
		path string
		data []byte
	}
	var entries []entry
	seen := map[string]bool{}
	var total int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !manifest.SafeRelative(f.Name) || strings.Contains(f.Name, `\`) {
			continue
		}
		if seen[f.Name] {
			writeError(w, http.StatusBadRequest, "O zip repete um arquivo.")
			return
		}
		seen[f.Name] = true
		if len(entries) >= agentproto.MaxSkillRunFiles {
			writeError(w, http.StatusRequestEntityTooLarge, "Passou de 100 arquivos.")
			return
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		// The zip's declared sizes are not trusted: read at most what is left.
		data, err := io.ReadAll(io.LimitReader(rc, agentproto.MaxSkillRunBytes-total+1))
		rc.Close()
		if err != nil {
			continue
		}
		total += int64(len(data))
		if total > agentproto.MaxSkillRunBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "Os arquivos passaram de 10 MB.")
			return
		}
		entries = append(entries, entry{f.Name, data})
	}
	for _, e := range entries {
		// The Finished result, sent after this upload, carries new/changed.
		if _, err := h.q.AddSkillRunFile(ctx, sqlc.AddSkillRunFileParams{SkillRunID: runID, RelPath: e.path, Size: int64(len(e.data)), Change: "new", Content: e.data}); err != nil {
			internalError(w, "insert skill file", err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// onSkillRunResult records what the Agente reported for a skill run.
func (h *Handler) onSkillRunResult(ctx context.Context, j sqlc.AgentJob, res agentproto.Result) error {
	if !j.SkillRunID.Valid {
		return h.finishJob(ctx, j.ID, "failed", res)
	}
	runID := j.SkillRunID.Int64
	if res.Event == agentproto.EventStarted {
		return h.q.StartSkillRun(ctx, runID)
	}
	run, err := h.q.GetSkillRun(ctx, runID)
	if err != nil {
		return err
	}
	// Same ceilings as the Agente's: an older or misbehaving one gets its
	// result cut, never refused, so the run always closes.
	res.Request = agentproto.CapText(res.Request, agentproto.MaxSkillRunText)
	res.FinalText = agentproto.CapText(res.FinalText, agentproto.MaxSkillRunText)
	res.KeptOnPC, res.KeptOnPCMore = agentproto.CapKept(res.KeptOnPC, max(res.KeptOnPCMore, 0))
	jobStatus := "done"
	fin := sqlc.FinishSkillRunParams{ID: runID, Status: "done", Request: res.Request, FinalText: res.FinalText, TextUnreadable: res.TextUnreadable,
		KeptOnPcMore: int32(min(res.KeptOnPCMore, math.MaxInt32))}
	if res.Event == agentproto.EventFailed {
		jobStatus, fin.Status, fin.ErrorMessage = "failed", "error", res.Error
		fin.Request, fin.FinalText, fin.KeptOnPcMore = "", "", 0
	}
	wasOpen := run.Status == "waiting" || run.Status == "running"
	if err := h.q.FinishSkillRun(ctx, fin); err != nil {
		return err
	}
	if !wasOpen {
		// A late result after the run was interrupted or expired: the run keeps
		// what it says; nothing more is recorded.
		return h.finishJob(ctx, j.ID, jobStatus, res)
	}
	if res.Event != agentproto.EventFailed {
		for _, f := range res.Files {
			if f.Change != "changed" {
				continue
			}
			if err := h.q.SetSkillRunFileChange(ctx, sqlc.SetSkillRunFileChangeParams{SkillRunID: runID, RelPath: f.Path, Change: "changed"}); err != nil {
				return err
			}
		}
		for _, f := range res.KeptOnPC {
			change := "new"
			if f.Change == "changed" {
				change = "changed"
			}
			if _, err := h.q.AddSkillRunFile(ctx, sqlc.AddSkillRunFileParams{SkillRunID: runID, RelPath: f.Path, Size: f.Size, Change: change, KeptOnPc: true}); err != nil {
				return err
			}
		}
	}
	h.keyAudit(ctx, run.PersonID, "skill_run_finish", "POST /api/agent/jobs/{id}/result")
	return h.finishJob(ctx, j.ID, jobStatus, res)
}
