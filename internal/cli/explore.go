package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"click2site/internal/explorer"
	"click2site/internal/share"
)

// cmdExplore expone operaciones nativas en Go del explorador y utilidades en
// lote desde la CLI con salida JSON estable y sin pisar archivos (PEC-809).
func (c *ctx) cmdExplore(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(c.out, `Uso: click2site explore <subcomando> [opciones] [--json]

Subcomandos (operaciones nativas en Go, nunca pisan archivos sin --overwrite):
  list <carpeta> [--dir SUB] [--sort name|date|size|type] [--desc] [--limit N]
  search <carpeta> [--q TEXTO] [--ext .pdf]
  hash <carpeta> <ruta-relativa>
  split <carpeta> <ruta-relativa> --part-bytes N [--dest SUB]
  join <carpeta> --dest <archivo> [--sha256 HASH] <parte1> <parte2>...
  zip <carpeta> --dest <archivo.zip> <ruta1> [ruta2...]
  unzip <carpeta> <archivo.zip> --dest <subcarpeta>
  strip-meta <carpeta> <imagen> [--dest <copia>]
  pdf-rotate <carpeta> <archivo.pdf> --deg 90|180|270 [--pages 1,2] [--dest <copia.pdf>]
  pdf-split <carpeta> <archivo.pdf> --pages 1,2 [--dest <copia.pdf>]
  pdf-merge <carpeta> --dest <unido.pdf> <a.pdf> <b.pdf> [c.pdf...]
  qr <texto-o-url> [--out archivo.svg|archivo.png]`)
		return ExitOK
	}

	sub := args[0]
	rest := args[1:]
	// Permitir --json en cualquier posición del subcomando.
	cleanRest := make([]string, 0, len(rest))
	for _, a := range rest {
		if a == "--json" {
			c.json = true
			continue
		}
		cleanRest = append(cleanRest, a)
	}
	rest = cleanRest
	switch sub {
	case "list":
		return c.exploreList(rest)
	case "search":
		return c.exploreSearch(rest)
	case "hash":
		return c.exploreHash(rest)
	case "split":
		return c.exploreSplit(rest)
	case "join":
		return c.exploreJoin(rest)
	case "zip":
		return c.exploreZip(rest)
	case "unzip":
		return c.exploreUnzip(rest)
	case "strip-meta":
		return c.exploreStripMeta(rest)
	case "pdf-rotate":
		return c.explorePDFRotate(rest)
	case "pdf-split":
		return c.explorePDFSplit(rest)
	case "pdf-merge":
		return c.explorePDFMerge(rest)
	case "qr":
		return c.exploreQR(rest)
	default:
		return c.fail("invalid_args", "click2site explore: subcomando desconocido %q", sub)
	}
}

func (c *ctx) exploreList(args []string) int {
	fs := flag.NewFlagSet("explore list", flag.ContinueOnError)
	fs.SetOutput(c.errOut)
	dir := fs.String("dir", "", "subcarpeta relativa")
	sortBy := fs.String("sort", "name", "orden: name, date, size, type")
	desc := fs.Bool("desc", false, "orden descendente")
	offset := fs.Int("offset", 0, "desplazamiento")
	limit := fs.Int("limit", 200, "máximo de resultados")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return ExitError
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "uso: click2site explore list <carpeta>")
	}
	st, err := explorer.Open(explorer.Options{Root: fs.Arg(0)})
	if err != nil {
		return c.fail("explorer_open", "%v", err)
	}
	res, err := st.List(*dir, explorer.ListOptions{SortBy: *sortBy, Desc: *desc, Offset: *offset, Limit: *limit})
	if err != nil {
		return c.fail("explorer_list", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(res)
		return ExitOK
	}
	for _, e := range res.Entries {
		kind := "FILE"
		if e.IsDir {
			kind = "DIR "
		}
		fmt.Fprintf(c.out, "%s  %10d  %s\n", kind, e.Size, e.RelPath)
	}
	return ExitOK
}

