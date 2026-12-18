package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"click2site/internal/cloudflare"
	"click2site/internal/provider"
	"click2site/internal/release"
	"click2site/internal/scaffold"
	"click2site/internal/secrets"
	"click2site/internal/server"
	"click2site/internal/state"
)

// publishWaitTimeout controla cuánto espera publish la URL pública (60 s por defecto; sobreescribible en tests).
var publishWaitTimeout = 60 * time.Second

type publishOpts struct {
	name                  string
	mode                  string
	port                  int
	yes                   bool
	releaseID             string
	allowSecrets          bool
	maxFileSize           int64
	publicURL             string
	tokenFile             string
	tokenStdin            bool
	tunnelToken           string
	fallback              string
	jsonStream            bool
	verifyNamed           bool
	allowPublicDB         bool
	teamID                string
	confirmProviderSwitch bool
	passwordFile          string
	passwordStdin         bool
	clearPassword         bool
}

// cmdPublish implementa `click2site publish`.
func (c *ctx) cmdPublish(args []string) int {
	opts := publishOpts{mode: "quick"}
	fs := c.newFlagSet("publish")
	fs.StringVar(&opts.name, "name", "", "nombre del sitio (por defecto, el de la carpeta)")
	fs.StringVar(&opts.mode, "mode", "quick", "modo: quick, named, ssh, netlify, vercel o cloudflare-workers")
	fs.IntVar(&opts.port, "port", 0, "puerto local (0 = automático)")
	fs.BoolVar(&opts.yes, "yes", false, "publicar sin pedir confirmación")
	fs.StringVar(&opts.releaseID, "release", "", "ID de la release preparada previamente a publicar")
	fs.BoolVar(&opts.allowSecrets, "allow-secrets", false, "publicar aunque el escáner encuentre secretos")
	fs.Int64Var(&opts.maxFileSize, "max-file-size", 0, "tamaño máximo de archivo en bytes (0 = 64 MiB)")
	fs.StringVar(&opts.publicURL, "public-url", "", "URL pública para el modo named (https://...)")
	fs.StringVar(&opts.tokenFile, "token-file", "", "ruta a un archivo que contiene el token")
	fs.BoolVar(&opts.tokenStdin, "token-stdin", false, "leer el token desde stdin")
	fs.StringVar(&opts.tunnelToken, "tunnel-token", "", "OBSOLETO: usá --token-file o --token-stdin (se eliminará en la próxima versión)")
	fs.StringVar(&opts.fallback, "fallback", "", "orden de respaldo separado por comas (quick, ssh, named, netlify, vercel, cloudflare-workers o none)")
	fs.BoolVar(&opts.jsonStream, "json-stream", false, "emitir eventos de progreso en formato NDJSON (un evento por línea)")
	fs.BoolVar(&opts.verifyNamed, "verify", false, "comprobar que la URL pública en modo named responda con el contenido publicado")
	fs.BoolVar(&opts.allowPublicDB, "allow-public-db", false, "confirmación aparte requerida al publicar bases de datos SQLite (se publica la base completa sin escaneo binario)")
	fs.StringVar(&opts.teamID, "team-id", "", "Team ID opcional al desplegar en Vercel")
	fs.BoolVar(&opts.confirmProviderSwitch, "confirm-provider-switch", false, "confirmación explícita al cambiar de proveedor o incluir más de un proveedor externo")
	fs.StringVar(&opts.passwordFile, "password-file", "", "archivo con la contraseña de protección básica (PV-1; nunca como argumento)")
	fs.BoolVar(&opts.passwordStdin, "password-stdin", false, "leer contraseña de protección básica desde stdin (PV-1)")
	fs.BoolVar(&opts.clearPassword, "clear-password", false, "quitar protección básica con contraseña del sitio")

	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.publishFail(opts.jsonStream, "validate", "invalid_args", "click2site publish: se espera exactamente una carpeta")
	}
	if provider.IsExternalProvider(opts.mode) {
		opts.mode = provider.CanonicalName(opts.mode)
	}
	isExternal := provider.IsExternalProvider(opts.mode)
	if !isExternal {
		switch opts.mode {
		case "quick", "named", "pinggy", "tunnl", "ssh":
		default:
			return c.publishFail(opts.jsonStream, "validate", "invalid_args", "suiso publish: modo inválido %q (quick, named, pinggy, tunnl, ssh, cloudflare-workers, netlify, vercel o github-pages)", opts.mode)
		}
	}
	wantsPassword := opts.passwordFile != "" || opts.passwordStdin
	if wantsPassword {
		if opts.tokenStdin && opts.passwordStdin {
			return c.publishFail(opts.jsonStream, "validate", "invalid_args", "click2site publish: no podés usar --token-stdin y --password-stdin a la vez; usá --password-file o --token-file")
		}
		// PV-3: bloquear publicación con contraseña en modos sin soporte real.
		if err := provider.CheckPasswordSupport(opts.mode); err != nil {
			return c.publishFail(opts.jsonStream, "validate", provider.ErrorCode(err), "click2site publish: %v", err)
		}
	}
	var passwordHash string
	if wantsPassword {
		rawPw, err := c.resolvePassword(&opts)
		if err != nil {
			return c.publishFail(opts.jsonStream, "validate", "invalid_args", "click2site publish: %v", err)
		}
		h, err := server.HashPassword(rawPw)
		if err != nil {
			return c.publishFail(opts.jsonStream, "validate", "invalid_args", "click2site publish: %v", err)
		}
		passwordHash = h
	}
	token, err := c.resolveTunnelToken(&opts)
	if err != nil {
		return c.publishFail(opts.jsonStream, "validate", "invalid_args", "click2site publish: %v", err)
	}
	opts.tunnelToken = token
	folder := fs.Arg(0)
	abs, err := filepath.Abs(folder)
	if err != nil {
		return c.publishFail(opts.jsonStream, "prepare", "invalid_args", "click2site publish: %v", err)
	}
	siteDir := filepath.Join(abs, "site")

	name := opts.name
	if name == "" {
		name = sanitizeName(filepath.Base(abs))
	}

	var panelMapping *cloudflare.PanelMapping
	if opts.mode == "named" {
		if opts.port == 0 {
			return c.publishFail(opts.jsonStream, "validate", "invalid_args", "click2site publish: el modo named requiere un puerto fijo (--port)")
		}
		if opts.publicURL == "" {
			return c.publishFail(opts.jsonStream, "validate", "invalid_args", "click2site publish: el modo named requiere --public-url (ver docs/NAMED-TUNNEL.md)")
		}
		m, mErr := cloudflare.BuildPanelMapping(opts.publicURL, opts.port)
		if mErr != nil {
			return c.publishFail(opts.jsonStream, "validate", "invalid_args", "click2site publish: %v", mErr)
		}
		panelMapping = &m
		if opts.tunnelToken == "" {
			// Permitir republicar en modo named reutilizando el token ya guardado en el almacén seguro (CS-1).
			hasSaved := false
			if stDir, dErr := state.Dir(); dErr == nil {
				secStore := secrets.OpenForStateDir(stDir)
				if savedTok, gErr := secStore.Get(secrets.NamedTokenKey(name)); gErr == nil && strings.TrimSpace(savedTok) != "" {
					hasSaved = true
				}
			}
			if !hasSaved {
				return c.publishFail(opts.jsonStream, "validate", "invalid_args", "click2site publish: el modo named requiere un token mediante --token-file o --token-stdin (ver docs/NAMED-TUNNEL.md)")
			}
		}
		if opts.tunnelToken != "" && cloudflare.LooksLikeGlobalAPIKey(opts.tunnelToken) {
			return c.publishFail(opts.jsonStream, "validate", "global_api_key_rejected", "click2site publish: lo entregado tiene formato de Global API Key de Cloudflare; nunca uses tu Global API Key acá. Usá el token específico del túnel (ver docs/NAMED-TUNNEL.md)")
		}
	}
	modes := opts.fallbackModes()
	externalInModes := map[string]bool{}
	for i, m := range modes {
		if provider.IsExternalProvider(m) {
			modes[i] = provider.CanonicalName(m)
			externalInModes[modes[i]] = true
			continue
		}
		switch m {
		case "quick", "named", "pinggy", "tunnl", "ssh":
		default:
			return c.publishFail(opts.jsonStream, "validate", "invalid_args", "suiso publish: modo de respaldo inválido %q", m)
		}
	}
	if len(externalInModes) > 1 && !opts.confirmProviderSwitch {
		msg := "un sitio nunca se publica en dos proveedores externos a la vez sin confirmación explícita (--confirm-provider-switch)"
		if opts.jsonStream {
			c.emitStream("confirm", "needs_confirmation", msg, map[string]any{"requiresProviderSwitchConfirmation": true, "modes": modes}, nil)
			return ExitNeedConfirm
		}
		if c.json {
			_ = c.outputJSON(map[string]any{"requiresConfirmation": true, "requiresProviderSwitchConfirmation": true, "modes": modes, "message": msg})
			return ExitNeedConfirm
		}
		fmt.Fprintf(c.errOut, "click2site publish: %s (código de salida 2).\n", msg)
		return ExitNeedConfirm
	}
	if isExternal {
		return c.publishToExternalProvider(abs, siteDir, folder, name, opts, modes)
	}
	releasesDir, err := state.ReleasesDir(name)
	if err != nil {
		return c.publishFail(opts.jsonStream, "prepare", "internal_error", "click2site publish: %v", err)
	}
	if err := state.Ensure(filepath.Dir(releasesDir)); err != nil {
		return c.publishFail(opts.jsonStream, "prepare", "internal_error", "click2site publish: %v", err)
	}

	store := &release.Store{Dir: releasesDir}
	var sum release.Summary

	if opts.jsonStream {
		c.emitStream("prepare", "started", "Preparando y escaneando la release", nil, nil)
	}

	if opts.releaseID != "" {
		sum, err = store.LoadPrepared(opts.releaseID)
		if err != nil {
			return c.publishFail(opts.jsonStream, "prepare", "not_found", "click2site publish: %v", err)
		}
		if passwordHash != "" {
			sum.Warnings = append(sum.Warnings, "protección básica con contraseña (PV-1 / R13): se pedirá contraseña antes de mostrar el sitio, pero esto es protección básica (quien tenga la contraseña puede reenviarla)")
		}
		if !opts.yes {
			if opts.jsonStream {
				c.emitStream("confirm", "needs_confirmation", "Se requiere confirmación antes de publicar", c.summaryMap(sum, opts, modes, panelMapping), nil)
				return ExitNeedConfirm
			}
			c.printPublishSummary(sum, opts, modes, panelMapping, folder)
			if !c.json {
				fmt.Fprintln(c.errOut, "click2site publish: sin --yes solo se muestra el resumen (código de salida 2).")
			}
			return ExitNeedConfirm
		}
	} else {
		if fi, err := os.Stat(siteDir); err != nil || !fi.IsDir() {
			if _, scErr := scaffold.Run(scaffold.Options{SourceDir: abs, MaxFileSize: opts.maxFileSize}); scErr != nil {
				return c.publishFail(opts.jsonStream, "prepare", "scaffold_error", "click2site publish: no existe %s y falló el scaffold automático (%v)", siteDir, scErr)
			}
		}
		if _, err := loadSiteConfig(siteDir); err != nil {
			return c.publishFail(opts.jsonStream, "prepare", "invalid_config", "click2site publish: %v", err)
		}

		sum, err = store.Prepare(siteDir, release.Options{
			MaxFileSize:  opts.maxFileSize,
			AllowSecrets: opts.allowSecrets,
		})
		if err != nil {
			if se, ok := err.(*release.SecretsError); ok {
				if opts.jsonStream {
					c.emitStream("scan", "error", "El escáner de secretos bloqueó la publicación", nil, &cliErrorBody{
						Code:     "secrets_found",
						Message:  "secretos encontrados",
						Findings: se.Findings,
					})
					return ExitError
				}
				c.printSecrets(se)
				return ExitError
			}
			return c.publishFail(opts.jsonStream, "prepare", "internal_error", "click2site publish: %v", err)
		}

		if unsynced := scaffold.DetectUnsyncedSourceFiles(abs, siteDir, opts.maxFileSize); len(unsynced) > 0 {
			msg := fmt.Sprintf("hay archivos en la carpeta que no están en site/: %s (usá 'click2site scaffold %s --update' para sincronizar)", strings.Join(unsynced, ", "), folder)
			sum.Warnings = append(sum.Warnings, msg)
			if opts.yes && !c.json && !opts.jsonStream {
				fmt.Fprintf(c.errOut, "Aviso: %s\n", msg)
			}
		}
		if hasPublicTabularData(siteDir, sum.FileList) {
			sum.Warnings = append(sum.Warnings, "aviso de privacidad: todos los datos tabulares (CSV/TSV/JSON) de este sitio quedarán públicos")
		}
		if hasNotebookFiles(siteDir, sum.FileList) {
			sum.Warnings = append(sum.Warnings, "aviso de privacidad: las salidas guardadas en notebooks (.ipynb) pueden contener datos o claves y quedarán públicas")
		}
		hasSQLite := hasSQLiteFiles(siteDir, sum.FileList)
		if hasSQLite {
			sum.Warnings = append(sum.Warnings, "aviso crítico de base de datos (PL-15): se publica la base SQLite completa y el escáner no revisa binarios; requiere confirmación aparte con --allow-public-db")
		}
		if opts.mode == "named" && len(modes) > 1 {
			for _, m := range modes[1:] {
				if m == "ssh" || m == "quick" || m == "pinggy" || m == "tunnl" {
					sum.Warnings = append(sum.Warnings, fmt.Sprintf("aviso de respaldo: pasar de named a %s cambiará la URL pública mientras dure el respaldo (desactivalo con --fallback none)", m))
					break
				}
			}
		}
		for _, m := range modes {
			if m == "ssh" {
				sum.Warnings = append(sum.Warnings, "aviso de respaldo: el respaldo SSH puede enviar el tráfico a través de localhost.run (desactivalo con --fallback "+opts.mode+")")
				break
			}
		}

		if passwordHash != "" {
			sum.Warnings = append(sum.Warnings, "protección básica con contraseña (PV-1 / R13): se pedirá contraseña antes de mostrar el sitio, pero esto es protección básica (quien tenga la contraseña puede reenviarla)")
		}
		if !opts.yes {
			if opts.jsonStream {
				c.emitStream("confirm", "needs_confirmation", "Se requiere confirmación antes de publicar", c.summaryMap(sum, opts, modes, panelMapping), nil)
				return ExitNeedConfirm
			}
			c.printPublishSummary(sum, opts, modes, panelMapping, folder)
			if !c.json {
				fmt.Fprintln(c.errOut, "click2site publish: sin --yes solo se muestra el resumen (código de salida 2).")
			}
			return ExitNeedConfirm
		}
	}

	// PL-15: publicar una base SQLite exige una confirmación aparte además de --yes.
	if hasSQLiteFiles(siteDir, sum.FileList) && !opts.allowPublicDB {
		msg := "esta publicación incluye una base de datos SQLite completa que quedará pública y el escáner no revisa binarios; confirmá explícitamente agregando --allow-public-db"
		if opts.jsonStream {
			payload := c.summaryMap(sum, opts, modes, panelMapping)
			payload["requiresSqliteConfirmation"] = true
			c.emitStream("confirm", "needs_confirmation", msg, payload, nil)
			return ExitNeedConfirm
		}
		if c.json {
			payload := c.summaryMap(sum, opts, modes, panelMapping)
			payload["requiresSqliteConfirmation"] = true
			payload["message"] = msg
			_ = c.outputJSON(payload)
			return ExitNeedConfirm
		}
		fmt.Fprintf(c.errOut, "click2site publish: %s (código de salida 2).\n", msg)
		return ExitNeedConfirm
	}

	if opts.jsonStream {
		c.emitStream("prepare", "ok", fmt.Sprintf("Release %s preparada (%d archivos)", sum.ReleaseID, sum.Files), map[string]any{
			"releaseId": sum.ReleaseID,
			"files":     sum.Files,
			"bytes":     sum.Bytes,
		}, nil)
		c.emitStream("daemon", "started", "Conectando con el demonio local", nil, nil)
	}

	client, err := c.ensureDaemon()
	if err != nil {
		return c.publishFail(opts.jsonStream, "daemon", "daemon_error", "click2site publish: %v", err)
	}
	if opts.jsonStream {
		c.emitStream("daemon", "ok", "Demonio local activo", nil, nil)
		c.emitStream("publish", "started", "Activando release y servidor local", nil, nil)
	}

	req := map[string]any{
		"name":          name,
		"folder":        abs,
		"siteDir":       siteDir,
		"releaseId":     sum.ReleaseID,
		"mode":          opts.mode,
		"port":          opts.port,
		"allowSecrets":  opts.allowSecrets,
		"maxFileSize":   opts.maxFileSize,
		"publicURL":     opts.publicURL,
		"tunnelToken":   opts.tunnelToken,
		"modes":         modes,
		"passwordHash":  passwordHash,
		"clearPassword": opts.clearPassword,
	}
	var resp publishResp
	if _, err := client.do(http.MethodPost, "/publish", req, &resp); err != nil {
		return c.publishFail(opts.jsonStream, "publish", "daemon_error", "click2site publish: %v", err)
	}

	if opts.jsonStream {
		c.emitStream("publish", "ok", "Servidor local activo en "+resp.LocalURL, map[string]any{
			"site":      resp.Site,
			"releaseId": resp.ReleaseID,
			"localUrl":  resp.LocalURL,
		}, nil)
		c.emitStream("tunnel", "started", "Esperando URL pública del túnel (hasta 60 s)", nil, nil)
	}

	publicURL := c.waitPublicURL(client, name)
	if publicURL == "" {
		hint := ""
		var logsResp struct {
			Events []struct {
				Msg string `json:"msg"`
			} `json:"events"`
		}
		if _, err := client.do(http.MethodGet, "/logs?name="+name, nil, &logsResp); err == nil {
			for i := len(logsResp.Events) - 1; i >= 0; i-- {
				msgLog := logsResp.Events[i].Msg
				low := strings.ToLower(msgLog)
				if strings.Contains(low, "status 429") || strings.Contains(low, "tunnelstore request failed") {
					hint = " Cloudflare limitó temporalmente la creación de enlaces rápidos (429); esperá unos segundos y volvé a intentarlo o usá el respaldo SSH."
					break
				}
				if strings.Contains(low, "nxdomain") || strings.Contains(low, "no propagó") || strings.Contains(low, "no such host") {
					hint = " El DNS temporal de trycloudflare.com no propagó a tiempo (" + msgLog + ")."
					break
				}
			}
		}
		msg := "el sitio está activo localmente en " + resp.LocalURL + ", pero el túnel no devolvió URL pública en 60 s." + hint + " Revisá los Registros en Mis sitios (o `click2site logs " + resp.Site + "`)."
		if opts.jsonStream {
			c.emitStream("tunnel", "error", msg, map[string]any{
				"site":      resp.Site,
				"releaseId": resp.ReleaseID,
				"mode":      resp.Mode,
				"localUrl":  resp.LocalURL,
				"timedOut":  true,
			}, &cliErrorBody{Code: "tunnel_timeout", Message: msg})
			return ExitError
		}
		if c.json {
			_ = c.outputJSON(map[string]any{
				"site":      resp.Site,
				"releaseId": resp.ReleaseID,
				"mode":      resp.Mode,
				"localUrl":  resp.LocalURL,
				"publicUrl": "",
				"timedOut":  true,
				"error":     cliErrorBody{Code: "tunnel_timeout", Message: msg},
			})
			return ExitError
		}
		fmt.Fprintf(c.out, "Local: %s\n", resp.LocalURL)
		fmt.Fprintf(c.errOut, "click2site publish: %s\n", msg)
		return ExitError
	}

	var namedVerify *cloudflare.VerifyResult
	if opts.mode == "named" && opts.verifyNamed {
		var logsResp struct {
			Events []struct {
				Msg string `json:"msg"`
			} `json:"events"`
		}
		var tLogs []string
		if _, err := client.do(http.MethodGet, "/logs?name="+name, nil, &logsResp); err == nil {
			for _, ev := range logsResp.Events {
				tLogs = append(tLogs, ev.Msg)
			}
		}
		vr := verifyNamedHook(c.runCtx, cloudflare.VerifyOptions{
			PublicURL:  publicURL,
			LocalPort:  opts.port,
			TunnelLogs: tLogs,
		})
		namedVerify = &vr
		if !vr.OK {
			msg := fmt.Sprintf("verificación de dominio propio (%s): %s %s", vr.Cause, vr.Message, vr.NextStep)
			if opts.jsonStream {
				c.emitStream("verify", "error", msg, map[string]any{"verification": vr}, &cliErrorBody{Code: "named_verify_" + vr.Cause, Message: msg})
				return ExitError
			}
			if c.json {
				_ = c.outputJSON(map[string]any{
					"site":         resp.Site,
					"releaseId":    resp.ReleaseID,
					"mode":         resp.Mode,
					"localUrl":     resp.LocalURL,
					"publicUrl":    publicURL,
					"verification": vr,
					"error":        cliErrorBody{Code: "named_verify_" + vr.Cause, Message: msg},
				})
				return ExitError
			}
			fmt.Fprintf(c.errOut, "click2site publish: %s\n", msg)
			return ExitError
		}
	}

	if opts.jsonStream {
		data := map[string]any{
			"site":      resp.Site,
			"releaseId": resp.ReleaseID,
			"mode":      resp.Mode,
			"localUrl":  resp.LocalURL,
			"publicUrl": publicURL,
		}
		if namedVerify != nil {
			data["verification"] = namedVerify
		}
		c.emitStream("tunnel", "ok", "Sitio publicado en "+publicURL, data, nil)
		return ExitOK
	}
	if c.json {
		outMap := map[string]any{
			"site":              resp.Site,
			"releaseId":         resp.ReleaseID,
			"mode":              resp.Mode,
			"localUrl":          resp.LocalURL,
			"publicUrl":         publicURL,
			"passwordProtected": passwordHash != "" || resp.PasswordProtected,
		}
		if panelMapping != nil {
			outMap["panelMapping"] = panelMapping
		}
		if namedVerify != nil {
			outMap["verification"] = namedVerify
		}
		_ = c.outputJSON(outMap)
		return ExitOK
	}
	fmt.Fprintf(c.out, "Sitio %q publicado.\n", resp.Site)
	fmt.Fprintf(c.out, "Local: %s\n", resp.LocalURL)
	fmt.Fprintf(c.out, "Público: %s\n", publicURL)
	if passwordHash != "" || resp.PasswordProtected {
		fmt.Fprintln(c.out, "Acceso: protección básica con contraseña (quien tenga la contraseña puede reenviarla).")
	}
	if resp.Mode == "quick" {
		fmt.Fprintln(c.errOut, "Aviso: el modo quick usa una URL temporal de Cloudflare, pensada solo para pruebas.")
	}
	return ExitOK
}

