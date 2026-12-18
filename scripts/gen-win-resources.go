//go:build ignore

// scripts/gen-win-resources.go genera con Go stdlib puro los 3 íconos oficiales
// Frutiger Aero en alta nitidez (16, 32, 48 y 256 px) + sus .ico + recursos COFF .syso:
//   - app:       baldosa azul cristal + globo blanco + flecha de cursor blanca con borde marino
//   - setup:     baldosa verde cristal + flecha de descarga blanca + insignia circular azul con cursor
//   - uninstall: baldosa roja cristal + tacho de basura blanco limpio
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

type rgb struct{ r, g, b float64 }

func main() {
	appAssets := flag.String("app-assets", "ui/app/frontend", "carpeta para icon.ico e icon-256.png de la app")
	setupDir := flag.String("setup-dir", "ui/cmd/click2site-setup", "carpeta para recursos del instalador")
	uninstDir := flag.String("uninstall-dir", "ui/cmd/click2site-uninstall", "carpeta para recursos del desinstalador")
	uiDir := flag.String("ui-dir", "ui/cmd/click2site-ui", "carpeta para rsrc_windows_amd64.syso de la app")
	flag.Parse()

	sizes := []int{16, 32, 48, 256}

	// 1. Ícono azul de la app (Globo + flecha cursor)
	appPNGs, appICO := renderVariant("app", sizes)
	writeFile(filepath.Join(*appAssets, "icon.ico"), appICO)
	writeFile(filepath.Join(*appAssets, "icon-256.png"), appPNGs[len(appPNGs)-1])
	writeFile(filepath.Join(*uiDir, "rsrc_windows_amd64.syso"), buildAMD64Syso(sizes, appPNGs, winManifest))
	// También copiamos el ícono azul de la app para el panel lateral del instalador!
	writeFile(filepath.Join(*setupDir, "app-icon-256.png"), appPNGs[len(appPNGs)-1])

	// 2. Ícono verde del instalador (Caja verde + flecha descarga + insignia azul con cursor)
	setupPNGs, setupICO := renderVariant("setup", sizes)
	writeFile(filepath.Join(*setupDir, "icon.ico"), setupICO)
	writeFile(filepath.Join(*setupDir, "icon-256.png"), setupPNGs[len(setupPNGs)-1])
	writeFile(filepath.Join(*setupDir, "rsrc_windows_amd64.syso"), buildAMD64Syso(sizes, setupPNGs, winManifest))

	// 3. Ícono rojo del desinstalador (Caja roja + tacho de basura blanco)
	unPNGs, unICO := renderVariant("uninstall", sizes)
	writeFile(filepath.Join(*uninstDir, "icon.ico"), unICO)
	writeFile(filepath.Join(*uninstDir, "icon-256.png"), unPNGs[len(unPNGs)-1])
	writeFile(filepath.Join(*uninstDir, "rsrc_windows_amd64.syso"), buildAMD64Syso(sizes, unPNGs, winManifest))

	fmt.Println("Generados los 3 íconos Frutiger Aero (app azul, setup verde, uninstall rojo) + .ico + .syso.")
}

func writeFile(path string, data []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}

func renderVariant(kind string, sizes []int) ([][]byte, []byte) {
	// Si existe el kit oficial de íconos Suisō en assets/suiso/, usarlo directamente
	// (pez de vidrio azul S para app, caja verde+flecha+cursor para setup, tacho rojo para uninstall).
	var pngPattern, icoPath string
	switch kind {
	case "setup":
		pngPattern = filepath.Join("assets", "suiso", "windows", "suiso-installer-%d.png")
		icoPath = filepath.Join("assets", "suiso", "windows", "suiso-setup.ico")
	case "uninstall":
		pngPattern = filepath.Join("assets", "suiso", "windows", "suiso-uninstaller-%d.png")
		icoPath = filepath.Join("assets", "suiso", "windows", "suiso-uninstall.ico")
	default:
		pngPattern = filepath.Join("assets", "suiso", "app", "suiso-app-%d.png")
		icoPath = filepath.Join("assets", "suiso", "windows", "suiso.ico")
	}
	if loaded, ok := loadBrandFrames(pngPattern, sizes); ok {
		icoBytes, err := os.ReadFile(icoPath)
		if err != nil || len(icoBytes) == 0 {
			icoBytes = buildICO(sizes, loaded)
		}
		return loaded, icoBytes
	}

	frames := make([][]byte, len(sizes))
	for i, sz := range sizes {
		var img *image.NRGBA
		switch kind {
		case "setup":
			img = renderSetupIcon(sz)
		case "uninstall":
			img = renderUninstallIcon(sz)
		default:
			img = renderAppIcon(sz)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			fatal(err)
		}
		frames[i] = buf.Bytes()
	}
	return frames, buildICO(sizes, frames)
}