func (c *ctx) exploreSearch(args []string) int {
	fs := flag.NewFlagSet("explore search", flag.ContinueOnError)
	fs.SetOutput(c.errOut)
	q := fs.String("q", "", "texto a buscar")
	ext := fs.String("ext", "", "extensión")
	limit := fs.Int("limit", 200, "máximo")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return ExitError
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "uso: click2site explore search <carpeta> [--q TEXTO] [--ext .pdf]")
	}
	st, err := explorer.Open(explorer.Options{Root: fs.Arg(0)})
	if err != nil {
		return c.fail("explorer_open", "%v", err)
	}
	res, err := st.Search(context.Background(), explorer.SearchOptions{Query: *q, Ext: *ext, Limit: *limit})
	if err != nil {
		return c.fail("explorer_search", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(res)
		return ExitOK
	}
	for _, e := range res.Entries {
		fmt.Fprintln(c.out, e.RelPath)
	}
	return ExitOK
}

func (c *ctx) exploreHash(args []string) int {
	if len(args) != 2 {
		return c.fail("invalid_args", "uso: click2site explore hash <carpeta> <ruta-relativa>")
	}
	st, err := explorer.Open(explorer.Options{Root: args[0]})
	if err != nil {
		return c.fail("explorer_open", "%v", err)
	}
	res, err := st.HashFile(args[1])
	if err != nil {
		return c.fail("explorer_hash", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(res)
		return ExitOK
	}
	fmt.Fprintf(c.out, "SHA-256: %s\nSHA-1:   %s\nMD5:     %s\n", res.SHA256, res.SHA1, res.MD5)
	return ExitOK
}

func (c *ctx) exploreSplit(args []string) int {
	fs := flag.NewFlagSet("explore split", flag.ContinueOnError)
	fs.SetOutput(c.errOut)
	partBytes := fs.Int64("part-bytes", 1<<20, "tamaño de cada parte en bytes")
	dest := fs.String("dest", "", "subcarpeta destino")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return ExitError
	}
	if fs.NArg() != 2 {
		return c.fail("invalid_args", "uso: click2site explore split <carpeta> <ruta-relativa> --part-bytes N")
	}
	st, err := explorer.Open(explorer.Options{Root: fs.Arg(0)})
	if err != nil {
		return c.fail("explorer_open", "%v", err)
	}
	res, err := st.SplitFile(fs.Arg(1), *partBytes, *dest)
	if err != nil {
		return c.fail("explorer_split", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(res)
		return ExitOK
	}
	fmt.Fprintf(c.out, "Creadas %d partes (SHA-256 %s)\n", len(res.Manifest.Parts), res.Manifest.SHA256)
	return ExitOK
}

func (c *ctx) exploreJoin(args []string) int {
	fs := flag.NewFlagSet("explore join", flag.ContinueOnError)
	fs.SetOutput(c.errOut)
	dest := fs.String("dest", "", "archivo destino relativo")
	expected := fs.String("sha256", "", "SHA-256 esperado")
	overwrite := fs.Bool("overwrite", false, "permitir sobrescribir destino")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return ExitError
	}
	if fs.NArg() < 2 || *dest == "" {
		return c.fail("invalid_args", "uso: click2site explore join <carpeta> --dest <archivo> <parte1> [parte2...]")
	}
	st, err := explorer.Open(explorer.Options{Root: fs.Arg(0)})
	if err != nil {
		return c.fail("explorer_open", "%v", err)
	}
	entry, sha, err := st.JoinFiles(fs.Args()[1:], *dest, *expected, *overwrite)
	if err != nil {
		return c.fail("explorer_join", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(map[string]any{"entry": entry, "sha256": sha})
		return ExitOK
	}
	fmt.Fprintf(c.out, "Unido en %s (SHA-256 %s)\n", entry.RelPath, sha)
	return ExitOK
}

func (c *ctx) exploreZip(args []string) int {
	fs := flag.NewFlagSet("explore zip", flag.ContinueOnError)
	fs.SetOutput(c.errOut)
	dest := fs.String("dest", "", "archivo .zip destino")
	overwrite := fs.Bool("overwrite", false, "permitir sobrescribir")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return ExitError
	}
	if fs.NArg() < 2 || *dest == "" {
		return c.fail("invalid_args", "uso: click2site explore zip <carpeta> --dest <archivo.zip> <ruta1> ...")
	}
	st, err := explorer.Open(explorer.Options{Root: fs.Arg(0)})
	if err != nil {
		return c.fail("explorer_open", "%v", err)
	}
	entry, err := st.CreateZip(fs.Args()[1:], *dest, *overwrite)
	if err != nil {
		return c.fail("explorer_zip", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(entry)
		return ExitOK
	}
	fmt.Fprintf(c.out, "ZIP creado: %s (%d bytes)\n", entry.RelPath, entry.Size)
	return ExitOK
}

func (c *ctx) exploreUnzip(args []string) int {
	fs := flag.NewFlagSet("explore unzip", flag.ContinueOnError)
	fs.SetOutput(c.errOut)
	dest := fs.String("dest", "", "subcarpeta destino")
	overwrite := fs.Bool("overwrite", false, "permitir sobrescribir")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return ExitError
	}
	if fs.NArg() != 2 || *dest == "" {
		return c.fail("invalid_args", "uso: click2site explore unzip <carpeta> <archivo.zip> --dest <subcarpeta>")
	}
	st, err := explorer.Open(explorer.Options{Root: fs.Arg(0)})
	if err != nil {
		return c.fail("explorer_open", "%v", err)
	}
	res, err := st.ExtractZip(fs.Arg(1), *dest, explorer.ExtractOptions{Overwrite: *overwrite})
	if err != nil {
		return c.fail("explorer_unzip", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(res)
		return ExitOK
	}
	fmt.Fprintf(c.out, "Extraídos %d archivos en %s\n", len(res.Extracted), res.DestRelDir)
	return ExitOK
}

func (c *ctx) exploreStripMeta(args []string) int {
	fs := flag.NewFlagSet("explore strip-meta", flag.ContinueOnError)
	fs.SetOutput(c.errOut)
	dest := fs.String("dest", "", "copia destino (opcional)")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return ExitError
	}
	if fs.NArg() != 2 {
		return c.fail("invalid_args", "uso: click2site explore strip-meta <carpeta> <imagen> [--dest copia]")
	}
	st, err := explorer.Open(explorer.Options{Root: fs.Arg(0)})
	if err != nil {
		return c.fail("explorer_open", "%v", err)
	}
	rep, err := st.StripImageMetadata(fs.Arg(1), *dest)
	if err != nil {
		return c.fail("explorer_strip_meta", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(rep)
		return ExitOK
	}
	fmt.Fprintf(c.out, "Copia sin metadatos: %s (antes: %d bloques, después: %d)\n", rep.StrippedRelPath, len(rep.MetadataBlocks), len(rep.RemainingBlocks))
	return ExitOK
}

func (c *ctx) exploreQR(args []string) int {
	fs := flag.NewFlagSet("explore qr", flag.ContinueOnError)
	fs.SetOutput(c.errOut)
	outPath := fs.String("out", "", "archivo .svg o .png destino")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return ExitError
	}
	if fs.NArg() != 1 {
		return c.fail("invalid_args", "uso: click2site explore qr <texto-o-url> [--out archivo.svg|archivo.png]")
	}
	qr, err := share.EncodeQR(fs.Arg(0))
	if err != nil {
		return c.fail("qr_encode", "%v", err)
	}
	if *outPath != "" {
		if _, err := os.Stat(*outPath); err == nil {
			return c.fail("exists", "el archivo destino ya existe (no se pisa): %s", *outPath)
		}
		var data []byte
		if strings.EqualFold(filepath.Ext(*outPath), ".png") {
			data, err = qr.PNG(8)
			if err != nil {
				return c.fail("qr_png", "%v", err)
			}
		} else {
			data = []byte(qr.SVG(6))
		}
		if err := os.WriteFile(*outPath, data, 0o644); err != nil {
			return c.fail("qr_write", "%v", err)
		}
		if c.json {
			_ = c.outputJSON(map[string]any{"out": *outPath, "version": qr.Version, "size": qr.Size})
			return ExitOK
		}
		fmt.Fprintf(c.out, "QR guardado en %s\n", *outPath)
		return ExitOK
	}
	svg := qr.SVG(6)
	if c.json {
		_ = c.outputJSON(map[string]any{"version": qr.Version, "size": qr.Size, "svg": svg})
		return ExitOK
	}
	fmt.Fprintln(c.out, svg)
	return ExitOK
}

