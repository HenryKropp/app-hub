package engine

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func hasPair(args []string, a, b string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == a && args[i+1] == b {
			return true
		}
	}
	return false
}

func TestStartArgsWithBlock(t *testing.T) {
	s := StartSpec{Name: "ziv-x-1", Image: "img", Network: "ziv-apps-1", Port: 8080, MemoryMB: 128, CPUs: 0.5,
		Labels: map[string]string{Label: "1"}, Egress: &Egress{Block: true, PorteiroIP: "10.89.0.2"}}
	args := startArgs(s, "/tmp/env")
	if slices.Contains(args, "-p") || slices.Contains(args, "--add-host") {
		t.Fatalf("a blocked box must have no published port nor host gateway: %v", args)
	}
	if !hasPair(args, "--label", EntradaLabel+"=porteiro") || !hasPair(args, "--label", PortLabel+"=8080") {
		t.Fatalf("entry labels missing: %v", args)
	}
	if args[len(args)-1] != "img" {
		t.Fatalf("image must be last: %v", args)
	}
}

func TestStartArgsWithoutBlockAsToday(t *testing.T) {
	for _, eg := range []*Egress{nil, {Block: false, PorteiroIP: "10.89.0.2"}} {
		args := startArgs(StartSpec{Name: "ziv-x-1", Image: "img", Network: "ziv-apps-1", Port: 8080, MemoryMB: 128, CPUs: 0.5, Egress: eg}, "/tmp/env")
		if !hasPair(args, "-p", "127.0.0.1::8080") || !hasPair(args, "--add-host", "host.containers.internal:host-gateway") {
			t.Fatalf("%v", args)
		}
		if slices.Contains(args, EntradaLabel+"=porteiro") {
			t.Fatalf("%v", args)
		}
	}
}

func TestNetworkCreateArgs(t *testing.T) {
	labels := map[string]string{Label: "1", WorkspaceLabel: "w0123456789a"}
	on := networkCreateArgs("ziv-apps-w0123456789a-1", labels, true)
	if !slices.Contains(on, "--internal") || !hasPair(on, "-o", "isolate=true") || on[len(on)-1] != "ziv-apps-w0123456789a-1" {
		t.Fatalf("%v", on)
	}
	if !hasPair(on, "--label", WorkspaceLabel+"=w0123456789a") {
		t.Fatalf("%v", on)
	}
	if off := networkCreateArgs("ziv-apps-1", map[string]string{Label: "1"}, false); slices.Contains(off, "--internal") {
		t.Fatalf("%v", off)
	}
}

func TestEnsurePorteiroArgs(t *testing.T) {
	args := porteiroRunArgs("localhost/ziv/porteiro:latest", "/srv/ziv/porteiro")
	for _, p := range [][2]string{
		{"--name", PorteiroName}, {"--label", InfraLabel + "=porteiro"}, {"--cap-drop", "ALL"},
		{"--security-opt", "no-new-privileges"}, {"--pids-limit", "64"}, {"--memory", "64m"},
		{"-p", "127.0.0.1:3130:3130"}, {"-v", "/srv/ziv/porteiro:/porteiro:Z"}, {"--restart", "always"},
		{"--userns", "keep-id:uid=65534,gid=65534"},
	} {
		if !hasPair(args, p[0], p[1]) {
			t.Fatalf("missing %s %s in %v", p[0], p[1], args)
		}
	}
	if !slices.Contains(args, "--read-only") || args[len(args)-1] != "localhost/ziv/porteiro:latest" {
		t.Fatalf("%v", args)
	}
	for _, a := range args {
		if strings.HasPrefix(a, Label+"=") {
			t.Fatalf("the porteiro must not look like an app box: %v", args)
		}
	}
}

func TestPorteiroDownIsErrPorteiro(t *testing.T) {
	p := NewPodman("ziv-no-such-podman-binary", WithPorteiro("img", t.TempDir()))
	err := p.EnsurePorteiro(context.Background())
	if !errors.Is(err, ErrPorteiro) {
		t.Fatalf("%v", err)
	}
	if _, err := p.PrepareEgress(context.Background(), "ziv-apps-1", map[string]string{Label: "1"}, true); !errors.Is(err, ErrPorteiro) && !errors.Is(err, ErrUnavailable) {
		t.Fatalf("prepare %v", err)
	}
}

func TestPorteiroToken(t *testing.T) {
	dir := t.TempDir()
	a, err := porteiroToken(dir)
	if err != nil || len(a) != 64 {
		t.Fatalf("%q %v", a, err)
	}
	if b, _ := porteiroToken(dir); b != a {
		t.Fatal("token must be kept")
	}
}

func TestFakePrepareEgress(t *testing.T) {
	f := NewFake()
	eg, err := f.PrepareEgress(context.Background(), "ziv-apps-1", map[string]string{Label: "1"}, true)
	if err != nil || eg.PorteiroIP != "10.0.0.2" || !eg.Block || eg.Subnet == "" {
		t.Fatalf("%+v %v", eg, err)
	}
	s := Scoped(f, "w0123456789a")
	if _, err := s.PrepareEgress(context.Background(), "ziv-apps-1", map[string]string{Label: "1"}, true); !errors.Is(err, ErrOtherWorkspace) {
		t.Fatalf("another company's network: %v", err)
	}
}
