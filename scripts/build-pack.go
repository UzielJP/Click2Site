//go:build ignore

// build-pack.go empaqueta, firma con Ed25519 y verifica paquetes opcionales
// offline (.zip + packs-index.json) para Suiso usando únicamente Go stdlib.
//
// Ejemplos de uso:
//
//	go run scripts/build-pack.go -mode keygen -priv-out pack.key -pub-out trusted-pubkey.txt
//	go run scripts/build-pack.go -mode build -id ocr-studio -version 5.1.1 -src ./staging-ocr -key pack.key -out ocr-studio-5.1.1.zip
//	go run scripts/build-pack.go -mode verify -zip ocr-studio-5.1.1.zip -pub trusted-pubkey.txt
package main

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"click2site/internal/packs"
)

func main() {
	var (
		mode        string
		id          string
		version     string
		license     string
		attribution string
		entryFile   string
		minEngine   string
		keyID       string
		coopCOEP    bool
		srcDir      string
		keyPath     string
		pubArg      string
		privOut     string
		pubOut      string
		outZip      string
		verifyZip   string
		indexPath   string
		archiveURL  string
	)

	flag.StringVar(&mode, "mode", "build", "modo: keygen | build | verify")
	flag.StringVar(&id, "id", "", "ID del paquete (ej. ocr-studio, media-studio)")
	flag.StringVar(&version, "version", "", "versión SemVer del paquete (usa versión oficial del catálogo si se omite)")
	flag.StringVar(&license, "license", "", "licencia SPDX permitida por PL-13")
	flag.StringVar(&attribution, "attribution", "", "atribución obligatoria para NOTICE")
	flag.StringVar(&entryFile, "entry", "", "archivo principal del paquete (ej. tesseract.min.js)")
	flag.StringVar(&minEngine, "min-engine", packs.CurrentEngineVersion, "versión mínima del motor Suiso")
	flag.StringVar(&keyID, "key-id", "suiso-offline-1", "identificador de clave de firma")
	flag.BoolVar(&coopCOEP, "coop-coep", false, "requiere Cross-Origin Isolation (COOP/COEP)")
	flag.StringVar(&srcDir, "src", "", "directorio fuente con los archivos del paquete")
	flag.StringVar(&keyPath, "key", "", "ruta al archivo de clave privada Ed25519 (0600)")
	flag.StringVar(&pubArg, "pub", "", "ruta o valor hex/base64 de clave pública Ed25519")
	flag.StringVar(&privOut, "priv-out", "suiso-packs.key", "salida para clave privada en mode=keygen (0600)")
	flag.StringVar(&pubOut, "pub-out", "trusted-pubkey.txt", "salida para clave pública en mode=keygen")
	flag.StringVar(&outZip, "out", "", "ruta del .zip firmado de salida")
	flag.StringVar(&verifyZip, "zip", "", "ruta del .zip a verificar en mode=verify")
	flag.StringVar(&indexPath, "index", "", "opcional: ruta de packs-index.json a crear/actualizar y firmar")
	flag.StringVar(&archiveURL, "archive-url", "", "opcional: URL del archivo .zip para packs-index.json")
	flag.Parse()

	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "keygen":
		must(runKeygen(privOut, pubOut))
	case "build":
		must(runBuild(buildOpts{
			ID:          id,
			Version:     version,
			License:     license,
			Attribution: attribution,
			EntryFile:   entryFile,
			MinEngine:   minEngine,
			KeyID:       keyID,
			COOPCOEP:    coopCOEP,
			SrcDir:      srcDir,
			KeyPath:     keyPath,
			OutZip:      outZip,
			IndexPath:   indexPath,
			ArchiveURL:  archiveURL,
		}))
	case "verify":
		zipTarget := verifyZip
		if zipTarget == "" {
			zipTarget = outZip
		}
		must(runVerify(zipTarget, pubArg))
	default:
		must(fmt.Errorf("modo no reconocido %q (usá keygen, build o verify)", mode))
	}
}

type buildOpts struct {
	ID          string
	Version     string
	License     string
	Attribution string
	EntryFile   string
	MinEngine   string
	KeyID       string
	COOPCOEP    bool
	SrcDir      string
	KeyPath     string
	OutZip      string
	IndexPath   string
	ArchiveURL  string
}