func parsePagesList(raw string) ([]int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var out []int
	for _, tok := range strings.Split(raw, ",") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		if a, b, ok := strings.Cut(tok, "-"); ok {
			start, e1 := strconv.Atoi(strings.TrimSpace(a))
			end, e2 := strconv.Atoi(strings.TrimSpace(b))
			if e1 != nil || e2 != nil || start < 1 || end < start {
				return nil, fmt.Errorf("rango de páginas inválido: %q", tok)
			}
			for p := start; p <= end; p++ {
				out = append(out, p)
			}
			continue
		}
		p, err := strconv.Atoi(tok)
		if err != nil || p < 1 {
			return nil, fmt.Errorf("número de página inválido: %q", tok)
		}
		out = append(out, p)
	}
	return out, nil
}

func (c *ctx) explorePDFRotate(args []string) int {
	fs := flag.NewFlagSet("explore pdf-rotate", flag.ContinueOnError)
	fs.SetOutput(c.errOut)
	deg := fs.Int("deg", 90, "grados: 90, 180 o 270")
	pagesRaw := fs.String("pages", "", "páginas (ej. 1,3-5; vacío=todas)")
	dest := fs.String("dest", "", "archivo PDF destino")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return ExitError
	}
	if fs.NArg() != 2 {
		return c.fail("invalid_args", "uso: click2site explore pdf-rotate <carpeta> <archivo.pdf> --deg 90")
	}
	pages, err := parsePagesList(*pagesRaw)
	if err != nil {
		return c.fail("invalid_args", "%v", err)
	}
	st, err := explorer.Open(explorer.Options{Root: fs.Arg(0)})
	if err != nil {
		return c.fail("explorer_open", "%v", err)
	}
	res, err := st.RotatePDF(fs.Arg(1), *dest, *deg, pages)
	if err != nil {
		return c.fail("pdf_rotate", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(res)
		return ExitOK
	}
	fmt.Fprintf(c.out, "PDF rotado guardado en %s\n", res.Entry.RelPath)
	return ExitOK
}

