package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"click2site/internal/release"
	"click2site/internal/secrets"
	"click2site/internal/state"
	"click2site/internal/vps"
)

// cmdVPS implementa `click2site vps ...` para gestionar servidores VPS propios
// con Caddy y despliegues atómicos con rollback (Hito 5 · VP-1 a VP-11).
func (c *ctx) cmdVPS(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		if c.json && len(args) == 0 {
			return c.fail("invalid_args", "click2site vps: indicá un subcomando")
		}
		fmt.Fprintln(c.out, `Uso:
  click2site vps add --name N --host H [--port 22] [--user deploy] [--json]
  click2site vps list [--json]
  click2site vps keygen --server N [--json]
  click2site vps trust --server N [--yes] [--json]
  click2site vps test --server N [--json]
  click2site vps bootstrap --server N [--firewall] [--ssh-port 22] [--yes] [--json]
  click2site vps deploy <carpeta> --server N --site S --domain D [--password-file F | --password-stdin] [--auth-user U] [--allow-secrets] [--yes] [--json]
  click2site vps releases --server N --site S [--json]
  click2site vps rollback --server N --site S --release R [--yes] [--json]
  click2site vps status --domain D [--server N] [--json]
  click2site vps remove --server N --site S [--confirm-name S] [--json]
  click2site vps audit [--limit 50] [--json]`)
		if len(args) == 0 {
			return ExitError
		}
		return ExitOK
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "add":
		return c.cmdVPSAdd(rest)
	case "list":
		return c.cmdVPSList(rest)
	case "keygen":
		return c.cmdVPSKeygen(rest)
	case "trust":
		return c.cmdVPSTrust(rest)
	case "test":
		return c.cmdVPSTest(rest)
	case "bootstrap":
		return c.cmdVPSBootstrap(rest)
	case "deploy":
		return c.cmdVPSDeploy(rest)
	case "releases":
		return c.cmdVPSReleases(rest)
	case "rollback":
		return c.cmdVPSRollback(rest)
	case "status":
		return c.cmdVPSStatus(rest)
	case "remove":
		return c.cmdVPSRemove(rest)
	case "audit":
		return c.cmdVPSAudit(rest)
	default:
		return c.fail("invalid_args", "click2site vps: subcomando desconocido %q", sub)
	}
}

func (c *ctx) openVPSStore() (*vps.Store, error) {
	dir, err := state.Dir()
	if err != nil {
		return nil, err
	}
	if err := state.Ensure(dir); err != nil {
		return nil, err
	}
	return vps.NewStore(dir, secrets.OpenForStateDir(dir)), nil
}

func (c *ctx) cmdVPSAdd(args []string) int {
	var name, host, user string
	var port int
	fs := c.newFlagSet("vps add")
	fs.StringVar(&name, "name", "", "alias del servidor")
	fs.StringVar(&host, "host", "", "IP o hostname del servidor")
	fs.IntVar(&port, "port", 22, "puerto SSH")
	fs.StringVar(&user, "user", "deploy", "usuario SSH")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	st, err := c.openVPSStore()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	prof, err := st.SaveProfile(vps.ServerProfile{Name: name, Host: host, Port: port, User: user})
	if err != nil {
		return c.fail("invalid_args", "click2site vps add: %v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"server": prof})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Servidor %q guardado (%s@%s:%d, sin secretos en el perfil).\n", prof.Name, prof.User, prof.Host, prof.Port)
	return ExitOK
}

func (c *ctx) cmdVPSList(args []string) int {
	fs := c.newFlagSet("vps list")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	st, err := c.openVPSStore()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	list, err := st.ListProfiles()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"servers": list})
		return ExitOK
	}
	if len(list) == 0 {
		fmt.Fprintln(c.out, "No hay servidores VPS registrados.")
		return ExitOK
	}
	for _, p := range list {
		fmt.Fprintf(c.out, "- %s (%s@%s:%d)\n", p.Name, p.User, p.Host, p.Port)
	}
	return ExitOK
}