func loadBrandFrames(pattern string, sizes []int) ([][]byte, bool) {
	frames := make([][]byte, len(sizes))
	for i, sz := range sizes {
		raw, err := os.ReadFile(fmt.Sprintf(pattern, sz))
		if err != nil || len(raw) == 0 {
			return nil, false
		}
		frames[i] = raw
	}
	return frames, true
}

// paintGlassTile pinta una baldosa de vidrio Frutiger Aero con reflejo superior y bisel.
func paintGlassTile(img *image.NRGBA, topC, midC, botC, glowC, borderC rgb, l, t, r, b, rad float64) {
	bounds := img.Bounds()
	w := r - l
	h := b - t
	s := math.Min(w, h)

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			fx := float64(x) + 0.5
			fy := float64(y) + 0.5
			d := sdRoundRect(fx, fy, l, t, r, b, rad)
			if d > 1.2 {
				continue
			}
			alpha := clamp01(0.5 - d)
			nx := (fx - l) / w
			ny := (fy - t) / h

			var cr, cg, cb float64
			if ny < 0.52 {
				cr, cg, cb = lerpRGB(topC, midC, clamp01(ny/0.52))
			} else {
				cr, cg, cb = lerpRGB(midC, botC, clamp01((ny-0.52)/0.48))
			}

			// Halo luminoso inferior
			glow := math.Exp(-math.Pow((nx-0.5)*2.0, 2)-math.Pow((ny-0.93)*3.8, 2)) * 0.45
			cr, cg, cb = overRGB(cr, cg, cb, glowC.r, glowC.g, glowC.b, glow)

			// Reflejo de vidrio curvo en mitad superior
			glossY := 0.48 - 0.08*math.Cos((nx-0.5)*math.Pi)
			if ny < glossY {
				gt := clamp01((glossY - ny) / glossY)
				ga := 0.16 + 0.50*math.Pow(gt, 1.28)
				edgeFade := clamp01((-d - s*0.025) / (s * 0.04))
				cr, cg, cb = overRGB(cr, cg, cb, 255, 255, 255, ga*edgeFade)
			}

			// Borde exterior definido + brillo interno superior
			if d > -s*0.036 {
				bm := clamp01((d + s*0.036) / (s * 0.036))
				cr, cg, cb = overRGB(cr, cg, cb, borderC.r, borderC.g, borderC.b, bm*0.82)
			} else if d > -s*0.072 {
				im := 1.0 - clamp01((d+s*0.072)/(s*0.036))
				cr, cg, cb = overRGB(cr, cg, cb, 255, 255, 255, im*0.35*(1.0-ny*0.55))
			}

			blendPixel(img, x, y, cr, cg, cb, alpha)
		}
	}
}

// renderAppIcon: baldosa azul glossy + globo terráqueo blanco + cursor flecha blanco con contorno azul marino.
func renderAppIcon(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	pad := s * 0.06
	paintGlassTile(img,
		rgb{135, 208, 255}, rgb{46, 138, 236}, rgb{20, 100, 212},
		rgb{150, 230, 255}, rgb{14, 72, 152},
		pad, pad, s-pad, s-pad, s*0.21,
	)

	// Globo blanco centrado levemente arriba-izquierda (como en el PDF)
	gcx, gcy := s*0.46, s*0.46
	gr := s * 0.255
	stroke := math.Max(1.3, s*0.048)

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx := float64(x) + 0.5
			fy := float64(y) + 0.5
			dx := fx - gcx
			dy := fy - gcy
			dist := math.Hypot(dx, dy)

			// Anillo exterior del globo
			dRing := math.Abs(dist-gr) - stroke*0.5
			cov := clamp01(0.5 - dRing)

			if dist <= gr+stroke*0.4 {
				// Ecuador horizontal
				dEq := math.Abs(dy) - stroke*0.44
				cov = math.Max(cov, clamp01(0.5-dEq)*clamp01(0.5-(dist-gr)))

				// Meridiano elíptico vertical (semieje x = 0.52*gr)
				ex := dx / (gr * 0.52)
				ey := dy / gr
				ed := math.Hypot(ex, ey)
				// distancia aproximada al contorno de la elipse
				grad := math.Hypot(ex/(gr*0.52), ey/gr)
				if grad > 1e-6 {
					dEll := math.Abs(ed-1.0)/grad - stroke*0.42
					cov = math.Max(cov, clamp01(0.5-dEll)*clamp01(0.5-(dist-gr)))
				}
			}

			if cov > 0.01 {
				blendPixel(img, x, y, 255, 255, 255, cov*0.97)
			}
		}
	}

	// Flecha de cursor blanca con contorno azul marino en esquina inferior derecha
	drawCursorArrow(img, s*0.55, s*0.52, s*0.40, rgb{11, 51, 108}, true)
	return img
}

