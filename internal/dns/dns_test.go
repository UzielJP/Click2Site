package dns

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestBuildRecordInstructions(t *testing.T) {
	// Dominio raíz con IPv4 + IPv6.
	g, err := BuildRecordInstructions("ejemplo.com", "203.0.113.10", "2001:db8::10", "")
	if err != nil {
		t.Fatalf("BuildRecordInstructions apex: %v", err)
	}
	if !g.IsApex || len(g.Records) != 2 || g.Records[0].Name != "@" || g.Records[0].Type != "A" || g.Records[1].Type != "AAAA" {
		t.Fatalf("registros apex inesperados: %+v", g)
	}
	if !strings.Contains(g.CloudflareProxyTip, "nube gris") {
		t.Errorf("falta explicación clara del proxy de Cloudflare: %s", g.CloudflareProxyTip)
	}

	// CNAME en raíz debe rechazarse.
	if _, err := BuildRecordInstructions("ejemplo.com", "", "", "servidor.ejemplo.org"); err == nil {
		t.Fatalf("esperaba error por CNAME en dominio raíz")
	}

	// Subdominio con CNAME válido.
	g2, err := BuildRecordInstructions("blog.ejemplo.com", "", "", "vps.ejemplo.org")
	if err != nil {
		t.Fatalf("BuildRecordInstructions subdominio: %v", err)
	}
	if g2.IsApex || len(g2.Records) != 1 || g2.Records[0].Name != "blog" || g2.Records[0].Type != "CNAME" {
		t.Fatalf("registro subdominio inesperado: %+v", g2)
	}
}

func TestCheckPropagationStates(t *testing.T) {
	// 1. Not found.
	res, err := CheckPropagation(context.Background(), PropagationOptions{
		Domain:        "app.ejemplo.com",
		ExpectedIPs:   []string{"203.0.113.10"},
		AllowExternal: true,
		SystemLookup: func(ctx context.Context, host string) ([]string, error) {
			return nil, errors.New("no such host")
		},
		PublicLookup: func(ctx context.Context, resolverAddr, host string) ([]string, error) {
			return nil, errors.New("no such host")
		},
	})
	if err != nil || res.Status != StatusNotFound {
		t.Fatalf("esperaba not_found, obtuve %+v err=%v", res, err)
	}

	// 2. Wrong IP.
	res, err = CheckPropagation(context.Background(), PropagationOptions{
		Domain:        "app.ejemplo.com",
		ExpectedIPs:   []string{"203.0.113.10"},
		AllowExternal: true,
		SystemLookup: func(ctx context.Context, host string) ([]string, error) {
			return []string{"198.51.100.99"}, nil
		},
		PublicLookup: func(ctx context.Context, resolverAddr, host string) ([]string, error) {
			return []string{"203.0.113.10"}, nil
		},
	})
	if err != nil || res.Status != StatusWrongIP {
		t.Fatalf("esperaba wrong_ip, obtuve %+v err=%v", res, err)
	}

	// 3. OK en ambos resolvers.
	res, err = CheckPropagation(context.Background(), PropagationOptions{
		Domain:        "app.ejemplo.com",
		ExpectedIPs:   []string{"203.0.113.10"},
		AllowExternal: true,
		SystemLookup: func(ctx context.Context, host string) ([]string, error) {
			return []string{"203.0.113.10"}, nil
		},
		PublicLookup: func(ctx context.Context, resolverAddr, host string) ([]string, error) {
			return []string{"203.0.113.10"}, nil
		},
	})
	if err != nil || res.Status != StatusOK || res.Public == nil || res.Public.Status != StatusOK {
		t.Fatalf("esperaba ok, obtuve %+v err=%v", res, err)
	}
}

func TestDiagnoseDetectsAllFiveCommonProblems(t *testing.T) {
	// 1. Registro faltante.
	rep, err := Diagnose(context.Background(), DiagnoseOptions{
		Domain:       "sitio.ejemplo.com",
		ExpectedIPv4: "203.0.113.10",
		LookupIPs:    func(ctx context.Context, host string) ([]string, error) { return nil, errors.New("nxdomain") },
		LookupCNAME:  func(ctx context.Context, host string) (string, error) { return "", errors.New("none") },
	})
	if err != nil || rep.OK || !hasIssue(rep, "missing_record") {
		t.Fatalf("esperaba missing_record, obtuve %+v", rep)
	}

	// 2. CNAME en raíz + IP errada + IPv6 sin servicio + puertos cerrados.
	rep, err = Diagnose(context.Background(), DiagnoseOptions{
		Domain:       "ejemplo.com",
		ExpectedIPv4: "203.0.113.10",
		LookupCNAME:  func(ctx context.Context, host string) (string, error) { return "otro.hosting.net.", nil },
		LookupIPs: func(ctx context.Context, host string) ([]string, error) {
			return []string{"198.51.100.5", "2001:db8::9"}, nil
		},
		DialTCP: func(ctx context.Context, addr string) error {
			return errors.New("connection refused")
		},
	})
	if err != nil || rep.OK {
		t.Fatalf("esperaba múltiples fallas, obtuve %+v", rep)
	}
	for _, code := range []string{"apex_cname", "wrong_ip", "ipv6_unreachable", "ports_closed"} {
		if !hasIssue(rep, code) {
			t.Errorf("faltó diagnosticar %s en %+v", code, rep.Issues)
		}
	}

	// 3. Todo correcto.
	rep, err = Diagnose(context.Background(), DiagnoseOptions{
		Domain:       "app.ejemplo.com",
		ExpectedIPv4: "203.0.113.10",
		LookupCNAME:  func(ctx context.Context, host string) (string, error) { return "app.ejemplo.com.", nil },
		LookupIPs:    func(ctx context.Context, host string) ([]string, error) { return []string{"203.0.113.10"}, nil },
		DialTCP:      func(ctx context.Context, addr string) error { return nil },
	})
	if err != nil || !rep.OK || len(rep.Issues) != 0 {
		t.Fatalf("esperaba OK sin issues, obtuve %+v", rep)
	}
}

func hasIssue(rep DiagnoseReport, code string) bool {
	for _, it := range rep.Issues {
		if it.Code == code && it.Fix != "" {
			return true
		}
	}
	return false
}