func runKeygen(privOut, pubOut string) error {
	pub, priv, err := packs.GenerateSigningKeyPair()
	if err != nil {
		return err
	}
	privEnc := base64.StdEncoding.EncodeToString(priv)
	pubEnc := base64.StdEncoding.EncodeToString(pub)
	if err := os.WriteFile(privOut, []byte(privEnc+"\n"), 0o600); err != nil {
		return fmt.Errorf("escribiendo clave privada: %w", err)
	}
	if err := os.WriteFile(pubOut, []byte(pubEnc+"\n"), 0o644); err != nil {
		return fmt.Errorf("escribiendo clave pública: %w", err)
	}
	fmt.Printf("Par Ed25519 generado:\n  Privada (0600, NO compartir): %s\n  Pública: %s\n  Clave pública base64: %s\n", privOut, pubOut, pubEnc)
	return nil
}

func runBuild(o buildOpts) error {
	id := strings.TrimSpace(strings.ToLower(o.ID))
	if id == "" {
		return errors.New("-id es obligatorio")
	}
	if strings.TrimSpace(o.SrcDir) == "" {
		return errors.New("-src es obligatorio")
	}
	if strings.TrimSpace(o.KeyPath) == "" {
		return errors.New("-key es obligatorio (archivo de clave privada Ed25519)")
	}
	if strings.TrimSpace(o.OutZip) == "" {
		return errors.New("-out es obligatorio (ruta del .zip firmado)")
	}

	if spec, ok := packs.FindOfficialPack(id); ok {
		if o.Version == "" {
			o.Version = spec.PinnedVersion
		}
		if o.License == "" {
			o.License = spec.License
		}
		if o.Attribution == "" {
			o.Attribution = spec.Attribution
		}
		if o.EntryFile == "" {
			o.EntryFile = spec.EntryFile
		}
		if !o.COOPCOEP && spec.NeedsCrossOriginIsolation {
			o.COOPCOEP = true
		}
	}

	rawKey, err := os.ReadFile(o.KeyPath)
	if err != nil {
		return fmt.Errorf("leyendo clave privada: %w", err)
	}
	priv, err := packs.ParsePrivateKey(string(rawKey))
	if err != nil {
		return err
	}
	pub := priv.Public().(ed25519.PublicKey)

	absSrc, err := filepath.Abs(o.SrcDir)
	if err != nil {
		return err
	}

	type fileItem struct {
		rel  string
		abs  string
		sha  string
		size int64
	}
	var items []fileItem
	err = filepath.WalkDir(absSrc, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == absSrc {
			return nil
		}
		name := d.Name()
		if isExcludedPackName(name) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink prohibido en paquete: %s", p)
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(absSrc, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if relSlash == "manifest.json" || relSlash == "pack.json" {
			return nil
		}
		sha, size, err := hashFile(p)
		if err != nil {
			return err
		}
		items = append(items, fileItem{rel: relSlash, abs: p, sha: sha, size: size})
		return nil
	})
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return errors.New("no se encontraron archivos empaquetables en -src")
	}
	sort.Slice(items, func(i, j int) bool { return items[i].rel < items[j].rel })

	digests := make([]packs.FileDigest, 0, len(items))
	for _, it := range items {
		digests = append(digests, packs.FileDigest{
			Path:   it.rel,
			SHA256: it.sha,
			Size:   it.size,
		})
	}

	manifest := packs.Manifest{
		ID:                        id,
		Version:                   o.Version,
		License:                   o.License,
		Attribution:               o.Attribution,
		Optional:                  true,
		EntryFile:                 o.EntryFile,
		MinEngine:                 o.MinEngine,
		NeedsCrossOriginIsolation: o.COOPCOEP,
		Files:                     digests,
		KeyID:                     o.KeyID,
	}
	_, signedManifestRaw, err := packs.SignManifest(manifest, priv)
	if err != nil {
		return fmt.Errorf("firmando manifest.json: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(o.OutZip), 0o755); err != nil {
		return err
	}
	zf, err := os.OpenFile(o.OutZip, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(zf)
	mw, err := zw.Create("manifest.json")
	if err != nil {
		zw.Close()
		zf.Close()
		return err
	}
	if _, err := mw.Write(signedManifestRaw); err != nil {
		zw.Close()
		zf.Close()
		return err
	}
	for _, it := range items {
		w, err := zw.Create(it.rel)
		if err != nil {
			zw.Close()
			zf.Close()
			return err
		}
		srcFile, err := os.Open(it.abs)
		if err != nil {
			zw.Close()
			zf.Close()
			return err
		}
		_, copyErr := io.Copy(w, srcFile)
		srcFile.Close()
		if copyErr != nil {
			zw.Close()
			zf.Close()
			return copyErr
		}
	}
	if err := zw.Close(); err != nil {
		zf.Close()
		return err
	}
	if err := zf.Close(); err != nil {
		return err
	}

	// Auto-verificar el .zip recién creado antes de darlo por bueno.
	verifyDir, err := os.MkdirTemp("", "suiso-build-pack-verify-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(verifyDir)
	mgr := packs.NewManager(packs.ManagerOptions{
		StateDir:      verifyDir,
		PublicKey:     pub,
		EngineVersion: packs.EffectiveEngineVersion(o.MinEngine),
	})
	verifiedM, err := mgr.ImportZip(o.OutZip, pub)
	if err != nil {
		return fmt.Errorf("auto-verificación del paquete recién creado falló: %w", err)
	}

	zipSHA, zipSize, err := hashFile(o.OutZip)
	if err != nil {
		return err
	}
	fmt.Printf("Paquete firmado y verificado: %s@%s\n  Archivo: %s (%d bytes)\n  SHA-256: %s\n  Archivos: %d\n",
		verifiedM.ID, verifiedM.Version, o.OutZip, zipSize, zipSHA, len(verifiedM.Files))

	if strings.TrimSpace(o.IndexPath) != "" {
		if err := upsertSignedIndex(o.IndexPath, priv, pub, verifiedM, o.ArchiveURL, zipSHA, zipSize, o.KeyID); err != nil {
			return err
		}
	}
	return nil
}

func upsertSignedIndex(indexPath string, priv ed25519.PrivateKey, pub ed25519.PublicKey, m packs.Manifest, archiveURL, zipSHA string, zipSize int64, keyID string) error {
	if strings.TrimSpace(archiveURL) == "" {
		archiveURL = "./" + filepath.Base(m.ID+"-"+m.Version+".zip")
	}
	var idx packs.PacksIndex
	if raw, err := os.ReadFile(indexPath); err == nil && len(raw) > 0 {
		existing, verr := packs.VerifyIndexBytes(raw, pub)
		if verr != nil {
			return fmt.Errorf("packs-index.json existente no superó verificación Ed25519: %w", verr)
		}
		idx = existing
	} else {
		idx.SchemaVersion = 1
	}
	idx.GeneratedAt = time.Now().UTC().Format(time.RFC3339)
	idx.KeyID = keyID

	entry := packs.PackIndexEntry{
		ID:                        m.ID,
		Version:                   m.Version,
		License:                   m.License,
		Attribution:               m.Attribution,
		EntryFile:                 m.EntryFile,
		MinEngine:                 m.MinEngine,
		NeedsCrossOriginIsolation: m.NeedsCrossOriginIsolation,
		ArchiveURL:                archiveURL,
		ArchiveSHA256:             zipSHA,
		ArchiveSize:               zipSize,
		Capabilities:              m.Capabilities,
	}
	replaced := false
	for i := range idx.Packs {
		if idx.Packs[i].ID == m.ID {
			idx.Packs[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		idx.Packs = append(idx.Packs, entry)
	}
	_, signedIdx, err := packs.SignIndex(idx, priv)
	if err != nil {
		return err
	}
	if err := os.WriteFile(indexPath, signedIdx, 0o644); err != nil {
		return err
	}
	fmt.Printf("Índice firmado actualizado: %s (%d paquete(s))\n", indexPath, len(idx.Packs))
	return nil
}

func runVerify(zipPath, pubArg string) error {
	if strings.TrimSpace(zipPath) == "" {
		return errors.New("-out (ruta del .zip) es obligatorio en mode=verify")
	}
	pubRaw := strings.TrimSpace(pubArg)
	if data, err := os.ReadFile(pubRaw); err == nil {
		pubRaw = string(data)
	}
	pub, err := packs.ParsePublicKey(pubRaw)
	if err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp("", "suiso-verify-pack-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	mgr := packs.NewManager(packs.ManagerOptions{
		StateDir:      tmpDir,
		PublicKey:     pub,
		EngineVersion: packs.CurrentEngineVersion,
	})
	m, err := mgr.ImportZip(zipPath, pub)
	if err != nil {
		return err
	}
	fmt.Printf("VERIFICADO OK: %s@%s (%s, %d archivos, COOP/COEP=%v)\n",
		m.ID, m.Version, m.License, len(m.Files), m.NeedsCrossOriginIsolation)
	return nil
}

func isExcludedPackName(name string) bool {
	if name == "node_modules" || name == ".git" || strings.HasPrefix(name, ".") {
		return true
	}
	return false
}

func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func must(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
