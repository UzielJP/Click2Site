package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"prompt2site/internal/cloudflare"
	"prompt2site/internal/secrets"
	"prompt2site/internal/state"
)

// cmdConnections implementa `prompt2site connections list|save|delete|consent-file` (CS-1, CS-2, CS-3).
func (c *ctx) cmdConnections(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		if c.json && len(args) == 0 {
			return c.fail("invalid_args", "prompt2site connections: indicá list, save, delete o consent-file")
		}
		fmt.Fprintln(c.out, `Uso:
  prompt2site connections list [--json]
  prompt2site connections save <nombre> --type <tipo> (--token-file <ruta> | --token-stdin) [--json]
  prompt2site connections delete <nombre> [--yes] [--json]
  prompt2site connections consent-file on|off [--json]`)
		if len(args) == 0 {
			return ExitError
		}
		return ExitOK
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list":
		return c.cmdConnectionsList(rest)
	case "save":
		return c.cmdConnectionsSave(rest)
	case "delete":
		return c.cmdConnectionsDelete(rest)
	case "consent-file":
		return c.cmdConnectionsConsentFile(rest)
	default:
		return c.fail("invalid_args", "prompt2site connections: subcomando desconocido %q (usá list, save, delete o consent-file)", sub)
	}
}

func (c *ctx) openSecretsAndState() (*secrets.Store, *state.File, string, error) {
	dir, err := state.Dir()
	if err != nil {
		return nil, nil, "", err
	}
	if err := state.Ensure(dir); err != nil {
		return nil, nil, "", err
	}
	st, err := state.Load()
	if err != nil {
		return nil, nil, "", err
	}
	return secrets.OpenForStateDir(dir), st, dir, nil
}

func (c *ctx) cmdConnectionsList(args []string) int {
	fs := c.newFlagSet("connections list")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	store, st, dir, err := c.openSecretsAndState()
	if err != nil {
		return c.fail("internal_error", "prompt2site connections list: %v", err)
	}
	meta, err := store.ListMeta()
	if err != nil {
		if errors.Is(err, secrets.ErrConsentRequired) {
			return c.fail("consent_required", "%v (usá `prompt2site connections consent-file on` si querés habilitar archivo 0600)", err)
		}
		if errors.Is(err, secrets.ErrLocked) {
			return c.fail("keychain_locked", "%v", err)
		}
		return c.fail("internal_error", "prompt2site connections list: %v", err)
	}

	type connRow struct {
		Name          string   `json:"name"`
		Type          string   `json:"type,omitempty"`
		UpdatedAt     string   `json:"updatedAt,omitempty"`
		AffectedSites []string `json:"affectedSites,omitempty"`
	}
	rows := make([]connRow, 0, len(meta))
	for _, m := range meta {
		rows = append(rows, connRow{
			Name:          m.Name,
			Type:          m.Type,
			UpdatedAt:     m.UpdatedAt,
			AffectedSites: secrets.AffectedSites(st, m.Name),
		})
	}
	if c.json {
		_ = c.outputJSON(map[string]any{
			"backend":     store.BackendName(),
			"fileConsent": secrets.HasFileFallbackConsent(dir),
			"connections": rows,
		})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Almacén activo: %s\n", store.BackendName())
	if len(rows) == 0 {
		fmt.Fprintln(c.out, "No hay conexiones guardadas.")
		return ExitOK
	}
	for _, r := range rows {
		typ := r.Type
		if typ == "" {
			typ = "desconocido"
		}
		line := fmt.Sprintf("- %s (%s", r.Name, typ)
		if r.UpdatedAt != "" {
			line += ", actualizado: " + r.UpdatedAt
		}
		line += ")"
		if len(r.AffectedSites) > 0 {
			line += " — sitios: " + strings.Join(r.AffectedSites, ", ")
		}
		fmt.Fprintln(c.out, line)
	}
	return ExitOK
}

func (c *ctx) cmdConnectionsSave(args []string) int {
	var (
		connType   string
		tokenFile  string
		tokenStdin bool
	)
	fs := c.newFlagSet("connections save")
	fs.StringVar(&connType, "type", "cloudflare-named-tunnel", "tipo de conexión (cloudflare-named-tunnel, cloudflare-api-token, vps-ssh-key)")
	fs.StringVar(&tokenFile, "token-file", "", "archivo con el secreto")
	fs.BoolVar(&tokenStdin, "token-stdin", false, "leer secreto desde stdin")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "prompt2site connections save: indicá el nombre de la conexión")
	}
	name := fs.Arg(0)
	if (tokenFile == "" && !tokenStdin) || (tokenFile != "" && tokenStdin) {
		return c.fail("invalid_args", "prompt2site connections save: indicá exactamente --token-file o --token-stdin (nunca pases secretos como argumento)")
	}
	val, err := c.readSecretFromSource(tokenFile, tokenStdin)
	if err != nil {
		return c.fail("invalid_args", "prompt2site connections save: %v", err)
	}
	if cloudflare.LooksLikeGlobalAPIKey(val) {
		return c.fail("global_api_key_rejected", "lo que pegaste tiene formato de Global API Key de Cloudflare; nunca uses tu Global API Key acá")
	}
	if connType == "cloudflare-named-tunnel" {
		v := cloudflare.ValidateTunnelToken(val)
		if !v.Valid {
			return c.fail("invalid_token", "%s", v.Error)
		}
	}
	store, _, _, err := c.openSecretsAndState()
	if err != nil {
		return c.fail("internal_error", "prompt2site connections save: %v", err)
	}
	if err := store.Set(name, connType, val); err != nil {
		if errors.Is(err, secrets.ErrConsentRequired) {
			return c.fail("consent_required", "%v", err)
		}
		if errors.Is(err, secrets.ErrLocked) {
			return c.fail("keychain_locked", "%v", err)
		}
		return c.fail("internal_error", "prompt2site connections save: %v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{
			"saved":   name,
			"type":    connType,
			"backend": store.BackendName(),
		})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Conexión %q (%s) guardada en %s.\n", name, connType, store.BackendName())
	return ExitOK
}