// publishToExternalProvider ejecuta el flujo completo R2/R3/R11/HE-2..HE-5 para
// proveedores de hosting estático (Netlify, Vercel, Cloudflare Workers Static Assets).
func (c *ctx) publishToExternalProvider(abs, siteDir, folder, name string, opts publishOpts, modes []string) int {
	p, err := lookupProviderHook(opts.mode)
	if err != nil {
		return c.publishFail(opts.jsonStream, "validate", provider.ErrorCode(err), "click2site publish: %v", err)
	}
	if err := provider.ValidateSiteName(p.Name(), name); err != nil {
		return c.publishFail(opts.jsonStream, "validate", provider.ErrorCode(err), "click2site publish: %v", err)
	}

	releasesDir, err := state.ReleasesDir(name)
	if err != nil {
		return c.publishFail(opts.jsonStream, "prepare", "internal_error", "click2site publish: %v", err)
	}
	if err := state.Ensure(filepath.Dir(releasesDir)); err != nil {
		return c.publishFail(opts.jsonStream, "prepare", "internal_error", "click2site publish: %v", err)
	}
	store := &release.Store{Dir: releasesDir}

	st, _ := state.Load()
	var existing state.Site
	var hasExisting bool
	if st != nil {
		existing, hasExisting = st.Get(name)
	}
	prevProvider := ""
	if hasExisting {
		if existing.Provider != "" {
			prevProvider = existing.Provider
		} else if existing.Mode != "" && existing.Mode != p.Name() {
			prevProvider = existing.Mode
		}
	}

	var sum release.Summary
	if opts.jsonStream {
		c.emitStream("prepare", "started", "Preparando y escaneando la release para "+p.DisplayName(), nil, nil)
	}
	if opts.releaseID != "" {
		sum, err = store.LoadPrepared(opts.releaseID)
		if err != nil {
			return c.publishFail(opts.jsonStream, "prepare", "not_found", "click2site publish: %v", err)
		}
	} else {
		if fi, err := os.Stat(siteDir); err != nil || !fi.IsDir() {
			if _, scErr := scaffold.Run(scaffold.Options{SourceDir: abs, MaxFileSize: opts.maxFileSize}); scErr != nil {
				return c.publishFail(opts.jsonStream, "prepare", "scaffold_error", "click2site publish: no existe %s y falló el scaffold automático (%v)", siteDir, scErr)
			}
		}
		if _, err := loadSiteConfig(siteDir); err != nil {
			return c.publishFail(opts.jsonStream, "prepare", "invalid_config", "click2site publish: %v", err)
		}
		sum, err = store.Prepare(siteDir, release.Options{
			MaxFileSize:  opts.maxFileSize,
			AllowSecrets: opts.allowSecrets,
		})
		if err != nil {
			if se, ok := err.(*release.SecretsError); ok {
				if opts.jsonStream {
					c.emitStream("scan", "error", "El escáner de secretos bloqueó la publicación", nil, &cliErrorBody{
						Code:     "secrets_found",
						Message:  "secretos encontrados",
						Findings: se.Findings,
					})
					return ExitError
				}
				c.printSecrets(se)
				return ExitError
			}
			return c.publishFail(opts.jsonStream, "prepare", "internal_error", "click2site publish: %v", err)
		}
	}

	guide := p.Guide()
	switchWarning := ""
	if prevProvider != "" && provider.CanonicalName(prevProvider) != p.Name() {
		switchWarning = fmt.Sprintf(
			"Este sitio estaba publicado en %q. Cambiar a %q cambiará la URL pública y el contenido anterior seguirá publicado en %q hasta que lo retires manualmente.",
			prevProvider, p.DisplayName(), prevProvider,
		)
		sum.Warnings = append(sum.Warnings, switchWarning)
	}
	if hasSQLiteFiles(siteDir, sum.FileList) {
		sum.Warnings = append(sum.Warnings, "aviso crítico de base de datos (PL-15): se publica la base SQLite completa y el escáner no revisa binarios; requiere confirmación aparte con --allow-public-db")
	}

	summaryPayload := c.summaryMap(sum, opts, modes, nil)
	summaryPayload["provider"] = p.Name()
	summaryPayload["providerDisplayName"] = p.DisplayName()
	summaryPayload["thirdPartyNotice"] = guide.ThirdPartyNotice
	summaryPayload["freeTierNotice"] = guide.FreeTierNotice
	summaryPayload["publicNotice"] = "El sitio publicado será accesible públicamente desde internet."
	if switchWarning != "" {
		summaryPayload["switchWarning"] = switchWarning
		summaryPayload["requiresProviderSwitchConfirmation"] = true
	}

	if !opts.yes {
		if opts.jsonStream {
			c.emitStream("confirm", "needs_confirmation", "Se requiere confirmación antes de publicar en "+p.DisplayName(), summaryPayload, nil)
			return ExitNeedConfirm
		}
		if c.json {
			_ = c.outputJSON(summaryPayload)
			return ExitNeedConfirm
		}
		c.printPublishSummary(sum, opts, modes, nil, folder)
		fmt.Fprintf(c.out, "Proveedor externo: %s\n", p.DisplayName())
		fmt.Fprintf(c.out, "%s\n", guide.ThirdPartyNotice)
		if guide.FreeTierNotice != "" {
			fmt.Fprintf(c.out, "Condiciones del plan gratuito: %s\n", guide.FreeTierNotice)
		}
		if switchWarning != "" {
			fmt.Fprintf(c.out, "Aviso de cambio de proveedor: %s\n", switchWarning)
		}
		fmt.Fprintln(c.errOut, "click2site publish: sin --yes solo se muestra el resumen (código de salida 2).")
		return ExitNeedConfirm
	}

	if hasSQLiteFiles(siteDir, sum.FileList) && !opts.allowPublicDB {
		msg := "esta publicación incluye una base de datos SQLite completa que quedará pública; confirmá agregando --allow-public-db"
		summaryPayload["requiresSqliteConfirmation"] = true
		summaryPayload["message"] = msg
		if opts.jsonStream {
			c.emitStream("confirm", "needs_confirmation", msg, summaryPayload, nil)
			return ExitNeedConfirm
		}
		if c.json {
			_ = c.outputJSON(summaryPayload)
			return ExitNeedConfirm
		}
		fmt.Fprintf(c.errOut, "click2site publish: %s (código de salida 2).\n", msg)
		return ExitNeedConfirm
	}

	// HE-5: cambiar de un proveedor externo existente a otro exige confirmación explícita.
	if hasExisting && existing.Provider != "" && existing.Provider != p.Name() && !opts.confirmProviderSwitch {
		msg := switchWarning + " Agregá --confirm-provider-switch para confirmar."
		summaryPayload["requiresProviderSwitchConfirmation"] = true
		summaryPayload["message"] = msg
		if opts.jsonStream {
			c.emitStream("confirm", "needs_confirmation", msg, summaryPayload, nil)
			return ExitNeedConfirm
		}
		if c.json {
			_ = c.outputJSON(summaryPayload)
			return ExitNeedConfirm
		}
		fmt.Fprintf(c.errOut, "click2site publish: %s (código de salida 2).\n", msg)
		return ExitNeedConfirm
	}

	tok := opts.tunnelToken
	if tok == "" {
		stDir, dErr := state.Dir()
		if dErr != nil {
			return c.publishFail(opts.jsonStream, "publish", "internal_error", "click2site publish: %v", dErr)
		}
		secStore := secrets.OpenForStateDir(stDir)
		tok, err = secStore.Get(provider.SecretName(p.Name()))
		if err != nil || strings.TrimSpace(tok) == "" {
			return c.publishFail(opts.jsonStream, "publish", provider.ErrCodeAuthInvalid, "click2site publish: no hay token guardado para %s; conectalo primero con `click2site provider connect %s`", p.DisplayName(), p.Name())
		}
	}

	if opts.jsonStream {
		c.emitStream("publish", "started", "Subiendo release congelada "+sum.ReleaseID+" a "+p.DisplayName(), map[string]any{
			"provider":  p.Name(),
			"releaseId": sum.ReleaseID,
		}, nil)
	}

	siteReq := provider.SiteRequest{
		Name:   name,
		TeamID: opts.teamID,
	}
	if hasExisting && existing.Provider == p.Name() {
		siteReq.SiteID = existing.ProviderSiteID
		siteReq.AccountID = existing.ProviderAccountID
		if siteReq.TeamID == "" {
			siteReq.TeamID = existing.ProviderTeamID
		}
	}

	depCtx, cancel := context.WithTimeout(c.runCtx, 5*time.Minute)
	defer cancel()
	res, siteInfo, err := provider.DeployPrepared(depCtx, p, store, tok, sum.ReleaseID, siteReq)
	if err != nil {
		return c.publishFail(opts.jsonStream, "publish", provider.ErrorCode(err), "click2site publish: %v", err)
	}

	if st == nil {
		st, _ = state.Load()
	}
	if st != nil {
		created := time.Now().Format(time.RFC3339)
		if hasExisting && existing.CreatedAt != "" {
			created = existing.CreatedAt
		}
		rec := state.Site{
			Name:              name,
			Folder:            abs,
			SiteDir:           siteDir,
			Mode:              p.Name(),
			PublicURL:         res.URL,
			Status:            "published",
			CreatedAt:         created,
			Modes:             modes,
			FixedURL:          true,
			MaxFileSize:       opts.maxFileSize,
			Provider:          p.Name(),
			ProviderSiteID:    siteInfo.ID,
			ProviderDeployID:  res.DeployID,
			ProviderAccountID: siteInfo.AccountID,
			ProviderTeamID:    siteInfo.TeamID,
		}
		st.Upsert(rec)
		_ = st.Save()
	}

	outMap := map[string]any{
		"site":             name,
		"releaseId":        sum.ReleaseID,
		"mode":             p.Name(),
		"provider":         p.Name(),
		"providerSiteId":   siteInfo.ID,
		"deployId":         res.DeployID,
		"publicUrl":        res.URL,
		"uploadedFiles":    res.UploadedFiles,
		"totalFiles":       res.TotalFiles,
		"preservedUrl":     res.PreservedURL,
		"thirdPartyNotice": guide.ThirdPartyNotice,
	}
	if opts.jsonStream {
		c.emitStream("publish", "ok", "Sitio publicado en "+res.URL, outMap, nil)
		return ExitOK
	}
	if c.json {
		_ = c.outputJSON(outMap)
		return ExitOK
	}
	fmt.Fprintf(c.out, "Sitio %q publicado en %s.\n", name, p.DisplayName())
	fmt.Fprintf(c.out, "Público: %s\n", res.URL)
	fmt.Fprintf(c.out, "Despliegue: %s (%d/%d archivos subidos)\n", res.DeployID, res.UploadedFiles, res.TotalFiles)
	fmt.Fprintf(c.out, "%s\n", guide.ThirdPartyNotice)
	return ExitOK
}