// renderSetupIcon: baldosa verde cristal + flecha descarga blanca + insignia circular azul con cursor.
func renderSetupIcon(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	// Baldosa verde ocupando casi todo, dejando espacio sutil para la insignia abajo a la derecha
	paintGlassTile(img,
		rgb{154, 236, 114}, rgb{62, 186, 36}, rgb{30, 144, 18},
		rgb{176, 248, 134}, rgb{24, 108, 14},
		s*0.05, s*0.05, s*0.90, s*0.90, s*0.20,
	)

	// Flecha blanca apuntando hacia abajo + bandeja inferior blanca
	cx := s * 0.475
	thick := math.Max(1.5, s*0.062)
	// Tallo vertical
	drawCapsule(img, cx, s*0.22, cx, s*0.56, thick*0.5, 255, 255, 255, 0.98)
	// Puntas V de la flecha
	drawCapsule(img, cx-s*0.145, s*0.43, cx, s*0.57, thick*0.5, 255, 255, 255, 0.98)
	drawCapsule(img, cx+s*0.145, s*0.43, cx, s*0.57, thick*0.5, 255, 255, 255, 0.98)
	// Bandeja en U abajo
	drawCapsule(img, s*0.22, s*0.64, s*0.22, s*0.74, thick*0.5, 255, 255, 255, 0.98)
	drawCapsule(img, s*0.22, s*0.74, s*0.64, s*0.74, thick*0.5, 255, 255, 255, 0.98)

	// Insignia circular azul brillante con borde blanco en esquina inferior derecha
	bcx, bcy := s*0.74, s*0.74
	brOuter := s * 0.225
	brInner := s * 0.185
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx := float64(x) + 0.5
			fy := float64(y) + 0.5
			dist := math.Hypot(fx-bcx, fy-bcy)
			if dist > brOuter+1.2 {
				continue
			}
			// Anillo blanco
			aOut := clamp01(0.5 - (dist - brOuter))
			if dist >= brInner-0.8 {
				blendPixel(img, x, y, 255, 255, 255, aOut)
			}
			// Círculo interior azul glossy
			aIn := clamp01(0.5 - (dist - brInner))
			if aIn > 0.01 {
				ny := clamp01((fy - (bcy - brInner)) / (2 * brInner))
				cr, cg, cb := lerpRGB(rgb{118, 198, 255}, rgb{22, 102, 214}, ny)
				if ny < 0.48 {
					cr, cg, cb = overRGB(cr, cg, cb, 255, 255, 255, (0.48-ny)*0.75)
				}
				blendPixel(img, x, y, cr, cg, cb, aIn)
			}
		}
	}
	// Cursor blanco dentro de la insignia azul
	drawCursorArrow(img, bcx-s*0.06, bcy-s*0.085, s*0.185, rgb{14, 70, 148}, false)
	return img
}

