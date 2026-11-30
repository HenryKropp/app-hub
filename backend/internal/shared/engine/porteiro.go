package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// DefaultPorteiroImage is the porteiro image when the config names none.
const DefaultPorteiroImage = "localhost/ziv/porteiro:latest"

// WithPorteiro sets the porteiro's image and the folder it shares with the
// Ziv (rules, log, token). Without it PrepareEgress fails with ErrPorteiro.
func WithPorteiro(image, dir string) Option {
	return func(p *Podman) {
		if image == "" {
			image = DefaultPorteiroImage
		}
		p.porteiroImage, p.porteiroDir = image, dir
		p.entradas = &Entradas{Addr: "127.0.0.1:" + strconv.Itoa(PorteiroPort), Token: func() (string, error) { return porteiroToken(dir) }}
	}
}

// porteiroToken reads (or creates) dir/token: 32 random bytes in hex, 0600.
func porteiroToken(dir string) (string, error) {
	name := filepath.Join(dir, "token")
	if b, err := os.ReadFile(name); err == nil && len(strings.TrimSpace(string(b))) == 64 {
		return strings.TrimSpace(string(b)), nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(raw)
	if err := os.WriteFile(name, []byte(tok+"\n"), 0o600); err != nil {
		return "", err
	}
	return tok, nil
}

// porteiroRunArgs is the podman run line of the porteiro box. It runs as
// 65534 inside, mapped to the Ziv's own user so it can write the shared
// folder, with every lock an app box has and a read-only root.
func porteiroRunArgs(image, dir string) []string {
	return []string{"run", "-d", "--name", PorteiroName, "--label", InfraLabel + "=porteiro",
		"--userns", "keep-id:uid=65534,gid=65534",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only",
		"--pids-limit", "64", "--memory", "64m",
		"--add-host", "host.containers.internal:host-gateway",
		"-p", "127.0.0.1:" + strconv.Itoa(PorteiroPort) + ":" + strconv.Itoa(PorteiroPort),
		"-v", dir + ":/porteiro:Z", "--restart", "always", image}
}

// porteiroBox inspects the porteiro: whether it exists, runs, its image, and
// whether it really is the porteiro (InfraLabel).
func (p *Podman) porteiroBox(ctx context.Context) (exists, running bool, image string, err error) {
	out, err := p.run(ctx, shortTimeout, nil, "container", "inspect", "--format",
		`{{index .Config.Labels "`+InfraLabel+`"}}|{{.State.Running}}|{{.ImageName}}`, "--", PorteiroName)
	if errors.Is(err, ErrNotFound) {
		return false, false, "", nil
	}
	if err != nil {
		return false, false, "", err
	}
	parts := strings.SplitN(strings.TrimSpace(string(out)), "|", 3)
	if len(parts) != 3 || parts[0] != "porteiro" {
		return true, false, "", errors.New("recusado: existe uma caixa ziv-porteiro que não é o porteiro")
	}
	return true, parts[1] == "true", parts[2], nil
}

// EnsurePorteiro makes sure the porteiro box runs with the configured image
// (it is made again when the image changed). Failures are ErrPorteiro.
func (p *Podman) EnsurePorteiro(ctx context.Context) error {
	p.porteiroMu.Lock()
	defer p.porteiroMu.Unlock()
	if err := p.ensurePorteiro(ctx); err != nil {
		slog.Error("porteiro", "err", err)
		if errors.Is(err, ErrPorteiro) {
			return err
		}
		return fmt.Errorf("%w (%v)", ErrPorteiro, err)
	}
	return nil
}

func (p *Podman) ensurePorteiro(ctx context.Context) error {
	if p.porteiroDir == "" {
		return ErrPorteiro
	}
	if _, err := porteiroToken(p.porteiroDir); err != nil {
		return err
	}
	exists, running, image, err := p.porteiroBox(ctx)
	if err != nil {
		return err
	}
	if exists && image == p.porteiroImage {
		if running {
			return nil
		}
		_, err := p.run(ctx, shortTimeout, nil, "start", "--", PorteiroName)
		return err
	}
	// The porteiro's address on each app network: running apps have it in
	// HTTPS_PROXY and DATABASE_URL, so a new porteiro takes the same ones.
	keep := map[string]string{}
	if exists { // another image: made again, and the networks joined again below
		if out, err := p.run(ctx, shortTimeout, nil, "container", "inspect", "--format",
			`{{range $k, $v := .NetworkSettings.Networks}}{{$k}}={{$v.IPAddress}};{{end}}`, "--", PorteiroName); err == nil {
			keep = parsePorteiroIPs(string(out))
		}
		if _, err := p.run(ctx, shortTimeout, nil, "rm", "-f", "--", PorteiroName); err != nil {
			return err
		}
	}
	if _, err = p.run(ctx, shortTimeout, nil, porteiroRunArgs(p.porteiroImage, p.porteiroDir)...); err != nil {
		return err
	}
	// A new porteiro is on no app network yet: join the ones already there,
	// so running apps keep their way out.
	out, err := p.run(ctx, shortTimeout, nil, "network", "ls", "--format", "{{.Name}}")
	if err != nil {
		return err
	}
	for _, n := range strings.Fields(string(out)) {
		if HubNetwork(n) {
			_, err := p.run(ctx, shortTimeout, nil, porteiroConnectArgs(n, keep[n])...)
			if err != nil && keep[n] != "" {
				slog.Warn("porteiro: endereço antigo não voltou; apps desta rede precisam reiniciar", "network", n, "ip", keep[n], "err", err)
				_, err = p.run(ctx, shortTimeout, nil, porteiroConnectArgs(n, "")...)
			}
			if err != nil {
				slog.Warn("porteiro: rede não conectada", "network", n, "err", err)
			}
		}
	}
	return nil
}

// parsePorteiroIPs reads "net=ip;net=ip;" (container inspect) into a map,
// leaving out networks without an address.
func parsePorteiroIPs(out string) map[string]string {
	ips := map[string]string{}
	for _, pair := range strings.Split(strings.TrimSpace(out), ";") {
		n, ip, ok := strings.Cut(pair, "=")
		if ok && n != "" && net.ParseIP(ip) != nil {
			ips[n] = ip
		}
	}
	return ips
}

// porteiroConnectArgs joins the porteiro to an app network, at ip when one
// is given (the address it had before being made again).
func porteiroConnectArgs(network, ip string) []string {
	args := []string{"network", "connect"}
	if ip != "" {
		args = append(args, "--ip", ip)
	}
	return append(args, "--", network, PorteiroName)
}

// networkCreateArgs is the podman command that makes an app's network.
// internal = no way out but the porteiro.
func networkCreateArgs(name string, labels map[string]string, internal bool) []string {
	args := []string{"network", "create", "--label", Label + "=" + labels[Label]}
	if key := WorkspaceOf(labels); key != "" {
		args = append(args, "--label", WorkspaceLabel+"="+key)
	}
	if internal {
		args = append(args, "--internal")
	}
	return append(args, "-o", "isolate=true", "--", name)
}

// networkInternal says whether an existing network is internal.
func (p *Podman) networkInternal(ctx context.Context, name string) (bool, error) {
	out, err := p.run(ctx, shortTimeout, nil, "network", "inspect", "--format", "{{.Internal}}", "--", name)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(out)) == "true", nil
}

