package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/HenryKropp/app-hub/backend/internal/skillpack"
)

// Skills pelo Claude (ADR 052): list, use, read a file and store. The Claude
// sees only the skills the person sees; every use is recorded.

// maxSkillInline is how much a skill may carry inside the tool call (works
// on claude.ai and the phone); bigger ones go by preparar_envio.
const maxSkillInline = 200 << 10

type skillsIn struct {
	Texto string `json:"texto,omitempty" jsonschema:"palavras para procurar no nome, descrição, área ou etiquetas; vazio lista todas"`
}

type skillItem struct {
	ID        int64  `json:"id"`
	Nome      string `json:"nome"`
	Descricao string `json:"descricao"`
	Area      string `json:"area"`
	TemScript bool   `json:"tem_script"`
	Link      string `json:"link"`
}

func (h *Handler) visibleSkills(ctx context.Context) ([]skillSummaryJSON, string) {
	var list []skillSummaryJSON
	_, _, msg := h.toolAPI(ctx, "GET", "/api/skills", nil, &list)
	return list, msg
}

func (h *Handler) toolSkills(ctx context.Context, _ *mcp.CallToolRequest, in skillsIn) (*mcp.CallToolResult, any, error) {
	list, msg := h.visibleSkills(ctx)
	if msg != "" {
		return toolFail(msg)
	}
	words := strings.Fields(foldText(in.Texto))
	found := []skillItem{}
	for _, s := range list {
		hay := foldText(strings.Join(append([]string{s.Name, s.Description, s.Area}, s.Tags...), " "))
		ok := true
		for _, w := range words {
			ok = ok && strings.Contains(hay, w)
		}
		if ok {
			found = append(found, skillItem{ID: s.ID, Nome: s.Name, Descricao: s.Description, Area: s.Area, TemScript: s.HasScript, Link: h.mcpLink("/skills/%d", s.ID)})
		}
	}
	var b strings.Builder
	if len(found) == 0 {
		b.WriteString("Não achei skills no Ziv com essa busca.")
	} else {
		fmt.Fprintf(&b, "%d skill(s) no Ziv:\n", len(found))
		for _, s := range found {
			fmt.Fprintf(&b, "- %s (id %d, %s): %s\n", s.Nome, s.ID, s.Area, s.Descricao)
		}
		b.WriteString("Para usar, chame usar_skill com o id ou o nome.")
	}
	return toolOK(b.String(), map[string]any{"skills": found})
}

type usarSkillIn struct {
	SkillID int64  `json:"skill_id,omitempty" jsonschema:"o id da skill"`
	Nome    string `json:"nome,omitempty" jsonschema:"o nome da skill, se não souber o id"`
}

// skillByIDOrName finds the skill by id or by exact name (ignoring case) among
// those the person sees.
func (h *Handler) skillByIDOrName(ctx context.Context, id int64, name string) (int64, string) {
	if id != 0 {
		return id, ""
	}
	want := foldText(strings.TrimSpace(name))
	if want == "" {
		return 0, "Diga qual skill: skill_id ou nome."
	}
	list, msg := h.visibleSkills(ctx)
	if msg != "" {
		return 0, msg
	}
	for _, s := range list {
		if foldText(s.Name) == want {
			return s.ID, ""
		}
	}
	return 0, "Não achei a skill " + fmt.Sprintf("%q", name) + " no Ziv, ou você não tem acesso a ela. Use skills para ver as que existem."
}

