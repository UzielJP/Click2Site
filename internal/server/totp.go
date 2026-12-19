package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// TOTPDefaultPeriod es el intervalo estándar de 30 segundos (RFC 6238).
	TOTPDefaultPeriod int64 = 30
	// TOTPDefaultDigits es la cantidad estándar de dígitos TOTP.
	TOTPDefaultDigits = 6
	// TOTPDefaultSkew tolera ±1 paso de 30 segundos por desfase horario.
	TOTPDefaultSkew = 1
	// TOTPSecretBytes es el tamaño recomendado de clave secreta (160 bits para HMAC-SHA1).
	TOTPSecretBytes = 20

	maxReplayEntries = 4096
)

var (
	// ErrInvalidTOTPSecret indica que la clave Base32 es inválida o demasiado corta.
	ErrInvalidTOTPSecret = errors.New("totp: secreto Base32 inválido")
	// ErrInvalidTOTPCode indica que el código OTP no coincide o tiene formato inválido.
	ErrInvalidTOTPCode = errors.New("totp: código inválido")
	// ErrTOTPReplay indica que el código OTP ya fue utilizado (protección anti-replay).
	ErrTOTPReplay = errors.New("totp: código ya utilizado (replay bloqueado)")
)

var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret genera un secreto criptográficamente aleatorio (160 bits)
// codificado en Base32 sin relleno para aplicaciones autenticadoras (RFC 6238).
func GenerateTOTPSecret() (string, error) {
	buf := make([]byte, TOTPSecretBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base32NoPad.EncodeToString(buf), nil
}

// NormalizeTOTPSecret limpia espacios, guiones y padding, y convierte a mayúsculas.
func NormalizeTOTPSecret(secret string) string {
	s := strings.ToUpper(strings.TrimSpace(secret))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	s = strings.TrimRight(s, "=")
	return s
}

// DecodeTOTPSecret valida y decodifica un secreto Base32 (mínimo 80 bits).
func DecodeTOTPSecret(secret string) ([]byte, error) {
	norm := NormalizeTOTPSecret(secret)
	if norm == "" {
		return nil, ErrInvalidTOTPSecret
	}
	raw, err := base32NoPad.DecodeString(norm)
	if err != nil || len(raw) < 10 {
		return nil, ErrInvalidTOTPSecret
	}
	return raw, nil
}

// GenerateHOTP calcula un código HOTP (RFC 4226) usando HMAC-SHA1 y truncamiento dinámico.
func GenerateHOTP(key []byte, counter uint64, digits int) (string, error) {
	if len(key) < 10 {
		return "", ErrInvalidTOTPSecret
	}
	if digits < 6 || digits > 8 {
		return "", fmt.Errorf("totp: cantidad de dígitos no soportada: %d", digits)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	binCode := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])

	mod := uint32(1)
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, binCode%mod), nil
}

// GenerateTOTPAt calcula el código RFC 6238 HMAC-SHA1 para un instante dado.
func GenerateTOTPAt(secret string, at time.Time, digits int, period int64) (string, error) {
	if digits == 0 {
		digits = TOTPDefaultDigits
	}
	if period <= 0 {
		period = TOTPDefaultPeriod
	}
	key, err := DecodeTOTPSecret(secret)
	if err != nil {
		return "", err
	}
	unixSec := at.Unix()
	if unixSec < 0 {
		return "", errors.New("totp: timestamp negativo")
	}
	step := uint64(unixSec / period)
	return GenerateHOTP(key, step, digits)
}

// GenerateTOTP genera el código TOTP de 6 dígitos (30 s) para el instante actual.
func GenerateTOTP(secret string) (string, error) {
	return GenerateTOTPAt(secret, time.Now().UTC(), TOTPDefaultDigits, TOTPDefaultPeriod)
}

// VerifyTOTPAt valida un código TOTP de 6 dígitos en tiempo constante con ventana ±skew.
// Devuelve el paso temporal coincidente (T) para que el llamador pueda registrar anti-replay.
func VerifyTOTPAt(secret, code string, at time.Time, skew int) (int64, bool) {
	key, err := DecodeTOTPSecret(secret)
	if err != nil {
		return 0, false
	}
	cleanCode := strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(cleanCode) != TOTPDefaultDigits {
		return 0, false
	}
	for i := 0; i < len(cleanCode); i++ {
		if cleanCode[i] < '0' || cleanCode[i] > '9' {
			return 0, false
		}
	}
	if skew < 0 {
		skew = 0
	}
	if skew > 5 {
		skew = 5
	}
	unixSec := at.Unix()
	if unixSec < 0 {
		return 0, false
	}
	baseStep := unixSec / TOTPDefaultPeriod

	// Evaluar toda la ventana en tiempo constante sin cortar antes de tiempo.
	var matchedStep int64
	matched := 0
	codeBytes := []byte(cleanCode)
	for delta := -skew; delta <= skew; delta++ {
		step := baseStep + int64(delta)
		if step < 0 {
			continue
		}
		cand, herr := GenerateHOTP(key, uint64(step), TOTPDefaultDigits)
		if herr != nil {
			continue
		}
		eq := subtle.ConstantTimeCompare(codeBytes, []byte(cand))
		if eq == 1 && matched == 0 {
			matched = 1
			matchedStep = step
		}
	}
	return matchedStep, matched == 1
}

