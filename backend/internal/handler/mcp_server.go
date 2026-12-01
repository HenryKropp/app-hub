package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpInstructions is what Claude always reads about the Ziv (MCP A).
const mcpInstructions = `O Ziv é o lugar da empresa onde ficam os apps, os artifacts e as skills do time. Estas ferramentas agem como a pessoa que conectou o Claude: veem e fazem só o que ela pode no Ziv.

O Ziv já dá pronto:
- app: a pessoa aperta Rodar, preenche a tela de entradas e recebe os arquivos na pasta de saída;
- app com tela: fica no ar 24h num endereço próprio, para o time;
- artifact: uma página para ler (relatório, painel);
- cofre: as senhas e chaves de cada app, fora do código;
- agenda: rodar um app sozinho em dia e hora marcados.

Regras:
1. Programa para a empresa é feito para o Ziv desde o começo. Antes de escrever ou adaptar um, chame receita_app_ziv e siga.
2. Para registrar ou atualizar um app a partir de uma pasta, chame formato_do_app e siga o protocolo.
3. Antes de mexer num app, chame problemas com o app_id e conte à pessoa o que achar. Depois de publicar ou rodar, confira o resultado sozinho.
4. Se algo falhou, leia o log antes de mandar outra versão.
5. Fale com a pessoa nas palavras do Ziv (app, app com tela, artifact, execução, cofre, agenda, ficha), sem termos técnicos, e termine com o link. Quando a resposta de uma ferramenta trouxer mensagem_para_pessoa, use essa frase.
6. Se a situacao for "esperando_aprovacao", diga à pessoa quem precisa aprovar, com as palavras de mensagem; não reenvie para tentar passar na frente.
7. Antes de uma tarefa que pareça um processo repetido da empresa, veja em skills se já existe uma e use com usar_skill. Quando a pessoa pedir para guardar uma skill no Ziv, use guardar_skill.`

// mcpPersonFrom is the person a tool call acts for (0 outside MCP).
func mcpPersonFrom(ctx context.Context) int64 {
	id, _ := mcpPersonID(ctx)
	return id
}

// newMCPServer builds the MCP server for this company with all its tools.
func (h *Handler) newMCPServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "ziv", Version: "1"}, &mcp.ServerOptions{Instructions: mcpInstructions})
	h.registerMCPTools(s)
	return s
}

// mcpHTTP is the /mcp endpoint: an MCP server behind a bearer check. It keeps
// sessions so a tool can ask the person in the chat (elicitation, plano de
// teste); each session belongs to the person whose token opened it.
func (h *Handler) mcpHTTP() http.Handler {
	return h.mcpHTTPFor(h.newMCPServer())
}

func (h *Handler) mcpHTTPFor(s *mcp.Server) http.Handler {
	sdk := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{
		// Idle sessions close; Claude starts a new one on its own.
		SessionTimeout: 30 * time.Minute,
		// The endpoint needs a bearer token, and behind a proxy on the same
		// machine the public Host is never localhost.
		DisableLocalhostProtection: true,
		// The SDK default (4 MiB) is below what the screen allows: a 16 MiB
		// HTML plus JSON escaping and the tool call envelope.
		MaxRequestBodyBytes:          maxArtifactBody + 1<<20,
		PropagateRequestCancellation: true,
	})
	// The token was already checked below; this only tells the SDK whose
	// session it is, so another person's token can't use it.
	bound := auth.RequireBearerToken(func(ctx context.Context, _ string, _ *http.Request) (*auth.TokenInfo, error) {
		id, _ := mcpPersonID(ctx)
		return &auth.TokenInfo{UserID: strconv.FormatInt(id, 10), Expiration: time.Now().Add(time.Hour)}, nil
	}, nil)(sseKeepalive(sdk, mcpKeepaliveEvery))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if !strings.EqualFold(scheme, "Bearer") || !strings.HasPrefix(token, "ziv_") {
			token = ""
		}
		_, p, err := h.mcpConnection(r.Context(), token)
		if err != nil {
			if !errors.Is(err, errMCPUnauthorized) {
				internalError(w, "mcp connection", err)
				return
			}
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+h.mcpResourceMetadataURL()+`"`)
			writeError(w, http.StatusUnauthorized, "Conecte o Claude ao Ziv de novo.")
			return
		}
		bound.ServeHTTP(w, r.WithContext(withMCPPerson(r.Context(), p.ID)))
	})
}

