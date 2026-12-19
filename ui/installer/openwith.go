package installer

import (
	"fmt"
	"sort"
	"strings"
)

const (
	// WindowsProgID es el identificador de clase en HKCU para "Abrir con".
	WindowsProgID = "Suiso.File"
	// WindowsCapabilitiesKey registra capacidades en Configuración > Aplicaciones predeterminadas.
	WindowsCapabilitiesKey = `HKCU\Software\Suiso\Capabilities`
	// WindowsDefaultAppsURI abre Configuración > Aplicaciones predeterminadas en Windows 10/11.
	WindowsDefaultAppsURI = "ms-settings:defaultapps"
)

// OpenWithGroup agrupa extensiones, MIME types y UTIs de los 21 visores para
// que el usuario elija qué grupos registrar (siempre desactivados por defecto).
type OpenWithGroup struct {
	ID              string   `json:"id"`
	Label           string   `json:"label"`
	DefaultSelected bool     `json:"defaultSelected"` // siempre false: nunca se impone
	Extensions      []string `json:"extensions"`
	MIMETypes       []string `json:"mimeTypes"`
	UTIs            []string `json:"utis"`
}

// AllOpenWithGroupIDs devuelve todos los IDs de grupos para revertir limpiamente en desinstalación.
func AllOpenWithGroupIDs() []string {
	groups := OpenWithGroups()
	ids := make([]string, 0, len(groups))
	for _, g := range groups {
		ids = append(ids, g.ID)
	}
	return ids
}

