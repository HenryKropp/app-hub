package handler

// E-mail code at sign-in (Segurança Fase 1, ADR 049). After the right
// password, a browser this person has never confirmed gets a 6-digit code by
// e-mail; once confirmed, the browser is known and is not asked again
// (Henry: no 30-day expiry). Without a mail sender the code is skipped, so
// nobody is locked out of a server where e-mail is not set up.

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/extlink"
)

const (
	trustedCookie    = "hub_trusted"
	trustedMaxAge    = 400 * 24 * 60 * 60 // the most browsers keep a cookie
	loginCodesPer15m = 5
)

// knownBrowser says whether this browser already confirmed a code for the
// person, and renews the cookie when it did.
func (h *Handler) knownBrowser(w http.ResponseWriter, r *http.Request, personID int64) bool {
	c, err := r.Cookie(trustedCookie)
	if err != nil || c.Value == "" {
		return false
	}
	n, err := h.q.TouchTrustedBrowser(r.Context(), sqlc.TouchTrustedBrowserParams{Token: extlink.Hash(c.Value), PersonID: personID})
	if err != nil {
		slog.Warn("touch trusted browser", "err", err)
		return false
	}
	if n == 0 {
		return false
	}
	h.setTrustedCookie(w, c.Value)
	return true
}

func (h *Handler) setTrustedCookie(w http.ResponseWriter, value string) {
	http.SetCookie(w, &http.Cookie{
		Name: trustedCookie, Value: value, Path: h.cookiePath(), MaxAge: trustedMaxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: h.cfg.SecureCookies(),
	})
}

// rememberBrowser marks this browser as known for the person.
func (h *Handler) rememberBrowser(w http.ResponseWriter, r *http.Request, q *sqlc.Queries, personID int64) error {
	token, err := randomToken()
	if err != nil {
		return err
	}
	_, ua := auditOrigin(r)
	if err := q.CreateTrustedBrowser(r.Context(), sqlc.CreateTrustedBrowserParams{Token: extlink.Hash(token), PersonID: personID, UserAgent: ua}); err != nil {
		return err
	}
	h.setTrustedCookie(w, token)
	return nil
}

// forgetBrowsers makes every browser of the person ask for a code again.
func forgetBrowsers(ctx context.Context, q *sqlc.Queries, personID int64) error {
	return q.DeletePersonTrustedBrowsers(ctx, personID)
}

// forgetOtherBrowsers keeps only this browser known (keepToken is the raw
// hub_trusted cookie; empty forgets all).
func forgetOtherBrowsers(ctx context.Context, q *sqlc.Queries, personID int64, keepToken string) error {
	if keepToken == "" {
		return forgetBrowsers(ctx, q, personID)
	}
	return q.DeletePersonTrustedBrowsersExcept(ctx, sqlc.DeletePersonTrustedBrowsersExceptParams{PersonID: personID, KeepToken: keepToken})
}

func currentTrustedToken(r *http.Request) string {
	if c, err := r.Cookie(trustedCookie); err == nil {
		return c.Value
	}
	return ""
}

func (h *Handler) companyLabel(ctx context.Context) string {
	if h.workspace != nil && h.workspace.Name != "" {
		return h.workspace.Name
	}
	var name string
	if err := h.q.SecurityDB().QueryRow(ctx, `SELECT company_name FROM hub_settings WHERE id=TRUE`).Scan(&name); err == nil && name != "" {
		return name
	}
	return "Ziv"
}

func (h *Handler) sendLoginCode(ctx context.Context, p sqlc.Person, code string) error {
	text := "Seu código de acesso ao Ziv (" + h.companyLabel(ctx) + "): " + code + "\n\n" +
		"Ele vale por 10 minutos. Se não foi você que tentou entrar, troque sua senha."
	return h.mail.Send(ctx, p.Email, "Seu código de acesso ao Ziv", text)
}