func (c *ctx) resolvePassword(opts *publishOpts) (string, error) {
	if opts.passwordFile != "" && opts.passwordStdin {
		return "", fmt.Errorf("indicá solo una fuente de contraseña (--password-file o --password-stdin)")
	}
	return c.readSecretFromSource(opts.passwordFile, opts.passwordStdin)
}

func (c *ctx) publishFail(stream bool, step, code, format string, args ...any) int {
	if stream {
		msg := fmt.Sprintf(format, args...)
		c.emitStream(step, "error", msg, nil, &cliErrorBody{Code: code, Message: msg})
		return ExitError
	}
	return c.fail(code, format, args...)
}

// resolveTunnelToken lee el token desde --token-file, --token-stdin o el
// obsoleto --tunnel-token (emitiendo aviso). Nunca imprime ni loguea el valor.
func (c *ctx) resolveTunnelToken(opts *publishOpts) (string, error) {
	sources := 0
	if opts.tokenFile != "" {
		sources++
	}
	if opts.tokenStdin {
		sources++
	}
	if opts.tunnelToken != "" {
		sources++
	}
	if sources > 1 {
		return "", fmt.Errorf("indicá solo una fuente de token (--token-file, --token-stdin o --tunnel-token)")
	}
	if opts.tunnelToken != "" {
		fmt.Fprintln(c.errOut, "aviso: --tunnel-token está obsoleto y se eliminará en la próxima versión; usá --token-file o --token-stdin para no exponer el token en el historial.")
		tok := strings.TrimSpace(opts.tunnelToken)
		if tok == "" {
			return "", fmt.Errorf("el token provisto está vacío")
		}
		return tok, nil
	}
	const maxTokenBytes = 64 * 1024
	if opts.tokenFile != "" {
		f, err := os.Open(opts.tokenFile)
		if err != nil {
			return "", fmt.Errorf("no se pudo leer --token-file: %w", err)
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxTokenBytes))
		if err != nil {
			return "", fmt.Errorf("no se pudo leer --token-file: %w", err)
		}
		tok := strings.TrimSpace(string(data))
		if tok == "" {
			return "", fmt.Errorf("el archivo indicado en --token-file está vacío")
		}
		return tok, nil
	}
	if opts.tokenStdin {
		in := c.in
		if in == nil {
			in = os.Stdin
		}
		data, err := io.ReadAll(io.LimitReader(in, maxTokenBytes))
		if err != nil {
			return "", fmt.Errorf("no se pudo leer el token desde stdin: %w", err)
		}
		tok := strings.TrimSpace(string(data))
		if tok == "" {
			return "", fmt.Errorf("no se recibió ningún token por stdin")
		}
		return tok, nil
	}
	return "", nil
}