func (c *ctx) cmdVPSKeygen(args []string) int {
	var serverName string
	fs := c.newFlagSet("vps keygen")
	fs.StringVar(&serverName, "server", "", "nombre del servidor")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	st, err := c.openVPSStore()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	res, err := st.GenerateSSHKey(c.runCtx, serverName)
	if err != nil {
		return c.fail("internal_error", "click2site vps keygen: %v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"key": res})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Clave ed25519 dedicada generada y guardada en almacén seguro (%s).\n", res.KeyRef)
	fmt.Fprintf(c.out, "Clave pública:\n%s\n\n%s\n", res.PublicKey, res.Instructions)
	return ExitOK
}

func (c *ctx) cmdVPSTrust(args []string) int {
	var serverName string
	var yes bool
	fs := c.newFlagSet("vps trust")
	fs.StringVar(&serverName, "server", "", "nombre del servidor")
	fs.BoolVar(&yes, "yes", false, "confirmar y fijar la huella SSH en known_hosts")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	st, err := c.openVPSStore()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	prof, ok, err := st.GetProfile(serverName)
	if err != nil || !ok {
		return c.fail("not_found", "servidor %q no encontrado", serverName)
	}
	id, err := st.InspectHostIdentity(c.runCtx, prof.Host, prof.Port)
	if err != nil {
		if errors.Is(err, vps.ErrHostKeyChanged) {
			if c.json {
				_ = c.outputJSON(map[string]any{
					"identity": id,
					"error":    cliErrorBody{Code: "host_key_changed", Message: id.Warning},
				})
				return ExitError
			}
			fmt.Fprintln(c.errOut, id.Warning)
			return ExitError
		}
		return c.fail("ssh_error", "%v", err)
	}
	if id.Status == "trusted" {
		if c.json {
			_ = c.outputJSON(map[string]any{"identity": id})
			return ExitOK
		}
		fmt.Fprintf(c.out, "Huella ya fijada y coincidente: %s\n", id.Fingerprint)
		return ExitOK
	}
	if !yes {
		if c.json {
			_ = c.outputJSON(map[string]any{"requiresConfirmation": true, "identity": id})
			return ExitNeedConfirm
		}
		fmt.Fprintf(c.out, "Huella SSH del servidor %s:%d:\n  %s\n", id.Host, id.Port, id.Fingerprint)
		fmt.Fprintln(c.errOut, "Verificá esta huella en el panel de tu proveedor y ejecutá con --yes para fijarla (código 2).")
		return ExitNeedConfirm
	}
	if err := st.PinHostIdentity(id); err != nil {
		return c.fail("ssh_error", "%v", err)
	}
	if c.json {
		id.Status = "trusted"
		_ = c.outputJSON(map[string]any{"identity": id})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Huella SSH fijada en %s.\n", st.KnownHostsPath())
	return ExitOK
}

func (c *ctx) cmdVPSTest(args []string) int {
	var serverName string
	fs := c.newFlagSet("vps test")
	fs.StringVar(&serverName, "server", "", "nombre del servidor")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	st, err := c.openVPSStore()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	prof, ok, err := st.GetProfile(serverName)
	if err != nil || !ok {
		return c.fail("not_found", "servidor %q no encontrado", serverName)
	}
	if err := st.TestConnection(c.runCtx, prof); err != nil {
		return c.fail("ssh_error", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"ok": true, "server": prof.Name})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Conexión SSH con %q (%s@%s:%d) verificada correctamente.\n", prof.Name, prof.User, prof.Host, prof.Port)
	return ExitOK
}

func (c *ctx) cmdVPSBootstrap(args []string) int {
	var serverName string
	var firewall, yes bool
	var sshPort int
	fs := c.newFlagSet("vps bootstrap")
	fs.StringVar(&serverName, "server", "", "nombre del servidor")
	fs.BoolVar(&firewall, "firewall", false, "habilitar firewall UFW dejando abierto SSH, 80 y 443")
	fs.IntVar(&sshPort, "ssh-port", 0, "puerto SSH a mantener abierto en UFW (por defecto el del servidor)")
	fs.BoolVar(&yes, "yes", false, "ejecutar el script en el servidor tras revisarlo")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	st, err := c.openVPSStore()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	prof, ok, err := st.GetProfile(serverName)
	if err != nil || !ok {
		return c.fail("not_found", "servidor %q no encontrado", serverName)
	}
	if sshPort == 0 {
		sshPort = prof.Port
	}
	opts := vps.BootstrapOptions{
		DeployUser:        "deploy",
		SSHPort:           sshPort,
		ConfigureFirewall: firewall,
		DeployPubKey:      prof.PubKey,
	}
	script, err := vps.RenderBootstrapScript(opts)
	if err != nil {
		return c.fail("invalid_args", "%v", err)
	}
	if !yes {
		if c.json {
			_ = c.outputJSON(map[string]any{"requiresConfirmation": true, "server": prof.Name, "script": script})
			return ExitNeedConfirm
		}
		fmt.Fprintln(c.out, script)
		fmt.Fprintln(c.errOut, "Revisá el script anterior. Podés copiarlo o ejecutarlo en el VPS agregando --yes (código 2).")
		return ExitNeedConfirm
	}
	if err := st.RunBootstrap(c.runCtx, prof, opts, c.out); err != nil {
		return c.fail("ssh_error", "bootstrap falló: %v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"ok": true, "server": prof.Name})
		return ExitOK
	}
	return ExitOK
}

func (c *ctx) cmdVPSDeploy(args []string) int {
	var serverName, siteName, domain, releaseID string
	var passwordFile, authUser string
	var allowSecrets, passwordStdin, yes bool
	var maxFileSize int64
	fs := c.newFlagSet("vps deploy")
	fs.StringVar(&serverName, "server", "", "nombre del servidor VPS")
	fs.StringVar(&siteName, "site", "", "nombre del sitio en el VPS")
	fs.StringVar(&domain, "domain", "", "dominio HTTPS del sitio")
	fs.StringVar(&releaseID, "release", "", "release preparada previamente")
	fs.BoolVar(&allowSecrets, "allow-secrets", false, "permitir subir aunque el escáner encuentre secretos")
	fs.Int64Var(&maxFileSize, "max-file-size", 0, "límite máximo por archivo")
	fs.StringVar(&passwordFile, "password-file", "", "archivo con la contraseña para Caddy basic_auth (PV-2; el hash se genera localmente)")
	fs.BoolVar(&passwordStdin, "password-stdin", false, "leer contraseña de protección básica desde stdin (PV-2)")
	fs.StringVar(&authUser, "auth-user", "click2site", "usuario para Caddy basic_auth (PV-2)")
	fs.BoolVar(&yes, "yes", false, "confirmar subida y activación en el VPS")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "click2site vps deploy: indicá la carpeta del proyecto")
	}
	if passwordFile != "" && passwordStdin {
		return c.fail("invalid_args", "click2site vps deploy: indicá solo --password-file o --password-stdin")
	}
	var basicAuthHash string
	if passwordFile != "" || passwordStdin {
		if err := vps.ValidateBasicAuthUser(authUser); err != nil {
			return c.fail("invalid_args", "click2site vps deploy: %v", err)
		}
		rawPw, err := c.readSecretFromSource(passwordFile, passwordStdin)
		if err != nil {
			return c.fail("invalid_args", "click2site vps deploy: %v", err)
		}
		// PV-2: el hash bcrypt se genera localmente antes de subir nada al VPS.
		h, err := vps.HashBcrypt(rawPw, vps.DefaultBcryptCost)
		if err != nil {
			return c.fail("invalid_args", "click2site vps deploy: %v", err)
		}
		basicAuthHash = h
	}
	st, err := c.openVPSStore()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	prof, ok, err := st.GetProfile(serverName)
	if err != nil || !ok {
		return c.fail("not_found", "servidor %q no encontrado", serverName)
	}
	abs, err := filepath.Abs(fs.Arg(0))
	if err != nil {
		return c.fail("invalid_args", "%v", err)
	}
	siteDir := filepath.Join(abs, "site")
	if fi, err := os.Stat(siteDir); err != nil || !fi.IsDir() {
		siteDir = abs
	}
	if siteName == "" {
		siteName = sanitizeName(filepath.Base(abs))
	}
	opts := vps.DeployOptions{
		Profile:       prof,
		SiteName:      siteName,
		Domain:        domain,
		SiteDir:       siteDir,
		ReleaseID:     releaseID,
		MaxFileSize:   maxFileSize,
		AllowSecrets:  allowSecrets,
		BasicAuthUser: authUser,
		BasicAuthHash: basicAuthHash,
	}
	plan, err := st.PrepareDeploy(opts)
	if err != nil {
		if se, ok := err.(*release.SecretsError); ok {
			c.printSecrets(se)
			return ExitError
		}
		return c.fail("invalid_args", "click2site vps deploy: %v", err)
	}
	if !yes {
		if c.json {
			_ = c.outputJSON(map[string]any{"requiresConfirmation": true, "plan": plan})
			return ExitNeedConfirm
		}
		fmt.Fprintf(c.out, "Destino VPS: %s (%s) — Sitio: %s — Dominio: https://%s\n", plan.ServerName, plan.Host, plan.SiteName, plan.Domain)
		fmt.Fprintf(c.out, "Release preparada: %s (%d archivos, %d bytes)\n", plan.Summary.ReleaseID, plan.Summary.Files, plan.Summary.Bytes)
		if plan.PasswordProtected {
			fmt.Fprintln(c.out, "Acceso: protección básica con contraseña vía Caddy basic_auth (quien tenga la contraseña puede reenviarla).")
		}
		fmt.Fprintf(c.out, "Caddyfile a validar:\n%s\n", plan.Caddyfile)
		fmt.Fprintln(c.errOut, "Volvé a ejecutar con --yes para subir y activar en el VPS (código 2).")
		return ExitNeedConfirm
	}
	res, err := st.DeployRelease(c.runCtx, opts, plan)
	if err != nil {
		return c.fail("deploy_error", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"deploy": res})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Sitio %q activado en https://%s (release %s vía %s).\n", res.SiteName, res.Domain, res.RemoteReleaseID, res.Transport)
	return ExitOK
}

func (c *ctx) cmdVPSReleases(args []string) int {
	var serverName, siteName string
	fs := c.newFlagSet("vps releases")
	fs.StringVar(&serverName, "server", "", "nombre del servidor")
	fs.StringVar(&siteName, "site", "", "nombre del sitio")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	st, err := c.openVPSStore()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	prof, ok, err := st.GetProfile(serverName)
	if err != nil || !ok {
		return c.fail("not_found", "servidor %q no encontrado", serverName)
	}
	rels, err := st.ListReleases(c.runCtx, prof, siteName)
	if err != nil {
		return c.fail("ssh_error", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"releases": rels})
		return ExitOK
	}
	for _, r := range rels {
		mark := " "
		if r.Active {
			mark = "*"
		}
		fmt.Fprintf(c.out, "%s %s\n", mark, r.ID)
	}
	return ExitOK
}

