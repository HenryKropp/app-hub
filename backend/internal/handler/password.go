package handler

// "Esqueci minha senha" and "Trocar a senha" (Segurança Fase 1, ADR 050).
// The forgot link is valid for 30 minutes and works once; only its hash is
// stored. Resetting or changing the password ends the other sessions and
// known browsers, and an e-mail tells the person the password changed. An
// administrator never sets someone else's password: the person uses forgot.

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/crypto/bcrypt"

	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/extlink"
)

const (
	resetTTL           = 30 * time.Minute
	resetsPerHour      = 3
	forgotAnswer       = "Se houver uma conta com esse e-mail, enviamos um link para criar uma senha nova."
	forgotNoMail       = "O envio de e-mail não está ligado. Peça ao administrador da sua empresa."
	resetLinkBad       = "Este link não vale mais. Peça um novo em \"Esqueci minha senha\"."
	ssoRequiredMessage = "Sua empresa pede que você entre com a conta Microsoft ou Google."
)

// ResetLink is one company's "criar senha nova" link. URL is a path
// ("/w/<slug>/redefinir-senha#token=…"); the e-mail makes it absolute.
type ResetLink struct{ CompanyName, URL string }

var errResetRefused = errors.New("reset refused")

// ssoRequiredFor says whether this company makes the person sign in with
// Microsoft/Google only (then no password).
func (h *Handler) ssoRequiredFor(ctx context.Context, p sqlc.Person) (bool, error) {
	provider, err := h.ssoRequiredProvider(ctx, p)
	return provider != "", err
}

// IssuePasswordReset creates a reset link when the e-mail has an active
// account here (with or without a password: that is how SSO-only people
// create one). ok is false when there is nothing to send, including when
// the person already asked 3 times in the last hour.
func (h *Handler) IssuePasswordReset(ctx context.Context, email string) (link string, ok bool, err error) {
	email = strings.ToLower(strings.TrimSpace(email))
	p, err := h.q.GetPersonByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if p.DisabledAt.Valid {
		return "", false, nil
	}
	if sso, err := h.ssoRequiredFor(ctx, p); err != nil || sso {
		return "", false, err
	}
	n, err := h.q.CountRecentPasswordResets(ctx, p.ID)
	if err != nil {
		return "", false, err
	}
	if n >= resetsPerHour {
		return "", false, nil
	}
	token, err := randomToken()
	if err != nil {
		return "", false, err
	}
	if err := h.q.CreatePasswordReset(ctx, sqlc.CreatePasswordResetParams{
		Token: extlink.Hash(token), PersonID: p.ID,
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(resetTTL), Valid: true},
	}); err != nil {
		return "", false, err
	}
	return h.basePath() + "/redefinir-senha#token=" + token, true, nil
}

func (h *Handler) basePath() string {
	if h.workspace != nil {
		return h.workspace.BasePath
	}
	return ""
}

// rootURL is the Ziv's address without the company path.
func (h *Handler) rootURL() string {
	return strings.TrimSuffix(strings.TrimRight(h.cfg.BaseURL, "/"), h.basePath())
}

// forgotPassword answers "Esqueci minha senha" inside one company.
func (h *Handler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	h.answerForgot(w, r, func(ctx context.Context, email string) ([]ResetLink, error) {
		link, ok, err := h.IssuePasswordReset(ctx, email)
		if err != nil || !ok {
			return nil, err
		}
		return []ResetLink{{CompanyName: h.companyLabel(ctx), URL: link}}, nil
	})
}

// entryForgotPassword answers "Esqueci minha senha" at the main entry: one
// e-mail with a link for every company where the e-mail has an account.
func (h *Handler) entryForgotPassword(w http.ResponseWriter, r *http.Request) {
	if h.workspace != nil && h.workspace.BasePath != "" {
		writeError(w, http.StatusForbidden, "Use a entrada principal do Ziv.")
		return
	}
	if h.workspace != nil && h.workspace.ForgotPassword != nil {
		h.answerForgot(w, r, h.workspace.ForgotPassword)
		return
	}
	h.forgotPassword(w, r)
}