// renderUninstallIcon: baldosa roja coral cristal + tacho de basura blanco limpio.
func renderUninstallIcon(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	pad := s * 0.06
	paintGlassTile(img,
		rgb{255, 144, 128}, rgb{228, 62, 44}, rgb{186, 28, 16},
		rgb{255, 166, 144}, rgb{142, 22, 12},
		pad, pad, s-pad, s-pad, s*0.21,
	)

	stroke := math.Max(1.4, s*0.056)
	// Tapa superior del tacho
	drawCapsule(img, s*0.30, s*0.32, s*0.70, s*0.32, stroke*0.48, 255, 255, 255, 0.98)
	// Manija de la tapa
	drawCapsule(img, s*0.42, s*0.25, s*0.58, s*0.25, stroke*0.45, 255, 255, 255, 0.98)
	drawCapsule(img, s*0.42, s*0.25, s*0.42, s*0.32, stroke*0.42, 255, 255, 255, 0.98)
	drawCapsule(img, s*0.58, s*0.25, s*0.58, s*0.32, stroke*0.42, 255, 255, 255, 0.98)
	// Cuerpo trapezoidal limpio del tacho (contorno blanco)
	drawCapsule(img, s*0.35, s*0.37, s*0.39, s*0.74, stroke*0.48, 255, 255, 255, 0.98)
	drawCapsule(img, s*0.65, s*0.37, s*0.61, s*0.74, stroke*0.48, 255, 255, 255, 0.98)
	drawCapsule(img, s*0.39, s*0.74, s*0.61, s*0.74, stroke*0.48, 255, 255, 255, 0.98)

	return img
}

// drawCursorArrow dibuja la clásica flecha de puntero inclinada (punta en ox, oy).
func drawCursorArrow(img *image.NRGBA, ox, oy, scale float64, outline rgb, withOutline bool) {
	// Polígono de cursor en coordenadas normalizadas [0..1]
	pts := [][2]float64{
		{0.00, 0.00},
		{0.05, 0.86},
		{0.31, 0.65},
		{0.50, 0.98},
		{0.68, 0.89},
		{0.49, 0.56},
		{0.82, 0.52},
	}
	poly := make([][2]float64, len(pts))
	for i, p := range pts {
		poly[i] = [2]float64{ox + p[0]*scale, oy + p[1]*scale}
	}

	outW := math.Max(1.0, scale*0.105)
	bounds := img.Bounds()
	minX := int(math.Max(0, ox-outW-3))
	minY := int(math.Max(0, oy-outW-3))
	maxX := int(math.Min(float64(bounds.Max.X), ox+scale+outW+3))
	maxY := int(math.Min(float64(bounds.Max.Y), oy+scale+outW+3))

	for y := minY; y < maxY; y++ {
		for x := minX; x < maxX; x++ {
			fx := float64(x) + 0.5
			fy := float64(y) + 0.5
			d := sdPolygon(fx, fy, poly)
			if withOutline {
				aOut := clamp01(0.5 - (d - outW))
				if aOut > 0.01 {
					blendPixel(img, x, y, outline.r, outline.g, outline.b, aOut)
				}
			}
			aIn := clamp01(0.5 - d)
			if aIn > 0.01 {
				blendPixel(img, x, y, 255, 255, 255, aIn)
			}
		}
	}
}

func drawCapsule(img *image.NRGBA, ax, ay, bx, by, r, cr, cg, cb, alpha float64) {
	bounds := img.Bounds()
	minX := int(math.Max(0, math.Min(ax, bx)-r-2))
	minY := int(math.Max(0, math.Min(ay, by)-r-2))
	maxX := int(math.Min(float64(bounds.Max.X), math.Max(ax, bx)+r+2))
	maxY := int(math.Min(float64(bounds.Max.Y), math.Max(ay, by)+r+2))

	for y := minY; y < maxY; y++ {
		for x := minX; x < maxX; x++ {
			d := sdSegment(float64(x)+0.5, float64(y)+0.5, ax, ay, bx, by) - r
			cov := clamp01(0.5 - d)
			if cov > 0.01 {
				blendPixel(img, x, y, cr, cg, cb, cov*alpha)
			}
		}
	}
}

func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	h := 0.0
	if denom > 1e-9 {
		h = clamp01((pax*bax + pay*bay) / denom)
	}
	return math.Hypot(pax-bax*h, pay-bay*h)
}

func sdPolygon(px, py float64, poly [][2]float64) float64 {
	d := 1e9
	inside := false
	n := len(poly)
	for i := 0; i < n; i++ {
		a := poly[i]
		b := poly[(i+1)%n]
		sd := sdSegment(px, py, a[0], a[1], b[0], b[1])
		if sd < d {
			d = sd
		}
		if (a[1] > py) != (b[1] > py) && px < (b[0]-a[0])*(py-a[1])/(b[1]-a[1])+a[0] {
			inside = !inside
		}
	}
	if inside {
		return -d
	}
	return d
}

