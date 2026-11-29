package handler

// Access review (Segurança Fase 1, ADR 049): every 90 days whoever manages
// people goes through the active people and marks each one "continua" or
// "remover". Removing is the same disable as on Equipe (it can be undone).
// Nobody loses access for lack of a decision; the review just cannot finish.

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HenryKropp/app-hub/backend/internal/access"
	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
)

const (
	accessReviewEvery = 90 * 24 * time.Hour
	msgReviewFinished = "Essa revisão já foi concluída."
	msgReviewMissing  = "Revisão não encontrada."
)

// brazilTime is the zone of the dates in the exported CSV.
var brazilTime = func() *time.Location {
	if loc, err := time.LoadLocation("America/Sao_Paulo"); err == nil {
		return loc
	}
	return time.FixedZone("BRT", -3*60*60)
}()

type accessReviewPerson struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Email       string     `json:"email"`
	RoleName    string     `json:"role_name"`
	Login       string     `json:"login"` // senha | microsoft | google
	LastLoginAt *time.Time `json:"last_login_at"`
	Decision    *string    `json:"decision"` // keep | remove | null
}

type accessReviewOpen struct {
	ID        int64                `json:"id"`
	StartedAt time.Time            `json:"started_at"`
	People    []accessReviewPerson `json:"people"`
}

// accessReviewDue answers when the next review is due: 90 days after the
// last finished one, or after the company was created (its first person).
func (h *Handler) accessReviewDue(ctx context.Context) (dueAt time.Time, lastFinished *time.Time, err error) {
	b, err := h.q.AccessReviewBase(ctx)
	if err != nil {
		return time.Time{}, nil, err
	}
	base := b.CompanyCreatedAt.Time
	if b.LastFinishedAt.Valid {
		t := b.LastFinishedAt.Time
		lastFinished, base = &t, t
	}
	return base.Add(accessReviewEvery), lastFinished, nil
}

// loginKind says how the person signs in: the bound Microsoft/Google
// account, or the password.
func loginKind(subject pgtype.Text) string {
	switch {
	case subject.Valid && strings.HasPrefix(subject.String, "microsoft:"):
		return "microsoft"
	case subject.Valid && strings.HasPrefix(subject.String, "google:"):
		return "google"
	}
	return "senha"
}

func (h *Handler) getAccessReview(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := h.requirePerm(w, r, access.ManagePeople); !ok {
		return
	}
	ctx := r.Context()
	dueAt, lastFinished, err := h.accessReviewDue(ctx)
	if err != nil {
		internalError(w, "access review due", err)
		return
	}
	var open *accessReviewOpen
	rev, err := h.q.GetOpenAccessReview(ctx)
	switch {
	case err == nil:
		rows, err := h.q.AccessReviewPeople(ctx, rev.ID)
		if err != nil {
			internalError(w, "access review people", err)
			return
		}
		open = &accessReviewOpen{ID: rev.ID, StartedAt: rev.StartedAt.Time, People: make([]accessReviewPerson, 0, len(rows))}
		for _, p := range rows {
			row := accessReviewPerson{ID: p.ID, Name: p.Name, Email: p.Email, RoleName: p.RoleName, Login: loginKind(p.SsoSubject)}
			if p.LastLoginAt.Valid {
				t := p.LastLoginAt.Time
				row.LastLoginAt = &t
			}
			if p.Decision.Valid {
				d := p.Decision.String
				row.Decision = &d
			}
			open.People = append(open.People, row)
		}
	case !errors.Is(err, pgx.ErrNoRows):
		internalError(w, "open access review", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"due": !time.Now().Before(dueAt), "due_at": dueAt, "last_finished_at": lastFinished, "open": open,
	})
}

func (h *Handler) startAccessReview(w http.ResponseWriter, r *http.Request) {
	me, _, ok := h.requirePerm(w, r, access.ManagePeople)
	if !ok {
		return
	}
	// A unique index allows one open review: a second start inserts nothing.
	rev, err := h.q.StartAccessReview(r.Context(), pgtype.Int8{Int64: me.ID, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusConflict, "Já existe uma revisão de acessos em andamento.")
		return
	}
	if err != nil {
		internalError(w, "start access review", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": rev.ID, "started_at": rev.StartedAt.Time})
}

// accessReviewFromPath loads the review in the URL (404 when missing).
func (h *Handler) accessReviewFromPath(w http.ResponseWriter, r *http.Request) (sqlc.AccessReview, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, msgReviewMissing)
		return sqlc.AccessReview{}, false
	}
	rev, err := h.q.GetAccessReview(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, msgReviewMissing)
		return sqlc.AccessReview{}, false
	}
	if err != nil {
		internalError(w, "get access review", err)
		return sqlc.AccessReview{}, false
	}
	return rev, true
}

