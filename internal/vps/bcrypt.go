package vps

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const (
	// DefaultBcryptCost es el costo estándar de Caddy/bcrypt para protección básica.
	DefaultBcryptCost = 10
	bcryptAlphabet    = "./ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	bcryptMagic       = "OrpheanBeholderScryDoubt"
)

var (
	validBcryptHashRe = regexp.MustCompile(`^\$2[aby]\$(0[4-9]|[12][0-9]|3[01])\$[./A-Za-z0-9]{53}$`)
	validAuthUserRe   = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,64}$`)

	piTablesOnce sync.Once
	initP        [18]uint32
	initS        [4][256]uint32
)

// ValidateBasicAuthUser valida un usuario para la directiva basic_auth de Caddy,
// rechazando espacios, llaves, comillas y saltos de línea (PV-2).
func ValidateBasicAuthUser(user string) error {
	if !validAuthUserRe.MatchString(user) {
		return fmt.Errorf("usuario de basic_auth inválido %q (solo letras, números, punto, guion y guion bajo)", user)
	}
	return nil
}

// ValidateBcryptHash valida estrictamente el formato OpenBSD bcrypt ($2a$/$2b$/$2y$)
// impidiendo inyección de directivas en el Caddyfile (PV-2).
func ValidateBcryptHash(hash string) error {
	if !validBcryptHashRe.MatchString(hash) {
		return errors.New("hash bcrypt inválido para Caddy basic_auth")
	}
	return nil
}

// HashBcrypt genera un hash OpenBSD bcrypt ($2a$) compatible con Caddy basic_auth
// usando únicamente la biblioteca estándar de Go (R12, PV-2).
func HashBcrypt(password string, cost int) (string, error) {
	if len([]rune(password)) < 8 {
		return "", errors.New("la contraseña debe tener al menos 8 caracteres")
	}
	if len(password) > 72 {
		return "", errors.New("la contraseña para Caddy basic_auth no puede superar 72 bytes")
	}
	if cost == 0 {
		cost = DefaultBcryptCost
	}
	if cost < 4 || cost > 31 {
		return "", fmt.Errorf("costo bcrypt fuera de rango: %d", cost)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return hashBcryptWithSalt([]byte(password), salt, cost), nil
}

// VerifyBcrypt verifica una contraseña contra un hash $2a$/$2b$ en tiempo constante.
func VerifyBcrypt(password, encodedHash string) bool {
	if err := ValidateBcryptHash(encodedHash); err != nil {
		return false
	}
	cost, err := strconv.Atoi(encodedHash[4:6])
	if err != nil {
		return false
	}
	salt, err := bcryptDecode(encodedHash[7:29], 16)
	if err != nil {
		return false
	}
	computed := hashBcryptWithSalt([]byte(password), salt, cost)
	// Comparar sufijo después del prefijo $2x$ para aceptar $2a$/$2b$/$2y$.
	return subtle.ConstantTimeCompare([]byte(computed[4:]), []byte(encodedHash[4:])) == 1
}

func hashBcryptWithSalt(password, salt []byte, cost int) string {
	// OpenBSD $2a$/$2b$: la clave incluye terminador NUL y se trunca a 72 bytes.
	key := make([]byte, len(password)+1)
	copy(key, password)
	if len(key) > 72 {
		key = key[:72]
	}

	var p [18]uint32
	var s [4][256]uint32
	loadPiTables(&p, &s)

	expandKey(&p, &s, salt, key)
	rounds := uint64(1) << uint(cost)
	for i := uint64(0); i < rounds; i++ {
		expandKeyNoSalt(&p, &s, key)
		expandKeyNoSalt(&p, &s, salt)
	}

	var ctext [6]uint32
	for i := 0; i < 6; i++ {
		ctext[i] = binary.BigEndian.Uint32([]byte(bcryptMagic[i*4 : (i+1)*4]))
	}
	for r := 0; r < 64; r++ {
		for i := 0; i < 6; i += 2 {
			ctext[i], ctext[i+1] = bfEncrypt(&p, &s, ctext[i], ctext[i+1])
		}
	}

	var out [24]byte
	for i := 0; i < 6; i++ {
		binary.BigEndian.PutUint32(out[i*4:(i+1)*4], ctext[i])
	}
	return fmt.Sprintf("$2a$%02d$%s%s", cost, bcryptEncode(salt), bcryptEncode(out[:23]))
}

func loadPiTables(p *[18]uint32, s *[4][256]uint32) {
	piTablesOnce.Do(func() {
		// Gauss-Legendre AGM con math/big.Float (34000 bits > 1042*32 = 33344 bits).
		const prec = 34000
		const totalWords = 18 + 4*256
		const totalBits = totalWords * 32

		newF := func(v float64) *big.Float {
			return new(big.Float).SetPrec(prec).SetFloat64(v)
		}
		a := newF(1)
		b := new(big.Float).SetPrec(prec).Sqrt(newF(0.5))
		t := newF(0.25)
		pv := newF(1)
		half := newF(0.5)
		two := newF(2)

		tmp := new(big.Float).SetPrec(prec)
		diff := new(big.Float).SetPrec(prec)
		prod := new(big.Float).SetPrec(prec)
		aNext := new(big.Float).SetPrec(prec)
		bNext := new(big.Float).SetPrec(prec)

		for i := 0; i < 14; i++ {
			aNext.Add(a, b)
			aNext.Mul(aNext, half)

			prod.Mul(a, b)
			bNext.Sqrt(prod)

			diff.Sub(a, aNext)
			diff.Mul(diff, diff)
			tmp.Mul(pv, diff)
			t.Sub(t, tmp)

			pv.Mul(pv, two)
			a.Set(aNext)
			b.Set(bNext)
		}

		num := new(big.Float).SetPrec(prec).Add(a, b)
		num.Mul(num, num)
		den := new(big.Float).SetPrec(prec).Mul(newF(4), t)
		pi := new(big.Float).SetPrec(prec).Quo(num, den)
		frac := new(big.Float).SetPrec(prec).Sub(pi, newF(3))

		// Escalar por 2^totalBits para extraer las 1042 palabras de 32 bits exactas.
		scale := new(big.Float).SetPrec(prec).SetMantExp(newF(1), totalBits)
		frac.Mul(frac, scale)
		intVal, _ := frac.Int(nil)
		raw := intVal.FillBytes(make([]byte, totalWords*4))

		idx := 0
		for i := 0; i < 18; i++ {
			initP[i] = binary.BigEndian.Uint32(raw[idx : idx+4])
			idx += 4
		}
		for i := 0; i < 4; i++ {
			for j := 0; j < 256; j++ {
				initS[i][j] = binary.BigEndian.Uint32(raw[idx : idx+4])
				idx += 4
			}
		}
	})
	*p = initP
	*s = initS
}

func nextWordCyclic(data []byte, offset *int) uint32 {
	var w uint32
	for i := 0; i < 4; i++ {
		w = (w << 8) | uint32(data[*offset])
		*offset++
		if *offset >= len(data) {
			*offset = 0
		}
	}
	return w
}

func expandKey(p *[18]uint32, s *[4][256]uint32, salt, key []byte) {
	kOff := 0
	for i := 0; i < 18; i++ {
		p[i] ^= nextWordCyclic(key, &kOff)
	}
	var l, r uint32
	sOff := 0
	for i := 0; i < 18; i += 2 {
		l ^= nextWordCyclic(salt, &sOff)
		r ^= nextWordCyclic(salt, &sOff)
		l, r = bfEncrypt(p, s, l, r)
		p[i], p[i+1] = l, r
	}
	for i := 0; i < 4; i++ {
		for j := 0; j < 256; j += 2 {
			l ^= nextWordCyclic(salt, &sOff)
			r ^= nextWordCyclic(salt, &sOff)
			l, r = bfEncrypt(p, s, l, r)
			s[i][j], s[i][j+1] = l, r
		}
	}
}

func expandKeyNoSalt(p *[18]uint32, s *[4][256]uint32, key []byte) {
	kOff := 0
	for i := 0; i < 18; i++ {
		p[i] ^= nextWordCyclic(key, &kOff)
	}
	var l, r uint32
	for i := 0; i < 18; i += 2 {
		l, r = bfEncrypt(p, s, l, r)
		p[i], p[i+1] = l, r
	}
	for i := 0; i < 4; i++ {
		for j := 0; j < 256; j += 2 {
			l, r = bfEncrypt(p, s, l, r)
			s[i][j], s[i][j+1] = l, r
		}
	}
}

func bfEncrypt(p *[18]uint32, s *[4][256]uint32, l, r uint32) (uint32, uint32) {
	xl, xr := l, r
	xl ^= p[0]
	for i := 1; i <= 16; i += 2 {
		xr ^= ((s[0][byte(xl>>24)] + s[1][byte(xl>>16)]) ^ s[2][byte(xl>>8)]) + s[3][byte(xl)] ^ p[i]
		xl ^= ((s[0][byte(xr>>24)] + s[1][byte(xr>>16)]) ^ s[2][byte(xr>>8)]) + s[3][byte(xr)] ^ p[i+1]
	}
	xr ^= p[17]
	return xr, xl
}

func bcryptEncode(src []byte) string {
	var b strings.Builder
	for i := 0; i < len(src); {
		c1 := uint32(src[i])
		i++
		b.WriteByte(bcryptAlphabet[(c1>>2)&0x3f])
		c1 = (c1 & 0x03) << 4
		if i >= len(src) {
			b.WriteByte(bcryptAlphabet[c1&0x3f])
			break
		}
		c2 := uint32(src[i])
		i++
		c1 |= (c2 >> 4) & 0x0f
		b.WriteByte(bcryptAlphabet[c1&0x3f])
		c1 = (c2 & 0x0f) << 2
		if i >= len(src) {
			b.WriteByte(bcryptAlphabet[c1&0x3f])
			break
		}
		c3 := uint32(src[i])
		i++
		c1 |= (c3 >> 6) & 0x03
		b.WriteByte(bcryptAlphabet[c1&0x3f])
		b.WriteByte(bcryptAlphabet[c3&0x3f])
	}
	return b.String()
}

func bcryptDecode(encoded string, maxLen int) ([]byte, error) {
	var dec [256]int8
	for i := range dec {
		dec[i] = -1
	}
	for i := 0; i < len(bcryptAlphabet); i++ {
		dec[bcryptAlphabet[i]] = int8(i)
	}
	out := make([]byte, 0, maxLen)
	i := 0
	for i < len(encoded) && len(out) < maxLen {
		if i+1 >= len(encoded) {
			return nil, errors.New("salt bcrypt truncado")
		}
		c1 := dec[encoded[i]]
		c2 := dec[encoded[i+1]]
		if c1 < 0 || c2 < 0 {
			return nil, errors.New("carácter inválido en salt bcrypt")
		}
		out = append(out, byte((c1<<2)|((c2&0x30)>>4)))
		i += 2
		if i >= len(encoded) || len(out) >= maxLen {
			break
		}
		c3 := dec[encoded[i]]
		if c3 < 0 {
			return nil, errors.New("carácter inválido en salt bcrypt")
		}
		out = append(out, byte(((c2&0x0f)<<4)|((c3&0x3c)>>2)))
		i++
		if i >= len(encoded) || len(out) >= maxLen {
			break
		}
		c4 := dec[encoded[i]]
		if c4 < 0 {
			return nil, errors.New("carácter inválido en salt bcrypt")
		}
		out = append(out, byte(((c3&0x03)<<6)|c4))
		i++
	}
	if len(out) != maxLen {
		return nil, errors.New("longitud de salt bcrypt inválida")
	}
	return out, nil
}