// hasPublicTabularData detecta sitios data-explorer o archivos CSV/TSV incluidos
// para advertir al usuario que todos los datos quedarán públicos (PL-4).
func hasPublicTabularData(siteDir string, files []release.FileEntry) bool {
	if data, err := os.ReadFile(filepath.Join(siteDir, "content.json")); err == nil {
		if strings.Contains(string(data), `"template": "data-explorer"`) {
			return true
		}
	}
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f.Path))
		if ext == ".csv" || ext == ".tsv" {
			return true
		}
	}
	return false
}

func hasNotebookFiles(siteDir string, files []release.FileEntry) bool {
	if data, err := os.ReadFile(filepath.Join(siteDir, "content.json")); err == nil {
		if strings.Contains(string(data), `"template": "notebook-viewer"`) {
			return true
		}
	}
	for _, f := range files {
		if strings.EqualFold(filepath.Ext(f.Path), ".ipynb") {
			return true
		}
	}
	return false
}

func hasSQLiteFiles(siteDir string, files []release.FileEntry) bool {
	if data, err := os.ReadFile(filepath.Join(siteDir, "content.json")); err == nil {
		if strings.Contains(string(data), `"template": "sqlite-studio"`) {
			return true
		}
	}
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f.Path))
		if ext == ".sqlite" || ext == ".sqlite3" || ext == ".db" {
			return true
		}
	}
	return false
}

