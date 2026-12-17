package explorer

import (
	"bytes"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func openFileReadOnly(absPath string) (*os.File, error) {
	return os.Open(absPath)
}

// ---- Hashes (H7-07) ----

type FileHashes struct {
	RelPath string `json:"relPath"`
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
	SHA1    string `json:"sha1"`
	MD5     string `json:"md5"`
}

// HashFile calcula SHA-256, SHA-1 y MD5 en streaming sin cargar el archivo completo en RAM.
func (s *Store) HashFile(relPath string) (FileHashes, error) {
	f, entry, err := s.OpenRead(relPath)
	if err != nil {
		return FileHashes{}, err
	}
	defer f.Close()

	h256 := sha256.New()
	h1 := sha1.New()
	hm := md5.New()
	if _, err := io.Copy(io.MultiWriter(h256, h1, hm), f); err != nil {
		return FileHashes{}, err
	}
	return FileHashes{
		RelPath: entry.RelPath,
		Size:    entry.Size,
		SHA256:  hex.EncodeToString(h256.Sum(nil)),
		SHA1:    hex.EncodeToString(h1.Sum(nil)),
		MD5:     hex.EncodeToString(hm.Sum(nil)),
	}, nil
}

// ---- Partir y unir archivos con SHA-256 (H7-05) ----

type SplitManifest struct {
	OriginalName string   `json:"originalName"`
	OriginalSize int64    `json:"originalSize"`
	SHA256       string   `json:"sha256"`
	PartSize     int64    `json:"partSize"`
	Parts        []string `json:"parts"`
}

type SplitResult struct {
	ManifestRelPath string        `json:"manifestRelPath"`
	Manifest        SplitManifest `json:"manifest"`
}

// SplitFile divide un archivo en partes numeradas y guarda un manifiesto con el
// SHA-256 original sin tocar el archivo fuente (H7-05).
func (s *Store) SplitFile(relPath string, partSize int64, destRelDir string) (SplitResult, error) {
	if partSize < 1024 {
		return SplitResult{}, errors.New("el tamaño de parte debe ser al menos 1024 bytes")
	}
	f, entry, err := s.OpenRead(relPath)
	if err != nil {
		return SplitResult{}, err
	}
	defer f.Close()

	if destRelDir == "" {
		destRelDir = path.Dir(entry.RelPath)
		if destRelDir == "." || destRelDir == "/" {
			destRelDir = ""
		}
	}
	var destAbs string
	var cleanDest string
	if destRelDir == "" {
		destAbs = s.root
	} else {
		destAbs, cleanDest, err = s.ResolveNew(destRelDir)
		if err != nil {
			return SplitResult{}, err
		}
		if err := os.MkdirAll(destAbs, 0o755); err != nil {
			return SplitResult{}, err
		}
	}

	h := sha256.New()
	buf := make([]byte, 32*1024)
	var parts []string
	var total int64
	partNum := 1
	for {
		var partBuf bytes.Buffer
		remaining := partSize
		for remaining > 0 {
			chunk := int64(len(buf))
			if remaining < chunk {
				chunk = remaining
			}
			n, rerr := f.Read(buf[:chunk])
			if n > 0 {
				_, _ = h.Write(buf[:n])
				_, _ = partBuf.Write(buf[:n])
				remaining -= int64(n)
				total += int64(n)
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				return SplitResult{}, rerr
			}
		}
		if partBuf.Len() == 0 {
			if partNum == 1 {
				// Archivo vacío -> una sola parte vacía.
				partName := fmt.Sprintf("%s.part%03d", entry.Name, partNum)
				partRel := joinRel(cleanDest, partName)
				pAbs, _, err := s.ResolveNew(partRel)
				if err != nil {
					return SplitResult{}, err
				}
				if err := writeAtomicValidated(pAbs, nil, nil); err != nil {
					return SplitResult{}, err
				}
				parts = append(parts, partRel)
			}
			break
		}
		partName := fmt.Sprintf("%s.part%03d", entry.Name, partNum)
		partRel := joinRel(cleanDest, partName)
		pAbs, _, err := s.ResolveNew(partRel)
		if err != nil {
			return SplitResult{}, err
		}
		if err := writeAtomicValidated(pAbs, partBuf.Bytes(), nil); err != nil {
			return SplitResult{}, err
		}
		parts = append(parts, partRel)
		partNum++
		if partNum > 999 {
			return SplitResult{}, errors.New("supera el límite de 999 partes")
		}
	}

	manifest := SplitManifest{
		OriginalName: entry.Name,
		OriginalSize: total,
		SHA256:       hex.EncodeToString(h.Sum(nil)),
		PartSize:     partSize,
		Parts:        parts,
	}
	manifestRel := joinRel(cleanDest, entry.Name+".parts.json")
	mAbs, _, err := s.ResolveNew(manifestRel)
	if err != nil {
		return SplitResult{}, err
	}
	raw, _ := json.MarshalIndent(manifest, "", "  ")
	if err := writeAtomicValidated(mAbs, raw, nil); err != nil {
		return SplitResult{}, err
	}
	return SplitResult{ManifestRelPath: manifestRel, Manifest: manifest}, nil
}

// JoinFiles une las partes indicadas en destRelPath y verifica SHA-256 si
// expectedSHA256 no está vacío (H7-05).
func (s *Store) JoinFiles(partRelPaths []string, destRelPath, expectedSHA256 string, overwrite bool) (Entry, string, error) {
	if len(partRelPaths) == 0 {
		return Entry{}, "", errors.New("se requiere al menos una parte para unir")
	}
	dstAbs, cleanDst, err := s.ResolveNew(destRelPath)
	if err != nil {
		return Entry{}, "", err
	}
	if _, serr := os.Stat(dstAbs); serr == nil && !overwrite {
		return Entry{}, "", ErrConflict
	}
	if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
		return Entry{}, "", err
	}

	tmp, err := os.CreateTemp(filepath.Dir(dstAbs), ".fischglas-join-*")
	if err != nil {
		return Entry{}, "", err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	h := sha256.New()
	for _, pr := range partRelPaths {
		pf, _, err := s.OpenRead(pr)
		if err != nil {
			_ = tmp.Close()
			return Entry{}, "", err
		}
		_, cerr := io.Copy(io.MultiWriter(tmp, h), pf)
		_ = pf.Close()
		if cerr != nil {
			_ = tmp.Close()
			return Entry{}, "", cerr
		}
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return Entry{}, "", err
	}
	if err := tmp.Close(); err != nil {
		return Entry{}, "", err
	}

	gotSHA := hex.EncodeToString(h.Sum(nil))
	if exp := strings.ToLower(strings.TrimSpace(expectedSHA256)); exp != "" && exp != gotSHA {
		return Entry{}, gotSHA, fmt.Errorf("SHA-256 no coincide: esperado %s, obtenido %s", exp, gotSHA)
	}

	if err := os.Rename(tmpName, dstAbs); err != nil {
		if _, serr := os.Stat(dstAbs); serr == nil {
			_ = os.Remove(dstAbs)
			if err2 := os.Rename(tmpName, dstAbs); err2 != nil {
				return Entry{}, gotSHA, err2
			}
		} else {
			return Entry{}, gotSHA, err
		}
	}
	cleanup = false
	entry, err := s.Stat(cleanDst)
	return entry, gotSHA, err
}

// ---- Correos .eml (H7-02) ----

type EMLAttachment struct {
	Index       int    `json:"index"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Size        int    `json:"size"`
}

type EMLMessage struct {
	RelPath     string          `json:"relPath"`
	From        string          `json:"from"`
	To          string          `json:"to"`
	Subject     string          `json:"subject"`
	Date        string          `json:"date"`
	TextBody    string          `json:"textBody"`
	HTMLBody    string          `json:"htmlBody,omitempty"`
	Attachments []EMLAttachment `json:"attachments,omitempty"`
}

// ParseEML analiza un archivo .eml y lista adjuntos sin ejecutar contenido (H7-02).
func (s *Store) ParseEML(relPath string) (EMLMessage, [][]byte, error) {
	data, entry, err := s.ReadBytes(relPath, 32<<20)
	if err != nil {
		return EMLMessage{}, nil, err
	}
	msg, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		return EMLMessage{}, nil, fmt.Errorf("correo .eml inválido: %w", err)
	}
	dec := new(mime.WordDecoder)
	decodeHdr := func(v string) string {
		if d, err := dec.DecodeHeader(v); err == nil {
			return d
		}
		return v
	}

	res := EMLMessage{
		RelPath: entry.RelPath,
		From:    decodeHdr(msg.Header.Get("From")),
		To:      decodeHdr(msg.Header.Get("To")),
		Subject: decodeHdr(msg.Header.Get("Subject")),
		Date:    msg.Header.Get("Date"),
	}
	var attBytes [][]byte

	var walkPart func(ctHeader, cte string, body io.Reader)
	walkPart = func(ctHeader, cte string, body io.Reader) {
		mediaType, params, err := mime.ParseMediaType(ctHeader)
		if err != nil {
			mediaType = "text/plain"
		}
		if strings.HasPrefix(strings.ToLower(mediaType), "multipart/") && params["boundary"] != "" {
			mr := multipart.NewReader(body, params["boundary"])
			for {
				p, perr := mr.NextPart()
				if perr != nil {
					break
				}
				disp := p.Header.Get("Content-Disposition")
				_, dParams, _ := mime.ParseMediaType(disp)
				fname := decodeHdr(p.FileName())
				if fname == "" && dParams["filename"] != "" {
					fname = decodeHdr(dParams["filename"])
				}
				pct := p.Header.Get("Content-Type")
				pcte := p.Header.Get("Content-Transfer-Encoding")
				if fname != "" || strings.HasPrefix(strings.ToLower(disp), "attachment") {
					rawAtt := decodeTransferEncoding(p, pcte)
					if fname == "" {
						fname = fmt.Sprintf("adjunto-%d.bin", len(res.Attachments)+1)
					}
					res.Attachments = append(res.Attachments, EMLAttachment{
						Index:       len(res.Attachments),
						Filename:    filepath.Base(fname),
						ContentType: pct,
						Size:        len(rawAtt),
					})
					attBytes = append(attBytes, rawAtt)
				} else {
					walkPart(pct, pcte, p)
				}
				_ = p.Close()
			}
			return
		}
		raw := decodeTransferEncoding(body, cte)
		switch strings.ToLower(mediaType) {
		case "text/html":
			if res.HTMLBody == "" {
				res.HTMLBody = string(raw)
			}
		default:
			if res.TextBody == "" {
				res.TextBody = string(raw)
			}
		}
	}

	walkPart(msg.Header.Get("Content-Type"), msg.Header.Get("Content-Transfer-Encoding"), msg.Body)
	return res, attBytes, nil
}

// SaveEMLAttachment guarda un adjunto de un .eml dentro de la carpeta destino (H7-02).
func (s *Store) SaveEMLAttachment(emlRelPath string, attIndex int, destRelDir string) (SaveResult, error) {
	msg, blobs, err := s.ParseEML(emlRelPath)
	if err != nil {
		return SaveResult{}, err
	}
	if attIndex < 0 || attIndex >= len(blobs) {
		return SaveResult{}, ErrNotFound
	}
	safeName := filepath.Base(strings.ReplaceAll(msg.Attachments[attIndex].Filename, "\\", "/"))
	if safeName == "" || safeName == "." || safeName == ".." {
		safeName = fmt.Sprintf("adjunto-%d.bin", attIndex+1)
	}
	if destRelDir == "" {
		d := path.Dir(msg.RelPath)
		if d != "." && d != "/" {
			destRelDir = d
		}
	}
	targetRel := joinRel(destRelDir, safeName)
	return s.SaveFile(targetRel, blobs[attIndex], SaveOptions{Note: "adjunto extraído de " + msg.RelPath})
}

func decodeTransferEncoding(r io.Reader, cte string) []byte {
	switch strings.ToLower(strings.TrimSpace(cte)) {
	case "base64":
		raw, _ := io.ReadAll(io.LimitReader(r, 24<<20))
		cleaned := strings.Map(func(c rune) rune {
			if c == '\r' || c == '\n' || c == ' ' || c == '\t' {
				return -1
			}
			return c
		}, string(raw))
		dec, err := base64.StdEncoding.DecodeString(cleaned)
		if err == nil {
			return dec
		}
		return raw
	case "quoted-printable":
		out, _ := io.ReadAll(io.LimitReader(quotedprintable.NewReader(r), 24<<20))
		return out
	default:
		out, _ := io.ReadAll(io.LimitReader(r, 24<<20))
		return out
	}
}

// ---- Limpiar metadatos de fotos JPEG/PNG sin pisar original (PEC-807) ----

type ImageMetadataReport struct {
	RelPath         string   `json:"relPath"`
	Format          string   `json:"format"`
	HasEXIF         bool     `json:"hasExif"`
	HasGPS          bool     `json:"hasGps"`
	MetadataBlocks  []string `json:"metadataBlocks"`
	StrippedRelPath string   `json:"strippedRelPath,omitempty"`
	RemainingBlocks []string `json:"remainingBlocks,omitempty"`
}

// InspectImageMetadata detecta bloques EXIF/GPS/XMP/COM en JPEG y chunks de texto
// en PNG usando Go stdlib puro.
func (s *Store) InspectImageMetadata(relPath string) (ImageMetadataReport, error) {
	data, entry, err := s.ReadBytes(relPath, 32<<20)
	if err != nil {
		return ImageMetadataReport{}, err
	}
	return analyzeImageMetadata(entry.RelPath, data)
}

// StripImageMetadata genera una copia limpia sin EXIF/GPS/comentarios/XMP
// mostrando metadatos antes y después, sin modificar jamás el original (PEC-807).
func (s *Store) StripImageMetadata(relPath, destRelPath string) (ImageMetadataReport, error) {
	data, entry, err := s.ReadBytes(relPath, 32<<20)
	if err != nil {
		return ImageMetadataReport{}, err
	}
	before, err := analyzeImageMetadata(entry.RelPath, data)
	if err != nil {
		return ImageMetadataReport{}, err
	}
	var cleaned []byte
	switch before.Format {
	case "jpeg":
		cleaned, err = stripJPEGMetadata(data)
	case "png":
		cleaned, err = stripPNGMetadata(data)
	default:
		return ImageMetadataReport{}, fmt.Errorf("limpieza de metadatos soportada para JPEG y PNG (recibido: %s)", before.Format)
	}
	if err != nil {
		return ImageMetadataReport{}, err
	}
	if strings.TrimSpace(destRelPath) == "" {
		dir := path.Dir(entry.RelPath)
		ext := path.Ext(entry.Name)
		stem := strings.TrimSuffix(entry.Name, ext)
		name := stem + "-sin-metadatos" + ext
		if dir == "." || dir == "/" {
			destRelPath = name
		} else {
			destRelPath = dir + "/" + name
		}
	}
	if _, err := s.SaveFile(destRelPath, cleaned, SaveOptions{Note: "copia sin metadatos (PEC-807)"}); err != nil {
		return ImageMetadataReport{}, err
	}
	after, _ := analyzeImageMetadata(destRelPath, cleaned)
	before.StrippedRelPath = destRelPath
	before.RemainingBlocks = after.MetadataBlocks
	return before, nil
}

func analyzeImageMetadata(relPath string, data []byte) (ImageMetadataReport, error) {
	rep := ImageMetadataReport{RelPath: relPath, MetadataBlocks: []string{}}
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xD8 {
		rep.Format = "jpeg"
		i := 2
		for i+4 <= len(data) {
			if data[i] != 0xFF {
				break
			}
			for i < len(data) && data[i] == 0xFF {
				i++
			}
			if i >= len(data) {
				break
			}
			marker := data[i]
			i++
			if marker == 0xDA || marker == 0xD9 {
				break
			}
			if marker >= 0xD0 && marker <= 0xD7 {
				continue
			}
			if i+2 > len(data) {
				break
			}
			segLen := int(binary.BigEndian.Uint16(data[i : i+2]))
			if segLen < 2 || i+segLen > len(data) {
				break
			}
			payload := data[i+2 : i+segLen]
			if marker == 0xE1 {
				if bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
					rep.HasEXIF = true
					rep.MetadataBlocks = append(rep.MetadataBlocks, fmt.Sprintf("APP1/EXIF (%d bytes)", segLen))
					if bytes.Contains(payload, []byte{0x88, 0x25}) || bytes.Contains(payload, []byte{0x25, 0x88}) || bytes.Contains(payload, []byte("GPS")) {
						rep.HasGPS = true
					}
				} else {
					rep.MetadataBlocks = append(rep.MetadataBlocks, fmt.Sprintf("APP1/XMP (%d bytes)", segLen))
				}
			} else if marker >= 0xE2 && marker <= 0xEF {
				rep.MetadataBlocks = append(rep.MetadataBlocks, fmt.Sprintf("APP%d (%d bytes)", marker-0xE0, segLen))
			} else if marker == 0xFE {
				rep.MetadataBlocks = append(rep.MetadataBlocks, fmt.Sprintf("COM (%d bytes)", segLen))
			}
			i += segLen
		}
		return rep, nil
	}
	pngSig := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}
	if len(data) >= 8 && bytes.Equal(data[:8], pngSig) {
		rep.Format = "png"
		i := 8
		for i+12 <= len(data) {
			length := int(binary.BigEndian.Uint32(data[i : i+4]))
			ctype := string(data[i+4 : i+8])
			if i+12+length > len(data) {
				break
			}
			switch ctype {
			case "tEXt", "iTXt", "zTXt", "eXIf", "tIME":
				if ctype == "eXIf" {
					rep.HasEXIF = true
				}
				rep.MetadataBlocks = append(rep.MetadataBlocks, fmt.Sprintf("%s (%d bytes)", ctype, length))
			}
			i += 12 + length
		}
		return rep, nil
	}
	return rep, errors.New("formato de imagen no reconocido (se espera JPEG o PNG)")
}

func stripJPEGMetadata(data []byte) ([]byte, error) {
	if len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, errors.New("JPEG inválido")
	}
	var out bytes.Buffer
	out.Write([]byte{0xFF, 0xD8})
	i := 2
	for i < len(data) {
		if data[i] != 0xFF {
			out.Write(data[i:])
			break
		}
		start := i
		for i < len(data) && data[i] == 0xFF {
			i++
		}
		if i >= len(data) {
			out.Write(data[start:])
			break
		}
		marker := data[i]
		i++
		if marker == 0xDA || marker == 0xD9 {
			out.Write(data[start:])
			break
		}
		if marker >= 0xD0 && marker <= 0xD7 {
			out.Write([]byte{0xFF, marker})
			continue
		}
		if i+2 > len(data) {
			out.Write(data[start:])
			break
		}
		segLen := int(binary.BigEndian.Uint16(data[i : i+2]))
		if segLen < 2 || i+segLen > len(data) {
			out.Write(data[start:])
			break
		}
		// Eliminar APP1..APP15 (EXIF, XMP, IPTC, ICC opcional) y COM (0xFE); conservar APP0 (JFIF).
		if (marker >= 0xE1 && marker <= 0xEF) || marker == 0xFE {
			i += segLen
			continue
		}
		out.Write([]byte{0xFF, marker})
		out.Write(data[i : i+segLen])
		i += segLen
	}
	return out.Bytes(), nil
}

func stripPNGMetadata(data []byte) ([]byte, error) {
	pngSig := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}
	if len(data) < 8 || !bytes.Equal(data[:8], pngSig) {
		return nil, errors.New("PNG inválido")
	}
	var out bytes.Buffer
	out.Write(pngSig)
	i := 8
	for i+12 <= len(data) {
		length := int(binary.BigEndian.Uint32(data[i : i+4]))
		ctype := string(data[i+4 : i+8])
		chunkEnd := i + 12 + length
		if chunkEnd > len(data) {
			return nil, errors.New("chunk PNG truncado")
		}
		switch ctype {
		case "tEXt", "iTXt", "zTXt", "eXIf", "tIME":
			// Descartar bloque de metadatos.
		default:
			out.Write(data[i:chunkEnd])
		}
		i = chunkEnd
		if ctype == "IEND" {
			break
		}
	}
	return out.Bytes(), nil
}

// ---- Diff de textos (H7-07) ----

type DiffLine struct {
	Kind string `json:"kind"` // eq, add, del
	Text string `json:"text"`
}

// DiffTexts calcula un diff línea a línea determinista (LCS acotado).
func DiffTexts(a, b string) []DiffLine {
	la := strings.Split(strings.ReplaceAll(a, "\r\n", "\n"), "\n")
	lb := strings.Split(strings.ReplaceAll(b, "\r\n", "\n"), "\n")
	if len(la)*len(lb) > 400000 {
		// Fallback lineal para archivos muy grandes.
		var out []DiffLine
		n := len(la)
		if len(lb) > n {
			n = len(lb)
		}
		for i := 0; i < n; i++ {
			if i < len(la) && i < len(lb) && la[i] == lb[i] {
				out = append(out, DiffLine{Kind: "eq", Text: la[i]})
			} else {
				if i < len(la) {
					out = append(out, DiffLine{Kind: "del", Text: la[i]})
				}
				if i < len(lb) {
					out = append(out, DiffLine{Kind: "add", Text: lb[i]})
				}
			}
		}
		return out
	}

	m, n := len(la), len(lb)
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if la[i] == lb[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	var out []DiffLine
	i, j := 0, 0
	for i < m && j < n {
		if la[i] == lb[j] {
			out = append(out, DiffLine{Kind: "eq", Text: la[i]})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			out = append(out, DiffLine{Kind: "del", Text: la[i]})
			i++
		} else {
			out = append(out, DiffLine{Kind: "add", Text: lb[j]})
			j++
		}
	}
	for ; i < m; i++ {
		out = append(out, DiffLine{Kind: "del", Text: la[i]})
	}
	for ; j < n; j++ {
		out = append(out, DiffLine{Kind: "add", Text: lb[j]})
	}
	return out
}

func joinRel(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}
