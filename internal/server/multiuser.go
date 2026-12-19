package server

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	usersFileName     = "users.json"
	auditLogFileName  = "audit.jsonl"
	defaultAuditLimit = 200
	maxAuditReadLimit = 2000
	maxSiteUsers      = 256
)

var (
	// ErrUserNotFound indica que la cuenta no existe en el sitio.
	ErrUserNotFound = errors.New("usuario no encontrado")
	// ErrUserExists indica que ya existe una cuenta con ese nombre de usuario.
	ErrUserExists = errors.New("el usuario ya existe")
	// ErrUserRevoked indica que la cuenta fue revocada por el dueño.
	ErrUserRevoked = errors.New("cuenta revocada")
	// ErrInvalidCredentials indica usuario o contraseña incorrectos.
	ErrInvalidCredentials = errors.New("usuario o contraseña incorrectos")
	// ErrTOTPRequired indica que la cuenta requiere código 2FA (TOTP).
	ErrTOTPRequired = errors.New("se requiere código de verificación en 2 pasos (TOTP)")
	// ErrInvalidUsername indica formato de nombre de usuario inválido.
	ErrInvalidUsername = errors.New("nombre de usuario inválido (2..64 caracteres: letras minúsculas, números, ., _, -)")
	// ErrInvalidRole indica un rol no permitido.
	ErrInvalidRole = errors.New("rol inválido (viewer, editor o admin)")

	usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,63}$`)

	// dummyPasswordHash se evalúa cuando un usuario no existe para igualar costo PBKDF2.
	dummyPasswordHashOnce sync.Once
	dummyPasswordHash     string
)

func getDummyPasswordHash() string {
	dummyPasswordHashOnce.Do(func() {
		h, err := derivePasswordHash("dummy-constant-time-work-factor", pbkdf2Iterations)
		if err == nil {
			dummyPasswordHash = h
		}
	})
	return dummyPasswordHash
}

// SiteUser representa una cuenta local por sitio (PEC-404).
// PasswordHash y TOTPSecret nunca se exponen fuera de este paquete ni en audit.jsonl.
type SiteUser struct {
	Username     string `json:"username"`
	PasswordHash string `json:"passwordHash"`
	Role         string `json:"role"` // viewer | editor | admin
	TOTPSecret   string `json:"totpSecret,omitempty"`
	TOTPEnabled  bool   `json:"totpEnabled"`
	LastTOTPStep int64  `json:"lastTotpStep,omitempty"`
	Revoked      bool   `json:"revoked"`
	TokenVersion int    `json:"tokenVersion"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