// loadSiteConfig lee .prompt2site.json si existe (validación estricta).
func loadSiteConfig(siteDir string) (server.SiteConfig, error) {
	p := filepath.Join(siteDir, ".prompt2site.json")
	if _, err := os.Stat(p); err != nil {
		if os.IsNotExist(err) {
			return server.SiteConfig{}, nil
		}
		return server.SiteConfig{}, err
	}
	return server.LoadSiteConfig(p)
}

// printSecrets muestra los hallazgos del escáner (con valores ya ocultos).
func (c *ctx) printSecrets(se *release.SecretsError) {
	if c.json {
		_ = c.outputJSON(map[string]any{
			"error": cliErrorBody{
				Code:     "secrets_found",
				Message:  "secretos encontrados",
				Findings: se.Findings,
			},
			"findings": se.Findings,
		})
		return
	}
	fmt.Fprintf(c.errOut, "click2site publish: el escáner de secretos bloqueó la publicación (%d hallazgos):\n", len(se.Findings))
	for _, f := range se.Findings {
		if f.Line > 0 {
			fmt.Fprintf(c.errOut, "  - %s:%d (%s): %s\n", f.File, f.Line, f.Pattern, f.Snippet)
		} else {
			fmt.Fprintf(c.errOut, "  - %s (%s)\n", f.File, f.Pattern)
		}
	}
	fmt.Fprintln(c.errOut, "Corregí los archivos o usá --allow-secrets solo si estás seguro de lo que exponés.")
}

