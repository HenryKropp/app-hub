package handler

import (
	"context"
	"strings"
	"testing"
)

func skillFiles(md string) []map[string]any {
	return []map[string]any{{"caminho": "SKILL.md", "conteudo": md}, {"caminho": "modelo.csv", "conteudo": "a,b"}}
}

func TestToolGuardarEUsarSkill(t *testing.T) {
	_, ana, _, _ := team(t)
	s := toolSession(t, ana)
	res, text, out := callTool(t, s, "guardar_skill", map[string]any{"arquivos": skillFiles(skillMD), "etiquetas": []string{"pdf"}})
	if res.IsError {
		t.Fatalf("guardar: %q", text)
	}
	id := int64(out["skill_id"].(float64))
	if !strings.Contains(text, "PDF em tabela") || !strings.Contains(text, "/skills/") {
		t.Fatalf("guardar text %q", text)
	}
	var origin string
	if err := testPool.QueryRow(context.Background(), `SELECT origin FROM skills WHERE id = $1`, id).Scan(&origin); err != nil || origin != "mcp" {
		t.Fatalf("origin %q %v", origin, err)
	}

	res, text, out = callTool(t, s, "usar_skill", map[string]any{"nome": "pdf em TABELA"})
	if res.IsError || !strings.Contains(text, "Passo 1: leia o PDF.") || !strings.Contains(text, "modelo.csv") {
		t.Fatalf("usar: %v %q", res.IsError, text)
	}
	var uses int
	if err := testPool.QueryRow(context.Background(), `SELECT count(*) FROM skill_uses WHERE skill_id = $1 AND channel = 'mcp'`, id).Scan(&uses); err != nil || uses != 1 {
		t.Fatalf("uses %d %v", uses, err)
	}

	res, text, _ = callTool(t, s, "arquivo_skill", map[string]any{"skill_id": id, "caminho": "modelo.csv"})
	if res.IsError || !strings.Contains(text, "a,b") {
		t.Fatalf("arquivo: %q", text)
	}

	res, text, _ = callTool(t, s, "skills", map[string]any{"texto": "planilha"})
	if res.IsError || !strings.Contains(text, "PDF em tabela") {
		t.Fatalf("skills: %q", text)
	}

	// New version through skill_id.
	md2 := strings.Replace(skillMD, "Passo 1", "Passo novo", 1)
	res, text, out = callTool(t, s, "guardar_skill", map[string]any{"skill_id": id, "arquivos": skillFiles(md2), "nota": "mudei"})
	if res.IsError || out["versao"].(float64) != 2 {
		t.Fatalf("versão: %q %v", text, out)
	}
}

func TestToolUsarSkillHiddenFromOutsider(t *testing.T) {
	_, ana, bia, _ := team(t)
	createSkill(t, ana, skillBody(skillMD))
	s := toolSession(t, bia)
	res, text, _ := callTool(t, s, "usar_skill", map[string]any{"nome": "PDF em tabela"})
	if !res.IsError || !strings.Contains(text, "Não achei") {
		t.Fatalf("outsider usar: %v %q", res.IsError, text)
	}
	res, text, _ = callTool(t, s, "skills", nil)
	if res.IsError || strings.Contains(text, "PDF em tabela") {
		t.Fatalf("outsider skills: %q", text)
	}
}

func TestToolGuardarSkillTooBigInline(t *testing.T) {
	_, ana, _, _ := team(t)
	s := toolSession(t, ana)
	big := skillMD + strings.Repeat("x", maxSkillInline)
	res, text, _ := callTool(t, s, "guardar_skill", map[string]any{"arquivos": []map[string]any{{"caminho": "SKILL.md", "conteudo": big}}})
	if !res.IsError || !strings.Contains(text, "preparar_envio") {
		t.Fatalf("big: %v %q", res.IsError, text)
	}
}

func TestToolGuardarSkillSecrets(t *testing.T) {
	_, ana, _, _ := team(t)
	s := toolSession(t, ana)
	files := []map[string]any{{"caminho": "SKILL.md", "conteudo": skillMD}, {"caminho": "uso.md", "conteudo": "client('ghp_0123456789abcdefghijklmnopqrstuvwxyz')"}}
	res, text, _ := callTool(t, s, "guardar_skill", map[string]any{"arquivos": files})
	if !res.IsError || !strings.Contains(text, "confirmar_segredos") {
		t.Fatalf("secrets: %v %q", res.IsError, text)
	}
	res, text, _ = callTool(t, s, "guardar_skill", map[string]any{"arquivos": files, "confirmar_segredos": true})
	if res.IsError {
		t.Fatalf("confirmed: %q", text)
	}
}

func TestBuscarFindsSkill(t *testing.T) {
	_, ana, _, _ := team(t)
	createSkill(t, ana, skillBody(skillMD))
	s := toolSession(t, ana)
	res, text, _ := callTool(t, s, "buscar", map[string]any{"texto": "pdf", "tipo": "skill"})
	if res.IsError || !strings.Contains(text, "PDF em tabela") {
		t.Fatalf("buscar: %q", text)
	}
}