func sdRoundRect(px, py, l, t, r, b, rad float64) float64 {
	cx := (l + r) * 0.5
	cy := (t + b) * 0.5
	hx := (r-l)*0.5 - rad
	hy := (b-t)*0.5 - rad
	qx := math.Abs(px-cx) - hx
	qy := math.Abs(py-cy) - hy
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - rad
}

func blendPixel(img *image.NRGBA, x, y int, sr, sg, sb, sa float64) {
	sa = clamp01(sa)
	if sa <= 0 {
		return
	}
	dst := img.NRGBAAt(x, y)
	da := float64(dst.A) / 255.0
	outA := sa + da*(1-sa)
	if outA <= 1e-6 {
		return
	}
	outR := (sr*sa + float64(dst.R)*da*(1-sa)) / outA
	outG := (sg*sa + float64(dst.G)*da*(1-sa)) / outA
	outB := (sb*sa + float64(dst.B)*da*(1-sa)) / outA
	img.SetNRGBA(x, y, color.NRGBA{
		R: uint8(clamp255(outR)),
		G: uint8(clamp255(outG)),
		B: uint8(clamp255(outB)),
		A: uint8(clamp255(outA * 255)),
	})
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clamp255(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func lerpRGB(a, b rgb, t float64) (float64, float64, float64) {
	return a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t
}

func overRGB(br, bg, bb, fr, fg, fb, a float64) (float64, float64, float64) {
	a = clamp01(a)
	return br*(1-a) + fr*a, bg*(1-a) + fg*a, bb*(1-a) + fb*a
}

func buildICO(sizes []int, frames [][]byte) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(frames)))
	offset := uint32(6 + 16*len(frames))
	for i, sz := range sizes {
		dim := byte(sz)
		if sz >= 256 {
			dim = 0
		}
		buf.WriteByte(dim)
		buf.WriteByte(dim)
		buf.WriteByte(0)
		buf.WriteByte(0)
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(frames[i])))
		_ = binary.Write(&buf, binary.LittleEndian, offset)
		offset += uint32(len(frames[i]))
	}
	for _, f := range frames {
		buf.Write(f)
	}
	return buf.Bytes()
}

func buildGroupIconData(sizes []int, frames [][]byte) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(frames)))
	for i, sz := range sizes {
		dim := byte(sz)
		if sz >= 256 {
			dim = 0
		}
		buf.WriteByte(dim)
		buf.WriteByte(dim)
		buf.WriteByte(0)
		buf.WriteByte(0)
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(frames[i])))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(i+1))
	}
	return buf.Bytes()
}

type resLeaf struct {
	resType uint32
	resID   uint32
	langID  uint32
	data    []byte
}