// decideAccessReview records "keep" or "remove" for one person. Remove
// disables the person right away (the same code as Equipe); keep after a
// remove in the same review lets the person sign in again, so a click by
// mistake is undone on the spot.
func (h *Handler) decideAccessReview(w http.ResponseWriter, r *http.Request) {
	me, acc, ok := h.requirePerm(w, r, access.ManagePeople)
	if !ok {
		return
	}
	rev, ok := h.accessReviewFromPath(w, r)
	if !ok {
		return
	}
	if rev.FinishedAt.Valid {
		writeError(w, http.StatusConflict, msgReviewFinished)
		return
	}
	var body struct {
		Decision string `json:"decision"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Decision != "keep" && body.Decision != "remove" {
		writeError(w, http.StatusBadRequest, `Escolha "Continua" ou "Remover".`)
		return
	}
	ctx := r.Context()
	pid, perr := strconv.ParseInt(r.PathValue("person_id"), 10, 64)
	p, err := h.q.GetPerson(ctx, pid)
	if perr != nil || errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Pessoa não encontrada.")
		return
	}
	if err != nil {
		internalError(w, "get person", err)
		return
	}
	prev, err := h.q.GetAccessReviewDecision(ctx, sqlc.GetAccessReviewDecisionParams{ReviewID: rev.ID, PersonID: p.ID})
	undecided := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !undecided {
		internalError(w, "get decision", err)
		return
	}
	if p.DisabledAt.Valid && undecided {
		// Disabled outside this review: not on its list.
		writeError(w, http.StatusNotFound, "Pessoa não encontrada.")
		return
	}
	switch {
	case body.Decision == "remove" && !p.DisabledAt.Valid:
		if !h.turnOffPerson(w, ctx, me, acc, p) {
			return
		}
	case body.Decision == "keep" && prev == "remove" && p.DisabledAt.Valid:
		role, err := h.q.GetRole(ctx, p.RoleID)
		if err != nil {
			internalError(w, "get role", err)
			return
		}
		if !holdsAll(acc, role.Permissions) {
			writeError(w, http.StatusForbidden, "Você não pode reativar quem tem mais permissões que você.")
			return
		}
		if _, err := h.q.SetPersonDisabled(ctx, sqlc.SetPersonDisabledParams{ID: p.ID, Disabled: false}); err != nil {
			internalError(w, "enable person", err)
			return
		}
	}
	if err := h.q.SetAccessReviewDecision(ctx, sqlc.SetAccessReviewDecisionParams{
		ReviewID: rev.ID, PersonID: p.ID, Decision: body.Decision, DecidedBy: pgtype.Int8{Int64: me.ID, Valid: true},
	}); err != nil {
		internalError(w, "set decision", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": p.ID, "decision": body.Decision})
}

func (h *Handler) finishAccessReview(w http.ResponseWriter, r *http.Request) {
	me, _, ok := h.requirePerm(w, r, access.ManagePeople)
	if !ok {
		return
	}
	rev, ok := h.accessReviewFromPath(w, r)
	if !ok {
		return
	}
	if rev.FinishedAt.Valid {
		writeError(w, http.StatusConflict, msgReviewFinished)
		return
	}
	ctx := r.Context()
	n, err := h.q.CountUndecidedPeople(ctx, rev.ID)
	if err != nil {
		internalError(w, "count undecided", err)
		return
	}
	if n > 0 {
		word := "pessoas"
		if n == 1 {
			word = "pessoa"
		}
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Falta decidir sobre %d %s.", n, word))
		return
	}
	done, err := h.q.FinishAccessReview(ctx, sqlc.FinishAccessReviewParams{ID: rev.ID, FinishedBy: pgtype.Int8{Int64: me.ID, Valid: true}})
	if err != nil {
		internalError(w, "finish access review", err)
		return
	}
	if done == 0 {
		writeError(w, http.StatusConflict, msgReviewFinished)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": rev.ID, "finished": true})
}

// exportAccessReview is the proof for the IT auditor: who was reviewed,
// role, decision, who decided and when (Brasília time).
func (h *Handler) exportAccessReview(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := h.requirePerm(w, r, access.ManagePeople); !ok {
		return
	}
	rev, ok := h.accessReviewFromPath(w, r)
	if !ok {
		return
	}
	rows, err := h.q.AccessReviewPeople(r.Context(), rev.ID)
	if err != nil {
		internalError(w, "access review people", err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="revisao-de-acessos-%d.csv"`, rev.ID))
	w.Header().Set("Cache-Control", "no-store")
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"nome", "email", "cargo", "decisao", "decidido_por", "decidido_em"})
	for _, p := range rows {
		if !p.Decision.Valid {
			continue
		}
		decision := "continua"
		if p.Decision.String == "remove" {
			decision = "remover"
		}
		_ = cw.Write([]string{csvSafe(p.Name), csvSafe(p.Email), csvSafe(p.RoleName), decision, csvSafe(p.DecidedByName.String), p.DecidedAt.Time.In(brazilTime).Format("2006-01-02 15:04")})
	}
	cw.Flush()
}

// csvSafe keeps a spreadsheet from running a name as a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// remindAccessReview e-mails every active person who manages people once per
// due date, when the review is due. Without a mail sender nothing is claimed,
// so the reminder still goes once e-mail is configured.
func (h *Handler) remindAccessReview(ctx context.Context, now time.Time) {
	if h.mail == nil {
		return
	}
	dueAt, _, err := h.accessReviewDue(ctx)
	if err != nil {
		slog.Error("access review due", "err", err)
		return
	}
	if now.Before(dueAt) {
		return
	}
	claimed, err := h.q.ClaimAccessReviewReminder(ctx, ts(dueAt))
	if err != nil {
		slog.Error("claim access review reminder", "err", err)
		return
	}
	if claimed == 0 {
		return
	}
	people, err := h.q.ListActivePeopleManagers(ctx)
	if err != nil {
		slog.Error("access review managers", "err", err)
		return
	}
	text := "Está na hora da revisão de acessos do Ziv (" + h.companyLabel(ctx) + ").\n\n" +
		"Entre no Ziv, vá em Admin › Revisão de acessos e marque, para cada pessoa, se ela continua ou deve ser removida.\n" +
		"Ninguém perde o acesso sozinho: a revisão serve para conferir quem ainda deve entrar."
	if h.cfg.BaseURL != "" {
		text += "\n\n" + h.rootURL() + h.cookiePath()
	}
	for _, p := range people {
		if err := h.mail.Send(ctx, p.Email, "Está na hora da revisão de acessos do Ziv", text); err != nil {
			slog.Error("access review reminder", "person", p.ID, "err", err)
		}
	}
}