func (c *ctx) cmdVPSRollback(args []string) int {
	var serverName, siteName, releaseID string
	var yes bool
	fs := c.newFlagSet("vps rollback")
	fs.StringVar(&serverName, "server", "", "nombre del servidor")
	fs.StringVar(&siteName, "site", "", "nombre del sitio")
	fs.StringVar(&releaseID, "release", "", "ID de la release a activar (r-...)")
	fs.BoolVar(&yes, "yes", false, "confirmar el cambio de versión")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if err := vps.ValidateSiteName(siteName); err != nil {
		return c.fail("invalid_args", "%v", err)
	}
	if err := vps.ValidateReleaseID(releaseID); err != nil {
		return c.fail("invalid_args", "%v", err)
	}
	if !yes {
		if c.json {
			_ = c.outputJSON(map[string]any{"requiresConfirmation": true, "server": serverName, "site": siteName, "release": releaseID})
			return ExitNeedConfirm
		}
		fmt.Fprintf(c.out, "Se activará la versión %s para el sitio %q en %q.\n", releaseID, siteName, serverName)
		fmt.Fprintln(c.errOut, "Volvé a ejecutar con --yes para confirmar (código 2).")
		return ExitNeedConfirm
	}
	st, err := c.openVPSStore()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	prof, ok, err := st.GetProfile(serverName)
	if err != nil || !ok {
		return c.fail("not_found", "servidor %q no encontrado", serverName)
	}
	if err := st.Rollback(c.runCtx, prof, siteName, releaseID); err != nil {
		return c.fail("ssh_error", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"rolledBackTo": releaseID, "site": siteName})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Versión %s activada para %q.\n", releaseID, siteName)
	return ExitOK
}