// mcpResourceMetadataURL is <origin>/.well-known/oauth-protected-resource<basePath>/mcp.
func (h *Handler) mcpResourceMetadataURL() string {
	origin := strings.TrimRight(h.cfg.BaseURL, "/")
	if u, err := url.Parse(h.cfg.BaseURL); err == nil && u.Scheme != "" && u.Host != "" {
		origin = u.Scheme + "://" + u.Host
	}
	base := ""
	if h.workspace != nil {
		base = h.workspace.BasePath
	}
	return origin + "/.well-known/oauth-protected-resource" + base + "/mcp"
}

// mcpRoutes are the only API routes MCP tools may call: each one was
// reviewed for use by Claude. {id} matches digits only.
var mcpRoutes = []string{
	"GET /api/apps",
	"GET /api/apps/{id}",
	"POST /api/apps/{id}/runs",
	"GET /api/runs",
	"GET /api/runs/{id}",
	"GET /api/artifacts",
	"GET /api/artifacts/{id}",
	"POST /api/artifacts",
	"POST /api/artifacts/{id}/versions",
	"GET /api/areas",
	"POST /api/scripts/import",
	"POST /api/apps/{id}/sources",
	// enviar_versao, ver_versao, baixar_arquivo_teste (ADR 044): the test plan
	// is confirmed only on the site, and a draft is never published by hand here
	"POST /api/apps/{id}/drafts",
	"POST /api/apps/{id}/drafts/{id}/test",
	"GET /api/apps/{id}/drafts/{id}",
	"GET /api/apps/{id}/drafts/{id}/files",
	// enviar_chaves: names and state only; the values arrive by curl, never here
	"GET /api/apps/{id}/keys",
	// publicar_app_com_tela: the settings values (PUT …/shared/config) stay site-only
	"GET /api/apps/{id}/shared",
	"PUT /api/apps/{id}/shared",
	"GET /api/apps/{id}/shared/check",
	"GET /api/apps/{id}/shared/config",
	"POST /api/apps/{id}/shared/publish",
	"GET /api/apps/{id}/shared/deployments/{id}",
	// ver_log_app (MCP F1): read only, passwords masked, only for who sees the technical part
	"GET /api/apps/{id}/shared/logs",
	// apagar_chave (MCP F2): only after the person confirms; the value is never read
	"DELETE /api/apps/{id}/keys/{name}",
	// problemas (MCP F3a): the person's own schedules, read only
	"GET /api/me/schedules",
	// ver_versao (ADR 046): read only, who still has to approve the app
	"GET /api/apps/{id}/governance",
	// skills (ADR 052): list, read, record a use, store
	"GET /api/skills",
	"GET /api/skills/{id}",
	"GET /api/skills/{id}/files",
	"POST /api/skills/{id}/uses",
	"POST /api/skills",
	"POST /api/skills/{id}/versions",
}

var errMCPRoute = errors.New("mcp: rota não liberada para o Claude")

func mcpRouteAllowed(method, path string) bool {
	got := strings.Split(path, "/")
	for _, route := range mcpRoutes {
		m, pattern, _ := strings.Cut(route, " ")
		want := strings.Split(pattern, "/")
		if m != method || len(want) != len(got) {
			continue
		}
		ok := true
		for i, seg := range want {
			if seg == "{id}" {
				ok = got[i] != "" && strings.Trim(got[i], "0123456789") == ""
			} else if seg == "{name}" { // a key name: letters, digits and _
				ok = got[i] != "" && strings.Trim(got[i], "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_") == ""
			} else {
				ok = seg == got[i]
			}
			if !ok {
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// callAPI runs one API route internally as the MCP person in ctx (set by
// mcpHTTP, see withMCPPerson); without one the route answers 401. It goes
// straight to the route table, so everything Secure adds is bypassed: the
// browser checks, the rate limits, the audit and the portal guard against
// reading server folders. That is why only the routes in mcpRoutes may be
// called; any other route is refused with errMCPRoute.
func (h *Handler) callAPI(ctx context.Context, method, path string, body any) (int, []byte, error) {
	route, _, _ := strings.Cut(path, "?")
	if !mcpRouteAllowed(method, route) {
		return 0, nil, fmt.Errorf("%w: %s %s", errMCPRoute, method, route)
	}
	var rd io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rd = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, path, rd)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.api.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes(), nil
}

// apiError is the "error" text of an API JSON reply, or "".
func apiError(raw []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return ""
	}
	return e.Error
}
