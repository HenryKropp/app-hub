package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/HenryKropp/app-hub/backend/internal/egress"
	"github.com/HenryKropp/app-hub/backend/internal/manifest"
	"github.com/HenryKropp/app-hub/backend/internal/risk"
	"github.com/HenryKropp/app-hub/backend/internal/versions"
)

// A version whose code or ficha uses a site the company forbade is never
// saved, by any path (Fase 2, "apps acessando fora").

// errForbiddenSites is returned by paths that do not answer the request
// themselves (a version found in the folder).
type errForbiddenSites struct{ Sites []string }

func (e errForbiddenSites) Error() string { return forbiddenMsg(e.Sites) }

func forbiddenMsg(sites []string) string {
	return "Este app usa " + sites[0] + ", que a empresa proibiu. Tire o site do código e da ficha, ou peça à TI."
}

// forbiddenSites lists the sites of rs on the company's forbidden list.
func (h *Handler) forbiddenSites(ctx context.Context, rs risk.Set) ([]string, error) {
	if len(rs.Domains) == 0 {
		return nil, nil
	}
	rows, err := h.q.ListForbiddenSites(ctx)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	list := make([]string, len(rows))
	for i, r := range rows {
		list[i] = r.Host
	}
	var out []string
	for _, d := range rs.Domains {
		if egress.IsForbidden(d, list) {
			out = append(out, d)
		}
	}
	return out, nil
}

// writeForbiddenSites answers 422 site_proibido.
func writeForbiddenSites(w http.ResponseWriter, sites []string) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"code": "site_proibido", "error": forbiddenMsg(sites), "sites": sites})
}

// refuseForbidden answers w and returns true when rs uses a forbidden site.
func (h *Handler) refuseForbidden(w http.ResponseWriter, ctx context.Context, rs risk.Set) bool {
	sites, err := h.forbiddenSites(ctx, rs)
	if err != nil {
		internalError(w, "forbidden sites", err)
		return true
	}
	if len(sites) > 0 {
		writeForbiddenSites(w, sites)
		return true
	}
	return false
}

// writeIfForbidden answers w when err is errForbiddenSites.
func writeIfForbidden(w http.ResponseWriter, err error) bool {
	var f errForbiddenSites
	if errors.As(err, &f) {
		writeForbiddenSites(w, f.Sites)
		return true
	}
	return false
}

// riskOfSnapshot reads the risk of a recorded version from its stored code.
func (h *Handler) riskOfSnapshot(ctx context.Context, m manifest.Manifest, snap versions.Snapshot) (risk.Set, error) {
	files := map[string][]byte{}
	for _, f := range snap {
		if f.SHA256 == "" || f.Size > 200<<10 {
			continue
		}
		b, err := h.q.GetCodeBlob(ctx, f.SHA256)
		if err != nil {
			continue // not a code file: its content was never kept
		}
		files[f.Path] = b
	}
	return risk.Of(m, files), nil
}