func (c *ctx) summaryMap(sum release.Summary, opts publishOpts, modes []string, mapping *cloudflare.PanelMapping) map[string]any {
	hasOversized := false
	for _, e := range sum.Excluded {
		if strings.Contains(e, "límite") {
			hasOversized = true
			break
		}
	}
	type typeBucket struct {
		Type  string `json:"type"`
		Count int    `json:"count"`
		Bytes int64  `json:"bytes"`
	}
	byType := map[string]*typeBucket{}
	for _, f := range sum.FileList {
		t := f.Type
		if t == "" {
			t = "other"
		}
		b, ok := byType[t]
		if !ok {
			b = &typeBucket{Type: t}
			byType[t] = b
		}
		b.Count++
		b.Bytes += f.Size
	}
	typeSummary := make([]typeBucket, 0, len(byType))
	for _, b := range byType {
		typeSummary = append(typeSummary, *b)
	}
	sort.Slice(typeSummary, func(i, j int) bool {
		if typeSummary[i].Count != typeSummary[j].Count {
			return typeSummary[i].Count > typeSummary[j].Count
		}
		return typeSummary[i].Type < typeSummary[j].Type
	})
	payload := map[string]any{
		"requiresConfirmation": true,
		"releaseId":            sum.ReleaseID,
		"site":                 sum.Site,
		"folder":               sum.Folder,
		"files":                sum.Files,
		"bytes":                sum.Bytes,
		"fileList":             sum.FileList,
		"typeSummary":          typeSummary,
		"excluded":             sum.Excluded,
		"unreviewed":           sum.Unreviewed,
		"warnings":             sum.Warnings,
		"mode":                 opts.mode,
		"modes":                modes,
		"port":                 opts.port,
	}
	if mapping != nil {
		payload["panelMapping"] = mapping
	}
	if hasOversized {
		payload["hint"] = "Para incluir archivos grandes, subí el límite con --max-file-size <bytes>."
	}
	return payload
}