func (c *ctx) cmdVPSStatus(args []string) int {
	var serverName, domain string
	fs := c.newFlagSet("vps status")
	fs.StringVar(&serverName, "server", "", "nombre del servidor (opcional para comprobar Caddy)")
	fs.StringVar(&domain, "domain", "", "dominio HTTPS del sitio")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	st, err := c.openVPSStore()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	opts := vps.HealthCheckOptions{Domain: domain}
	if serverName != "" {
		if prof, ok, err := st.GetProfile(serverName); err == nil && ok {
			opts.Profile = &prof
		}
	}
	rep, err := st.CheckSiteHTTPS(c.runCtx, opts)
	if err != nil {
		return c.fail("invalid_args", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"health": rep})
		if !rep.OK {
			return ExitError
		}
		return ExitOK
	}
	fmt.Fprintf(c.out, "Sitio https://%s — OK=%v (certificado válido=%v, días=%d, HTTP=%d, Caddy=%v)\n",
		rep.Domain, rep.OK, rep.CertValid, rep.CertDaysLeft, rep.HTTPStatus, rep.CaddyActive)
	for _, p := range rep.Problems {
		fmt.Fprintf(c.out, "  - Problema: %s\n", p)
	}
	if rep.ConcreteAction != "" {
		fmt.Fprintf(c.out, "  Siguiente paso: %s\n", rep.ConcreteAction)
	}
	if !rep.OK {
		return ExitError
	}
	return ExitOK
}

