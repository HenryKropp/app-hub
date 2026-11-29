// Package porteiro holds the files the Ziv and the porteiro (the box every
// app's internet goes through) use to talk: the rules the Ziv writes, one
// file per app network, and the log the porteiro writes, one file per hour.
package porteiro

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HenryKropp/app-hub/backend/internal/egress"
)

// RulesFile is one app network's rules.
type RulesFile struct {
	Workspace string   `json:"workspace"`
	AppID     int64    `json:"app_id"`
	Test      bool     `json:"test"`
	Subnet    string   `json:"subnet"` // the network's range: who is asking
	AppIP     string   `json:"app_ip"` // the box's address, for the way in
	Block     bool     `json:"block"`
	Allowed   []string `json:"allowed"`
	Forbidden []string `json:"forbidden"`
}

// Rules is the part the proxy decides with.
func (f RulesFile) Rules() egress.Rules {
	return egress.Rules{Allowed: f.Allowed, Forbidden: f.Forbidden, Block: f.Block}
}

var networkRe = regexp.MustCompile(`^ziv-apps-(?:(w[0-9a-f]{11})-)?([0-9]+)(-teste)?$`)

// ParseNetwork reads an app network name: ziv-apps-[<company key>-]<id>[-teste].
func ParseNetwork(name string) (workspace string, appID int64, test bool, ok bool) {
	m := networkRe.FindStringSubmatch(name)
	if m == nil {
		return "", 0, false, false
	}
	id, err := strconv.ParseInt(m[2], 10, 64)
	if err != nil || id <= 0 {
		return "", 0, false, false
	}
	return m[1], id, m[3] != "", true
}

func rulesDir(dir string) string { return filepath.Join(dir, "regras") }
func logDir(dir string) string   { return filepath.Join(dir, "registro") }

// writeAtomic writes b to name through a temporary file and a rename, so a
// reader never sees half a file.
func writeAtomic(name string, b []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(name), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	_ = tmp.Chmod(mode) // Windows (tests) has no modes
	if err := tmp.Close(); err != nil {
		return err
	}
	// Windows refuses a rename over a file someone is reading; the server is
	// Linux, but tests run here too.
	for i := 0; ; i++ {
		err = os.Rename(tmp.Name(), name)
		if err == nil || i == 50 {
			return err
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// WriteRules writes dir/regras/<network>.json.
func WriteRules(dir, network string, f RulesFile) error {
	if _, _, _, ok := ParseNetwork(network); !ok {
		return fmt.Errorf("porteiro: rede inválida %q", network)
	}
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(rulesDir(dir), network+".json"), b, 0o644)
}

// RemoveRules deletes a network's rules; a missing file is fine.
func RemoveRules(dir, network string) error {
	if _, _, _, ok := ParseNetwork(network); !ok {
		return fmt.Errorf("porteiro: rede inválida %q", network)
	}
	err := os.Remove(filepath.Join(rulesDir(dir), network+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// LoadRules reads every network's rules. A file that does not parse is
// skipped (its network gets no rule, so its connections are closed).
func LoadRules(dir string) (map[string]RulesFile, error) {
	entries, err := os.ReadDir(rulesDir(dir))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]RulesFile{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string]RulesFile{}
	for _, e := range entries {
		network, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || e.IsDir() {
			continue
		}
		if _, _, _, ok := ParseNetwork(network); !ok {
			continue
		}
		b, err := os.ReadFile(filepath.Join(rulesDir(dir), e.Name()))
		if err != nil {
			continue
		}
		var f RulesFile
		if json.Unmarshal(b, &f) == nil {
			out[network] = f
		}
	}
	return out, nil
}

// LogWriter appends entries to dir/registro/AAAAMMDD-HH.jsonl (UTC hour).
type LogWriter struct {
	Dir string
	mu  sync.Mutex
}

func (w *LogWriter) Write(e egress.Entry) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := os.MkdirAll(logDir(w.Dir), 0o755); err != nil {
		return err
	}
	name := filepath.Join(logDir(w.Dir), time.Now().UTC().Format("20060102-15")+".jsonl")
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b) // one write per line: lines never interleave
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// keepLogs is how long a fully read log file stays.
const keepLogs = 48 * time.Hour

// LogReader reads the log from where it stopped; State is a file that keeps
// how far each log file was read.
type LogReader struct {
	Dir   string
	State string
}

// Next returns the complete lines written since the last call and deletes
// log files read to the end and older than 48 hours.
func (r *LogReader) Next() ([]egress.Entry, error) {
	offsets := map[string]int64{}
	if b, err := os.ReadFile(r.State); err == nil {
		_ = json.Unmarshal(b, &offsets)
	}
	entries, err := os.ReadDir(logDir(r.Dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var out []egress.Entry
	next := map[string]int64{}
	for _, name := range names {
		path := filepath.Join(logDir(r.Dir), name)
		off := offsets[name]
		got, newOff, size, mod, err := readFrom(path, off)
		if err != nil {
			next[name] = off
			continue
		}
		out = append(out, got...)
		if newOff == size && time.Since(mod) > keepLogs {
			_ = os.Remove(path)
			continue
		}
		next[name] = newOff
	}
	b, _ := json.Marshal(next)
	if err := writeAtomic(r.State, b, 0o600); err != nil {
		return out, err
	}
	return out, nil
}

// readFrom reads the complete lines of path after off.
func readFrom(path string, off int64) ([]egress.Entry, int64, int64, time.Time, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, off, 0, time.Time{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, off, 0, time.Time{}, err
	}
	if off > info.Size() {
		off = 0 // the file was replaced
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return nil, off, 0, time.Time{}, err
	}
	data, err := io.ReadAll(bufio.NewReader(f))
	if err != nil {
		return nil, off, 0, time.Time{}, err
	}
	end := bytes.LastIndexByte(data, '\n')
	if end < 0 {
		return nil, off, info.Size(), info.ModTime(), nil
	}
	var out []egress.Entry
	for _, line := range bytes.Split(data[:end], []byte("\n")) {
		var e egress.Entry
		if len(bytes.TrimSpace(line)) > 0 && json.Unmarshal(line, &e) == nil {
			out = append(out, e)
		}
	}
	return out, off + int64(end) + 1, info.Size(), info.ModTime(), nil
}
