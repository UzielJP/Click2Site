package tunnel

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// pinggyURLRe captura las URLs HTTPS emitidas por Pinggy (ej. https://xxxx.a.free.pinggy.link).
var pinggyURLRe = regexp.MustCompile(`https://[a-z0-9-]+(?:\.[a-z0-9-]+)*\.pinggy\.(?:link|io)`)

// tunnlURLRe captura las URLs HTTPS emitidas por tunnl.gg (ej. https://happy-tiger-a1b2.tunnl.gg).
var tunnlURLRe = regexp.MustCompile(`https://[a-z0-9-]+(?:\.[a-z0-9-]+)*\.tunnl\.gg`)

// Pinggy expone el puerto local vía Pinggy sobre SSH en puerto 443 (atraviesa
// firewalls que bloquean puerto 22 y sin el estrangulamiento de 4 KB/s de
// localhost.run; sesiones gratuitas de hasta 60 min).
type Pinggy struct {
	Binary     string
	PrefixArgs []string
	ExtraArgs  []string
	Client     *http.Client
	URLPattern *regexp.Regexp
}

// Mode implementa Tunnel.
func (p *Pinggy) Mode() string { return "pinggy" }

// BuildArgs construye los argumentos de OpenSSH para Pinggy en puerto 443.
func (p *Pinggy) BuildArgs(localPort int) []string {
	args := append([]string{}, p.PrefixArgs...)
	args = append(args,
		"-p", "443",
		"-T",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=15",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ServerAliveInterval=30",
		"-R", fmt.Sprintf("0:127.0.0.1:%d", localPort),
		"free@a.pinggy.io",
	)
	return append(args, p.ExtraArgs...)
}

// Run implementa Tunnel.
func (p *Pinggy) Run(ctx context.Context, localPort int, events chan<- Event) error {
	urlRe := p.URLPattern
	if urlRe == nil {
		urlRe = pinggyURLRe
	}
	return runSSHTunnel(ctx, sshTunnelSpec{
		providerName: "pinggy.io",
		binary:       p.Binary,
		args:         p.BuildArgs(localPort),
		urlPattern:   urlRe,
		client:       p.Client,
	}, events)
}

// Tunnl expone el puerto local vía tunnl.gg (servidor MIT open source, cero
// instalación, HTTPS nativo y URL estable si se entrega IdentityFile con llave SSH).
type Tunnl struct {
	Binary       string
	IdentityFile string // opcional: usa stable@proxy.tunnl.gg para URL fija por llave
	PrefixArgs   []string
	ExtraArgs    []string
	Client       *http.Client
	URLPattern   *regexp.Regexp
}

// Mode implementa Tunnel.
func (t *Tunnl) Mode() string { return "tunnl" }

// BuildArgs construye los argumentos de OpenSSH para tunnl.gg.
func (t *Tunnl) BuildArgs(localPort int) []string {
	args := append([]string{}, t.PrefixArgs...)
	args = append(args,
		"-T",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=15",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ServerAliveInterval=30",
	)
	target := "proxy.tunnl.gg"
	if key := strings.TrimSpace(t.IdentityFile); key != "" {
		args = append(args, "-i", key, "-o", "IdentitiesOnly=yes")
		target = "stable@proxy.tunnl.gg"
	}
	args = append(args, "-R", fmt.Sprintf("80:127.0.0.1:%d", localPort), target)
	return append(args, t.ExtraArgs...)
}

// Run implementa Tunnel.
func (t *Tunnl) Run(ctx context.Context, localPort int, events chan<- Event) error {
	urlRe := t.URLPattern
	if urlRe == nil {
		urlRe = tunnlURLRe
	}
	return runSSHTunnel(ctx, sshTunnelSpec{
		providerName: "tunnl.gg",
		binary:       t.Binary,
		args:         t.BuildArgs(localPort),
		urlPattern:   urlRe,
		client:       t.Client,
	}, events)
}