// printPublishSummary muestra qué se va a exponer.
func (c *ctx) printPublishSummary(sum release.Summary, opts publishOpts, modes []string, mapping *cloudflare.PanelMapping, folder string) {
	if c.json {
		_ = c.outputJSON(c.summaryMap(sum, opts, modes, mapping))
		return
	}
	hasOversized := false
	for _, e := range sum.Excluded {
		if strings.Contains(e, "límite") {
			hasOversized = true
			break
		}
	}
	fmt.Fprintf(c.out, "Release ID: %s\n", sum.ReleaseID)
	fmt.Fprintf(c.out, "Sitio: %s\n", sum.Site)
	fmt.Fprintf(c.out, "Carpeta: %s\n", sum.Folder)
	fmt.Fprintf(c.out, "Archivos: %d (%d bytes)\n", sum.Files, sum.Bytes)
	fmt.Fprintf(c.out, "Modo: %s (orden: %s)\n", opts.mode, strings.Join(modes, " -> "))
	if mapping != nil {
		fmt.Fprintf(c.out, "Mapeo en Cloudflare Public Hostnames: %s -> %s -> %s\n", mapping.Hostname, mapping.ServiceType, mapping.PanelTarget)
	}
	if len(sum.FileList) > 0 {
		fmt.Fprintln(c.out, "Archivos incluidos:")
		for _, f := range sum.FileList {
			meta := ""
			if f.Type != "" {
				meta += "[" + f.Type + "] "
			}
			dateStr := ""
			if len(f.ModTime) >= 10 {
				dateStr = ", " + f.ModTime[:10]
			}
			fmt.Fprintf(c.out, "  - %s %s(%d bytes%s, sha256: %s)\n", f.Path, meta, f.Size, dateStr, f.SHA256)
		}
	}
	for _, u := range sum.Unreviewed {
		fmt.Fprintf(c.out, "Sin revisar (binario): %s\n", u)
	}
	for _, w := range sum.Warnings {
		if strings.HasPrefix(w, "hay archivos") || strings.HasPrefix(w, "aviso de privacidad") || strings.HasPrefix(w, "aviso de respaldo") || strings.HasPrefix(w, "aviso crítico") || strings.HasPrefix(w, "protección básica") || strings.HasPrefix(w, "Este sitio estaba publicado") {
			fmt.Fprintf(c.out, "Aviso: %s\n", w)
		} else {
			fmt.Fprintf(c.out, "Aviso: %s quedó excluido (nunca se publica)\n", w)
		}
	}
	for _, e := range sum.Excluded {
		fmt.Fprintf(c.out, "Excluido: %s\n", e)
	}
	if hasOversized {
		fmt.Fprintln(c.out, "Sugerencia: para incluir archivos que superan el límite, usá --max-file-size <bytes>.")
	}
	if sum.ReleaseID != "" {
		fmt.Fprintf(c.out, "Para confirmar esta revisión exacta: click2site publish %s --name %s --yes --release %s\n", folder, sum.Site, sum.ReleaseID)
	}
}

