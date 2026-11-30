package skillpack

import (
	"strings"
	"testing"
)

const okMD = "---\nname: PDF em tabela\ndescription: Converte PDF\n---\nPasso 1"

func TestBuildMinimal(t *testing.T) {
	p, err := Build(map[string][]byte{"SKILL.md": []byte(okMD)})
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "PDF em tabela" || p.Description != "Converte PDF" || len(p.Files) != 1 || p.HasScript {
		t.Fatalf("%+v", p)
	}
}

func TestBuildStripsTopFolder(t *testing.T) {
	p, err := Build(map[string][]byte{"pdf/SKILL.md": []byte(okMD), "pdf/modelo.csv": []byte("a,b")})
	if err != nil {
		t.Fatal(err)
	}
	if p.Files[0].Path != "SKILL.md" || p.Files[1].Path != "modelo.csv" {
		t.Fatalf("%+v", p.Files)
	}
}

func TestBuildHasScript(t *testing.T) {
	p, err := Build(map[string][]byte{"SKILL.md": []byte(okMD), "scripts/run.py": []byte("print(1)")})
	if err != nil || !p.HasScript {
		t.Fatalf("%v %+v", err, p)
	}
	if !IsScript("a/b.PS1") || IsScript("notas.md") {
		t.Fatal("IsScript")
	}
}

func TestBuildRefusesBinary(t *testing.T) {
	_, err := Build(map[string][]byte{"SKILL.md": []byte(okMD), "logo.png": []byte("\x89PNG\x00")})
	if err == nil || !strings.Contains(err.Error(), "logo.png") {
		t.Fatalf("%v", err)
	}
}

func TestBuildNeedsSkillMD(t *testing.T) {
	_, err := Build(map[string][]byte{"leia.md": []byte(okMD)})
	if err == nil || !strings.Contains(err.Error(), "SKILL.md") {
		t.Fatalf("%v", err)
	}
}

func TestBuildNeedsName(t *testing.T) {
	_, err := Build(map[string][]byte{"SKILL.md": []byte("Passo 1 sem topo")})
	if err == nil || !strings.Contains(err.Error(), "name:") {
		t.Fatalf("%v", err)
	}
	_, err = Build(map[string][]byte{"SKILL.md": []byte("---\ndescription: x\n---\nPasso")})
	if err == nil || !strings.Contains(err.Error(), "name:") {
		t.Fatalf("%v", err)
	}
}

func TestBuildRefusesUnsafePath(t *testing.T) {
	_, err := Build(map[string][]byte{"SKILL.md": []byte(okMD), "../fora.md": []byte("x")})
	if err == nil {
		t.Fatal("unsafe path accepted")
	}
}

func TestBuildDropsSecretFiles(t *testing.T) {
	p, err := Build(map[string][]byte{"SKILL.md": []byte(okMD), ".env": []byte("A=1")})
	if err != nil || len(p.Files) != 1 {
		t.Fatalf("%v %+v", err, p.Files)
	}
}

func TestBuildCountsSecrets(t *testing.T) {
	p, err := Build(map[string][]byte{"SKILL.md": []byte(okMD), "uso.py": []byte("client('ghp_0123456789abcdefghijklmnopqrstuvwxyz')")})
	if err != nil || p.SecretCount == 0 {
		t.Fatalf("%v %+v", err, p)
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	p, err := Build(map[string][]byte{"SKILL.md": []byte(okMD), "run.sh": []byte("echo")})
	if err != nil {
		t.Fatal(err)
	}
	q, err := Decode(Encode(p))
	if err != nil || q.Name != p.Name || len(q.Files) != 2 || !q.HasScript || q.Size != p.Size {
		t.Fatalf("%v %+v", err, q)
	}
}

// Windows ignores case: skill.md would overwrite SKILL.md on the PC.
func TestBuildRefusesCaseCollisions(t *testing.T) {
	for _, other := range []string{"skill.md", "Skill.MD", "a/b.txt"} {
		files := map[string][]byte{"SKILL.md": []byte(okMD), "A/B.txt": []byte("1"), other: []byte("x")}
		if other != "a/b.txt" {
			delete(files, "A/B.txt")
		}
		_, err := Build(files)
		if err == nil || !strings.Contains(err.Error(), "maiúscula") {
			t.Fatalf("%s: %v", other, err)
		}
	}
}
