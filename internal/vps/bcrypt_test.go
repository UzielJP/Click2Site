package vps

import (
	"strings"
	"testing"
)

// TestBcryptOfficialVectors verifica la implementación stdlib contra vectores
// oficiales de OpenBSD / golang.org/x/crypto/bcrypt (PV-2, R12).
func TestBcryptOfficialVectors(t *testing.T) {
	vectors := []struct {
		password string
		hash     string
	}{
		{"", "$2a$06$DCq7YPn5Rq63x1Lad4cll.TV4S6ytwfsfvkgY8jIucDrjc8deX1s."},
		{"a", "$2a$06$m0CrhHm10qJ3lXRY.5zDGO3rS2KdeeWLuGmsfGlMfOxih58VYVfxe"},
		{"abc", "$2a$06$If6bvum7DFjUnE9p2uDeDu0YHzrHM6tf.iqN8.yx.jNN1ILEf7h0i"},
		{"abcdefghijklmnopqrstuvwxyz", "$2a$06$.rCVZVOThsIa97pEDOxvGuRRgzG64bvtJ0938xuqzv18d3ZpQhstC"},
		{"~!@#$%^&*()      ~!@#$%^&*()PNBFRD", "$2a$06$fPIsBO8qRqkjj273rfaOI.HtSV9jLDpTbZn782DC6/t7qT67P6FfO"},
	}
	for _, tc := range vectors {
		if !VerifyBcrypt(tc.password, tc.hash) {
			t.Errorf("VerifyBcrypt falló para vector oficial %q -> %s", tc.password, tc.hash)
		}
		if VerifyBcrypt(tc.password+"x", tc.hash) {
			t.Errorf("VerifyBcrypt aceptó contraseña alterada para %q", tc.password)
		}
	}
}

func TestHashBcryptAndCaddyInjectionBlocking(t *testing.T) {
	if _, err := HashBcrypt("corta77", 6); err == nil {
		t.Fatal("HashBcrypt debía rechazar contraseñas menores a 8 caracteres")
	}
	h, err := HashBcrypt("clave-vps-segura", 6)
	if err != nil {
		t.Fatalf("HashBcrypt: %v", err)
	}
	if !strings.HasPrefix(h, "$2a$06$") || len(h) != 60 {
		t.Fatalf("formato bcrypt inesperado: %q (len=%d)", h, len(h))
	}
	if !VerifyBcrypt("clave-vps-segura", h) {
		t.Fatal("VerifyBcrypt no validó su propio hash")
	}

	// Rechazar intentos de inyección de directivas en Caddyfile (PV-2).
	badUsers := []string{"admin\nreverse_proxy 127.0.0.1:9000", "user {", "a b", ""}
	for _, u := range badUsers {
		if err := ValidateBasicAuthUser(u); err == nil {
			t.Errorf("debió rechazar usuario peligroso %q", u)
		}
	}
	badHashes := []string{
		h + "\nrespond \"hacked\"",
		"not-a-bcrypt-hash",
		"$2a$10$short",
	}
	for _, bh := range badHashes {
		if err := ValidateBcryptHash(bh); err == nil {
			t.Errorf("debió rechazar hash peligroso %q", bh)
		}
	}

	// RenderSiteCaddyfile con protección básica genera basic_auth y bloquea inyección.
	caddy, err := RenderSiteCaddyfile(SiteCaddyConfig{
		SiteName:      "privado",
		Domain:        "privado.example.com",
		BasicAuthUser: "lector",
		BasicAuthHash: h,
	})
	if err != nil {
		t.Fatalf("RenderSiteCaddyfile: %v", err)
	}
	if !strings.Contains(caddy, "basic_auth {") || !strings.Contains(caddy, "\t\tlector "+h+"\n") {
		t.Fatalf("Caddyfile no contiene bloque basic_auth esperado:\n%s", caddy)
	}
	if _, err := RenderSiteCaddyfile(SiteCaddyConfig{
		SiteName:      "privado",
		Domain:        "privado.example.com",
		BasicAuthUser: "lector\nreverse_proxy 127.0.0.1:9999",
		BasicAuthHash: h,
	}); err == nil {
		t.Fatal("RenderSiteCaddyfile debía rechazar inyección en BasicAuthUser")
	}
}