func (h *Handler) toolUsarSkill(ctx context.Context, _ *mcp.CallToolRequest, in usarSkillIn) (*mcp.CallToolResult, any, error) {
	id, msg := h.skillByIDOrName(ctx, in.SkillID, in.Nome)
	if msg != "" {
		return toolFail(msg)
	}
	var d skillDetailJSON
	if _, _, msg := h.toolAPI(ctx, "GET", fmt.Sprintf("/api/skills/%d", id), nil, &d); msg != "" {
		return toolFail(msg)
	}
	if _, _, msg := h.auditedAPI(ctx, "POST", fmt.Sprintf("/api/skills/%d/uses", id), "POST /api/skills/{id}/uses", nil, nil); msg != "" {
		return toolFail(msg)
	}
	others := []string{}
	for _, f := range d.Files {
		if f.Path != skillpack.SkillFile {
			others = append(others, f.Path)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Skill %q do Ziv, versão %d. Siga as instruções abaixo.\n\n%s\n", d.Name, d.Current, d.SkillMD)
	if len(others) > 0 {
		fmt.Fprintf(&b, "\nArquivos de apoio (leia com arquivo_skill quando as instruções pedirem): %s\n", strings.Join(others, ", "))
	}
	if d.HasScript {
		b.WriteString("Esta skill tem script: antes de rodar um script dela no computador, diga à pessoa o que ele faz.\n")
	}
	return toolOK(b.String(), map[string]any{"skill_id": d.ID, "nome": d.Name, "versao": d.Current, "skill_md": d.SkillMD, "arquivos": others})
}

type arquivoSkillIn struct {
	SkillID int64  `json:"skill_id" jsonschema:"o id da skill"`
	Caminho string `json:"caminho" jsonschema:"o caminho do arquivo, como usar_skill listou"`
}

func (h *Handler) toolArquivoSkill(ctx context.Context, _ *mcp.CallToolRequest, in arquivoSkillIn) (*mcp.CallToolResult, any, error) {
	var f skillpack.File
	route := fmt.Sprintf("/api/skills/%d/files?path=%s", in.SkillID, url.QueryEscape(in.Caminho))
	if _, _, msg := h.toolAPI(ctx, "GET", route, nil, &f); msg != "" {
		return toolFail(msg)
	}
	return toolOK(f.Content, map[string]any{"caminho": f.Path, "conteudo": f.Content})
}

type guardarSkillFile struct {
	Caminho  string `json:"caminho" jsonschema:"caminho dentro da pasta da skill, por exemplo SKILL.md ou modelos/email.md"`
	Conteudo string `json:"conteudo" jsonschema:"o texto do arquivo"`
}

type guardarSkillIn struct {
	SkillID           int64              `json:"skill_id,omitempty" jsonschema:"para mandar uma versão nova de uma skill que já existe"`
	Arquivos          []guardarSkillFile `json:"arquivos,omitempty" jsonschema:"os arquivos da pasta da skill, com o SKILL.md; até 200 KB no total"`
	Envio             int64              `json:"envio,omitempty" jsonschema:"para skill maior: o número que preparar_envio devolveu, depois do curl"`
	Area              string             `json:"area,omitempty" jsonschema:"o nome da área; sem ela, a área da pessoa (só para skill nova)"`
	Etiquetas         []string           `json:"etiquetas,omitempty" jsonschema:"palavras para achar depois (só para skill nova)"`
	Nota              string             `json:"nota,omitempty" jsonschema:"o que mudou nesta versão"`
	ConfirmarSegredos bool               `json:"confirmar_segredos,omitempty" jsonschema:"true só depois que a pessoa confirmar que pode guardar mesmo com possíveis senhas ou chaves"`
}

func (h *Handler) toolGuardarSkill(ctx context.Context, _ *mcp.CallToolRequest, in guardarSkillIn) (*mcp.CallToolResult, any, error) {
	if (len(in.Arquivos) == 0) == (in.Envio == 0) {
		return toolFail("Mande os arquivos da skill em arquivos (até 200 KB) ou, para uma skill maior, o número do envio em envio.")
	}
	files := []skillpack.File{}
	var upID int64 // the envio is used up only when the skill is saved
	if in.Envio != 0 {
		up, res, msg := h.envioFiles(ctx, in.Envio)
		if msg != "" {
			return toolFail(msg)
		}
		names := make([]string, 0, len(res.Files))
		for name := range res.Files {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			body := res.Files[name]
			// Checked here: JSON would silently turn binary bytes into text.
			if !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0 {
				return toolFail("Só entram arquivos de texto na skill. Tire " + name + " da pasta e prepare um envio novo.")
			}
			files = append(files, skillpack.File{Path: name, Content: string(body)})
		}
		upID = up.ID
	} else {
		total := 0
		for _, f := range in.Arquivos {
			total += len(f.Conteudo)
			files = append(files, skillpack.File{Path: f.Caminho, Content: f.Conteudo})
		}
		if total > maxSkillInline {
			return toolFail("Skill grande: passa de 200 KB. Use preparar_envio, mande a pasta com o curl e chame guardar_skill com envio.")
		}
	}
	body := map[string]any{"files": files, "note": in.Nota, "confirm_secrets": in.ConfirmarSegredos}
	var (
		d      skillDetailJSON
		status int
		raw    []byte
		msg    string
	)
	if in.SkillID != 0 {
		status, raw, msg = h.auditedAPI(ctx, "POST", fmt.Sprintf("/api/skills/%d/versions", in.SkillID), "POST /api/skills/{id}/versions", body, &d)
	} else {
		areaID, areaMsg := h.artifactArea(ctx, in.Area)
		if areaMsg != "" {
			return toolFail(areaMsg)
		}
		tags := in.Etiquetas
		if tags == nil {
			tags = []string{}
		}
		body["area_id"], body["tags"] = areaID, tags
		status, raw, msg = h.auditedAPI(ctx, "POST", "/api/skills", "POST /api/skills", body, &d)
	}
	if msg != "" {
		var e struct {
			Code        string `json:"code"`
			SecretCount int    `json:"secret_count"`
		}
		_ = json.Unmarshal(raw, &e)
		if status == http.StatusConflict && e.Code == "skill_secrets_confirmation_required" {
			return toolFail(fmt.Sprintf("O Ziv achou %d trecho(s) na skill que parecem senhas ou chaves. Nada foi guardado. "+
				"Tire esses trechos, ou pergunte à pessoa se quer guardar mesmo assim; "+
				"só se ela confirmar, chame guardar_skill de novo com confirmar_segredos: true. Nunca mostre os valores na conversa.", e.SecretCount))
		}
		return toolFail(msg)
	}
	if upID != 0 {
		if err := h.q.UseMCPUpload(context.WithoutCancel(ctx), upID); err != nil {
			slog.Error("mcp use upload", "err", err)
		}
	}
	link := h.mcpLink("/skills/%d", d.ID)
	who := "Para abrir para a empresa, peça ao líder da área"
	if len(d.Leaders) > 0 {
		who += " (" + strings.Join(d.Leaders, ", ") + ")"
	}
	seen := "A skill já aparece para a área " + d.Area + ". " + who + "."
	if !d.Restricted {
		seen = "A skill já aparece para a empresa toda."
	}
	text := fmt.Sprintf("Guardei a skill %q no Ziv, versão %d. %s\nLink: %s", d.Name, d.Current, seen, link)
	return toolOK(text, map[string]any{"skill_id": d.ID, "nome": d.Name, "versao": d.Current, "link": link,
		"mensagem_para_pessoa": fmt.Sprintf("Guardei a skill %q no Ziv. %s Link: %s", d.Name, seen, link)})
}
