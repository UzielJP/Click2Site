package cloudflare

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func makeValidTunnelToken(t *testing.T, acct, tunID, secret string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"a": acct, "t": tunID, "s": secret})
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func TestValidateTunnelToken(t *testing.T) {
	// 1. Token válido de Cloudflare Zero Trust.
	valid := makeValidTunnelToken(t, "acct_123", "tun_456", "sec_789")
	res := ValidateTunnelToken(valid)
	if !res.Valid || res.AccountTag != "acct_123" || res.TunnelID != "tun_456" {
		t.Fatalf("token válido rechazado: %+v", res)
	}

	// 2. Global API Key (37 hex): debe detectarse y rechazarse con advertencia clara.
	globalKey := "0123456789abcdef0123456789abcdef01234"
	if !LooksLikeGlobalAPIKey(globalKey) {
		t.Fatalf("no detectó Global API Key de 37 hex")
	}
	res = ValidateTunnelToken(globalKey)
	if res.Valid || !res.IsGlobalAPIKey || !strings.Contains(res.Error, "Global API Key") {
		t.Fatalf("esperaba rechazo por Global API Key, obtuve: %+v", res)
	}

	// 3. Comando completo pegado por error.
	res = ValidateTunnelToken("cloudflared tunnel run --token " + valid)
	if res.Valid || !strings.Contains(res.Error, "comando completo") {
		t.Fatalf("esperaba rechazo por comando completo, obtuve: %+v", res)
	}

	// 4. Token vacío o corrupto.
	if r := ValidateTunnelToken("   "); r.Valid {
		t.Fatalf("token vacío aceptado")
	}
	if r := ValidateTunnelToken("not-valid-base64!!!"); r.Valid {
		t.Fatalf("token inválido aceptado")
	}
}

func TestBuildPanelMappingAndGuide(t *testing.T) {
	m, err := BuildPanelMapping("https://blog.ejemplo.org/", 8080)
	if err != nil {
		t.Fatalf("BuildPanelMapping: %v", err)
	}
	if m.Hostname != "blog.ejemplo.org" || m.Subdomain != "blog" || m.Domain != "ejemplo.org" {
		t.Fatalf("desglose de dominio inesperado: %+v", m)
	}
	if m.ServiceType != "HTTP" || m.PanelTarget != "127.0.0.1:8080" || m.PublicURL != "https://blog.ejemplo.org" {
		t.Fatalf("mapeo inesperado: %+v", m)
	}
	g := TunnelGuide("blog.ejemplo.org", 8080)
	if !strings.Contains(g.Warning, "Global API Key") || g.Mapping == nil || len(g.Steps) < 4 {
		t.Fatalf("guía incompleta: %+v", g)
	}
}

func TestVerifyNamedDistinguishesTokenDNSAndPanelRoute(t *testing.T) {
	// 1. Falla por token en logs.
	res := VerifyNamed(context.Background(), VerifyOptions{
		PublicURL:  "https://mi.ejemplo.com",
		LocalPort:  8080,
		TunnelLogs: []string{"ERR Failed to parse tunnel token: invalid tunnel token"},
	})
	if res.OK || res.Cause != CauseToken {
		t.Fatalf("esperaba causa token, obtuve %+v", res)
	}

	// 2. Falla por DNS no resuelto.
	res = VerifyNamed(context.Background(), VerifyOptions{
		PublicURL: "https://noexiste.ejemplo.com",
		LocalPort: 8080,
		LookupHost: func(ctx context.Context, host string) ([]string, error) {
			return nil, errors.New("no such host")
		},
	})
	if res.OK || res.Cause != CauseDNS {
		t.Fatalf("esperaba causa dns, obtuve %+v", res)
	}

	// 3. Falla por ruta del panel (502 / 1033).
	badRouteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("Error 1033 Argo Tunnel error"))
	}))
	defer badRouteSrv.Close()
	res = VerifyNamed(context.Background(), VerifyOptions{
		PublicURL: badRouteSrv.URL,
		LocalPort: 0,
		LookupHost: func(ctx context.Context, host string) ([]string, error) {
			return []string{"127.0.0.1"}, nil
		},
		HTTPClient: badRouteSrv.Client(),
	})
	if res.OK || res.Cause != CausePanelRoute {
		t.Fatalf("esperaba causa panel_route (502), obtuve %+v", res)
	}

	// 4. Contenido distinto al local => panel_route (apunta a otro servicio).
	localSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>mi sitio real</html>"))
	}))
	defer localSrv.Close()
	var localPort int
	if err := json.Unmarshal([]byte(localSrv.URL[strings.LastIndex(localSrv.URL, ":")+1:]), &localPort); err != nil {
		t.Fatal(err)
	}
	otherSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>otro servicio distinto</html>"))
	}))
	defer otherSrv.Close()
	res = VerifyNamed(context.Background(), VerifyOptions{
		PublicURL: otherSrv.URL,
		LocalPort: localPort,
		LookupHost: func(ctx context.Context, host string) ([]string, error) {
			return []string{"127.0.0.1"}, nil
		},
		HTTPClient: otherSrv.Client(),
	})
	if res.OK || res.Cause != CausePanelRoute {
		t.Fatalf("esperaba panel_route por contenido distinto, obtuve %+v", res)
	}

	// 5. Coincidencia exacta => ok.
	res = VerifyNamed(context.Background(), VerifyOptions{
		PublicURL: localSrv.URL,
		LocalPort: localPort,
		LookupHost: func(ctx context.Context, host string) ([]string, error) {
			return []string{"127.0.0.1"}, nil
		},
		HTTPClient: localSrv.Client(),
	})
	if !res.OK || res.Cause != CauseOK {
		t.Fatalf("esperaba ok, obtuve %+v", res)
	}
}