func (c *ctx) cmdConnectionsDelete(args []string) int {
	var yes bool
	fs := c.newFlagSet("connections delete")
	fs.BoolVar(&yes, "yes", false, "confirmar la eliminación de la conexión")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "prompt2site connections delete: indicá el nombre de la conexión")
	}
	name := fs.Arg(0)
	store, st, _, err := c.openSecretsAndState()
	if err != nil {
		return c.fail("internal_error", "prompt2site connections delete: %v", err)
	}
	affected := secrets.AffectedSites(st, name)
	if !yes {
		msg := fmt.Sprintf("Vas a eliminar la conexión %q.", name)
		if len(affected) > 0 {
			msg += fmt.Sprintf(" Dejarán de funcionar estos sitios: %s.", strings.Join(affected, ", "))
		}
		if c.json {
			_ = c.outputJSON(map[string]any{
				"requiresConfirmation": true,
				"name":                 name,
				"affectedSites":        affected,
				"message":              msg,
			})
			return ExitNeedConfirm
		}
		fmt.Fprintln(c.out, msg)
		fmt.Fprintf(c.errOut, "prompt2site connections delete: volvé a ejecutar con --yes para confirmar (código 2).\n")
		return ExitNeedConfirm
	}
	if err := store.Delete(name); err != nil {
		return c.fail("internal_error", "prompt2site connections delete: %v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{
			"deleted":       name,
			"affectedSites": affected,
		})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Conexión %q eliminada.\n", name)
	if len(affected) > 0 {
		fmt.Fprintf(c.out, "Sitios que requerirán nueva credencial: %s\n", strings.Join(affected, ", "))
	}
	return ExitOK
}

func (c *ctx) cmdConnectionsConsentFile(args []string) int {
	fs := c.newFlagSet("connections consent-file")
	if ok, code := c.parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 || (fs.Arg(0) != "on" && fs.Arg(0) != "off") {
		return c.fail("invalid_args", "prompt2site connections consent-file: usá on u off")
	}
	allow := fs.Arg(0) == "on"
	dir, err := state.Dir()
	if err != nil {
		return c.fail("internal_error", "%v", err)
	}
	if err := state.Ensure(dir); err != nil {
		return c.fail("internal_error", "%v", err)
	}
	if err := secrets.SetFileFallbackConsent(dir, allow); err != nil {
		return c.fail("internal_error", "%v", err)
	}
	store := secrets.OpenForStateDir(dir)
	if c.json {
		_ = c.outputJSON(map[string]any{
			"allowFileFallback": allow,
			"backend":           store.BackendName(),
		})
		return ExitOK
	}
	if allow {
		fmt.Fprintln(c.out, "Consentimiento guardado: si el llavero del sistema no está disponible, se usará un archivo local 0600.")
	} else {
		fmt.Fprintln(c.out, "Consentimiento revocado: solo se usará el llavero del sistema operativo.")
	}
	return ExitOK
}

func (c *ctx) readSecretFromSource(tokenFile string, tokenStdin bool) (string, error) {
	const maxSecretBytes = 64 * 1024
	if tokenFile != "" {
		f, err := os.Open(tokenFile)
		if err != nil {
			return "", fmt.Errorf("no se pudo leer --token-file: %w", err)
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxSecretBytes))
		if err != nil {
			return "", fmt.Errorf("no se pudo leer --token-file: %w", err)
		}
		val := strings.TrimSpace(string(data))
		if val == "" {
			return "", errors.New("el archivo indicado en --token-file está vacío")
		}
		return val, nil
	}
	in := c.in
	if in == nil {
		in = os.Stdin
	}
	data, err := io.ReadAll(io.LimitReader(in, maxSecretBytes))
	if err != nil {
		return "", fmt.Errorf("no se pudo leer desde stdin: %w", err)
	}
	val := strings.TrimSpace(string(data))
	if val == "" {
		return "", errors.New("no se recibió ningún valor por stdin")
	}
	return val, nil
}