func (c *ctx) cmdVPSRemove(args []string) int {
	var serverName, siteName, confirmName string
	fs := c.newFlagSet("vps remove")
	fs.StringVar(&serverName, "server", "", "nombre del servidor")
	fs.StringVar(&siteName, "site", "", "nombre del sitio a retirar")
	fs.StringVar(&confirmName, "confirm-name", "", "escribí exactamente el nombre del sitio para confirmar")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	plan, err := vps.PlanRemoveSite(siteName)
	if err != nil {
		return c.fail("invalid_args", "%v", err)
	}
	if confirmName != siteName {
		if c.json {
			_ = c.outputJSON(map[string]any{"requiresConfirmation": true, "plan": plan, "hint": "Pasá --confirm-name " + siteName + " para confirmar"})
			return ExitNeedConfirm
		}
		fmt.Fprintf(c.out, "Se eliminarán del servidor %q:\n", serverName)
		for _, p := range plan.Paths {
			fmt.Fprintf(c.out, "  - %s\n", p)
		}
		fmt.Fprintf(c.errOut, "Para confirmar, volvé a ejecutar con --confirm-name %s (código 2).\n", siteName)
		return ExitNeedConfirm
	}
	st, err := c.openVPSStore()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	prof, ok, err := st.GetProfile(serverName)
	if err != nil || !ok {
		return c.fail("not_found", "servidor %q no encontrado", serverName)
	}
	rem, err := st.RemoveSite(c.runCtx, prof, siteName, confirmName)
	if err != nil {
		return c.fail("ssh_error", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"removed": rem})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Sitio %q retirado del servidor %q.\n", siteName, serverName)
	return ExitOK
}

func (c *ctx) cmdVPSAudit(args []string) int {
	var limit int
	fs := c.newFlagSet("vps audit")
	fs.IntVar(&limit, "limit", 50, "cantidad máxima de comandos a mostrar")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	st, err := c.openVPSStore()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	entries, err := st.ReadAudit(limit)
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"entries": entries})
		return ExitOK
	}
	if len(entries) == 0 {
		fmt.Fprintln(c.out, "No hay comandos remotos registrados.")
		return ExitOK
	}
	for _, e := range entries {
		status := "OK"
		if !e.OK {
			status = "ERROR"
		}
		fmt.Fprintf(c.out, "%s [%s] (%s) %s -> %s\n", e.Timestamp, status, e.Server, e.Action, e.Command)
	}
	return ExitOK
}