// VerifyTOTP valida un código TOTP contra el reloj actual con ventana ±1 paso (±30 s).
func VerifyTOTP(secret, code string) (int64, bool) {
	return VerifyTOTPAt(secret, code, time.Now().UTC(), TOTPDefaultSkew)
}

// BuildOTPAuthURI construye el URI estándar otpauth://totp/... para importar en apps 2FA o QR.
func BuildOTPAuthURI(issuer, account, secret string) (string, error) {
	if _, err := DecodeTOTPSecret(secret); err != nil {
		return "", err
	}
	normSecret := NormalizeTOTPSecret(secret)
	cleanIssuer := sanitizeOTPAuthLabel(issuer)
	if cleanIssuer == "" {
		cleanIssuer = "Suiso"
	}
	cleanAccount := sanitizeOTPAuthAccount(account)
	if cleanAccount == "" {
		return "", errors.New("totp: nombre de cuenta obligatorio para otpauth URI")
	}

	label := url.PathEscape(cleanIssuer) + ":" + url.PathEscape(cleanAccount)
	q := url.Values{}
	q.Set("secret", normSecret)
	q.Set("issuer", cleanIssuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprintf("%d", TOTPDefaultDigits))
	q.Set("period", fmt.Sprintf("%d", TOTPDefaultPeriod))
	return "otpauth://totp/" + label + "?" + q.Encode(), nil
}

func sanitizeOTPAuthLabel(s string) string {
	s = strings.TrimSpace(s)
	s = strings.NewReplacer("\r", "", "\n", "", ":", "").Replace(s)
	return s
}

func sanitizeOTPAuthAccount(s string) string {
	s = strings.TrimSpace(s)
	s = strings.NewReplacer("\r", "", "\n", "").Replace(s)
	return s
}

// TOTPReplayGuard impide reutilizar códigos TOTP aceptados previamente (RFC 6238 §5.2).
type TOTPReplayGuard struct {
	mu       sync.Mutex
	lastStep map[string]int64
}

// NewTOTPReplayGuard crea un verificador TOTP con protección anti-replay en memoria.
func NewTOTPReplayGuard() *TOTPReplayGuard {
	return &TOTPReplayGuard{
		lastStep: make(map[string]int64),
	}
}

// Seed precarga el último paso temporal aceptado para una cuenta (p. ej. al leer disco).
func (g *TOTPReplayGuard) Seed(accountKey string, step int64) {
	if accountKey == "" || step <= 0 {
		return
	}
	g.mu.Lock()
	if step > g.lastStep[accountKey] {
		g.lastStep[accountKey] = step
	}
	g.mu.Unlock()
}

// Reset borra el historial de pasos de una cuenta (p. ej. al rotar el secreto TOTP).
func (g *TOTPReplayGuard) Reset(accountKey string) {
	g.mu.Lock()
	delete(g.lastStep, accountKey)
	g.mu.Unlock()
}

// Verify valida el código TOTP en ventana ±1 y bloquea cualquier repetición de un paso <= último aceptado.
func (g *TOTPReplayGuard) Verify(accountKey, secret, code string, at time.Time) (int64, error) {
	step, ok := VerifyTOTPAt(secret, code, at, TOTPDefaultSkew)
	if !ok {
		return 0, ErrInvalidTOTPCode
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if prev, exists := g.lastStep[accountKey]; exists && step <= prev {
		return 0, ErrTOTPReplay
	}
	if len(g.lastStep) >= maxReplayEntries {
		// Evicción simple de entradas antiguas para acotar memoria.
		cutoff := at.Unix()/TOTPDefaultPeriod - 10
		for k, v := range g.lastStep {
			if v < cutoff {
				delete(g.lastStep, k)
			}
		}
	}
	g.lastStep[accountKey] = step
	return step, nil
}
