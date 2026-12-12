package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"click2site/internal/provider"
	"click2site/internal/secrets"
)

// lookupProviderHook permite inyectar proveedores simulados en pruebas de CLI.
var lookupProviderHook = provider.Lookup

// oauthConfigHook permite sustituir la configuración OAuth en pruebas de CLI.
var oauthConfigHook = provider.OAuthConfigFor

func (c *ctx) cmdProvider(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		if c.json && len(args) == 0 {
			return c.fail("invalid_args", "click2site provider: indicá list, guide, connect, oauth, deploys, rollback o capabilities")
		}
		fmt.Fprintln(c.out, `Uso:
  click2site provider list [--json]
  click2site provider guide <netlify|vercel|cloudflare-workers> [--json]
  click2site provider connect <netlify|vercel|cloudflare-workers> (--token-file <ruta> | --token-stdin) [--test] [--yes] [--json]
  click2site provider oauth <netlify|vercel|cloudflare-workers> [--client-id <id>] [--redirect-port <puerto>] [--no-open] [--json]
  click2site provider deploys <sitio> [--json]
  click2site provider rollback <sitio> [--deploy <id>] [--yes] [--json]
  click2site provider capabilities [--json]`)
		if len(args) == 0 {
			return ExitError
		}
		return ExitOK
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list":
		return c.cmdProviderList(rest)
	case "guide":
		return c.cmdProviderGuide(rest)
	case "connect":
		return c.cmdProviderConnect(rest)
	case "oauth":
		return c.cmdProviderOAuth(rest)
	case "deploys":
		return c.cmdProviderDeploys(rest)
	case "rollback":
		return c.cmdProviderRollback(rest)
	case "capabilities":
		return c.cmdProviderCapabilities(rest)
	default:
		return c.fail("invalid_args", "click2site provider: subcomando desconocido %q", sub)
	}
}

func (c *ctx) cmdProviderList(args []string) int {
	fs := c.newFlagSet("provider list")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	store, st, _, err := c.openSecretsAndState()
	if err != nil {
		return c.fail("internal_error", "click2site provider list: %v", err)
	}
	saved := map[string]string{}
	if meta, err := store.ListMeta(); err == nil {
		for _, m := range meta {
			saved[m.Name] = m.UpdatedAt
		}
	}
	type row struct {
		Provider      string                   `json:"provider"`
		DisplayName   string                   `json:"displayName"`
		Connected     bool                     `json:"connected"`
		SecretKeyName string                   `json:"secretKeyName"`
		UpdatedAt     string                   `json:"updatedAt,omitempty"`
		AffectedSites []string                 `json:"affectedSites,omitempty"`
		Guide         provider.ConnectionGuide `json:"guide"`
		Capabilities  provider.Capabilities    `json:"capabilities"`
	}
	provs := provider.All()
	rows := make([]row, 0, len(provs))
	for _, p := range provs {
		sk := provider.SecretName(p.Name())
		upd, ok := saved[sk]
		rows = append(rows, row{
			Provider:      p.Name(),
			DisplayName:   p.DisplayName(),
			Connected:     ok,
			SecretKeyName: sk,
			UpdatedAt:     upd,
			AffectedSites: secrets.AffectedSites(st, sk),
			Guide:         p.Guide(),
			Capabilities:  p.Capabilities(),
		})
	}
	if c.json {
		_ = c.outputJSON(map[string]any{
			"providers":    rows,
			"capabilities": provider.AllCapabilities(),
		})
		return ExitOK
	}
	for _, r := range rows {
		stTxt := "sin conectar"
		if r.Connected {
			stTxt = "conectado"
		}
		fmt.Fprintf(c.out, "- %s (%s): %s\n", r.DisplayName, r.Provider, stTxt)
	}
	return ExitOK
}

func (c *ctx) cmdProviderGuide(args []string) int {
	fs := c.newFlagSet("provider guide")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "click2site provider guide: indicá el proveedor (netlify, vercel o cloudflare-workers)")
	}
	p, err := lookupProviderHook(fs.Arg(0))
	if err != nil {
		return c.fail(provider.ErrorCode(err), "%v", err)
	}
	g := p.Guide()
	caps := p.Capabilities()
	if c.json {
		_ = c.outputJSON(map[string]any{
			"guide":        g,
			"capabilities": caps,
		})
		return ExitOK
	}
	fmt.Fprintf(c.out, "=== %s ===\n", g.DisplayName)
	fmt.Fprintf(c.out, "Página de token: %s\n", g.TokenURL)
	fmt.Fprintf(c.out, "Revocación:      %s\n\n", g.RevokeURL)
	for i, s := range g.Steps {
		fmt.Fprintf(c.out, "%d. %s\n", i+1, s)
	}
	fmt.Fprintf(c.out, "\nPermisos: %s\n", g.ScopeWarning)
	fmt.Fprintf(c.out, "Plan gratuito: %s\n", g.FreeTierNotice)
	fmt.Fprintf(c.out, "Contraseña: %s\n", caps.PasswordProtectionNote)
	fmt.Fprintf(c.out, "%s\n", g.ThirdPartyNotice)
	return ExitOK
}

