package porteiro

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/HenryKropp/app-hub/backend/internal/egress"
)

func TestRulesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	f := RulesFile{Workspace: "w0123456789a", AppID: 12, Subnet: "10.89.1.0/24", AppIP: "10.89.1.5", Block: true,
		Allowed: []string{"api.x.com"}, Forbidden: []string{"wetransfer.com"}}
	if err := WriteRules(dir, "ziv-apps-w0123456789a-12", f); err != nil {
		t.Fatal(err)
	}
	all, err := LoadRules(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := all["ziv-apps-w0123456789a-12"]
	if !ok || got.AppID != 12 || got.Subnet != f.Subnet || !got.Block || got.Allowed[0] != "api.x.com" || got.Forbidden[0] != "wetransfer.com" {
		t.Fatalf("%+v", all)
	}
	if err := RemoveRules(dir, "ziv-apps-w0123456789a-12"); err != nil {
		t.Fatal(err)
	}
	if all, _ := LoadRules(dir); len(all) != 0 {
		t.Fatalf("after remove %+v", all)
	}
	if err := RemoveRules(dir, "ziv-apps-99"); err != nil {
		t.Fatal("removing a missing file must not fail")
	}
	if err := WriteRules(dir, "../fora", f); err == nil {
		t.Fatal("bad network name accepted")
	}
}

func TestRulesNeverHalfWritten(t *testing.T) {
	dir := t.TempDir()
	big := RulesFile{AppID: 1, Subnet: "10.89.1.0/24"}
	for i := 0; i < 2000; i++ {
		big.Allowed = append(big.Allowed, "site-numero-muito-comprido.exemplo.com")
	}
	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				if err := WriteRules(dir, "ziv-apps-1", big); err != nil {
					t.Error(err)
					return
				}
			}
		}
	}()
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(filepath.Join(dir, "regras", "ziv-apps-1.json"))
		if err != nil {
			continue
		}
		var f RulesFile
		if err := json.Unmarshal(b, &f); err != nil {
			close(stop)
			wg.Wait()
			t.Fatalf("half-written file: %v", err)
		}
	}
	close(stop)
	wg.Wait()
}

func TestLogReaderCompleteLinesAndOffset(t *testing.T) {
	dir := t.TempDir()
	w := &LogWriter{Dir: dir}
	now := time.Now()
	if err := w.Write(egress.Entry{Scope: "ziv-apps-1", Host: "a.com", Port: 443, Decision: egress.Passed, Start: now, End: now}); err != nil {
		t.Fatal(err)
	}
	r := &LogReader{Dir: dir, State: filepath.Join(dir, "estado.json")}
	got, err := r.Next()
	if err != nil || len(got) != 1 || got[0].Host != "a.com" {
		t.Fatalf("%+v %v", got, err)
	}
	// A line still being written is left for the next read.
	name := filepath.Join(dir, "registro", now.UTC().Format("20060102-15")+".jsonl")
	fh, _ := os.OpenFile(name, os.O_APPEND|os.O_WRONLY, 0o644)
	fh.WriteString(`{"scope":"ziv-apps-1","host":"b.c`)
	fh.Close()
	if got, err := r.Next(); err != nil || len(got) != 0 {
		t.Fatalf("partial line read: %+v %v", got, err)
	}
	fh, _ = os.OpenFile(name, os.O_APPEND|os.O_WRONLY, 0o644)
	fh.WriteString(`om","port":443,"decision":"passou"}` + "\n")
	fh.Close()
	// A new reader picks up where the state file says.
	r2 := &LogReader{Dir: dir, State: filepath.Join(dir, "estado.json")}
	if got, err := r2.Next(); err != nil || len(got) != 1 || got[0].Host != "b.com" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestLogReaderRemovesOldFiles(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "registro"), 0o755)
	old := filepath.Join(dir, "registro", "20000101-00.jsonl")
	os.WriteFile(old, []byte(`{"host":"a.com","port":443,"decision":"passou"}`+"\n"), 0o644)
	past := time.Now().Add(-72 * time.Hour)
	os.Chtimes(old, past, past)
	r := &LogReader{Dir: dir, State: filepath.Join(dir, "estado.json")}
	if got, err := r.Next(); err != nil || len(got) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old file read and kept")
	}
}

func TestParseNetwork(t *testing.T) {
	cases := []struct {
		name string
		ws   string
		id   int64
		test bool
		ok   bool
	}{
		{"ziv-apps-12", "", 12, false, true},
		{"ziv-apps-w0123456789a-12", "w0123456789a", 12, false, true},
		{"ziv-apps-12-teste", "", 12, true, true},
		{"ziv-apps-w0123456789a-7-teste", "w0123456789a", 7, true, true},
		{"ziv-apps-", "", 0, false, false},
		{"podman", "", 0, false, false},
		{"ziv-apps-wabc-12", "", 0, false, false},
		{"ziv-apps-12-outro", "", 0, false, false},
	}
	for _, c := range cases {
		ws, id, test, ok := ParseNetwork(c.name)
		if ws != c.ws || id != c.id || test != c.test || ok != c.ok {
			t.Errorf("ParseNetwork(%q) = %q %d %v %v", c.name, ws, id, test, ok)
		}
	}
}
