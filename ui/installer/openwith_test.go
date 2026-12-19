package installer

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenWithGroupsDefaultOffAndCoverAll21Viewers(t *testing.T) {
	groups := OpenWithGroups()
	extSet := map[string]bool{}
	for _, g := range groups {
		if g.DefaultSelected {
			t.Fatalf("el grupo %q debe estar desactivado por defecto (No)", g.ID)
		}
		for _, ext := range g.Extensions {
			extSet[ext] = true
		}
	}
	required := []string{
		".png", ".heic", ".heif", ".tif", ".tiff", ".psd",
		".txt", ".md", ".json", ".csv", ".pdf", ".mp3", ".mp4",
		".html", ".svg", ".zip", ".rar", ".7z", ".xz", ".apk",
		".epub", ".cbz", ".cbr", ".cb7", ".xlsx", ".docx",
		".pptx", ".vcf", ".ics", ".eml", ".ttf", ".gpx",
	}
	for _, ext := range required {
		if !extSet[ext] {
			t.Errorf("falta la extensión %q en OpenWithGroups()", ext)
		}
	}
}

func TestWindowsOpenWithHKCUPlanApplyRevertAndNeverTouchesUserChoice(t *testing.T) {
	exe := `C:\Users\Demo\AppData\Local\Click2Site\click2site-ui.exe`
	plan := BuildWindowsOpenWithPlan(exe, []string{"images", "documents", "office"})
	if len(plan.SetOps) == 0 {
		t.Fatal("plan vacío")
	}

	foundCmd := false
	foundRegApps := false
	for _, op := range plan.SetOps {
		if strings.Contains(strings.ToLower(op.Key), "userchoice") {
			t.Fatalf("el plan tocó UserChoice (prohibido): %+v", op)
		}
		if !strings.HasPrefix(op.Key, `HKCU\`) {
			t.Fatalf("el plan usó una colmena fuera de HKCU: %+v", op)
		}
		if strings.HasSuffix(op.Key, `\shell\open\command`) && op.Data == `"`+exe+`" "%1"` {
			foundCmd = true
		}
		if op.Key == `HKCU\Software\RegisteredApplications` && op.ValueName == "Suiso" {
			foundRegApps = true
		}
	}
	if !foundCmd || !foundRegApps {
		t.Fatalf("faltan entradas clave en plan: foundCmd=%v foundRegApps=%v", foundCmd, foundRegApps)
	}

	reg := NewMemoryRegistry()
	if err := ApplyWindowsOpenWith(reg, plan); err != nil {
		t.Fatalf("ApplyWindowsOpenWith: %v", err)
	}
	if len(reg.Data) == 0 {
		t.Fatal("ApplyWindowsOpenWith no escribió nada en el registro en memoria")
	}
	if err := RevertWindowsOpenWith(reg, plan); err != nil {
		t.Fatalf("RevertWindowsOpenWith: %v", err)
	}
	if len(reg.Data) != 0 {
		t.Fatalf("RevertWindowsOpenWith dejó claves huérfanas: %+v", reg.Data)
	}

	// Golden file determinista para el contenido .reg generado.
	goldenPlan := BuildWindowsOpenWithPlan(exe, []string{"ebooks"})
	gotReg := RenderWindowsRegFile(goldenPlan)
	wantBytes, err := os.ReadFile(filepath.Join("testdata", "windows_openwith.golden.reg"))
	if err != nil {
		t.Fatalf("leyendo golden file: %v", err)
	}
	wantReg := strings.ReplaceAll(string(wantBytes), "\r\n", "\n")
	if gotReg != wantReg {
		t.Fatalf("RenderWindowsRegFile difiere del golden file.\n--- GOT ---\n%s\n--- WANT ---\n%s", gotReg, wantReg)
	}
}

func TestLinuxDesktopEntryValidAndNeverRunsXdgMimeDefault(t *testing.T) {
	out := RenderLinuxDesktopEntry("/home/user/.local/bin/click2site-ui")
	for _, want := range []string{
		"[Desktop Entry]",
		"Type=Application",
		`Exec="/home/user/.local/bin/click2site-ui" %F`,
		"Terminal=false",
		"MimeType=",
		"application/pdf;",
		"image/png;",
		"application/epub+zip;",
		"application/vnd.android.package-archive;",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en .desktop:\n%s", want, out)
		}
	}
	if strings.Contains(out, "xdg-mime default") {
		t.Fatal(".desktop no debe invocar xdg-mime default")
	}
}

func TestMacOSInfoPlistValidXMLAlternateRankAndOpenInPlace(t *testing.T) {
	plist := RenderMacOSInfoPlist("1.2.0")
	if !strings.Contains(plist, "<key>LSSupportsOpeningDocumentsInPlace</key>\n  <true/>") {
		t.Fatal("falta LSSupportsOpeningDocumentsInPlace=true en Info.plist")
	}
	if strings.Contains(plist, "<string>Owner</string>") {
		t.Fatal("Info.plist no puede declararse LSHandlerRank=Owner")
	}
	if !strings.Contains(plist, "<string>Alternate</string>") {
		t.Fatal("Info.plist debe usar LSHandlerRank=Alternate")
	}

	// Validar que el XML del plist está completamente bien formado.
	dec := xml.NewDecoder(strings.NewReader(plist))
	for {
		if _, err := dec.Token(); err != nil {
			if err == io.EOF {
				break
			}
			t.Fatalf("Info.plist XML mal formado: %v", err)
		}
	}
}