func (c *ctx) cmdProviderConnect(args []string) int {
	var (
		tokenFile  string
		tokenStdin bool
		doTest     bool
		yes        bool
	)
	fs := c.newFlagSet("provider connect")
	fs.StringVar(&tokenFile, "token-file", "", "archivo con el token del proveedor")
	fs.BoolVar(&tokenStdin, "token-stdin", false, "leer el token desde stdin")
	fs.BoolVar(&doTest, "test", true, "confirmar la conexión con una llamada de prueba al proveedor")
	fs.BoolVar(&yes, "yes", false, "aceptar la llamada de prueba al proveedor antes de ejecutarla")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "click2site provider connect: indicá el proveedor (netlify, vercel o cloudflare-workers)")
	}
	p, err := lookupProviderHook(fs.Arg(0))
	if err != nil {
		return c.fail(provider.ErrorCode(err), "%v", err)
	}
	if (tokenFile == "" && !tokenStdin) || (tokenFile != "" && tokenStdin) {
		return c.fail("invalid_args", "click2site provider connect: indicá exactamente --token-file o --token-stdin (nunca pases tokens como argumento)")
	}
	tok, err := c.readSecretFromSource(tokenFile, tokenStdin)
	if err != nil {
		return c.fail("invalid_args", "click2site provider connect: %v", err)
	}
	if err := p.ValidateTokenFormat(tok); err != nil {
		return c.fail(provider.ErrorCode(err), "%v", err)
	}

	g := p.Guide()
	if doTest && !yes {
		msg := fmt.Sprintf("Se enviará una llamada de prueba a %s para confirmar que el token funciona antes de guardarlo en el llavero. %s", g.DisplayName, g.ScopeWarning)
		if c.json {
			_ = c.outputJSON(map[string]any{
				"requiresConfirmation": true,
				"provider":             p.Name(),
				"displayName":          g.DisplayName,
				"scopeWarning":         g.ScopeWarning,
				"revokeUrl":            g.RevokeURL,
				"message":              msg,
			})
			return ExitNeedConfirm
		}
		fmt.Fprintln(c.out, msg)
		fmt.Fprintln(c.errOut, "Volvé a ejecutar con --yes para autorizar la llamada de prueba y guardar la conexión (código 2).")
		return ExitNeedConfirm
	}

	var cred *provider.CredentialInfo
	if doTest {
		tCtx, cancel := context.WithTimeout(c.runCtx, 25*time.Second)
		defer cancel()
		cred, err = p.ValidateCredential(tCtx, tok)
		if err != nil {
			return c.fail(provider.ErrorCode(err), "%v", err)
		}
	}

	store, _, _, err := c.openSecretsAndState()
	if err != nil {
		return c.fail("internal_error", "click2site provider connect: %v", err)
	}
	secretKey := provider.SecretName(p.Name())
	if err := store.Set(secretKey, "static-provider-"+p.Name(), tok); err != nil {
		if errors.Is(err, secrets.ErrConsentRequired) {
			return c.fail("consent_required", "%v", err)
		}
		if errors.Is(err, secrets.ErrLocked) {
			return c.fail("keychain_locked", "%v", err)
		}
		return c.fail("internal_error", "click2site provider connect: %v", err)
	}

	if c.json {
		out := map[string]any{
			"connected":     true,
			"provider":      p.Name(),
			"displayName":   g.DisplayName,
			"secretKeyName": secretKey,
			"backend":       store.BackendName(),
			"scopeWarning":  g.ScopeWarning,
			"revokeUrl":     g.RevokeURL,
		}
		if cred != nil {
			out["credential"] = cred
		}
		_ = c.outputJSON(out)
		return ExitOK
	}
	fmt.Fprintf(c.out, "Conexión con %s guardada en %s (clave: %s).\n", g.DisplayName, store.BackendName(), secretKey)
	if cred != nil && cred.AccountName != "" {
		fmt.Fprintf(c.out, "Cuenta verificada: %s\n", cred.AccountName)
	}
	fmt.Fprintf(c.out, "Aviso: %s\n", g.ScopeWarning)
	return ExitOK
}

