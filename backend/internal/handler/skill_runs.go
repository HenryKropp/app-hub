package handler

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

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
}

func toSkillRunJSON(r sqlc.SkillRun) skillRunJSON {
	return skillRunJSON{ID: r.ID, SkillID: r.SkillID, Version: r.Version, Status: r.Status, Folder: r.Folder, Mode: r.Mode,
		Extra: r.Extra, CreatedAt: r.CreatedAt.Time}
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
	if err := h.q.SetSkillRunFolder(ctx, sqlc.SetSkillRunFolderParams{PersonID: me.ID, SkillID: s.ID, Folder: folder}); err != nil {
		slog.Error("remember skill folder", "skill", s.ID, "err", err) // the run can still go ahead
	}
	if err := h.q.InsertSkillUse(ctx, sqlc.InsertSkillUseParams{SkillID: s.ID, Version: v.Number, PersonID: me.ID, Channel: "agente"}); err != nil {
		return sqlc.SkillRun{}, nil, err
	}
	run, err := h.q.CreateSkillRun(ctx, sqlc.CreateSkillRunParams{SkillID: s.ID, Version: v.Number, PersonID: me.ID, ComputerID: comp.ID,
		Folder: folder, Mode: "window", Extra: extra})
	if err != nil {
		return sqlc.SkillRun{}, nil, err
	}
	raw, err := json.Marshal(agentproto.ClaudePayload{SkillRunID: run.ID, Slug: slug, Files: skillpack.ForClaudeCode(pack, slug),
		Folder: folder, Extra: extra, Mode: "window"})
	if err != nil {
		return sqlc.SkillRun{}, nil, err
	}
	if _, err := h.q.CreateClaudeJob(ctx, sqlc.CreateClaudeJobParams{ComputerID: comp.ID, SkillRunID: pgtype.Int8{Int64: run.ID, Valid: true}, Payload: raw}); err != nil {
		return sqlc.SkillRun{}, nil, err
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
	jobStatus := "done"
	fin := sqlc.FinishSkillRunParams{ID: runID, Status: "done", Request: res.Request, FinalText: res.FinalText, TextUnreadable: res.TextUnreadable}
	if res.Event == agentproto.EventFailed {
		jobStatus, fin.Status, fin.ErrorMessage = "failed", "error", res.Error
		fin.Request, fin.FinalText = "", ""
	}
	if err := h.q.FinishSkillRun(ctx, fin); err != nil {
		return err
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