// askLoginCode sends a code and answers the browser with the challenge.
func (h *Handler) askLoginCode(w http.ResponseWriter, r *http.Request, p sqlc.Person) {
	n, err := h.q.CountRecentLoginChallenges(r.Context(), p.ID)
	if err != nil {
		internalError(w, "count login codes", err)
		return
	}
	if n >= loginCodesPer15m {
		w.Header().Set("Retry-After", "900")
		writeError(w, http.StatusTooManyRequests, "Muitos códigos pedidos. Aguarde alguns minutos e tente novamente.")
		return
	}
	challenge, err := randomToken()
	if err != nil {
		internalError(w, "challenge", err)
		return
	}
	code := extlink.NewCode()
	if err := h.q.CreateLoginChallenge(r.Context(), sqlc.CreateLoginChallengeParams{
		ID: extlink.Hash(challenge), PersonID: p.ID, CodeHash: extlink.Hash(code),
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(extlink.CodeTTL), Valid: true},
	}); err != nil {
		internalError(w, "create login code", err)
		return
	}
	if err := h.sendLoginCode(r.Context(), p, code); err != nil {
		slog.Warn("send login code", "err", err)
		_, _ = h.q.SecurityDB().Exec(r.Context(), `DELETE FROM login_challenges WHERE id=$1`, extlink.Hash(challenge))
		writeError(w, http.StatusBadGateway, "Não consegui enviar o código. Tente de novo.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"needs_code": true, "challenge": challenge, "email_hint": extlink.MaskEmail(p.Email)})
}

const wrongLoginCode = "Código errado ou vencido. Confira o e-mail ou peça outro."

func (h *Handler) confirmLoginCode(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Challenge string `json:"challenge"`
		Code      string `json:"code"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	id := extlink.Hash(b.Challenge)
	row, err := h.q.ReserveLoginCodeTry(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, wrongLoginCode)
		return
	}
	if err != nil {
		internalError(w, "reserve login code", err)
		return
	}
	if subtle.ConstantTimeCompare([]byte(row.CodeHash), []byte(extlink.Hash(b.Code))) != 1 {
		writeError(w, http.StatusUnauthorized, wrongLoginCode)
		return
	}
	p, err := h.q.GetPerson(r.Context(), row.PersonID)
	if err != nil || p.DisabledAt.Valid {
		writeError(w, http.StatusUnauthorized, wrongLoginCode)
		return
	}
	// The company may have required Microsoft/Google after the code was sent.
	if provider, err := h.ssoRequiredProvider(r.Context(), p); err != nil {
		internalError(w, "sso required", err)
		return
	} else if provider != "" {
		writeError(w, http.StatusForbidden, "Sua empresa pede para entrar com "+providerLabel(provider)+".")
		return
	}
	err = h.q.InTx(r.Context(), func(q *sqlc.Queries) error {
		n, err := q.UseLoginChallenge(r.Context(), id)
		if err != nil {
			return err
		}
		if n == 0 {
			return pgx.ErrNoRows
		}
		return h.rememberBrowser(w, r, q, p.ID)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, wrongLoginCode)
		return
	}
	if err != nil {
		internalError(w, "use login code", err)
		return
	}
	h.finishLogin(w, r, p, "password")
}

func (h *Handler) resendLoginCode(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Challenge string `json:"challenge"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if h.mail == nil {
		writeError(w, http.StatusServiceUnavailable, "O envio de e-mail não está ligado.")
		return
	}
	code := extlink.NewCode()
	personID, err := h.q.ResendLoginChallenge(r.Context(), sqlc.ResendLoginChallengeParams{
		ID: extlink.Hash(b.Challenge), CodeHash: extlink.Hash(code),
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(extlink.CodeTTL), Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		w.Header().Set("Retry-After", "900")
		writeError(w, http.StatusTooManyRequests, "Não dá para reenviar este código. Entre de novo com sua senha.")
		return
	}
	if err != nil {
		internalError(w, "resend login code", err)
		return
	}
	p, err := h.q.GetPerson(r.Context(), personID)
	if err != nil || p.DisabledAt.Valid {
		writeError(w, http.StatusTooManyRequests, "Não dá para reenviar este código. Entre de novo com sua senha.")
		return
	}
	if err := h.sendLoginCode(r.Context(), p, code); err != nil {
		slog.Warn("resend login code", "err", err)
		writeError(w, http.StatusBadGateway, "Não consegui enviar o código. Tente de novo.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// finishLogin opens the session and answers with the person.
func (h *Handler) finishLogin(w http.ResponseWriter, r *http.Request, p sqlc.Person, method string) {
	if err := h.startSession(w, r, p.ID, method); err != nil {
		internalError(w, "session", err)
		return
	}
	out, err := h.personOut(r.Context(), p)
	if err != nil {
		internalError(w, "person", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
