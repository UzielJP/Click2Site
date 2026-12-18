package vps

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"click2site/internal/release"
	"click2site/internal/server"
)

// CommandRunner abstrae la ejecución de comandos externos (ssh, ssh-keygen,
// ssh-keyscan, rsync) para permitir pruebas unitarias sin tocar servidores reales.
type CommandRunner interface {
	Run(ctx context.Context, name string, args []string, stdin io.Reader) ([]byte, error)
	RunStreaming(ctx context.Context, name string, args []string, stdin io.Reader, out io.Writer) error
	LookPath(file string) (string, error)
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args []string, stdin io.Reader) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = stdin
	return cmd.CombinedOutput()
}

func (execRunner) RunStreaming(ctx context.Context, name string, args []string, stdin io.Reader, out io.Writer) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = stdin
	cmd.Stdout = out
	cmd.Stderr = out
	return cmd.Run()
}

func (execRunner) LookPath(file string) (string, error) {
	return exec.LookPath(file)
}

// withTempKeyFile materializa temporalmente la clave privada desde CS-1 en un
// archivo 0600 (eliminado inmediatamente al retornar) para invocar ssh/rsync.
func (s *Store) withTempKeyFile(profile ServerProfile, fn func(keyPath string) error) error {
	keyRef := profile.KeyRef
	if keyRef == "" {
		keyRef = SSHKeyRef(profile.Name)
	}
	priv, err := s.Secrets.Get(keyRef)
	if err != nil {
		return fmt.Errorf("no se encontró la clave SSH %q en el almacén seguro: %w", keyRef, err)
	}
	tmpDir, err := os.MkdirTemp("", "p2s-key-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	keyFile := filepath.Join(tmpDir, "id")
	if !strings.HasSuffix(priv, "\n") {
		priv += "\n"
	}
	if err := os.WriteFile(keyFile, []byte(priv), 0o600); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(keyFile, 0o600)
	}
	defer os.Remove(keyFile)
	return fn(keyFile)
}

// ensureHostTrusted exige que la huella del servidor esté fijada en known_hosts (VP-3).
func (s *Store) ensureHostTrusted(profile ServerProfile) error {
	_, found, err := s.findKnownHost(profile.Host, profile.Port)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("la huella SSH de %s:%d aún no fue confirmada y fijada (usá `prompt2site vps trust` primero)", profile.Host, profile.Port)
	}
	return nil
}

func (s *Store) sshBaseArgs(profile ServerProfile, keyFile string) []string {
	port := profile.Port
	if port == 0 {
		port = 22
	}
	return []string{
		"-i", keyFile,
		"-p", strconv.Itoa(port),
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=yes",
		"-o", "UserKnownHostsFile=" + s.KnownHostsPath(),
		"-o", "ConnectTimeout=10",
		"-o", "IdentitiesOnly=yes",
		profile.User + "@" + profile.Host,
	}
}

func (s *Store) runSSH(ctx context.Context, profile ServerProfile, action, remoteCmd string, stdin io.Reader) ([]byte, error) {
	if err := s.ensureHostTrusted(profile); err != nil {
		return nil, err
	}
	var out []byte
	var runErr error
	err := s.withTempKeyFile(profile, func(keyFile string) error {
		args := append(s.sshBaseArgs(profile, keyFile), remoteCmd)
		out, runErr = s.runner().Run(ctx, "ssh", args, stdin)
		return nil
	})
	if err != nil {
		return nil, err
	}
	entry := AuditEntry{
		Server:  profile.Name,
		Action:  action,
		Command: sanitizeAuditCmd(remoteCmd),
		OK:      runErr == nil,
	}
	if runErr != nil {
		entry.Error = runErr.Error()
	}
	_ = s.RecordAudit(entry)
	return out, runErr
}