func buildAMD64Syso(sizes []int, pngFrames [][]byte, manifest string) []byte {
	const langNeutral = 0x0409
	var leaves []resLeaf
	for i, f := range pngFrames {
		leaves = append(leaves, resLeaf{resType: 3, resID: uint32(i + 1), langID: langNeutral, data: f})
	}
	leaves = append(leaves, resLeaf{resType: 14, resID: 1, langID: langNeutral, data: buildGroupIconData(sizes, pngFrames)})
	leaves = append(leaves, resLeaf{resType: 24, resID: 1, langID: langNeutral, data: []byte(manifest)})

	type typeGroup struct {
		typ   uint32
		items []resLeaf
	}
	groups := []typeGroup{
		{typ: 3, items: leaves[:len(pngFrames)]},
		{typ: 14, items: leaves[len(pngFrames) : len(pngFrames)+1]},
		{typ: 24, items: leaves[len(pngFrames)+1:]},
	}

	const dirHdrSize = 16
	const dirEntSize = 8
	const dataEntSize = 16

	rootSize := dirHdrSize + dirEntSize*len(groups)
	typeDirOffsets := make([]uint32, len(groups))
	cursor := uint32(rootSize)
	for gi, g := range groups {
		typeDirOffsets[gi] = cursor
		cursor += uint32(dirHdrSize + dirEntSize*len(g.items))
	}
	langDirOffsets := make([]uint32, len(leaves))
	leafIdx := 0
	for _, g := range groups {
		for range g.items {
			langDirOffsets[leafIdx] = cursor
			cursor += uint32(dirHdrSize + dirEntSize)
			leafIdx++
		}
	}
	dataEntOffsets := make([]uint32, len(leaves))
	for i := range leaves {
		dataEntOffsets[i] = cursor
		cursor += dataEntSize
	}
	for cursor%8 != 0 {
		cursor++
	}
	payloadOffsets := make([]uint32, len(leaves))
	for i, lf := range leaves {
		payloadOffsets[i] = cursor
		cursor += uint32(len(lf.data))
		for cursor%4 != 0 {
			cursor++
		}
	}

	rsrc := make([]byte, cursor)
	writeDirHeader := func(off uint32, idCount uint16) {
		binary.LittleEndian.PutUint16(rsrc[off+14:off+16], idCount)
	}
	writeDirEntry := func(off, id, childOff uint32, isSubdir bool) {
		binary.LittleEndian.PutUint32(rsrc[off:off+4], id)
		v := childOff
		if isSubdir {
			v |= 0x80000000
		}
		binary.LittleEndian.PutUint32(rsrc[off+4:off+8], v)
	}

	writeDirHeader(0, uint16(len(groups)))
	for gi, g := range groups {
		writeDirEntry(uint32(dirHdrSize+gi*dirEntSize), g.typ, typeDirOffsets[gi], true)
	}

	type coffReloc struct {
		VirtualAddress   uint32
		SymbolTableIndex uint32
		Type             uint16
	}
	var relocs []coffReloc

	leafIdx = 0
	for gi, g := range groups {
		tOff := typeDirOffsets[gi]
		writeDirHeader(tOff, uint16(len(g.items)))
		for ii, lf := range g.items {
			writeDirEntry(tOff+uint32(dirHdrSize+ii*dirEntSize), lf.resID, langDirOffsets[leafIdx], true)

			lOff := langDirOffsets[leafIdx]
			writeDirHeader(lOff, 1)
			writeDirEntry(lOff+dirHdrSize, lf.langID, dataEntOffsets[leafIdx], false)

			dOff := dataEntOffsets[leafIdx]
			binary.LittleEndian.PutUint32(rsrc[dOff:dOff+4], payloadOffsets[leafIdx])
			binary.LittleEndian.PutUint32(rsrc[dOff+4:dOff+8], uint32(len(lf.data)))
			relocs = append(relocs, coffReloc{
				VirtualAddress:   dOff,
				SymbolTableIndex: 0,
				Type:             0x0003,
			})

			copy(rsrc[payloadOffsets[leafIdx]:], lf.data)
			leafIdx++
		}
	}

	const fileHdrSize = 20
	const secHdrSize = 40
	rawDataOff := uint32(fileHdrSize + secHdrSize)
	relocOff := rawDataOff + uint32(len(rsrc))
	symOff := relocOff + uint32(10*len(relocs))

	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint16(0x8664))
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	_ = binary.Write(&out, binary.LittleEndian, symOff)
	_ = binary.Write(&out, binary.LittleEndian, uint32(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	_ = binary.Write(&out, binary.LittleEndian, uint16(0x0004))

	var secName [8]byte
	copy(secName[:], ".rsrc")
	out.Write(secName[:])
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(rsrc)))
	_ = binary.Write(&out, binary.LittleEndian, rawDataOff)
	_ = binary.Write(&out, binary.LittleEndian, relocOff)
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(relocs)))
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x40000040))

	out.Write(rsrc)
	for _, rl := range relocs {
		_ = binary.Write(&out, binary.LittleEndian, rl.VirtualAddress)
		_ = binary.Write(&out, binary.LittleEndian, rl.SymbolTableIndex)
		_ = binary.Write(&out, binary.LittleEndian, rl.Type)
	}

	out.Write(secName[:])
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	_ = binary.Write(&out, binary.LittleEndian, int16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	out.WriteByte(3)
	out.WriteByte(0)
	_ = binary.Write(&out, binary.LittleEndian, uint32(4))

	return out.Bytes()
}

const winManifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity version="1.0.0.0" processorArchitecture="amd64" name="dev.click2site.desktop" type="win32"/>
  <description>Click2Site</description>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
    </application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2,System</dpiAwareness>
    </windowsSettings>
  </application>
</assembly>
`
