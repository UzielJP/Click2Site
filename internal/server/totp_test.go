package server

import (
	"encoding/base32"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestTOTPRFC6238AppendixBVectorsSHA1(t *testing.T) {
	// Secreto oficial RFC 6238 Appendix B para SHA-1: ASCII "12345678901234567890" (20 bytes).
	rfcSecret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	vectors := []struct {
		unix int64
		want string
	}{
		{59, "94287082"},
		{1111111109, "07081804"},
		{1111111111, "14050471"},
		{1234567890, "89005924"},
		{2000000000, "69279037"},
		{20000000000, "65353130"},
	}
	for _, tc := range vectors {
		got, err := GenerateTOTPAt(rfcSecret, time.Unix(tc.unix, 0).UTC(), 8, 30)
		if err != nil {
			t.Fatalf("GenerateTOTPAt(%d): %v", tc.unix, err)
		}
		if got != tc.want {
			t.Fatalf("RFC 6238 vector t=%d: obtuve %s, esperaba %s", tc.unix, got, tc.want)
		}
	}
}

func TestTOTPSecretGenerationSkewAndReplayProtection(t *testing.T) {
	sec1, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret: %v", err)
	}
	sec2, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret #2: %v", err)
	}
	if sec1 == sec2 {
		t.Fatal("dos secretos generados aleatoriamente no deben coincidir")
	}
	raw, err := DecodeTOTPSecret(sec1)
	if err != nil || len(raw) != TOTPSecretBytes {
		t.Fatalf("DecodeTOTPSecret inválido: len=%d err=%v", len(raw), err)
	}

	baseTime := time.Unix(1700000010, 0).UTC()
	codePrev, _ := GenerateTOTPAt(sec1, baseTime.Add(-30*time.Second), 6, 30)
	codeNow, _ := GenerateTOTPAt(sec1, baseTime, 6, 30)
	codeNext, _ := GenerateTOTPAt(sec1, baseTime.Add(30*time.Second), 6, 30)
	codeTooOld, _ := GenerateTOTPAt(sec1, baseTime.Add(-60*time.Second), 6, 30)
	codeTooNew, _ := GenerateTOTPAt(sec1, baseTime.Add(60*time.Second), 6, 30)

	// Ventana ±1 acepta -30s, 0s, +30s y rechaza ±60s.
	for _, tc := range []struct {
		label string
		code  string
		want  bool
	}{
		{"-30s", codePrev, true},
		{"0s", codeNow, true},
		{"+30s", codeNext, true},
		{"-60s", codeTooOld, false},
		{"+60s", codeTooNew, false},
		{"corto", "12345", false},
		{"letras", "12ab56", false},
	} {
		_, ok := VerifyTOTPAt(sec1, tc.code, baseTime, TOTPDefaultSkew)
		if ok != tc.want {
			t.Fatalf("VerifyTOTPAt(%s=%q) = %v, esperaba %v", tc.label, tc.code, ok, tc.want)
		}
	}

	// Protección anti-replay (RFC 6238 §5.2).
	guard := NewTOTPReplayGuard()
	stepNow, err := guard.Verify("ana", sec1, codeNow, baseTime)
	if err != nil || stepNow != baseTime.Unix()/30 {
		t.Fatalf("primer uso de codeNow falló: step=%d err=%v", stepNow, err)
	}
	// Repetir el mismo código -> ErrTOTPReplay.
	if _, err := guard.Verify("ana", sec1, codeNow, baseTime); !errors.Is(err, ErrTOTPReplay) {
		t.Fatalf("replay del mismo código debía devolver ErrTOTPReplay, obtuve %v", err)
	}
	// Intentar un paso anterior (-30s) tras aceptar paso actual -> ErrTOTPReplay.
	if _, err := guard.Verify("ana", sec1, codePrev, baseTime); !errors.Is(err, ErrTOTPReplay) {
		t.Fatalf("código de paso anterior debía bloquearse como replay, obtuve %v", err)
	}
	// El paso siguiente (+30s) sí es aceptado y avanza el contador.
	stepNext, err := guard.Verify("ana", sec1, codeNext, baseTime)
	if err != nil || stepNext != stepNow+1 {
		t.Fatalf("paso siguiente debía aceptarse: step=%d err=%v", stepNext, err)
	}
}

func TestBuildOTPAuthURI(t *testing.T) {
	sec, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	uri, err := BuildOTPAuthURI("Suiso: Sitio", "ana@local", sec)
	if err != nil {
		t.Fatalf("BuildOTPAuthURI: %v", err)
	}
	if !strings.HasPrefix(uri, "otpauth://totp/") {
		t.Fatalf("prefijo otpauth inválido: %q", uri)
	}
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatalf("url.Parse: %v", err)
	}
	q := u.Query()
	if q.Get("secret") != sec || q.Get("algorithm") != "SHA1" || q.Get("digits") != "6" || q.Get("period") != "30" {
		t.Fatalf("parámetros otpauth inesperados: %v", q)
	}
	if strings.Contains(q.Get("issuer"), ":") {
		t.Fatalf("issuer no debe contener dos puntos: %q", q.Get("issuer"))
	}
	if _, err := BuildOTPAuthURI("Suiso", "ana", "NO-ES-BASE32!!!"); err == nil {
		t.Fatal("BuildOTPAuthURI debía rechazar secreto inválido")
	}
}