func (s *Store) runSSHStreaming(ctx context.Context, profile ServerProfile, action, remoteCmd string, stdin io.Reader, out io.Writer) error {
	if err := s.ensureHostTrusted(profile); err != nil {
		return err
	}
	var runErr error
	err := s.withTempKeyFile(profile, func(keyFile string) error {
		args := append(s.sshBaseArgs(profile, keyFile), remoteCmd)
		runErr = s.runner().RunStreaming(ctx, "ssh", args, stdin, out)
		return nil
	})
	if err != nil {
		return err
	}
	entry := AuditEntry{
		Server:  profile.Name,
		Action:  action,
		Command: sanitizeAuditCmd(remoteCmd),
		OK:      runErr == nil,
	}
	if runErr != nil {
		entry.Error = runErr.Error()
	}
	_ = s.RecordAudit(entry)
	return runErr
}

func sanitizeAuditCmd(cmd string) string {
	s := strings.TrimSpace(strings.ReplaceAll(cmd, "\r\n", "\n"))
	if len(s) > 400 {
		s = s[:400] + "…"
	}
	return s
}

// TestConnection comprueba la conectividad SSH con la clave dedicada sin contraseña (VP-1).
func (s *Store) TestConnection(ctx context.Context, profile ServerProfile) error {
	out, err := s.runSSH(ctx, profile, "test-connection", "echo prompt2site-ok", nil)
	if err != nil {
		return fmt.Errorf("prueba de conexión SSH falló: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// RunBootstrap ejecuta el script de preparación en el VPS mostrando la salida en vivo (VP-4).
func (s *Store) RunBootstrap(ctx context.Context, profile ServerProfile, opts BootstrapOptions, liveOut io.Writer) error {
	script, err := RenderBootstrapScript(opts)
	if err != nil {
		return err
	}
	if liveOut == nil {
		liveOut = io.Discard
	}
	return s.runSSHStreaming(ctx, profile, "bootstrap", "bash -s", strings.NewReader(script), liveOut)
}

// DeployOptions configura la subida y activación atómica en un VPS (VP-5, VP-6, VP-7).
type DeployOptions struct {
	Profile       ServerProfile
	SiteName      string
	Domain        string
	SiteDir       string
	ReleaseID     string // si se preparó antes (opcional)
	MaxFileSize   int64
	AllowSecrets  bool
	KeepPrevious  int    // default: 3 releases anteriores además de la activa
	BasicAuthUser string // PV-2: usuario de basic_auth en Caddy (default "click2site")
	BasicAuthHash string // PV-2: hash bcrypt generado localmente antes de subir
}

// DeployPlan resume qué se va a subir al VPS antes de pedir confirmación (VP-6).
type DeployPlan struct {
	ServerName        string          `json:"serverName"`
	Host              string          `json:"host"`
	SiteName          string          `json:"siteName"`
	Domain            string          `json:"domain"`
	Summary           release.Summary `json:"summary"`
	Caddyfile         string          `json:"caddyfile"`
	PasswordProtected bool            `json:"passwordProtected,omitempty"`
	StagedDir         string          `json:"-"`
}

// PrepareDeploy congela la release, corre el escáner de secretos y genera el
// Caddyfile del sitio para mostrar antes de confirmar (VP-5, VP-6).
func (s *Store) PrepareDeploy(opts DeployOptions) (DeployPlan, error) {
	if err := ValidateSiteName(opts.SiteName); err != nil {
		return DeployPlan{}, err
	}
	domain, err := ValidateDomain(opts.Domain)
	if err != nil {
		return DeployPlan{}, err
	}
	var siteCfg server.SiteConfig
	cfgPath := filepath.Join(opts.SiteDir, ".prompt2site.json")
	if _, statErr := os.Stat(cfgPath); statErr == nil {
		siteCfg, err = server.LoadSiteConfig(cfgPath)
		if err != nil {
			return DeployPlan{}, err
		}
	}
	caddyfile, err := RenderSiteCaddyfile(SiteCaddyConfig{
		SiteName:      opts.SiteName,
		Domain:        domain,
		SiteConfig:    siteCfg,
		BasicAuthUser: opts.BasicAuthUser,
		BasicAuthHash: opts.BasicAuthHash,
	})
	if err != nil {
		return DeployPlan{}, err
	}

	relStore := &release.Store{Dir: filepath.Join(s.StateDir, "vps-staging", opts.SiteName)}
	var sum release.Summary
	if opts.ReleaseID != "" {
		sum, err = relStore.LoadPrepared(opts.ReleaseID)
	} else {
		sum, err = relStore.Prepare(opts.SiteDir, release.Options{
			MaxFileSize:  opts.MaxFileSize,
			AllowSecrets: opts.AllowSecrets,
		})
	}
	if err != nil {
		return DeployPlan{}, err
	}
	return DeployPlan{
		ServerName:        opts.Profile.Name,
		Host:              opts.Profile.Host,
		SiteName:          opts.SiteName,
		Domain:            domain,
		Summary:           sum,
		Caddyfile:         caddyfile,
		PasswordProtected: opts.BasicAuthHash != "",
		StagedDir:         filepath.Join(relStore.Dir, "pending", sum.ReleaseID),
	}, nil
}

// DeployResult describe el despliegue completado en el VPS.
type DeployResult struct {
	SiteName        string `json:"siteName"`
	Domain          string `json:"domain"`
	RemoteReleaseID string `json:"remoteReleaseId"`
	Transport       string `json:"transport"` // "rsync" o "tar-ssh"
	RolledBack      bool   `json:"rolledBack,omitempty"`
}

// DeployRelease sube una release congelada con rsync o tar sobre SSH, verifica
// integridad SHA-256, aplica/valida Caddyfile (restaurando si falla), realiza
// el swap atómico de `current` con `ln -sfn` y `mv -T`, verifica desde el
// servidor y conserva las últimas 3 releases anteriores (VP-5, VP-6, VP-7).
func (s *Store) DeployRelease(ctx context.Context, opts DeployOptions, plan DeployPlan) (DeployResult, error) {
	if err := ValidateSiteName(opts.SiteName); err != nil {
		return DeployResult{}, err
	}
	domain, err := ValidateDomain(plan.Domain)
	if err != nil {
		return DeployResult{}, err
	}
	keepPrev := opts.KeepPrevious
	if keepPrev <= 0 {
		keepPrev = 3
	}

	remoteRelID := "r-" + time.Now().UTC().Format("20060102-150405.000000")
	siteRoot := "/var/www/prompt2site/" + opts.SiteName
	remoteRelDir := siteRoot + "/releases/" + remoteRelID
	localDir := plan.StagedDir
	if localDir == "" {
		localDir = plan.Summary.ReleaseDir
	}
	if localDir == "" {
		return DeployResult{}, errors.New("la release preparada no tiene directorio local")
	}

	// 1. Crear directorio destino remoto.
	mkdirCmd := fmt.Sprintf("mkdir -p %s", shellQuote(remoteRelDir))
	if out, err := s.runSSH(ctx, opts.Profile, "prepare-dir", mkdirCmd, nil); err != nil {
		return DeployResult{}, fmt.Errorf("creando carpeta remota: %v (%s)", err, strings.TrimSpace(string(out)))
	}

	// 2. Subir archivos: rsync si existe local y remotamente, o tar por SSH (Windows compatible).
	transport, err := s.uploadDirectory(ctx, opts.Profile, localDir, remoteRelDir)
	if err != nil {
		_, _ = s.runSSH(ctx, opts.Profile, "cleanup-failed-upload", "rm -rf "+shellQuote(remoteRelDir), nil)
		return DeployResult{}, err
	}

	// 3. Verificar integridad SHA-256 en el servidor remoto antes de tocar current (VP-6).
	manifest, err := buildSHA256Manifest(localDir)
	if err != nil {
		_, _ = s.runSSH(ctx, opts.Profile, "cleanup-failed-upload", "rm -rf "+shellQuote(remoteRelDir), nil)
		return DeployResult{}, err
	}
	if manifest != "" {
		verifyCmd := fmt.Sprintf("cd %s && sha256sum -c -", shellQuote(remoteRelDir))
		if out, err := s.runSSH(ctx, opts.Profile, "verify-integrity", verifyCmd, strings.NewReader(manifest)); err != nil {
			_, _ = s.runSSH(ctx, opts.Profile, "cleanup-failed-upload", "rm -rf "+shellQuote(remoteRelDir), nil)
			return DeployResult{}, fmt.Errorf("falló la verificación de integridad SHA-256 en el VPS (current no cambió): %v (%s)", err, strings.TrimSpace(string(out)))
		}
	}

	// 4. Registrar symlink previo (si existe) para rollback automático si la verificación falla.
	prevOut, _ := s.runSSH(ctx, opts.Profile, "read-current", fmt.Sprintf("readlink -f %s 2>/dev/null || true", shellQuote(siteRoot+"/current")), nil)
	prevTarget := strings.TrimSpace(string(prevOut))

	// 5. Activar symlink atómicamente con ln -sfn + mv -T (VP-7).
	swapCmd := fmt.Sprintf("ln -sfn %s %s && mv -Tf %s %s",
		shellQuote(remoteRelDir), shellQuote(siteRoot+"/current.next"),
		shellQuote(siteRoot+"/current.next"), shellQuote(siteRoot+"/current"))
	if out, err := s.runSSH(ctx, opts.Profile, "activate-symlink", swapCmd, nil); err != nil {
		return DeployResult{}, fmt.Errorf("activando symlink atómico current: %v (%s)", err, strings.TrimSpace(string(out)))
	}

	// 6. Escribir Caddyfile del sitio, ejecutar caddy validate antes de recargar y restaurar si falla (VP-5).
	caddyPath := "/etc/caddy/sites-enabled/" + opts.SiteName + ".caddy"
	caddyBackup := caddyPath + ".bak"
	reloadCaddy := "if [ -x /usr/bin/systemctl ]; then sudo /usr/bin/systemctl reload caddy; else sudo /bin/systemctl reload caddy; fi"
	caddyCmd := fmt.Sprintf(
		"if [ -f %s ]; then cp %s %s; fi; "+
			"cat > %s; "+
			"if ! sudo /usr/bin/caddy validate --config /etc/caddy/Caddyfile; then "+
			"  if [ -f %s ]; then mv %s %s; else rm -f %s; fi; "+
			"  exit 1; "+
			"fi; "+
			"rm -f %s; "+
			"%s",
		shellQuote(caddyPath), shellQuote(caddyPath), shellQuote(caddyBackup),
		shellQuote(caddyPath),
		shellQuote(caddyBackup), shellQuote(caddyBackup), shellQuote(caddyPath), shellQuote(caddyPath),
		shellQuote(caddyBackup),
		reloadCaddy,
	)
	if out, err := s.runSSH(ctx, opts.Profile, "apply-caddyfile", caddyCmd, strings.NewReader(plan.Caddyfile)); err != nil {
		if prevTarget != "" {
			_ = s.restoreSymlink(ctx, opts.Profile, siteRoot, prevTarget)
		}
		return DeployResult{SiteName: opts.SiteName, Domain: domain, RemoteReleaseID: remoteRelID, Transport: transport, RolledBack: prevTarget != ""},
			fmt.Errorf("caddy validate/reload falló (se restauró la configuración anterior): %v (%s)", err, strings.TrimSpace(string(out)))
	}

	// 7. Verificar desde el servidor que Caddy responde realmente sin depender del DNS (VP-7).
	// Si tiene protección básica (PV-2), 401 Unauthorized confirma que Caddy y basic_auth están activos.
	probeCmd := localProbeCommand(domain, opts.BasicAuthHash != "")
	if out, err := s.runSSH(ctx, opts.Profile, "verify-local-serving", probeCmd, nil); err != nil {
		rolled := false
		if prevTarget != "" {
			if s.restoreSymlink(ctx, opts.Profile, siteRoot, prevTarget) == nil {
				rolled = true
			}
		}
		return DeployResult{SiteName: opts.SiteName, Domain: domain, RemoteReleaseID: remoteRelID, Transport: transport, RolledBack: rolled},
			fmt.Errorf("el servidor no respondió tras activar la release (rollback=%v): %v (%s)", rolled, err, strings.TrimSpace(string(out)))
	}

	// 8. Conservar la release activa + últimas 3 anteriores (VP-7).
	keepTotal := keepPrev + 1
	pruneCmd := fmt.Sprintf(
		"cd %s && ls -1dt r-* 2>/dev/null | tail -n +%d | xargs -r rm -rf --",
		shellQuote(siteRoot+"/releases"), keepTotal+1,
	)
	_, _ = s.runSSH(ctx, opts.Profile, "prune-releases", pruneCmd, nil)

	return DeployResult{
		SiteName:        opts.SiteName,
		Domain:          domain,
		RemoteReleaseID: remoteRelID,
		Transport:       transport,
	}, nil
}

func localProbeCommand(domain string, basicAuth bool) string {
	if basicAuth {
		// Importante: no encadenar ambos curl dentro del mismo $(...), porque
		// curl -w '%{http_code}' escribe "000" a stdout al fallar antes de que
		// || ejecute el respaldo HTTP (lo que concatenaba "000200").
		return fmt.Sprintf(
			"code=$(curl -sS -o /dev/null -w '%%{http_code}' --max-time 8 -k --resolve %s %s 2>/dev/null || true); "+
				"if [ -z \"$code\" ] || [ \"$code\" = \"000\" ]; then "+
				"code=$(curl -sS -o /dev/null -w '%%{http_code}' --max-time 8 -H %s http://127.0.0.1/ 2>/dev/null || true); "+
				"fi; "+
				"[ -n \"$code\" ] || code=000; "+
				"case \"$code\" in 200|301|302|401) exit 0;; *) echo \"HTTP $code\"; exit 1;; esac",
			shellQuote(domain+":443:127.0.0.1"),
			shellQuote("https://"+domain+"/"),
			shellQuote("Host: "+domain),
		)
	}
	return fmt.Sprintf(
		"curl -fsS --max-time 8 -k --resolve %s %s >/dev/null 2>&1 || "+
			"curl -fsS --max-time 8 -H %s http://127.0.0.1/ >/dev/null 2>&1",
		shellQuote(domain+":443:127.0.0.1"),
		shellQuote("https://"+domain+"/"),
		shellQuote("Host: "+domain),
	)
}

func (s *Store) restoreSymlink(ctx context.Context, profile ServerProfile, siteRoot, target string) error {
	cmd := fmt.Sprintf("ln -sfn %s %s && mv -Tf %s %s",
		shellQuote(target), shellQuote(siteRoot+"/current.next"),
		shellQuote(siteRoot+"/current.next"), shellQuote(siteRoot+"/current"))
	_, err := s.runSSH(ctx, profile, "rollback-symlink", cmd, nil)
	return err
}

func (s *Store) uploadDirectory(ctx context.Context, profile ServerProfile, localDir, remoteDir string) (string, error) {
	// Intentar rsync si está disponible localmente y remotamente.
	if _, err := s.runner().LookPath("rsync"); err == nil {
		if _, rErr := s.runSSH(ctx, profile, "check-rsync", "command -v rsync >/dev/null 2>&1", nil); rErr == nil {
			var rsyncErr error
			var rsyncOut []byte
			err := s.withTempKeyFile(profile, func(keyFile string) error {
				port := profile.Port
				if port == 0 {
					port = 22
				}
				sshCmd := fmt.Sprintf("ssh -i %s -p %d -o BatchMode=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile=%s -o IdentitiesOnly=yes",
					shellQuote(keyFile), port, shellQuote(s.KnownHostsPath()))
				src := filepath.Clean(localDir) + string(os.PathSeparator)
				dst := fmt.Sprintf("%s@%s:%s/", profile.User, profile.Host, remoteDir)
				rsyncOut, rsyncErr = s.runner().Run(ctx, "rsync", []string{"-az", "--delete", "-e", sshCmd, src, dst}, nil)
				return nil
			})
			if err == nil && rsyncErr == nil {
				_ = s.RecordAudit(AuditEntry{Server: profile.Name, Action: "upload-rsync", Command: "rsync -az -> " + remoteDir, OK: true})
				return "rsync", nil
			}
			_ = s.RecordAudit(AuditEntry{Server: profile.Name, Action: "upload-rsync-fallback", Command: "rsync falló, pasando a tar por SSH", OK: false, Error: strings.TrimSpace(string(rsyncOut))})
		}
	}

	// Fallback universal (incluye Windows sin rsync): stream tar por stdin de SSH
	// vía io.Pipe para no cargar sitios enteros en RAM.
	pr, pw := io.Pipe()
	packErrCh := make(chan error, 1)
	go func() {
		err := streamDirectoryTar(localDir, pw)
		_ = pw.CloseWithError(err)
		packErrCh <- err
	}()
	extractCmd := fmt.Sprintf("tar -xf - -C %s", shellQuote(remoteDir))
	out, sshErr := s.runSSH(ctx, profile, "upload-tar-ssh", extractCmd, pr)
	_ = pr.Close()
	packErr := <-packErrCh
	if sshErr != nil {
		return "", fmt.Errorf("subiendo release por tar/SSH: %v (%s)", sshErr, strings.TrimSpace(string(out)))
	}
	if packErr != nil && !errors.Is(packErr, io.ErrClosedPipe) {
		return "", fmt.Errorf("empaquetando tar local: %w", packErr)
	}
	return "tar-ssh", nil
}

// streamDirectoryTar escribe los archivos regulares de rootDir en w como tar POSIX en streaming.
func streamDirectoryTar(rootDir string, w io.Writer) error {
	tw := tar.NewWriter(w)
	err := filepath.WalkDir(rootDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == rootDir {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(rootDir, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = relSlash
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(tw, f)
		_ = f.Close()
		return copyErr
	})
	if err != nil {
		_ = tw.Close()
		return err
	}
	return tw.Close()
}

// packDirectoryTar empaqueta los archivos regulares de rootDir en un tar POSIX.
func packDirectoryTar(rootDir string) ([]byte, error) {
	var buf bytes.Buffer
	if err := streamDirectoryTar(rootDir, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildSHA256Manifest(rootDir string) (string, error) {
	type line struct {
		path string
		hash string
	}
	var lines []line
	err := filepath.WalkDir(rootDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(rootDir, p)
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, copyErr := io.Copy(h, f)
		_ = f.Close()
		if copyErr != nil {
			return copyErr
		}
		lines = append(lines, line{
			path: filepath.ToSlash(rel),
			hash: hex.EncodeToString(h.Sum(nil)),
		})
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].path < lines[j].path })
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l.hash + "  " + l.path + "\n")
	}
	return b.String(), nil
}

// RemoteRelease representa una versión disponible en el VPS para rollback (VP-8).
type RemoteRelease struct {
	ID     string `json:"id"`
	Active bool   `json:"active"`
}

// ListReleases lista las releases disponibles de un sitio en el VPS (VP-8).
func (s *Store) ListReleases(ctx context.Context, profile ServerProfile, siteName string) ([]RemoteRelease, error) {
	if err := ValidateSiteName(siteName); err != nil {
		return nil, err
	}
	siteRoot := "/var/www/prompt2site/" + siteName
	cmd := fmt.Sprintf("ACTIVE=$(basename \"$(readlink -f %s 2>/dev/null || true)\"); echo \"ACTIVE:$ACTIVE\"; ls -1dt %s/r-* 2>/dev/null | xargs -r -n1 basename || true",
		shellQuote(siteRoot+"/current"), shellQuote(siteRoot+"/releases"))
	out, err := s.runSSH(ctx, profile, "list-releases", cmd, nil)
	if err != nil {
		return nil, fmt.Errorf("listando releases remotas: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	activeID := ""
	var list []RemoteRelease
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "ACTIVE:") {
			activeID = strings.TrimPrefix(line, "ACTIVE:")
			continue
		}
		if ValidateReleaseID(line) == nil {
			list = append(list, RemoteRelease{ID: line, Active: line == activeID})
		}
	}
	return list, nil
}

// Rollback activa una release anterior elegida tras confirmación explícita (VP-8).
func (s *Store) Rollback(ctx context.Context, profile ServerProfile, siteName, releaseID string) error {
	if err := ValidateSiteName(siteName); err != nil {
		return err
	}
	if err := ValidateReleaseID(releaseID); err != nil {
		return err
	}
	siteRoot := "/var/www/prompt2site/" + siteName
	target := siteRoot + "/releases/" + releaseID
	cmd := fmt.Sprintf("test -d %s && ln -sfn %s %s && mv -Tf %s %s",
		shellQuote(target), shellQuote(target), shellQuote(siteRoot+"/current.next"),
		shellQuote(siteRoot+"/current.next"), shellQuote(siteRoot+"/current"))
	if out, err := s.runSSH(ctx, profile, "rollback", cmd, nil); err != nil {
		return fmt.Errorf("rollback a %s falló: %v (%s)", releaseID, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// RemovePlan lista exactamente qué rutas se eliminarán del VPS (VP-11).
type RemovePlan struct {
	SiteName  string   `json:"siteName"`
	Paths     []string `json:"paths"`
	Confirmed bool     `json:"confirmed"`
}

// PlanRemoveSite devuelve las rutas exactas que se borrarán al retirar un sitio (VP-11).
func PlanRemoveSite(siteName string) (RemovePlan, error) {
	if err := ValidateSiteName(siteName); err != nil {
		return RemovePlan{}, err
	}
	return RemovePlan{
		SiteName: siteName,
		Paths: []string{
			"/etc/caddy/sites-enabled/" + siteName + ".caddy",
			"/var/www/prompt2site/" + siteName,
		},
	}, nil
}

// RemoveSite retira un sitio del VPS exigiendo que typedName coincida
// exactamente con siteName (VP-11).
func (s *Store) RemoveSite(ctx context.Context, profile ServerProfile, siteName, typedName string) (RemovePlan, error) {
	plan, err := PlanRemoveSite(siteName)
	if err != nil {
		return RemovePlan{}, err
	}
	if typedName != siteName {
		return plan, fmt.Errorf("para retirar el sitio debés escribir exactamente su nombre (%q)", siteName)
	}
	caddyFile := plan.Paths[0]
	siteDir := plan.Paths[1]
	cmd := fmt.Sprintf("rm -f %s && rm -rf %s && sudo /usr/bin/caddy validate --config /etc/caddy/Caddyfile && (if [ -x /usr/bin/systemctl ]; then sudo /usr/bin/systemctl reload caddy; else sudo /bin/systemctl reload caddy; fi)",
		shellQuote(caddyFile), shellQuote(siteDir))
	if out, err := s.runSSH(ctx, profile, "remove-site", cmd, nil); err != nil {
		return plan, fmt.Errorf("retirando sitio %q: %v (%s)", siteName, err, strings.TrimSpace(string(out)))
	}
	plan.Confirmed = true
	return plan, nil
}

// SiteHealthReport resume DNS, certificado HTTPS, contenido y estado de Caddy (VP-9).
type SiteHealthReport struct {
	Domain         string   `json:"domain"`
	OK             bool     `json:"ok"`
	DNSIPs         []string `json:"dnsIps,omitempty"`
	CertValid      bool     `json:"certValid"`
	CertExpiresAt  string   `json:"certExpiresAt,omitempty"`
	CertDaysLeft   int      `json:"certDaysLeft,omitempty"`
	HTTPStatus     int      `json:"httpStatus,omitempty"`
	CaddyActive    bool     `json:"caddyActive"`
	Problems       []string `json:"problems,omitempty"`
	ConcreteAction string   `json:"concreteAction,omitempty"`
}

// HealthCheckOptions permite inyectar comprobadores para pruebas unitarias (VP-9).
type HealthCheckOptions struct {
	Domain          string
	Profile         *ServerProfile // opcional: si se provee, consulta `systemctl is-active caddy`
	ExpectedSnippet string         // texto esperado en la respuesta HTTPS (opcional)
	LookupHost      func(ctx context.Context, host string) ([]string, error)
	CheckTLS        func(ctx context.Context, host string) (expires time.Time, err error)
	HTTPClient      *http.Client
}

// CheckSiteHTTPS verifica DNS, certificado válido y vencimiento, contenido
// esperado y estado de Caddy, traduciendo errores comunes a pasos concretos (VP-9).
func (s *Store) CheckSiteHTTPS(ctx context.Context, opts HealthCheckOptions) (SiteHealthReport, error) {
	domain, err := ValidateDomain(opts.Domain)
	if err != nil {
		return SiteHealthReport{}, err
	}
	rep := SiteHealthReport{Domain: domain}

	lookup := opts.LookupHost
	if lookup == nil {
		lookup = net.DefaultResolver.LookupHost
	}
	ips, dnsErr := lookup(ctx, domain)
	if dnsErr != nil || len(ips) == 0 {
		rep.Problems = append(rep.Problems, "el dominio no resuelve en DNS")
		rep.ConcreteAction = "Revisá los registros A/AAAA de " + domain + " con `prompt2site dns diagnose`."
	} else {
		rep.DNSIPs = ips
	}

	checkTLS := opts.CheckTLS
	if checkTLS == nil {
		checkTLS = func(ctx context.Context, host string) (time.Time, error) {
			d := &tls.Dialer{
				NetDialer: &net.Dialer{Timeout: 6 * time.Second},
				Config:    &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
			}
			conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, "443"))
			if err != nil {
				return time.Time{}, err
			}
			defer conn.Close()
			state := conn.(*tls.Conn).ConnectionState()
			if len(state.PeerCertificates) == 0 {
				return time.Time{}, errors.New("el servidor no presentó certificado TLS")
			}
			return state.PeerCertificates[0].NotAfter, nil
		}
	}
	exp, tlsErr := checkTLS(ctx, domain)
	if tlsErr != nil {
		rep.Problems = append(rep.Problems, "certificado HTTPS inválido o puerto 443 inaccesible: "+tlsErr.Error())
		if rep.ConcreteAction == "" {
			rep.ConcreteAction = "Verificá que los puertos 80 y 443 estén abiertos en el VPS, que DNS apunte a su IP y que Caddy esté activo."
		}
	} else {
		rep.CertValid = true
		rep.CertExpiresAt = exp.UTC().Format(time.RFC3339)
		rep.CertDaysLeft = int(time.Until(exp).Hours() / 24)
		if rep.CertDaysLeft <= 7 {
			rep.Problems = append(rep.Problems, fmt.Sprintf("el certificado vence en %d día(s)", rep.CertDaysLeft))
		}
	}

	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	if req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+domain+"/", nil); reqErr == nil {
		resp, httpErr := client.Do(req)
		if httpErr != nil {
			rep.Problems = append(rep.Problems, "error consultando HTTPS: "+httpErr.Error())
		} else {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
			_ = resp.Body.Close()
			rep.HTTPStatus = resp.StatusCode
			if resp.StatusCode >= 400 {
				rep.Problems = append(rep.Problems, fmt.Sprintf("el sitio devolvió HTTP %d", resp.StatusCode))
			} else if opts.ExpectedSnippet != "" && !strings.Contains(string(body), opts.ExpectedSnippet) {
				rep.Problems = append(rep.Problems, "el contenido recibido no coincide con el esperado")
			}
		}
	}

	if opts.Profile != nil {
		out, cErr := s.runSSH(ctx, *opts.Profile, "check-caddy", "systemctl is-active caddy", nil)
		if cErr == nil && strings.TrimSpace(string(out)) == "active" {
			rep.CaddyActive = true
		} else {
			rep.Problems = append(rep.Problems, "el servicio Caddy no está activo en el VPS")
			if rep.ConcreteAction == "" {
				rep.ConcreteAction = "Ejecutá `sudo systemctl status caddy` y `sudo journalctl -u caddy -n 50` en el VPS."
			}
		}
	} else {
		rep.CaddyActive = rep.CertValid && rep.HTTPStatus >= 200 && rep.HTTPStatus < 400
	}

	rep.OK = len(rep.Problems) == 0
	return rep, nil
}