// SiteUserView es la representación segura de un usuario para UI/API (sin hashes ni secretos).
type SiteUserView struct {
	Username    string `json:"username"`
	Role        string `json:"role"`
	TOTPEnabled bool   `json:"totpEnabled"`
	Revoked     bool   `json:"revoked"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

// AuditEvent representa una línea del registro local audit.jsonl (sin contraseñas ni tokens).
type AuditEvent struct {
	Timestamp string `json:"timestamp"`
	Site      string `json:"site,omitempty"`
	Username  string `json:"username,omitempty"`
	Action    string `json:"action"`
	Outcome   string `json:"outcome"` // allow | deny | info
	Reason    string `json:"reason,omitempty"`
	ClientIP  string `json:"clientIp,omitempty"`
	Method    string `json:"method,omitempty"`
	Path      string `json:"path,omitempty"`
}

type usersDiskFile struct {
	Version int        `json:"version"`
	Site    string     `json:"site"`
	Users   []SiteUser `json:"users"`
}

// MultiUserStore administra cuentas locales, TOTP 2FA y auditoría audit.jsonl por sitio (PEC-404).
type MultiUserStore struct {
	siteName string
	dir      string

	mu     sync.RWMutex
	users  map[string]*SiteUser
	replay *TOTPReplayGuard
}

// OpenMultiUserStore abre o inicializa el almacén de usuarios locales para un sitio.
func OpenMultiUserStore(siteName, dir string) (*MultiUserStore, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("multiuser: directorio de almacenamiento obligatorio")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	store := &MultiUserStore{
		siteName: strings.TrimSpace(siteName),
		dir:      absDir,
		users:    make(map[string]*SiteUser),
		replay:   NewTOTPReplayGuard(),
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

// SiteName devuelve el nombre del sitio asociado.
func (s *MultiUserStore) SiteName() string {
	return s.siteName
}

// Dir devuelve el directorio donde viven users.json y audit.jsonl.
func (s *MultiUserStore) Dir() string {
	return s.dir
}

// HasUsers indica si el sitio tiene al menos una cuenta multiusuario configurada.
func (s *MultiUserStore) HasUsers() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.users) > 0
}

// NormalizeUsername limpia y valida el nombre de usuario.
func NormalizeUsername(raw string) (string, error) {
	u := strings.ToLower(strings.TrimSpace(raw))
	if !usernameRe.MatchString(u) {
		return "", ErrInvalidUsername
	}
	return u, nil
}

// NormalizeRole valida y normaliza el rol del usuario.
func NormalizeRole(raw string) (string, error) {
	r := strings.ToLower(strings.TrimSpace(raw))
	if r == "" {
		return "viewer", nil
	}
	switch r {
	case "viewer", "editor", "admin":
		return r, nil
	default:
		return "", ErrInvalidRole
	}
}

// AddUser crea una nueva cuenta local con hash PBKDF2-SHA256 (600.000 iteraciones) y TOTP opcional.
func (s *MultiUserStore) AddUser(username, password, role string, enableTOTP bool) (SiteUserView, string, string, error) {
	u, err := NormalizeUsername(username)
	if err != nil {
		return SiteUserView{}, "", "", err
	}
	r, err := NormalizeRole(role)
	if err != nil {
		return SiteUserView{}, "", "", err
	}
	pwHash, err := HashPassword(password)
	if err != nil {
		return SiteUserView{}, "", "", err
	}

	var totpSecret, otpURI string
	if enableTOTP {
		totpSecret, err = GenerateTOTPSecret()
		if err != nil {
			return SiteUserView{}, "", "", err
		}
		issuer := "Suiso"
		if s.siteName != "" {
			issuer = "Suiso-" + s.siteName
		}
		otpURI, err = BuildOTPAuthURI(issuer, u, totpSecret)
		if err != nil {
			return SiteUserView{}, "", "", err
		}
	}

	s.mu.Lock()
	if _, exists := s.users[u]; exists {
		s.mu.Unlock()
		return SiteUserView{}, "", "", ErrUserExists
	}
	if len(s.users) >= maxSiteUsers {
		s.mu.Unlock()
		return SiteUserView{}, "", "", errors.New("se alcanzó el máximo de usuarios locales para este sitio")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	rec := &SiteUser{
		Username:     u,
		PasswordHash: pwHash,
		Role:         r,
		TOTPSecret:   totpSecret,
		TOTPEnabled:  enableTOTP,
		TokenVersion: 1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	s.users[u] = rec
	if err := s.saveLocked(); err != nil {
		delete(s.users, u)
		s.mu.Unlock()
		return SiteUserView{}, "", "", err
	}
	view := rec.view()
	s.mu.Unlock()

	s.LogAudit(AuditEvent{
		Username: u,
		Action:   "user_added",
		Outcome:  "info",
		Reason:   fmt.Sprintf("role=%s totp=%t", r, enableTOTP),
	})
	return view, totpSecret, otpURI, nil
}

// UpdatePassword reemplaza la contraseña de un usuario (PBKDF2-SHA256 600k) e invalida sus sesiones.
func (s *MultiUserStore) UpdatePassword(username, newPassword string) error {
	u, err := NormalizeUsername(username)
	if err != nil {
		return err
	}
	pwHash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}

	s.mu.Lock()
	rec, ok := s.users[u]
	if !ok {
		s.mu.Unlock()
		return ErrUserNotFound
	}
	prevHash := rec.PasswordHash
	prevVer := rec.TokenVersion
	rec.PasswordHash = pwHash
	rec.TokenVersion++
	rec.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.saveLocked(); err != nil {
		rec.PasswordHash = prevHash
		rec.TokenVersion = prevVer
		s.mu.Unlock()
		return err
	}
	s.mu.Unlock()

	s.LogAudit(AuditEvent{Username: u, Action: "password_updated", Outcome: "info"})
	return nil
}

// SetRole actualiza el rol del usuario.
func (s *MultiUserStore) SetRole(username, role string) (SiteUserView, error) {
	u, err := NormalizeUsername(username)
	if err != nil {
		return SiteUserView{}, err
	}
	r, err := NormalizeRole(role)
	if err != nil {
		return SiteUserView{}, err
	}
	s.mu.Lock()
	rec, ok := s.users[u]
	if !ok {
		s.mu.Unlock()
		return SiteUserView{}, ErrUserNotFound
	}
	prev := rec.Role
	rec.Role = r
	rec.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.saveLocked(); err != nil {
		rec.Role = prev
		s.mu.Unlock()
		return SiteUserView{}, err
	}
	view := rec.view()
	s.mu.Unlock()

	s.LogAudit(AuditEvent{Username: u, Action: "role_updated", Outcome: "info", Reason: "role=" + r})
	return view, nil
}

// SetRevoked revoca o reactiva una cuenta, invalidando de inmediato sus cookies activas.
func (s *MultiUserStore) SetRevoked(username string, revoked bool) (SiteUserView, error) {
	u, err := NormalizeUsername(username)
	if err != nil {
		return SiteUserView{}, err
	}
	s.mu.Lock()
	rec, ok := s.users[u]
	if !ok {
		s.mu.Unlock()
		return SiteUserView{}, ErrUserNotFound
	}
	prevRev := rec.Revoked
	prevVer := rec.TokenVersion
	rec.Revoked = revoked
	rec.TokenVersion++
	rec.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.saveLocked(); err != nil {
		rec.Revoked = prevRev
		rec.TokenVersion = prevVer
		s.mu.Unlock()
		return SiteUserView{}, err
	}
	view := rec.view()
	s.mu.Unlock()

	action := "user_revoked"
	if !revoked {
		action = "user_restored"
	}
	s.LogAudit(AuditEvent{Username: u, Action: action, Outcome: "info"})
	return view, nil
}

// DeleteUser elimina permanentemente una cuenta del sitio.
func (s *MultiUserStore) DeleteUser(username string) error {
	u, err := NormalizeUsername(username)
	if err != nil {
		return err
	}
	s.mu.Lock()
	rec, ok := s.users[u]
	if !ok {
		s.mu.Unlock()
		return ErrUserNotFound
	}
	delete(s.users, u)
	if err := s.saveLocked(); err != nil {
		s.users[u] = rec
		s.mu.Unlock()
		return err
	}
	s.replay.Reset(u)
	s.mu.Unlock()

	s.LogAudit(AuditEvent{Username: u, Action: "user_deleted", Outcome: "info"})
	return nil
}

// EnableTOTP genera un nuevo secreto Base32 y URI otpauth:// para el usuario e invalida sesiones previas.
func (s *MultiUserStore) EnableTOTP(username string) (SiteUserView, string, string, error) {
	u, err := NormalizeUsername(username)
	if err != nil {
		return SiteUserView{}, "", "", err
	}
	secret, err := GenerateTOTPSecret()
	if err != nil {
		return SiteUserView{}, "", "", err
	}
	issuer := "Suiso"
	if s.siteName != "" {
		issuer = "Suiso-" + s.siteName
	}
	uri, err := BuildOTPAuthURI(issuer, u, secret)
	if err != nil {
		return SiteUserView{}, "", "", err
	}

	s.mu.Lock()
	rec, ok := s.users[u]
	if !ok {
		s.mu.Unlock()
		return SiteUserView{}, "", "", ErrUserNotFound
	}
	prevSec, prevEn, prevStep, prevVer := rec.TOTPSecret, rec.TOTPEnabled, rec.LastTOTPStep, rec.TokenVersion
	rec.TOTPSecret = secret
	rec.TOTPEnabled = true
	rec.LastTOTPStep = 0
	rec.TokenVersion++
	rec.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.saveLocked(); err != nil {
		rec.TOTPSecret, rec.TOTPEnabled, rec.LastTOTPStep, rec.TokenVersion = prevSec, prevEn, prevStep, prevVer
		s.mu.Unlock()
		return SiteUserView{}, "", "", err
	}
	s.replay.Reset(u)
	view := rec.view()
	s.mu.Unlock()

	s.LogAudit(AuditEvent{Username: u, Action: "totp_enabled", Outcome: "info"})
	return view, secret, uri, nil
}

// DisableTOTP desactiva TOTP 2FA para el usuario y limpia su secreto.
func (s *MultiUserStore) DisableTOTP(username string) (SiteUserView, error) {
	u, err := NormalizeUsername(username)
	if err != nil {
		return SiteUserView{}, err
	}
	s.mu.Lock()
	rec, ok := s.users[u]
	if !ok {
		s.mu.Unlock()
		return SiteUserView{}, ErrUserNotFound
	}
	prevSec, prevEn, prevStep, prevVer := rec.TOTPSecret, rec.TOTPEnabled, rec.LastTOTPStep, rec.TokenVersion
	rec.TOTPSecret = ""
	rec.TOTPEnabled = false
	rec.LastTOTPStep = 0
	rec.TokenVersion++
	rec.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := s.saveLocked(); err != nil {
		rec.TOTPSecret, rec.TOTPEnabled, rec.LastTOTPStep, rec.TokenVersion = prevSec, prevEn, prevStep, prevVer
		s.mu.Unlock()
		return SiteUserView{}, err
	}
	s.replay.Reset(u)
	view := rec.view()
	s.mu.Unlock()

	s.LogAudit(AuditEvent{Username: u, Action: "totp_disabled", Outcome: "info"})
	return view, nil
}

// VerifyUserTOTP verifica un código TOTP del usuario (p. ej. prueba al enlazar app 2FA)
// sin consumir el paso de login a menos que consume==true.
func (s *MultiUserStore) VerifyUserTOTP(username, code string, at time.Time, consume bool) (bool, error) {
	u, err := NormalizeUsername(username)
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	rec, ok := s.users[u]
	if !ok {
		s.mu.Unlock()
		return false, ErrUserNotFound
	}
	if !rec.TOTPEnabled || rec.TOTPSecret == "" {
		s.mu.Unlock()
		return false, errors.New("este usuario no tiene TOTP 2FA activado")
	}
	secret := rec.TOTPSecret
	s.mu.Unlock()

	if at.IsZero() {
		at = time.Now().UTC()
	}
	if !consume {
		_, valid := VerifyTOTPAt(secret, code, at, TOTPDefaultSkew)
		return valid, nil
	}
	step, verr := s.replay.Verify(u, secret, code, at)
	if verr != nil {
		return false, verr
	}
	s.mu.Lock()
	if cur, exists := s.users[u]; exists && step > cur.LastTOTPStep {
		cur.LastTOTPStep = step
		_ = s.saveLocked()
	}
	s.mu.Unlock()
	return true, nil
}

// ListUsers devuelve la lista pública de usuarios (sin hashes ni secretos TOTP).
func (s *MultiUserStore) ListUsers() []SiteUserView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]SiteUserView, 0, len(s.users))
	for _, rec := range s.users {
		out = append(out, rec.view())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Username < out[j].Username })
	return out
}

// Authenticate verifica usuario + contraseña PBKDF2-SHA256 + TOTP 2FA (con anti-replay)
// y registra el resultado en audit.jsonl sin loguear contraseñas ni códigos.
func (s *MultiUserStore) Authenticate(username, password, totpCode string, at time.Time, clientIP, method, reqPath string) (SiteUser, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	u := strings.ToLower(strings.TrimSpace(username))

	s.mu.RLock()
	rec, exists := s.users[u]
	var snap SiteUser
	if exists {
		snap = *rec
	}
	s.mu.RUnlock()

	if !exists {
		// Igualar costo computacional de verificación PBKDF2 ante usuario inexistente.
		if dh := getDummyPasswordHash(); dh != "" {
			_ = VerifyPassword(password, dh)
		}
		s.LogAudit(AuditEvent{
			Username: u,
			Action:   "login_fail",
			Outcome:  "deny",
			Reason:   "unknown_user",
			ClientIP: clientIP,
			Method:   method,
			Path:     reqPath,
		})
		return SiteUser{}, ErrInvalidCredentials
	}

	if snap.Revoked {
		s.LogAudit(AuditEvent{
			Username: u,
			Action:   "login_fail",
			Outcome:  "deny",
			Reason:   "user_revoked",
			ClientIP: clientIP,
			Method:   method,
			Path:     reqPath,
		})
		return SiteUser{}, ErrUserRevoked
	}

	if !VerifyPassword(password, snap.PasswordHash) {
		s.LogAudit(AuditEvent{
			Username: u,
			Action:   "login_fail",
			Outcome:  "deny",
			Reason:   "bad_password",
			ClientIP: clientIP,
			Method:   method,
			Path:     reqPath,
		})
		return SiteUser{}, ErrInvalidCredentials
	}

	// Rehashear en silencio si el usuario tenía un hash con menos iteraciones.
	if NeedsRehash(snap.PasswordHash) {
		if upgraded, herr := derivePasswordHash(password, pbkdf2Iterations); herr == nil {
			s.mu.Lock()
			if cur, ok := s.users[u]; ok && cur.PasswordHash == snap.PasswordHash {
				cur.PasswordHash = upgraded
				cur.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
				_ = s.saveLocked()
				snap.PasswordHash = upgraded
			}
			s.mu.Unlock()
		}
	}

	if snap.TOTPEnabled {
		if strings.TrimSpace(totpCode) == "" {
			s.LogAudit(AuditEvent{
				Username: u,
				Action:   "totp_fail",
				Outcome:  "deny",
				Reason:   "missing_totp",
				ClientIP: clientIP,
				Method:   method,
				Path:     reqPath,
			})
			return SiteUser{}, ErrTOTPRequired
		}
		step, terr := s.replay.Verify(u, snap.TOTPSecret, totpCode, at)
		if terr != nil {
			reason := "invalid_totp"
			if errors.Is(terr, ErrTOTPReplay) {
				reason = "totp_replay"
			}
			s.LogAudit(AuditEvent{
				Username: u,
				Action:   "totp_fail",
				Outcome:  "deny",
				Reason:   reason,
				ClientIP: clientIP,
				Method:   method,
				Path:     reqPath,
			})
			return SiteUser{}, terr
		}
		s.mu.Lock()
		if cur, ok := s.users[u]; ok && step > cur.LastTOTPStep {
			cur.LastTOTPStep = step
			_ = s.saveLocked()
			snap.LastTOTPStep = step
		}
		s.mu.Unlock()
	}

	s.LogAudit(AuditEvent{
		Username: u,
		Action:   "login_ok",
		Outcome:  "allow",
		Reason:   "role=" + snap.Role,
		ClientIP: clientIP,
		Method:   method,
		Path:     reqPath,
	})
	return snap, nil
}

// lookupActiveSessionUser busca un usuario activo para validar su cookie firmada.
func (s *MultiUserStore) lookupActiveSessionUser(username string, tokenVersion int) (SiteUser, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.users[strings.ToLower(strings.TrimSpace(username))]
	if !ok || rec.Revoked || rec.TokenVersion != tokenVersion {
		return SiteUser{}, false
	}
	return *rec, true
}

// LogAudit agrega una línea JSON a audit.jsonl con permisos 0600. Nunca recibe secretos.
func (s *MultiUserStore) LogAudit(ev AuditEvent) {
	if ev.Timestamp == "" {
		ev.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if ev.Site == "" {
		ev.Site = s.siteName
	}
	line, err := json.Marshal(ev)
	if err != nil {
		return
	}
	line = append(line, '\n')

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ensurePrivateDir(s.dir); err != nil {
		return
	}
	p := filepath.Join(s.dir, auditLogFileName)
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	if runtime.GOOS != "windows" {
		_ = f.Chmod(0o600)
	}
	_, _ = f.Write(line)
}

// ReadAudit devuelve los últimos eventos de auditoría (más recientes primero).
func (s *MultiUserStore) ReadAudit(limit int) ([]AuditEvent, error) {
	if limit <= 0 {
		limit = defaultAuditLimit
	}
	if limit > maxAuditReadLimit {
		limit = maxAuditReadLimit
	}

	s.mu.RLock()
	p := filepath.Join(s.dir, auditLogFileName)
	s.mu.RUnlock()

	f, err := os.Open(p)
	if errors.Is(err, os.ErrNotExist) {
		return []AuditEvent{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var all []AuditEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 256*1024)
	for sc.Scan() {
		raw := strings.TrimSpace(sc.Text())
		if raw == "" {
			continue
		}
		var ev AuditEvent
		if json.Unmarshal([]byte(raw), &ev) == nil {
			all = append(all, ev)
		}
	}
	if len(all) > limit {
		all = all[len(all)-limit:]
	}
	// Ordenar más recientes primero para la interfaz.
	for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
		all[i], all[j] = all[j], all[i]
	}
	return all, sc.Err()
}

func (u *SiteUser) view() SiteUserView {
	return SiteUserView{
		Username:    u.Username,
		Role:        u.Role,
		TOTPEnabled: u.TOTPEnabled,
		Revoked:     u.Revoked,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}

func (s *MultiUserStore) load() error {
	p := filepath.Join(s.dir, usersFileName)
	raw, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var disk usersDiskFile
	if err := json.Unmarshal(raw, &disk); err != nil {
		return fmt.Errorf("multiuser: %s inválido: %w", usersFileName, err)
	}
	for i := range disk.Users {
		u := disk.Users[i]
		norm, nerr := NormalizeUsername(u.Username)
		if nerr != nil {
			continue
		}
		u.Username = norm
		if u.TokenVersion <= 0 {
			u.TokenVersion = 1
		}
		cp := u
		s.users[norm] = &cp
		if cp.LastTOTPStep > 0 {
			s.replay.Seed(norm, cp.LastTOTPStep)
		}
	}
	return nil
}

func (s *MultiUserStore) saveLocked() error {
	if err := ensurePrivateDir(s.dir); err != nil {
		return err
	}
	list := make([]SiteUser, 0, len(s.users))
	for _, u := range s.users {
		list = append(list, *u)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Username < list[j].Username })
	disk := usersDiskFile{
		Version: 1,
		Site:    s.siteName,
		Users:   list,
	}
	data, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(s.dir, usersFileName)
	tmp, err := os.CreateTemp(s.dir, "users-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if runtime.GOOS != "windows" {
		if err := tmp.Chmod(0o600); err != nil {
			_ = tmp.Close()
			return err
		}
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		_ = os.Remove(target)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func ensurePrivateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return os.Chmod(dir, 0o700)
	}
	return nil
}