func (c *ctx) cmdProviderOAuth(args []string) int {
	var (
		clientID     string
		redirectPort int
		noOpen       bool
		timeout      int
	)
	fs := c.newFlagSet("provider oauth")
	fs.StringVar(&clientID, "client-id", "", "Client ID de la app OAuth (opcional si ya está configurado en la compilación o variable de entorno)")
	fs.IntVar(&redirectPort, "redirect-port", 0, "puerto fijo en 127.0.0.1 para /callback (0 = usa puertos por defecto o efímero)")
	fs.BoolVar(&noOpen, "no-open", false, "no abrir el navegador automáticamente (imprime la URL)")
	fs.IntVar(&timeout, "timeout", 180, "tiempo máximo en segundos esperando el callback del navegador")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "click2site provider oauth: indicá el proveedor (netlify, vercel o cloudflare-workers)")
	}
	provName := provider.CanonicalName(fs.Arg(0))
	cfg, err := oauthConfigHook(provName, clientID)
	if err != nil {
		return c.fail(provider.ErrorCode(err), "%v", err)
	}
	if redirectPort > 0 {
		cfg.CallbackPorts = []int{redirectPort}
	}
	sess, err := provider.StartOAuthPKCE(cfg)
	if err != nil {
		return c.fail(provider.ErrorCode(err), "%v", err)
	}
	defer sess.Close()

	if !noOpen {
		_ = openHTTPSInBrowser(sess.AuthorizeURL)
	} else if !c.json {
		fmt.Fprintf(c.out, "Abrí esta URL en tu navegador para autorizar %s:\n%s\n", provName, sess.AuthorizeURL)
	}

	waitCtx, cancel := context.WithTimeout(c.runCtx, time.Duration(timeout)*time.Second)
	defer cancel()
	tokRes, err := sess.WaitAndExchangeFull(waitCtx)
	if err != nil {
		return c.fail(provider.ErrorCode(err), "%v", err)
	}

	store, _, _, err := c.openSecretsAndState()
	if err != nil {
		return c.fail("internal_error", "click2site provider oauth: %v", err)
	}
	secretKey := provider.SecretName(provName)
	if err := store.Set(secretKey, "static-provider-"+provName, tokRes.AccessToken); err != nil {
		return c.fail("internal_error", "click2site provider oauth: %v", err)
	}
	if tokRes.RefreshToken != "" {
		_ = store.Set(secretKey+":refresh", "static-provider-"+provName+"-refresh", tokRes.RefreshToken)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{
			"connected":       true,
			"method":          "oauth_pkce",
			"provider":        provName,
			"secretKeyName":   secretKey,
			"hasRefreshToken": tokRes.RefreshToken != "",
			"backend":         store.BackendName(),
		})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Conexión OAuth con %s guardada en %s (clave: %s).\n", provName, store.BackendName(), secretKey)
	return ExitOK
}

func (c *ctx) cmdProviderDeploys(args []string) int {
	fs := c.newFlagSet("provider deploys")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "click2site provider deploys: indicá el nombre del sitio")
	}
	siteName := fs.Arg(0)
	store, st, _, err := c.openSecretsAndState()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	s, ok := st.Get(siteName)
	if !ok || !provider.IsExternalProvider(s.Provider) {
		return c.fail("not_found", "el sitio %q no está publicado en un proveedor de hosting estático", siteName)
	}
	p, err := lookupProviderHook(s.Provider)
	if err != nil {
		return c.fail(provider.ErrorCode(err), "%v", err)
	}
	tok, err := store.Get(provider.SecretName(p.Name()))
	if err != nil || strings.TrimSpace(tok) == "" {
		return c.fail("provider_auth_invalid", "no hay token guardado para %s; conectá el proveedor primero", p.DisplayName())
	}
	tCtx, cancel := context.WithTimeout(c.runCtx, 25*time.Second)
	defer cancel()
	deploys, err := p.ListDeploys(tCtx, tok, provider.SiteInfo{
		ID:        s.ProviderSiteID,
		Name:      s.Name,
		URL:       s.PublicURL,
		AccountID: s.ProviderAccountID,
		TeamID:    s.ProviderTeamID,
	})
	if err != nil {
		return c.fail(provider.ErrorCode(err), "%v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{
			"site":     s.Name,
			"provider": p.Name(),
			"url":      s.PublicURL,
			"deploys":  deploys,
		})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Despliegues de %q en %s (%s):\n", s.Name, p.DisplayName(), s.PublicURL)
	for _, d := range deploys {
		mark := " "
		if d.Active {
			mark = "*"
		}
		fmt.Fprintf(c.out, " %s %s  (%s, %s)\n", mark, d.ID, d.State, d.CreatedAt)
	}
	return ExitOK
}