// RenderWindowsRegFile serializa un WindowsRegPlan en formato .reg determinista
// (útil para auditoría y pruebas golden file sin tocar el registro real).
func RenderWindowsRegFile(plan WindowsRegPlan) string {
	var b strings.Builder
	b.WriteString("Windows Registry Editor Version 5.00\n\n")
	byKey := map[string][]RegOp{}
	var keys []string
	for _, op := range plan.SetOps {
		k := strings.Replace(op.Key, `HKCU\`, `HKEY_CURRENT_USER\`, 1)
		if _, seen := byKey[k]; !seen {
			keys = append(keys, k)
		}
		byKey[k] = append(byKey[k], op)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.WriteString("[" + k + "]\n")
		ops := byKey[k]
		sort.Slice(ops, func(i, j int) bool { return ops[i].ValueName < ops[j].ValueName })
		for _, op := range ops {
			escaped := strings.ReplaceAll(strings.ReplaceAll(op.Data, `\`, `\\`), `"`, `\"`)
			if op.ValueName == "" {
				b.WriteString(`@="` + escaped + `"` + "\n")
			} else {
				b.WriteString(`"` + op.ValueName + `"="` + escaped + `"` + "\n")
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// OpenWithGroups devuelve los grupos que cubren los 21 visores integrados.
func OpenWithGroups() []OpenWithGroup {
	return []OpenWithGroup{
		{
			ID: "images", Label: "Imágenes (PNG, JPG, WebP, GIF, BMP, ICO, AVIF, HEIC, TIFF, PSD)", DefaultSelected: false,
			Extensions: []string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".ico", ".avif", ".heic", ".heif", ".tif", ".tiff", ".psd"},
			MIMETypes:  []string{"image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp", "image/x-icon", "image/avif", "image/heic", "image/heif", "image/tiff", "image/vnd.adobe.photoshop"},
			UTIs:       []string{"public.png", "public.jpeg", "org.webmproject.webp", "com.compuserve.gif", "com.microsoft.bmp", "public.heic", "public.heif", "public.tiff", "com.adobe.photoshop-image"},
		},
		{
			ID: "documents", Label: "Documentos PDF, Markdown y Texto", DefaultSelected: false,
			Extensions: []string{".pdf", ".md", ".markdown", ".txt", ".log"},
			MIMETypes:  []string{"application/pdf", "text/markdown", "text/plain"},
			UTIs:       []string{"com.adobe.pdf", "net.daringfireball.markdown", "public.plain-text"},
		},
		{
			ID: "office", Label: "Oficina (Excel, Word, PowerPoint, LibreOffice, RTF, Publisher)", DefaultSelected: false,
			Extensions: []string{".xlsx", ".xls", ".ods", ".docx", ".pptx", ".odt", ".odp", ".rtf", ".pub", ".doc", ".ppt"},
			MIMETypes: []string{
				"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
				"application/vnd.ms-excel",
				"application/vnd.oasis.opendocument.spreadsheet",
				"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
				"application/vnd.openxmlformats-officedocument.presentationml.presentation",
				"application/vnd.oasis.opendocument.text",
				"application/vnd.oasis.opendocument.presentation",
				"application/rtf",
				"application/x-mspublisher",
				"application/msword",
				"application/vnd.ms-powerpoint",
			},
			UTIs: []string{
				"org.openxmlformats.spreadsheetml.sheet",
				"org.openxmlformats.wordprocessingml.document",
				"org.openxmlformats.presentationml.presentation",
				"org.oasis-open.opendocument.text",
				"org.oasis-open.opendocument.spreadsheet",
				"org.oasis-open.opendocument.presentation",
				"public.rtf",
			},
		},
		{
			ID: "audio", Label: "Audio (MP3, WAV, OGG, M4A, FLAC, AAC, OPUS)", DefaultSelected: false,
			Extensions: []string{".mp3", ".wav", ".ogg", ".oga", ".m4a", ".flac", ".aac", ".opus"},
			MIMETypes:  []string{"audio/mpeg", "audio/wav", "audio/ogg", "audio/mp4", "audio/flac", "audio/aac", "audio/opus"},
			UTIs:       []string{"public.mp3", "com.microsoft.waveform-audio", "public.mpeg-4-audio", "org.xiph.flac"},
		},
		{
			ID: "video", Label: "Video (MP4, WebM, OGV, MOV, MKV)", DefaultSelected: false,
			Extensions: []string{".mp4", ".webm", ".ogv", ".mov", ".mkv"},
			MIMETypes:  []string{"video/mp4", "video/webm", "video/ogg", "video/quicktime", "video/x-matroska"},
			UTIs:       []string{"public.mpeg-4", "com.apple.quicktime-movie", "org.matroska.mkv"},
		},
		{
			ID: "archives", Label: "Comprimidos y APK (ZIP, TAR, GZ, TGZ, RAR, 7Z, XZ, APK)", DefaultSelected: false,
			Extensions: []string{".zip", ".tar", ".gz", ".tgz", ".rar", ".7z", ".xz", ".apk"},
			MIMETypes:  []string{"application/zip", "application/x-tar", "application/gzip", "application/vnd.rar", "application/x-rar-compressed", "application/x-7z-compressed", "application/x-xz", "application/vnd.android.package-archive"},
			UTIs:       []string{"public.zip-archive", "public.tar-archive", "org.gnu.gnu-zip-archive", "com.rarlab.rar-archive", "org.7-zip.7-zip-archive", "org.tukaani.xz-archive"},
		},
		{
			ID: "ebooks", Label: "Libros y Cómics (EPUB, CBZ, CBR, CB7)", DefaultSelected: false,
			Extensions: []string{".epub", ".cbz", ".cbr", ".cb7"},
			MIMETypes:  []string{"application/epub+zip", "application/vnd.comicbook+zip", "application/vnd.comicbook-rar", "application/x-cb7", "application/vnd.comicbook+7z"},
			UTIs:       []string{"org.idpf.epub-container", "public.zip-archive", "org.7-zip.7-zip-archive"},
		},
		{
			ID: "data", Label: "Datos, Notebooks, SQLite y Código", DefaultSelected: false,
			Extensions: []string{".json", ".jsonl", ".csv", ".tsv", ".ipynb", ".sqlite", ".sqlite3", ".db", ".diff", ".patch", ".js", ".ts", ".go", ".py", ".kt", ".rs", ".java", ".cpp", ".css", ".xml", ".yml", ".yaml", ".toml", ".sql"},
			MIMETypes:  []string{"application/json", "text/csv", "text/tab-separated-values", "application/vnd.sqlite3", "text/javascript", "text/css", "application/xml"},
			UTIs:       []string{"public.json", "public.comma-separated-values-text", "public.source-code", "public.xml"},
		},
		{
			ID: "web", Label: "Web aislada (HTML, SVG)", DefaultSelected: false,
			Extensions: []string{".html", ".htm", ".svg"},
			MIMETypes:  []string{"text/html", "image/svg+xml"},
			UTIs:       []string{"public.html", "public.svg-image"},
		},
		{
			ID: "specialized", Label: "Especializados y 3D (EML, VCF, ICS, Fuentes, GPX, GLB/STL/OBJ)", DefaultSelected: false,
			Extensions: []string{".eml", ".vcf", ".ics", ".ttf", ".otf", ".woff", ".woff2", ".gpx", ".glb", ".gltf", ".stl", ".obj"},
			MIMETypes:  []string{"message/rfc822", "text/vcard", "text/calendar", "font/ttf", "font/otf", "font/woff", "font/woff2", "application/gpx+xml", "model/gltf-binary", "model/gltf+json", "model/stl"},
			UTIs:       []string{"com.apple.mail.email", "public.vcard", "com.apple.ical.ics", "public.font", "com.topografix.gpx"},
		},
	}
}

// RegOp describe una operación atómica sobre HKCU (nunca sobre HKLM ni UserChoice).
type RegOp struct {
	Key       string
	ValueName string // vacío => valor por defecto (Default)
	ValueType string // REG_SZ
	Data      string
}

// WindowsRegPlan contiene las escrituras de instalación y las claves/valores exactos a revertir.
type WindowsRegPlan struct {
	SetOps      []RegOp
	DeleteVals  []RegOp
	DeleteTrees []string
}

// RegistryStore abstrae el registro de Windows para probar instalación y reversión en memoria.
type RegistryStore interface {
	SetValue(key, name, valType, data string) error
	DeleteValue(key, name string) error
	DeleteTree(key string) error
}

// MemoryRegistry simula el registro HKCU en memoria para pruebas deterministas.
type MemoryRegistry struct {
	Data map[string]map[string]string
}

func NewMemoryRegistry() *MemoryRegistry {
	return &MemoryRegistry{Data: map[string]map[string]string{}}
}

func (m *MemoryRegistry) SetValue(key, name, _, data string) error {
	if _, ok := m.Data[key]; !ok {
		m.Data[key] = map[string]string{}
	}
	m.Data[key][name] = data
	return nil
}

func (m *MemoryRegistry) DeleteValue(key, name string) error {
	if vals, ok := m.Data[key]; ok {
		delete(vals, name)
		if len(vals) == 0 {
			delete(m.Data, key)
		}
	}
	return nil
}

func (m *MemoryRegistry) DeleteTree(prefix string) error {
	for k := range m.Data {
		if k == prefix || strings.HasPrefix(k, prefix+`\`) {
			delete(m.Data, k)
		}
	}
	return nil
}

// BuildWindowsOpenWithPlan genera de forma pura las operaciones HKCU para los grupos elegidos.
// Nunca genera operaciones sobre UserChoice ni sobre HKLM.
func BuildWindowsOpenWithPlan(exePath string, selectedGroupIDs []string) WindowsRegPlan {
	sel := map[string]bool{}
	for _, id := range selectedGroupIDs {
		sel[strings.TrimSpace(id)] = true
	}
	var exts []string
	seen := map[string]bool{}
	for _, g := range OpenWithGroups() {
		if !sel[g.ID] {
			continue
		}
		for _, ext := range g.Extensions {
			if !seen[ext] {
				seen[ext] = true
				exts = append(exts, ext)
			}
		}
	}
	sort.Strings(exts)

	var plan WindowsRegPlan
	if len(exts) == 0 {
		return plan
	}

	progKey := `HKCU\Software\Classes\` + WindowsProgID
	cmdKey := progKey + `\shell\open\command`
	cmdVal := fmt.Sprintf(`"%s" "%%1"`, exePath)
	appKey := `HKCU\Software\Suiso`
	assocKey := WindowsCapabilitiesKey + `\FileAssociations`
	regAppsKey := `HKCU\Software\RegisteredApplications`

	plan.SetOps = append(plan.SetOps,
		RegOp{Key: progKey, ValueName: "", ValueType: "REG_SZ", Data: "Archivo abierto con Suiso"},
		RegOp{Key: cmdKey, ValueName: "", ValueType: "REG_SZ", Data: cmdVal},
		RegOp{Key: WindowsCapabilitiesKey, ValueName: "ApplicationName", ValueType: "REG_SZ", Data: "Suiso"},
		RegOp{Key: WindowsCapabilitiesKey, ValueName: "ApplicationDescription", ValueType: "REG_SZ", Data: "Explorador y visor universal de archivos local (sin anuncios ni IA)"},
		RegOp{Key: regAppsKey, ValueName: "Suiso", ValueType: "REG_SZ", Data: `Software\Suiso\Capabilities`},
	)
	plan.DeleteVals = append(plan.DeleteVals, RegOp{Key: regAppsKey, ValueName: "Suiso"})

	for _, ext := range exts {
		owKey := `HKCU\Software\Classes\` + ext + `\OpenWithProgids`
		plan.SetOps = append(plan.SetOps,
			RegOp{Key: owKey, ValueName: WindowsProgID, ValueType: "REG_SZ", Data: ""},
			RegOp{Key: assocKey, ValueName: ext, ValueType: "REG_SZ", Data: WindowsProgID},
		)
		plan.DeleteVals = append(plan.DeleteVals, RegOp{Key: owKey, ValueName: WindowsProgID})
	}
	plan.DeleteTrees = append(plan.DeleteTrees, progKey, appKey)
	return plan
}

// ApplyWindowsOpenWith aplica el plan HKCU en el registro proporcionado.
func ApplyWindowsOpenWith(reg RegistryStore, plan WindowsRegPlan) error {
	for _, op := range plan.SetOps {
		if strings.Contains(strings.ToLower(op.Key), "userchoice") {
			return fmt.Errorf("operación prohibida sobre UserChoice: %s", op.Key)
		}
		if !strings.HasPrefix(op.Key, `HKCU\`) {
			return fmt.Errorf("solo se permite registrar por usuario en HKCU: %s", op.Key)
		}
		if err := reg.SetValue(op.Key, op.ValueName, op.ValueType, op.Data); err != nil {
			return err
		}
	}
	return nil
}

// RevertWindowsOpenWith elimina completamente todo lo registrado por el instalador.
func RevertWindowsOpenWith(reg RegistryStore, plan WindowsRegPlan) error {
	for _, op := range plan.DeleteVals {
		if err := reg.DeleteValue(op.Key, op.ValueName); err != nil {
			return err
		}
	}
	for _, tree := range plan.DeleteTrees {
		if err := reg.DeleteTree(tree); err != nil {
			return err
		}
	}
	return nil
}

// RenderLinuxDesktopEntry genera un archivo .desktop válido con los MIME types
// de los 21 visores y Exec con %F (sin invocar jamás xdg-mime default, Paso 4B-C).
func RenderLinuxDesktopEntry(exePath string) string {
	seen := map[string]bool{}
	var mimes []string
	for _, g := range OpenWithGroups() {
		for _, m := range g.MIMETypes {
			if !seen[m] {
				seen[m] = true
				mimes = append(mimes, m)
			}
		}
	}
	sort.Strings(mimes)
	return strings.Join([]string{
		"[Desktop Entry]",
		"Type=Application",
		"Name=Suiso",
		"Comment=Explorador y visor universal de archivos local",
		fmt.Sprintf(`Exec="%s" %%F`, exePath),
		"Icon=suiso",
		"Terminal=false",
		"NoDisplay=false",
		"Categories=Utility;FileTools;Viewer;",
		"MimeType=" + strings.Join(mimes, ";") + ";",
		"",
	}, "\n")
}

// RenderMacOSInfoPlist genera un Info.plist válido con CFBundleDocumentTypes
// para los 21 visores, LSHandlerRank=Alternate (nunca Owner) y
// LSSupportsOpeningDocumentsInPlace=true (Paso 4B-D).
func RenderMacOSInfoPlist(version string) string {
	if strings.TrimSpace(version) == "" {
		version = "1.2.0"
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString(`<plist version="1.0">` + "\n<dict>\n")
	b.WriteString("  <key>CFBundleDevelopmentRegion</key>\n  <string>es</string>\n")
	b.WriteString("  <key>CFBundleDisplayName</key>\n  <string>Suiso</string>\n")
	b.WriteString("  <key>CFBundleExecutable</key>\n  <string>click2site-ui</string>\n")
	b.WriteString("  <key>CFBundleName</key>\n  <string>Suiso</string>\n")
	b.WriteString("  <key>CFBundleIdentifier</key>\n  <string>app.suiso.desktop</string>\n")
	b.WriteString("  <key>CFBundlePackageType</key>\n  <string>APPL</string>\n")
	b.WriteString("  <key>CFBundleShortVersionString</key>\n  <string>" + version + "</string>\n")
	b.WriteString("  <key>CFBundleVersion</key>\n  <string>" + version + "</string>\n")
	b.WriteString("  <key>LSMinimumSystemVersion</key>\n  <string>12.0</string>\n")
	b.WriteString("  <key>LSSupportsOpeningDocumentsInPlace</key>\n  <true/>\n")
	b.WriteString("  <key>CFBundleDocumentTypes</key>\n  <array>\n")
	for _, g := range OpenWithGroups() {
		b.WriteString("    <dict>\n")
		b.WriteString("      <key>CFBundleTypeName</key>\n      <string>" + xmlEscapePlist(g.Label) + "</string>\n")
		b.WriteString("      <key>CFBundleTypeRole</key>\n      <string>Viewer</string>\n")
		b.WriteString("      <key>LSHandlerRank</key>\n      <string>Alternate</string>\n")
		b.WriteString("      <key>LSItemContentTypes</key>\n      <array>\n")
		for _, uti := range g.UTIs {
			b.WriteString("        <string>" + xmlEscapePlist(uti) + "</string>\n")
		}
		b.WriteString("      </array>\n")
		b.WriteString("    </dict>\n")
	}
	b.WriteString("  </array>\n</dict>\n</plist>\n")
	return b.String()
}

func xmlEscapePlist(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}