// publishResp es la respuesta de POST /publish.
type publishResp struct {
	Site              string `json:"site"`
	ReleaseID         string `json:"releaseId,omitempty"`
	Mode              string `json:"mode"`
	LocalURL          string `json:"localUrl"`
	PasswordProtected bool   `json:"passwordProtected,omitempty"`
}

// statusResp es la respuesta de GET /status.
type statusResp struct {
	Sites []struct {
		Name              string `json:"name"`
		Mode              string `json:"mode"`
		Port              int    `json:"port"`
		LocalURL          string `json:"localUrl"`
		PublicURL         string `json:"publicUrl"`
		Status            string `json:"status"`
		Healthy           bool   `json:"healthy"`
		CreatedAt         string `json:"createdAt"`
		LastRecovery      string `json:"lastRecovery"`
		Provider          string `json:"provider,omitempty"`
		ProviderDeployID  string `json:"providerDeployId,omitempty"`
		PasswordProtected bool   `json:"passwordProtected,omitempty"`
	} `json:"sites"`
}

// waitPublicURL espera (hasta publishWaitTimeout, 60 s por defecto) a que el
// estado muestre la URL pública.
func (c *ctx) waitPublicURL(client *daemonClient, name string) string {
	timeout := publishWaitTimeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	deadline := time.Now().Add(timeout)
	pollInterval := 250 * time.Millisecond
	if timeout < pollInterval {
		pollInterval = timeout / 4
		if pollInterval < 10*time.Millisecond {
			pollInterval = 10 * time.Millisecond
		}
	}
	for {
		var st statusResp
		if _, err := client.do(http.MethodGet, "/status", nil, &st); err == nil {
			for _, s := range st.Sites {
				if s.Name == name && s.PublicURL != "" {
					return s.PublicURL
				}
			}
		}
		if !time.Now().Before(deadline) {
			return ""
		}
		time.Sleep(pollInterval)
	}
}

func (o *publishOpts) fallbackModes() []string {
	if strings.EqualFold(strings.TrimSpace(o.fallback), "none") {
		return []string{o.mode}
	}
	if o.fallback != "" {
		var out []string
		for _, m := range strings.Split(o.fallback, ",") {
			if m = strings.TrimSpace(m); m != "" {
				out = append(out, m)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	switch o.mode {
	case "named":
		return []string{"named", "pinggy", "ssh"}
	case "pinggy":
		return []string{"pinggy", "tunnl", "ssh"}
	case "tunnl":
		return []string{"tunnl", "pinggy", "ssh"}
	case "ssh":
		return []string{"ssh"}
	case "netlify", "vercel", "cloudflare-workers", "github-pages", "mock":
		return []string{o.mode}
	default:
		return []string{"quick", "pinggy", "tunnl", "ssh"}
	}
}

// sanitizeName normaliza un nombre de sitio: minúsculas, letras, números,
// guiones y guiones bajos.
func sanitizeName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "sitio"
	}
	return out
}