func (c *ctx) explorePDFSplit(args []string) int {
	fs := flag.NewFlagSet("explore pdf-split", flag.ContinueOnError)
	fs.SetOutput(c.errOut)
	pagesRaw := fs.String("pages", "", "páginas a extraer (ej. 1,2)")
	dest := fs.String("dest", "", "archivo PDF destino")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return ExitError
	}
	if fs.NArg() != 2 || strings.TrimSpace(*pagesRaw) == "" {
		return c.fail("invalid_args", "uso: click2site explore pdf-split <carpeta> <archivo.pdf> --pages 1,2")
	}
	pages, err := parsePagesList(*pagesRaw)
	if err != nil {
		return c.fail("invalid_args", "%v", err)
	}
	st, err := explorer.Open(explorer.Options{Root: fs.Arg(0)})
	if err != nil {
		return c.fail("explorer_open", "%v", err)
	}
	res, err := st.SplitPDF(fs.Arg(1), pages, *dest)
	if err != nil {
		return c.fail("pdf_split", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(res)
		return ExitOK
	}
	fmt.Fprintf(c.out, "PDF separado guardado en %s\n", res.Entry.RelPath)
	return ExitOK
}

func (c *ctx) explorePDFMerge(args []string) int {
	fs := flag.NewFlagSet("explore pdf-merge", flag.ContinueOnError)
	fs.SetOutput(c.errOut)
	dest := fs.String("dest", "", "archivo PDF unido destino")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return ExitError
	}
	if fs.NArg() < 3 {
		return c.fail("invalid_args", "uso: click2site explore pdf-merge <carpeta> [--dest unido.pdf] <a.pdf> <b.pdf>...")
	}
	st, err := explorer.Open(explorer.Options{Root: fs.Arg(0)})
	if err != nil {
		return c.fail("explorer_open", "%v", err)
	}
	res, err := st.MergePDFs(fs.Args()[1:], *dest)
	if err != nil {
		return c.fail("pdf_merge", "%v", err)
	}
	if c.json {
		_ = c.outputJSON(res)
		return ExitOK
	}
	fmt.Fprintf(c.out, "PDF unido guardado en %s\n", res.Entry.RelPath)
	return ExitOK
}
