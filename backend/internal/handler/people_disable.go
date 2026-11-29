package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/HenryKropp/app-hub/backend/internal/access"
	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
)

// idleComputerLimit is how long a paired computer may stay silent before it
// must be paired again (Fase 0 de segurança).
const idleComputerLimit = 90 * 24 * time.Hour

// disablePerson takes a person out of the company without deleting anything:
// no sign-in, and every session, Claude connection and paired computer ends.
func (h *Handler) disablePerson(w http.ResponseWriter, r *http.Request) {
	me, acc, p, ok := h.personToToggle(w, r)
	if !ok {
		return
	}
	if !h.turnOffPerson(w, r.Context(), me, acc, p) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": p.ID, "disabled": true})
}

// turnOffPerson is the one place a person is disabled (Equipe and the access
// review): it refuses oneself, someone with more permissions and the last
// manager, then ends every session, known browser, computer and Claude
// connection. On refusal it has already answered w.
func (h *Handler) turnOffPerson(w http.ResponseWriter, ctx context.Context, me sqlc.Person, acc *access.Person, p sqlc.Person) bool {
	cur, err := h.q.GetRole(ctx, p.RoleID)
	if err != nil {
		internalError(w, "get role", err)
		return false
	}
	if !holdsAll(acc, cur.Permissions) {
		writeError(w, http.StatusForbidden, "Você não pode desativar quem tem mais permissões que você.")
		return false
	}
	if p.ID == me.ID {
		writeError(w, http.StatusBadRequest, "Você não pode desativar a si mesmo.")
		return false
	}
	if isManager(cur.Permissions) {
		n, err := h.q.CountManagersExceptPerson(ctx, p.ID)
		if err != nil {
			internalError(w, "count managers", err)
			return false
		}
		if n == 0 {
			writeError(w, http.StatusConflict, lastManager)
			return false
		}
	}
	err = h.q.InTx(ctx, func(q *sqlc.Queries) error {
		if _, err := q.SetPersonDisabled(ctx, sqlc.SetPersonDisabledParams{ID: p.ID, Disabled: true}); err != nil {
			return err
		}
		if err := q.DeletePersonSessions(ctx, p.ID); err != nil {
			return err
		}
		if err := forgetBrowsers(ctx, q, p.ID); err != nil {
			return err
		}
		if err := q.RevokePersonComputers(ctx, p.ID); err != nil {
			return err
		}
		return q.RevokePersonMCPConnections(ctx, p.ID)
	})
	if err != nil {
		internalError(w, "disable person", err)
		return false
	}
	return true
}

// enablePerson lets a disabled person sign in again; computers and Claude
// connections stay ended and are connected anew.
func (h *Handler) enablePerson(w http.ResponseWriter, r *http.Request) {
	_, _, p, ok := h.personToToggle(w, r)
	if !ok {
		return
	}
	if _, err := h.q.SetPersonDisabled(r.Context(), sqlc.SetPersonDisabledParams{ID: p.ID, Disabled: false}); err != nil {
		internalError(w, "enable person", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": p.ID, "disabled": false})
}

// personToToggle checks that the caller manages people and holds every
// permission of the person's role, like changing the role does.
func (h *Handler) personToToggle(w http.ResponseWriter, r *http.Request) (sqlc.Person, *access.Person, sqlc.Person, bool) {
	me, acc, ok := h.requirePerm(w, r, access.ManagePeople)
	if !ok {
		return sqlc.Person{}, nil, sqlc.Person{}, false
	}
	id, _ := pathID(r)
	p, err := h.q.GetPerson(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Pessoa não encontrada.")
		return sqlc.Person{}, nil, sqlc.Person{}, false
	}
	if err != nil {
		internalError(w, "get person", err)
		return sqlc.Person{}, nil, sqlc.Person{}, false
	}
	role, err := h.q.GetRole(r.Context(), p.RoleID)
	if err != nil {
		internalError(w, "get role", err)
		return sqlc.Person{}, nil, sqlc.Person{}, false
	}
	if !holdsAll(acc, role.Permissions) {
		writeError(w, http.StatusForbidden, "Você não pode desativar quem tem mais permissões que você.")
		return sqlc.Person{}, nil, sqlc.Person{}, false
	}
	return me, acc, p, true
}

// revokeIdleComputers ends the access of computers silent for 90 days.
func (h *Handler) revokeIdleComputers(ctx context.Context, now time.Time) {
	n, err := h.q.RevokeIdleComputers(ctx, ts(now.Add(-idleComputerLimit)))
	if err != nil {
		slog.Error("revoke idle computers", "err", err)
		return
	}
	if n > 0 {
		slog.Info("idle computers revoked", "count", n)
	}
}