// appBoxesOn lists the boxes on a network other than the porteiro.
func (p *Podman) appBoxesOn(ctx context.Context, name string) ([]string, error) {
	out, err := p.run(ctx, shortTimeout, nil, "ps", "-a", "--filter", "network="+name, "--format", "{{.Names}}")
	if err != nil {
		return nil, err
	}
	var boxes []string
	for _, n := range strings.Fields(string(out)) {
		if n != PorteiroName {
			boxes = append(boxes, n)
		}
	}
	return boxes, nil
}

// PrepareEgress: the app's network exists with the right kind (made again
// when it changed and no box is on it), the porteiro runs and is on it.
func (p *Podman) PrepareEgress(ctx context.Context, name string, labels map[string]string, block bool) (Egress, error) {
	appLabel := labels[Label]
	if !HubNetwork(name) || !hubOwned(appLabel) {
		return Egress{}, fmt.Errorf("rede %q não é de um app do Ziv", name)
	}
	if err := p.EnsurePorteiro(ctx); err != nil {
		return Egress{}, err
	}
	ok, err := p.exists(ctx, "network", "exists", name)
	if err != nil {
		return Egress{}, err
	}
	if ok {
		internal, err := p.networkInternal(ctx, name)
		if err != nil {
			return Egress{}, err
		}
		if internal != block {
			boxes, err := p.appBoxesOn(ctx, name)
			if err != nil {
				return Egress{}, err
			}
			if len(boxes) > 0 {
				return Egress{}, errors.New("a trava de sites mudou: pare o app antes de ligá-lo de novo")
			}
			if err := p.RemoveNetwork(ctx, name); err != nil {
				return Egress{}, err
			}
			ok = false
		}
	}
	if !ok {
		if _, err := p.run(ctx, shortTimeout, nil, networkCreateArgs(name, labels, block)...); err != nil {
			if again, xerr := p.exists(ctx, "network", "exists", name); xerr != nil || !again {
				return Egress{}, err
			}
		}
	}
	if _, err := p.run(ctx, shortTimeout, nil, "network", "connect", "--", name, PorteiroName); err != nil &&
		!strings.Contains(strings.ToLower(err.Error()), "already") {
		return Egress{}, fmt.Errorf("%w (%v)", ErrPorteiro, err)
	}
	out, err := p.run(ctx, shortTimeout, nil, "container", "inspect", "--format",
		`{{(index .NetworkSettings.Networks "`+name+`").IPAddress}}`, "--", PorteiroName)
	if err != nil {
		return Egress{}, fmt.Errorf("%w (%v)", ErrPorteiro, err)
	}
	ip := strings.TrimSpace(string(out))
	if net.ParseIP(ip) == nil {
		return Egress{}, fmt.Errorf("%w (sem endereço na rede %s)", ErrPorteiro, name)
	}
	sub, err := p.run(ctx, shortTimeout, nil, "network", "inspect", "--format", `{{range .Subnets}}{{.Subnet}} {{end}}`, "--", name)
	if err != nil {
		return Egress{}, err
	}
	subnet := ""
	for _, s := range strings.Fields(string(sub)) {
		if _, n, err := net.ParseCIDR(s); err == nil && n.Contains(net.ParseIP(ip)) {
			subnet = n.String()
		}
	}
	return Egress{Block: block, PorteiroIP: ip, Subnet: subnet}, nil
}