func TestCreateTunnelPartialFailureAndCleanup(t *testing.T) {
	failDNS := true
	deletedTunnel := false
	deletedDNS := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user/tokens/verify":
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"tok-1","status":"active"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/accounts/acc1/cfd_tunnel":
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"tun-99","token":"eyJhIjoiYWNjMSIsInQiOiJ0dW4tOTkiLCJzIjoic2VjIn0="}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/accounts/acc1/cfd_tunnel/tun-99/configurations":
			_, _ = w.Write([]byte(`{"success":true,"result":{}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/zones/zone1/dns_records":
			if failDNS {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"Authentication error"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"dns-77","type":"CNAME","name":"app.ejemplo.com","content":"tun-99.cfargotunnel.com","proxied":true}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/accounts/acc1/cfd_tunnel/tun-99":
			deletedTunnel = true
			_, _ = w.Write([]byte(`{"success":true,"result":{}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/zones/zone1/dns_records/dns-77":
			deletedDNS = true
			_, _ = w.Write([]byte(`{"success":true,"result":{}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":404,"message":"not found"}]}`))
		}
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTPClient: srv.Client()}
	req := TunnelCreateRequest{
		AccountID:  "acc1",
		ZoneID:     "zone1",
		TunnelName: "mi-tunel",
		Hostname:   "app.ejemplo.com",
		Port:       8080,
	}

	// Rechaza Global API Key antes de llamar a red.
	if _, err := client.VerifyAPIToken(context.Background(), "0123456789abcdef0123456789abcdef01234"); err == nil {
		t.Fatalf("VerifyAPIToken aceptó Global API Key")
	}

	// Plan previo sin ejecutar nada.
	plan, err := PlanTunnelCreation(req)
	if err != nil || !plan.RequiresConfirmation || len(plan.Actions) != 3 {
		t.Fatalf("PlanTunnelCreation inesperado: %+v, err=%v", plan, err)
	}

	// Falla en paso 3 (DNS): debe reportar lo ya creado (túnel + ruta) y permitir limpieza.
	partial, err := client.CreateTunnelWithRoute(context.Background(), "scoped_api_token_ok", req)
	if err == nil {
		t.Fatalf("esperaba error en paso 3 (DNS)")
	}
	if partial.Resources.TunnelID != "tun-99" || !partial.Resources.RouteSet || partial.Resources.DNSRecordID != "" {
		t.Fatalf("recursos parciales inesperados: %+v", partial.Resources)
	}
	clean := client.CleanupResources(context.Background(), "scoped_api_token_ok", partial.Resources)
	if !clean.DeletedTunnel || !deletedTunnel || len(clean.Errors) != 0 {
		t.Fatalf("cleanup parcial falló: %+v", clean)
	}

	// Flujo completo exitoso y deshacer registro DNS (DN-4).
	failDNS = false
	okRes, err := client.CreateTunnelWithRoute(context.Background(), "scoped_api_token_ok", req)
	if err != nil {
		t.Fatalf("CreateTunnelWithRoute completo falló: %v", err)
	}
	if okRes.Resources.DNSRecordID != "dns-77" || okRes.TunnelToken == "" {
		t.Fatalf("resultado completo incompleto: %+v", okRes)
	}
	if err := client.DeleteDNSRecord(context.Background(), "scoped_api_token_ok", "zone1", "dns-77"); err != nil {
		t.Fatalf("DeleteDNSRecord falló: %v", err)
	}
	if !deletedDNS {
		t.Fatalf("DeleteDNSRecord no invocó DELETE en Cloudflare")
	}
}