func (c *ctx) cmdProviderRollback(args []string) int {
	var (
		deployID string
		yes      bool
	)
	fs := c.newFlagSet("provider rollback")
	fs.StringVar(&deployID, "deploy", "", "ID del despliegue anterior a activar")
	fs.BoolVar(&yes, "yes", false, "confirmar el rollback remoto")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "click2site provider rollback: indicá el nombre del sitio")
	}
	siteName := fs.Arg(0)
	store, st, _, err := c.openSecretsAndState()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	s, ok := st.Get(siteName)
	if !ok || !provider.IsExternalProvider(s.Provider) {
		return c.fail("not_found", "el sitio %q no está publicado en un proveedor de hosting estático", siteName)
	}
	p, err := lookupProviderHook(s.Provider)
	if err != nil {
		return c.fail(provider.ErrorCode(err), "%v", err)
	}
	tok, err := store.Get(provider.SecretName(p.Name()))
	if err != nil || strings.TrimSpace(tok) == "" {
		return c.fail("provider_auth_invalid", "no hay token guardado para %s", p.DisplayName())
	}
	info := provider.SiteInfo{
		ID:        s.ProviderSiteID,
		Name:      s.Name,
		URL:       s.PublicURL,
		AccountID: s.ProviderAccountID,
		TeamID:    s.ProviderTeamID,
	}
	tCtx, cancel := context.WithTimeout(c.runCtx, 25*time.Second)
	defer cancel()
	deploys, err := p.ListDeploys(tCtx, tok, info)
	if err != nil {
		return c.fail(provider.ErrorCode(err), "%v", err)
	}
	if deployID == "" {
		for _, d := range deploys {
			if !d.Active {
				deployID = d.ID
				break
			}
		}
		if deployID == "" {
			return c.fail("not_found", "no hay un despliegue anterior disponible para %q", siteName)
		}
	}
	if !yes {
		msg := fmt.Sprintf("Vas a restaurar el despliegue %q de %q en %s conservando la URL %s.", deployID, s.Name, p.DisplayName(), s.PublicURL)
		if c.json {
			_ = c.outputJSON(map[string]any{
				"requiresConfirmation": true,
				"site":                 s.Name,
				"provider":             p.Name(),
				"targetDeployId":       deployID,
				"url":                  s.PublicURL,
				"deploys":              deploys,
				"message":              msg,
			})
			return ExitNeedConfirm
		}
		fmt.Fprintln(c.out, msg)
		fmt.Fprintf(c.errOut, "Volvé a ejecutar con --deploy %s --yes para confirmar (código 2).\n", deployID)
		return ExitNeedConfirm
	}

	res, err := p.ActivateDeploy(tCtx, tok, info, deployID)
	if err != nil {
		return c.fail(provider.ErrorCode(err), "%v", err)
	}
	s.ProviderDeployID = res.DeployID
	if res.URL != "" {
		s.PublicURL = res.URL
	}
	st.Upsert(s)
	_ = st.Save()

	if c.json {
		_ = c.outputJSON(map[string]any{
			"site":         s.Name,
			"provider":     p.Name(),
			"deployId":     res.DeployID,
			"url":          res.URL,
			"preservedUrl": res.PreservedURL,
		})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Despliegue %s restaurado en %s (%s).\n", res.DeployID, p.DisplayName(), res.URL)
	return ExitOK
}

func (c *ctx) cmdProviderCapabilities(args []string) int {
	fs := c.newFlagSet("provider capabilities")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	caps := provider.AllCapabilities()
	if c.json {
		_ = c.outputJSON(map[string]any{
			"capabilities": caps,
		})
		return ExitOK
	}
	fmt.Fprintln(c.out, "Protección básica con contraseña y capacidades por modo:")
	for _, capInfo := range caps {
		avail := "NO"
		if capInfo.PasswordProtection == provider.PasswordSupported {
			avail = "SÍ (protección básica)"
		}
		fmt.Fprintf(c.out, "- %-20s | Contraseña: %-22s | %s\n", capInfo.Mode, avail, capInfo.PasswordProtectionNote)
	}
	return ExitOK
}

func openHTTPSInBrowser(rawURL string) error {
	if !strings.HasPrefix(rawURL, "https://") {
		return fmt.Errorf("solo se abren URLs https:// en el navegador")
	}
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL).Start()
	case "darwin":
		return exec.Command("open", rawURL).Start()
	default:
		return exec.Command("xdg-open", rawURL).Start()
	}
}
