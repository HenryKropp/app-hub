package handler

// Connected devices (Segurança Fase 1, ADR 050): each person sees where they
// are signed in and can end any of those sessions; a manager can sign a
// person out everywhere without disabling them.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/HenryKropp/app-hub/backend/internal/access"
	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
)

// currentSessionToken is the browser's session cookie, or "".
func currentSessionToken(r *http.Request) string {
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value
	}
	return ""
}

// endPersonSessions deletes the person's sessions, except the one whose raw
// token is keepToken (empty ends all). q may be bound to a transaction.
func endPersonSessions(ctx context.Context, q *sqlc.Queries, personID int64, keepToken string) error {
	if keepToken == "" {
		return q.DeletePersonSessions(ctx, personID)
	}
	return q.DeletePersonSessionsExcept(ctx, sqlc.DeletePersonSessionsExceptParams{PersonID: personID, KeepToken: keepToken})
}

type deviceOut struct {
	ID         int64     `json:"id"`
	IP         string    `json:"ip"`
	UserAgent  string    `json:"user_agent"`
	Method     string    `json:"method"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
	Current    bool      `json:"current"`
}

// mySessions lists the browser sessions of the signed-in person. Claude
// (MCP) callers have no browser session and get only the browser ones.
func (h *Handler) mySessions(w http.ResponseWriter, r *http.Request) {
	me, ok := h.currentPerson(w, r)
	if !ok {
		return
	}
	rows, err := h.q.ListPersonSessions(r.Context(), sqlc.ListPersonSessionsParams{PersonID: me.ID, CurrentToken: currentSessionToken(r)})
	if err != nil {
		internalError(w, "list sessions", err)
		return
	}
	out := make([]deviceOut, 0, len(rows))
	for _, s := range rows {
		out = append(out, deviceOut{ID: s.ID, IP: s.Ip, UserAgent: s.UserAgent, Method: s.Method, CreatedAt: s.CreatedAt.Time, LastUsedAt: s.LastUsedAt.Time, Current: s.Current})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) endMySession(w http.ResponseWriter, r *http.Request) {
	me, ok := h.currentPerson(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "Aparelho não encontrado.")
		return
	}
	n, err := h.q.DeletePersonSession(r.Context(), sqlc.DeletePersonSessionParams{ID: id, PersonID: me.ID})
	if err != nil {
		internalError(w, "end session", err)
		return
	}
	if n == 0 {
		writeError(w, http.StatusNotFound, "Aparelho não encontrado.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) endMyOtherSessions(w http.ResponseWriter, r *http.Request) {
	me, ok := h.currentPerson(w, r)
	if !ok {
		return
	}
	keep := currentSessionToken(r)
	if keep == "" {
		// Called from Claude (no browser): there is no "this device" to keep.
		writeError(w, http.StatusBadRequest, "Abra o Ziv no navegador para sair dos outros aparelhos.")
		return
	}
	if err := h.q.InTx(r.Context(), func(q *sqlc.Queries) error {
		if err := endPersonSessions(r.Context(), q, me.ID, keep); err != nil {
			return err
		}
		return forgetOtherBrowsers(r.Context(), q, me.ID, currentTrustedToken(r))
	}); err != nil {
		internalError(w, "end other sessions", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// endPersonSessionsRoute signs a person out of every browser. Computers and
// Claude connections stay (that is what "desativar" is for).
func (h *Handler) endPersonSessionsRoute(w http.ResponseWriter, r *http.Request) {
	_, acc, ok := h.requirePerm(w, r, access.ManagePeople)
	if !ok {
		return
	}
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "Pessoa não encontrada.")
		return
	}
	if !h.mayActOnPerson(w, r.Context(), acc, id, "Você não pode encerrar as sessões de quem tem mais permissões que você.") {
		return
	}
	if err := h.q.InTx(r.Context(), func(q *sqlc.Queries) error {
		if err := endPersonSessions(r.Context(), q, id, ""); err != nil {
			return err
		}
		return forgetBrowsers(r.Context(), q, id)
	}); err != nil {
		internalError(w, "end person sessions", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// mayActOnPerson says whether the caller may act on person id (sign out,
// release the company account): the person exists and has no permission
// the caller lacks (the holdsAll rule of disable and role change). On
// refusal it has already answered w (404, or 403 with refused).
func (h *Handler) mayActOnPerson(w http.ResponseWriter, ctx context.Context, acc *access.Person, id int64, refused string) bool {
	p, err := h.q.GetPerson(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Pessoa não encontrada.")
		return false
	}
	if err != nil {
		internalError(w, "get person", err)
		return false
	}
	role, err := h.q.GetRole(ctx, p.RoleID)
	if err != nil {
		internalError(w, "get role", err)
		return false
	}
	if !holdsAll(acc, role.Permissions) {
		writeError(w, http.StatusForbidden, refused)
		return false
	}
	return true
}
