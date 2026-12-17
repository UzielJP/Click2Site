package share

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
)

func FuzzEncodeQR(f *testing.F) {
	f.Add("https://127.0.0.1:43210/#token=abcdef0123456789")
	f.Add("hola mundo")
	f.Add("")
	f.Add(strings.Repeat("x", 300))

	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 512 {
			return
		}
		qr, err := EncodeQR(text)
		if err != nil {
			return
		}
		wantSize := 17 + 4*qr.Version
		if qr.Size != wantSize || len(qr.Modules) != wantSize {
			t.Fatalf("matriz QR corrupta: version=%d size=%d rows=%d", qr.Version, qr.Size, len(qr.Modules))
		}
		if !qr.Modules[0][0] || qr.Modules[1][1] || !qr.Modules[3][3] {
			t.Fatalf("patrón finder corrupto para texto len=%d", len(text))
		}
		svg := qr.SVG(2)
		if !strings.HasPrefix(svg, "<svg ") || !strings.HasSuffix(svg, "</svg>") {
			t.Fatalf("SVG corrupto")
		}
		pngData, err := qr.PNG(2)
		if err != nil {
			t.Fatalf("PNG falló: %v", err)
		}
		if _, err := png.Decode(bytes.NewReader(pngData)); err != nil {
			t.Fatalf("PNG corrupto: %v", err)
		}
	})
}
