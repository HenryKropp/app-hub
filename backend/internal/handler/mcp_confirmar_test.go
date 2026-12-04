package handler

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// elicitSession is toolSession for a client that could show a box: asked
// counts the boxes the Ziv opened (it must never open one, ADR 057).
func elicitSession(t *testing.T, c *client, answer func(*mcp.ElicitRequest) (*mcp.ElicitResult, error)) (*mcp.ClientSession, *atomic.Int32) {
	t.Helper()
	asked := &atomic.Int32{}
	client := mcp.NewClient(&mcp.Implementation{Name: "teste", Version: "1"}, &mcp.ClientOptions{
		ElicitationHandler: func(_ context.Context, r *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
			asked.Add(1)
			return answer(r)
		},
	})
	s, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   c.srv.URL + "/mcp",
		HTTPClient: &http.Client{Transport: bearerTransport{newMCPCode(t, c).Code}},
		MaxRetries: -1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, asked
}

func accept(*mcp.ElicitRequest) (*mcp.ElicitResult, error) {
	return &mcp.ElicitResult{Action: "accept", Content: map[string]any{}}, nil
}

func planVia(t *testing.T, appID int64) string {
	t.Helper()
	var via string
	_ = testPool.QueryRow(context.Background(), "SELECT confirmed_via FROM app_test_plans WHERE app_id = $1", appID).Scan(&via)
	return via
}

// The plan comes as organized text plus the site link; nothing is confirmed
// in the chat, even by a client that would accept a box (ADR 057).
func TestChatPlanAsTextOnEnviar(t *testing.T) {
	c, h := newPoolClient(t)
	setupAdmin(t, c)
	pairComputer(t, c, "PC")
	s, asked := elicitSession(t, c, accept)
	appID, draftID, text := enviarNovo(t, h, s)
	if asked.Load() != 0 {
		t.Fatalf("the Ziv opened %d boxes", asked.Load())
	}
	if planVia(t, appID) != "" {
		t.Fatalf("plan confirmed via %q", planVia(t, appID))
	}
	link := "http://hub.test/apps/" + itoa(appID) + "/plano-de-teste"
	for _, want := range []string{
		`**Plano de teste de "Conta CNPJs"**`,
		"- Onde roda: no computador de quem confirmar",
		"- Acessa: nada externo",
		"- Pula: nada",
		"- Chaves do Cofre: nada",
		"Confirme aqui (o responsável pelo app ou um administrador): " + link,
		"Não confirme pela pessoa",
		"Depois acompanhe com ver_versao.",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %q", want, text)
		}
	}
	if d := draftRow(t, h, draftID); d.Stage != "esperando_confirmacao" {
		t.Fatalf("stage %q", d.Stage)
	}
}

// ver_versao shows the same plan while it waits.
func TestChatPlanAsTextOnVer(t *testing.T) {
	c, h := newPoolClient(t)
	setupAdmin(t, c)
	s, asked := elicitSession(t, c, accept)
	appID, draftID, _ := enviarNovo(t, h, s)
	_, text, out := callTool(t, s, "ver_versao", map[string]any{"app_id": appID, "versao": draftID})
	// Claude Code hands Claude only the structured answer: the plan must be
	// there too (Henry's test, 2026-12-04).
	if p, _ := out["plano_de_teste"].(string); !strings.Contains(p, "- Onde roda:") || !strings.Contains(p, "sem resumir") || !strings.Contains(p, "/plano-de-teste") {
		t.Fatalf("structured plan %q", p)
	}
	if asked.Load() != 0 || planVia(t, appID) != "" {
		t.Fatalf("asked %d via %q", asked.Load(), planVia(t, appID))
	}
	if !strings.Contains(text, `**Plano de teste de "Conta CNPJs"**`) || !strings.Contains(text, "/apps/"+itoa(appID)+"/plano-de-teste") {
		t.Fatalf("text %q", text)
	}
	// The plan comes right after the situation line, with the order to copy
	// it as is (Henry's test of 2026-12-04: Claude had summarized it away).
	plan := strings.Index(text, "**Plano de teste")
	if !strings.Contains(text, "sem resumir") || plan < 0 || strings.Count(text[:plan], "\n") > 3 {
		t.Fatalf("plan not at the top: %q", text)
	}
}