func (h *Handler) answerForgot(w http.ResponseWriter, r *http.Request, issue func(context.Context, string) ([]ResetLink, error)) {
	var b struct {
		Email string `json:"email"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if h.mail == nil {
		writeError(w, http.StatusServiceUnavailable, forgotNoMail)
		return
	}
	email := strings.ToLower(strings.TrimSpace(b.Email))
	if strings.Contains(email, "@") {
		links, err := issue(r.Context(), email)
		if err != nil {
			internalError(w, "issue password reset", err)
			return
		}
		if len(links) > 0 {
			// Sent in the background: waiting for the provider would make a real
			// account answer slower than an unknown one. A failure is only logged
			// (same answer either way).
			sender, text := h.mail, h.resetMailText(links)
			h.mailSends.Add(1)
			go func() {
				defer h.mailSends.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				if err := sender.Send(ctx, email, "Criar uma senha nova no Ziv", text); err != nil {
					slog.Warn("send password reset", "err", err)
				}
			}()
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": forgotAnswer})
}

func (h *Handler) resetMailText(links []ResetLink) string {
	var b strings.Builder
	b.WriteString("Recebemos um pedido para criar uma senha nova no Ziv.\n\n")
	if len(links) == 1 {
		b.WriteString("Use o link abaixo. Ele vale por 30 minutos e serve uma vez.\n\n")
	} else {
		b.WriteString("Você tem conta em mais de uma empresa. Use o link da empresa que quiser. Cada link vale por 30 minutos e serve uma vez.\n\n")
	}
	for _, l := range links {
		url := l.URL
		if strings.HasPrefix(url, "/") {
			url = h.rootURL() + url
		}
		b.WriteString(l.CompanyName + ": " + url + "\n")
	}
	b.WriteString("\nSe não foi você que pediu, ignore este e-mail. Sua senha continua a mesma.")
	return b.String()
}

func passwordRuleMessage(pw string) string {
	switch {
	case len(pw) < 8:
		return "A senha precisa ter pelo menos 8 caracteres."
	case len(pw) > 72:
		return "A senha pode ter no máximo 72 bytes."
	}
	return ""
}

// sendPasswordNotice tells the person the password changed (best effort).
func (h *Handler) sendPasswordNotice(ctx context.Context, p sqlc.Person) {
	if h.mail == nil {
		return
	}
	text := "Sua senha foi trocada no Ziv (" + h.companyLabel(ctx) + ").\n\n" +
		"Se não foi você, use \"Esqueci minha senha\" na tela de entrada para criar uma senha nova e avise o administrador da sua empresa."
	if err := h.mail.Send(ctx, p.Email, "Sua senha do Ziv foi trocada", text); err != nil {
		slog.Warn("send password notice", "err", err)
	}
}

// resetPassword uses a forgot link: sets the password, ends every session
// and known browser, remembers this browser and opens a session (no code:
// the link already proved the e-mail).
func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if msg := passwordRuleMessage(b.Password); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(b.Password), 12)
	if err != nil {
		internalError(w, "hash", err)
		return
	}
	var p sqlc.Person
	err = h.q.InTx(r.Context(), func(q *sqlc.Queries) error {
		personID, err := q.UsePasswordReset(r.Context(), extlink.Hash(b.Token))
		if errors.Is(err, pgx.ErrNoRows) {
			return errResetRefused
		}
		if err != nil {
			return err
		}
		if p, err = q.GetPerson(r.Context(), personID); err != nil {
			return err
		}
		if p.DisabledAt.Valid {
			return errResetRefused
		}
		if sso, err := h.ssoRequiredFor(r.Context(), p); err != nil {
			return err
		} else if sso {
			return errResetRefused
		}
		if err := q.SetPersonPassword(r.Context(), sqlc.SetPersonPasswordParams{ID: p.ID, PasswordHash: string(hash)}); err != nil {
			return err
		}
		if err := q.CancelPersonPasswordResets(r.Context(), p.ID); err != nil {
			return err
		}
		if err := endPersonSessions(r.Context(), q, p.ID, ""); err != nil {
			return err
		}
		if err := forgetBrowsers(r.Context(), q, p.ID); err != nil {
			return err
		}
		return h.rememberBrowser(w, r, q, p.ID)
	})
	if errors.Is(err, errResetRefused) {
		writeError(w, http.StatusBadRequest, resetLinkBad)
		return
	}
	if err != nil {
		internalError(w, "reset password", err)
		return
	}
	h.sendPasswordNotice(r.Context(), p)
	h.finishLogin(w, r, p, "reset")
}

// changePassword is Configurações → Senha: keeps this session and browser,
// ends the others.
func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	me, ok := h.currentPerson(w, r)
	if !ok {
		return
	}
	var b struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	keep := currentSessionToken(r)
	if keep == "" {
		writeError(w, http.StatusBadRequest, "Abra o Ziv no navegador para trocar a senha.")
		return
	}
	if sso, err := h.ssoRequiredFor(r.Context(), me); err != nil {
		internalError(w, "sso required", err)
		return
	} else if sso {
		writeError(w, http.StatusForbidden, ssoRequiredMessage)
		return
	}
	if me.PasswordHash == "" {
		writeError(w, http.StatusBadRequest, `Você ainda não tem senha. Use "Esqueci minha senha" para criar uma.`)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(me.PasswordHash), []byte(b.Current)) != nil {
		writeError(w, http.StatusBadRequest, "A senha atual não confere.")
		return
	}
	if msg := passwordRuleMessage(b.Password); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(b.Password), 12)
	if err != nil {
		internalError(w, "hash", err)
		return
	}
	if err := h.q.InTx(r.Context(), func(q *sqlc.Queries) error {
		if err := q.SetPersonPassword(r.Context(), sqlc.SetPersonPasswordParams{ID: me.ID, PasswordHash: string(hash)}); err != nil {
			return err
		}
		if err := q.CancelPersonPasswordResets(r.Context(), me.ID); err != nil {
			return err
		}
		if err := endPersonSessions(r.Context(), q, me.ID, keep); err != nil {
			return err
		}
		return forgetOtherBrowsers(r.Context(), q, me.ID, currentTrustedToken(r))
	}); err != nil {
		internalError(w, "change password", err)
		return
	}
	h.sendPasswordNotice(r.Context(), me)
	w.WriteHeader(http.StatusNoContent)
}
