package vps

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"prompt2site/internal/secrets"
)

// ServerProfile almacena los datos de conexión de un VPS SIN secretos (VP-1).
type ServerProfile struct {
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	KeyRef    string `json:"keyRef,omitempty"`
	PubKey    string `json:"pubKey,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
}

// SSHKeyRef devuelve el identificador de la clave privada SSH en internal/secrets (VP-2).
func SSHKeyRef(serverName string) string {
	return "vps-ssh:" + serverName
}

// Store administra perfiles de VPS, known_hosts dedicado y el rastro de auditoría.
type Store struct {
	StateDir string
	Secrets  *secrets.Store
	Runner   CommandRunner // nil => ejecutor real de ssh/ssh-keygen/ssh-keyscan
}

// NewStore crea un Store respaldado por stateDir y el almacén seguro CS-1.
func NewStore(stateDir string, sec *secrets.Store) *Store {
	if sec == nil {
		sec = secrets.OpenForStateDir(stateDir)
	}
	return &Store{
		StateDir: stateDir,
		Secrets:  sec,
		Runner:   execRunner{},
	}
}

func (s *Store) runner() CommandRunner {
	if s.Runner != nil {
		return s.Runner
	}
	return execRunner{}
}

func (s *Store) profilesPath() string {
	return filepath.Join(s.StateDir, "vps-servers.json")
}

// KnownHostsPath devuelve la ruta del archivo known_hosts propio de prompt2site (VP-3).
func (s *Store) KnownHostsPath() string {
	return filepath.Join(s.StateDir, "vps_known_hosts")
}

// AuditPath devuelve la ruta del historial visible de comandos remotos (VP-10).
func (s *Store) AuditPath() string {
	return filepath.Join(s.StateDir, "vps-audit.jsonl")
}

// ListProfiles devuelve los perfiles de servidores registrados ordenados por nombre.
func (s *Store) ListProfiles() ([]ServerProfile, error) {
	data, err := os.ReadFile(s.profilesPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []ServerProfile
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("vps: leyendo perfiles: %w", err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// GetProfile devuelve un perfil de VPS por nombre.
func (s *Store) GetProfile(name string) (ServerProfile, bool, error) {
	list, err := s.ListProfiles()
	if err != nil {
		return ServerProfile{}, false, err
	}
	for _, p := range list {
		if p.Name == name {
			return p, true, nil
		}
	}
	return ServerProfile{}, false, nil
}

// SaveProfile valida y guarda un perfil de servidor (sin secretos, VP-1).
func (s *Store) SaveProfile(p ServerProfile) (ServerProfile, error) {
	if err := ValidateServerName(p.Name); err != nil {
		return ServerProfile{}, err
	}
	if err := ValidateHost(p.Host); err != nil {
		return ServerProfile{}, err
	}
	if p.Port == 0 {
		p.Port = 22
	}
	if err := ValidatePort(p.Port); err != nil {
		return ServerProfile{}, err
	}
	if p.User == "" {
		p.User = "deploy"
	}
	if err := ValidateUser(p.User); err != nil {
		return ServerProfile{}, err
	}
	if p.CreatedAt == "" {
		p.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}

	list, err := s.ListProfiles()
	if err != nil {
		return ServerProfile{}, err
	}
	replaced := false
	for i := range list {
		if list[i].Name == p.Name {
			if p.KeyRef == "" {
				p.KeyRef = list[i].KeyRef
			}
			if p.PubKey == "" {
				p.PubKey = list[i].PubKey
			}
			list[i] = p
			replaced = true
			break
		}
	}
	if !replaced {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return ServerProfile{}, err
	}
	if err := writePrivateFile(s.profilesPath(), data); err != nil {
		return ServerProfile{}, err
	}
	return p, nil
}

// KeyGenResult describe la clave SSH dedicada generada para un VPS (VP-2).
type KeyGenResult struct {
	ServerName   string `json:"serverName"`
	KeyRef       string `json:"keyRef"`
	PublicKey    string `json:"publicKey"`
	Instructions string `json:"instructions"`
}

// GenerateSSHKey crea un par ed25519 dedicado con ssh-keygen, guarda la clave
// privada exclusivamente en el almacén seguro CS-1 y borra el archivo temporal (VP-2).
func (s *Store) GenerateSSHKey(ctx context.Context, serverName string) (KeyGenResult, error) {
	if err := ValidateServerName(serverName); err != nil {
		return KeyGenResult{}, err
	}
	tmpDir, err := os.MkdirTemp("", "p2s-sshkey-*")
	if err != nil {
		return KeyGenResult{}, err
	}
	defer os.RemoveAll(tmpDir)

	keyPath := filepath.Join(tmpDir, "id_ed25519")
	comment := "prompt2site-" + serverName
	out, err := s.runner().Run(ctx, "ssh-keygen", []string{"-t", "ed25519", "-N", "", "-C", comment, "-f", keyPath}, nil)
	if err != nil {
		return KeyGenResult{}, fmt.Errorf("ssh-keygen falló (%v): %s", err, strings.TrimSpace(string(out)))
	}
	privBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return KeyGenResult{}, fmt.Errorf("leyendo clave privada generada: %w", err)
	}
	pubBytes, err := os.ReadFile(keyPath + ".pub")
	if err != nil {
		return KeyGenResult{}, fmt.Errorf("leyendo clave pública generada: %w", err)
	}
	// Borrar de inmediato del directorio temporal antes de salir.
	_ = os.Remove(keyPath)

	ref := SSHKeyRef(serverName)
	if err := s.Secrets.Set(ref, "vps-ssh-ed25519", string(privBytes)); err != nil {
		return KeyGenResult{}, fmt.Errorf("guardando clave privada en almacén seguro: %w", err)
	}
	pub := strings.TrimSpace(string(pubBytes))

	if prof, ok, err := s.GetProfile(serverName); err == nil && ok {
		prof.KeyRef = ref
		prof.PubKey = pub
		_, _ = s.SaveProfile(prof)
	}

	return KeyGenResult{
		ServerName:   serverName,
		KeyRef:       ref,
		PublicKey:    pub,
		Instructions: "Copiá esta clave pública en el panel de tu proveedor de VPS (sección SSH Keys) o agregala a ~/.ssh/authorized_keys del servidor. prompt2site nunca pide la contraseña de tu servidor.",
	}, nil
}

// HostIdentity describe la huella SSH de un servidor para verificación TOFU (VP-3).
type HostIdentity struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Fingerprint string `json:"fingerprint"`
	KeyLine     string `json:"keyLine"`
	Status      string `json:"status"` // "new", "trusted", "changed"
	PinnedLine  string `json:"pinnedLine,omitempty"`
	Warning     string `json:"warning,omitempty"`
}

// ErrHostKeyChanged se devuelve cuando la huella del servidor cambió respecto a
// la fijada en vps_known_hosts. Nunca existe opción para ignorarlo (VP-3).
var ErrHostKeyChanged = errors.New("ALERTA DE SEGURIDAD: la huella SSH del servidor cambió respecto a la fijada; conexión bloqueada para evitar suplantación (MITM)")

// InspectHostIdentity obtiene la huella remota vía ssh-keyscan y ssh-keygen -lf
// y la compara con vps_known_hosts (VP-3).
func (s *Store) InspectHostIdentity(ctx context.Context, host string, port int) (HostIdentity, error) {
	if err := ValidateHost(host); err != nil {
		return HostIdentity{}, err
	}
	if port == 0 {
		port = 22
	}
	if err := ValidatePort(port); err != nil {
		return HostIdentity{}, err
	}

	scanOut, err := s.runner().Run(ctx, "ssh-keyscan", []string{"-T", "5", "-p", strconv.Itoa(port), "-t", "ed25519", host}, nil)
	if err != nil {
		return HostIdentity{}, fmt.Errorf("ssh-keyscan falló para %s:%d (%v): %s", host, port, err, strings.TrimSpace(string(scanOut)))
	}
	keyLine := firstNonCommentLine(string(scanOut))
	if keyLine == "" {
		return HostIdentity{}, fmt.Errorf("no se obtuvo ninguna clave de host ed25519 desde %s:%d", host, port)
	}

	fpOut, err := s.runner().Run(ctx, "ssh-keygen", []string{"-lf", "-"}, bytes.NewBufferString(keyLine+"\n"))
	if err != nil {
		return HostIdentity{}, fmt.Errorf("calculando huella SSH: %v", err)
	}
	fp := strings.TrimSpace(string(fpOut))

	pinned, found, err := s.findKnownHost(host, port)
	if err != nil {
		return HostIdentity{}, err
	}
	id := HostIdentity{
		Host:        host,
		Port:        port,
		Fingerprint: fp,
		KeyLine:     keyLine,
	}
	if !found {
		id.Status = "new"
		return id, nil
	}
	if extractKeyMaterial(pinned) == extractKeyMaterial(keyLine) {
		id.Status = "trusted"
		id.PinnedLine = pinned
		return id, nil
	}
	id.Status = "changed"
	id.PinnedLine = pinned
	id.Warning = ErrHostKeyChanged.Error() + ". Revisá en el panel de tu proveedor si reinstalaste el VPS; si no lo hiciste, alguien podría estar interceptando la conexión."
	return id, ErrHostKeyChanged
}

// PinHostIdentity fija la huella en vps_known_hosts tras confirmación explícita del usuario (VP-3).
// Si ya existía una huella distinta, rechaza la operación (no permite sobreescribir silenciosamente).
func (s *Store) PinHostIdentity(id HostIdentity) error {
	if err := ValidateHost(id.Host); err != nil {
		return err
	}
	if id.Port == 0 {
		id.Port = 22
	}
	if err := ValidatePort(id.Port); err != nil {
		return err
	}
	line := strings.TrimSpace(id.KeyLine)
	if line == "" || strings.ContainsAny(line, "\r\n") {
		return errors.New("línea de clave de host inválida")
	}
	pinned, found, err := s.findKnownHost(id.Host, id.Port)
	if err != nil {
		return err
	}
	if found {
		if extractKeyMaterial(pinned) == extractKeyMaterial(line) {
			return nil
		}
		return ErrHostKeyChanged
	}
	var existing []byte
	if b, err := os.ReadFile(s.KnownHostsPath()); err == nil {
		existing = b
	}
	var buf bytes.Buffer
	buf.Write(existing)
	if len(existing) > 0 && !bytes.HasSuffix(existing, []byte("\n")) {
		buf.WriteByte('\n')
	}
	buf.WriteString(line + "\n")
	return writePrivateFile(s.KnownHostsPath(), buf.Bytes())
}

func knownHostToken(host string, port int) string {
	if port == 22 || port == 0 {
		return host
	}
	return fmt.Sprintf("[%s]:%d", host, port)
}

func (s *Store) findKnownHost(host string, port int) (string, bool, error) {
	f, err := os.Open(s.KnownHostsPath())
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	defer f.Close()
	tok := knownHostToken(host, port)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		for _, h := range strings.Split(fields[0], ",") {
			if strings.EqualFold(h, tok) || (port == 22 && strings.EqualFold(h, host)) {
				return line, true, nil
			}
		}
	}
	return "", false, sc.Err()
}

func extractKeyMaterial(line string) string {
	fields := strings.Fields(line)
	if len(fields) >= 3 {
		return fields[1] + " " + fields[2]
	}
	return strings.TrimSpace(line)
}

func firstNonCommentLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			return line
		}
	}
	return ""
}

// AuditEntry registra cada comando remoto ejecutado, sin secretos (VP-10).
type AuditEntry struct {
	Timestamp string `json:"ts"`
	Server    string `json:"server"`
	Action    string `json:"action"`
	Command   string `json:"command"`
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
}

// RecordAudit agrega una entrada al rastro de seguridad visible en vps-audit.jsonl (VP-10).
func (s *Store) RecordAudit(entry AuditEntry) error {
	if entry.Timestamp == "" {
		entry.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.StateDir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(s.AuditPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

// ReadAudit devuelve las últimas limit entradas del historial de comandos remotos (VP-10).
func (s *Store) ReadAudit(limit int) ([]AuditEntry, error) {
	f, err := os.Open(s.AuditPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var all []AuditEntry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e AuditEntry
		if json.Unmarshal([]byte(line), &e) == nil {
			all = append(all, e)
		}
	}
	if limit > 0 && len(all) > limit {
		all = all[len(all)-limit:]
	}
	return all, sc.Err()
}

func writePrivateFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "vps-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if runtime.GOOS != "windows" {
		if err := tmp.Chmod(0o600); err != nil {
			tmp.Close()
			return err
		}
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		_ = os.Remove(path)
	}
	return os.Rename(tmpName, path)
}
