// Package share implementa salas de compartición local/túnel con puertos
// separados en 127.0.0.1, tokens aleatorios hasheados, roles Ver/Editar,
// generador QR propio (SVG/PNG), seguimiento al presentador vía long polling
// (sin SSE), subidas por partes, control de conflictos e historial (H3 y H4).
package share

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
)

// QRMatrix representa un código QR ISO/IEC 18004 (ECC nivel L, versiones 1..10).
type QRMatrix struct {
	Version int
	Size    int
	Modules [][]bool
}

type qrVersionSpec struct {
	version  int
	size     int
	ecPerBlk int
	g1Blocks int
	g1Data   int
	g2Blocks int
	g2Data   int
	align    []int
}

var qrVersionsL = []qrVersionSpec{
	{1, 21, 7, 1, 19, 0, 0, nil},
	{2, 25, 10, 1, 34, 0, 0, []int{6, 18}},
	{3, 29, 15, 1, 55, 0, 0, []int{6, 22}},
	{4, 33, 20, 1, 80, 0, 0, []int{6, 26}},
	{5, 37, 26, 1, 108, 0, 0, []int{6, 30}},
	{6, 41, 18, 2, 68, 0, 0, []int{6, 34}},
	{7, 45, 20, 2, 78, 0, 0, []int{6, 22, 38}},
	{8, 49, 24, 2, 97, 0, 0, []int{6, 24, 42}},
	{9, 53, 30, 2, 116, 0, 0, []int{6, 26, 46}},
	{10, 57, 18, 2, 68, 2, 69, []int{6, 28, 50}},
}

// EncodeQR codifica un texto/URL (hasta 271 bytes) en un código QR estándar
// usando únicamente la biblioteca estándar de Go (H3-02, H8-02).
func EncodeQR(text string) (*QRMatrix, error) {
	raw := []byte(text)
	if len(raw) == 0 {
		return nil, errors.New("qr: texto vacío")
	}

	var spec *qrVersionSpec
	for i := range qrVersionsL {
		v := &qrVersionsL[i]
		totalData := v.g1Blocks*v.g1Data + v.g2Blocks*v.g2Data
		ccBits := 8
		if v.version >= 10 {
			ccBits = 16
		}
		// 4 bits modo byte + ccBits longitud + 8*len(raw) bits datos
		neededBytes := (4 + ccBits + len(raw)*8 + 7) / 8
		if neededBytes <= totalData {
			spec = v
			break
		}
	}
	if spec == nil {
		return nil, fmt.Errorf("qr: texto demasiado largo (%d bytes, máximo 271)", len(raw))
	}

	totalData := spec.g1Blocks*spec.g1Data + spec.g2Blocks*spec.g2Data
	dataCodewords := encodeByteData(raw, spec.version, totalData)
	finalCodewords := interleaveWithECC(dataCodewords, spec)

	size := spec.size
	grid := make([][]bool, size)
	isFunc := make([][]bool, size)
	for y := 0; y < size; y++ {
		grid[y] = make([]bool, size)
		isFunc[y] = make([]bool, size)
	}

	drawFunctionPatterns(grid, isFunc, spec)
	placeDataBits(grid, isFunc, finalCodewords)

	// Evaluar las 8 máscaras y elegir la de menor penalización.
	bestMask := 0
	bestScore := 1 << 30
	var bestGrid [][]bool
	for mask := 0; mask < 8; mask++ {
		cand := cloneGrid(grid)
		applyMask(cand, isFunc, mask)
		drawFormatBits(cand, mask)
		if spec.version >= 7 {
			drawVersionBits(cand, spec.version)
		}
		sc := penaltyScore(cand)
		if sc < bestScore {
			bestScore = sc
			bestMask = mask
			bestGrid = cand
		}
	}
	_ = bestMask
	return &QRMatrix{Version: spec.version, Size: size, Modules: bestGrid}, nil
}

// SVG renderiza el QR como SVG nítido con margen silencioso de 4 módulos.
func (q *QRMatrix) SVG(scale int) string {
	if scale <= 0 {
		scale = 6
	}
	quiet := 4
	total := (q.Size + quiet*2) * scale
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" shape-rendering="crispEdges">`, total, total, total, total)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#ffffff"/>`, total, total)
	b.WriteString(`<path fill="#0b1f33" d="`)
	for y := 0; y < q.Size; y++ {
		for x := 0; x < q.Size; x++ {
			if q.Modules[y][x] {
				px := (x + quiet) * scale
				py := (y + quiet) * scale
				fmt.Fprintf(&b, "M%d %dh%dv%dh-%dz", px, py, scale, scale, scale)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}

// PNG renderiza el QR como imagen PNG descargable con margen silencioso de 4 módulos.
func (q *QRMatrix) PNG(scale int) ([]byte, error) {
	if scale <= 0 {
		scale = 8
	}
	quiet := 4
	dim := (q.Size + quiet*2) * scale
	img := image.NewRGBA(image.Rect(0, 0, dim, dim))
	bg := color.RGBA{255, 255, 255, 255}
	fg := color.RGBA{11, 31, 51, 255}
	for y := 0; y < dim; y++ {
		for x := 0; x < dim; x++ {
			img.SetRGBA(x, y, bg)
		}
	}
	for y := 0; y < q.Size; y++ {
		for x := 0; x < q.Size; x++ {
			if !q.Modules[y][x] {
				continue
			}
			px := (x + quiet) * scale
			py := (y + quiet) * scale
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetRGBA(px+dx, py+dy, fg)
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func encodeByteData(raw []byte, version, totalData int) []byte {
	var bits []bool
	pushBits := func(val, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, (val&(1<<i)) != 0)
		}
	}
	pushBits(0x4, 4) // modo Byte
	ccBits := 8
	if version >= 10 {
		ccBits = 16
	}
	pushBits(len(raw), ccBits)
	for _, b := range raw {
		pushBits(int(b), 8)
	}
	// Terminador hasta 4 ceros sin pasar capacidad.
	capBits := totalData * 8
	for i := 0; i < 4 && len(bits) < capBits; i++ {
		bits = append(bits, false)
	}
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	out := make([]byte, 0, totalData)
	for i := 0; i < len(bits); i += 8 {
		var b byte
		for j := 0; j < 8; j++ {
			b <<= 1
			if bits[i+j] {
				b |= 1
			}
		}
		out = append(out, b)
	}
	pads := [2]byte{0xEC, 0x11}
	for i := 0; len(out) < totalData; i++ {
		out = append(out, pads[i%2])
	}
	return out
}

func interleaveWithECC(data []byte, spec *qrVersionSpec) []byte {
	gen := rsGeneratorPoly(spec.ecPerBlk)
	totalBlocks := spec.g1Blocks + spec.g2Blocks
	dataBlocks := make([][]byte, 0, totalBlocks)
	eccBlocks := make([][]byte, 0, totalBlocks)

	pos := 0
	for i := 0; i < spec.g1Blocks; i++ {
		blk := data[pos : pos+spec.g1Data]
		pos += spec.g1Data
		dataBlocks = append(dataBlocks, blk)
		eccBlocks = append(eccBlocks, rsRemainder(blk, gen))
	}
	for i := 0; i < spec.g2Blocks; i++ {
		blk := data[pos : pos+spec.g2Data]
		pos += spec.g2Data
		dataBlocks = append(dataBlocks, blk)
		eccBlocks = append(eccBlocks, rsRemainder(blk, gen))
	}

	maxDataLen := spec.g1Data
	if spec.g2Data > maxDataLen {
		maxDataLen = spec.g2Data
	}
	var out []byte
	for i := 0; i < maxDataLen; i++ {
		for _, blk := range dataBlocks {
			if i < len(blk) {
				out = append(out, blk[i])
			}
		}
	}
	for i := 0; i < spec.ecPerBlk; i++ {
		for _, ecc := range eccBlocks {
			out = append(out, ecc[i])
		}
	}
	return out
}

func gfMul(x, y byte) byte {
	var r byte
	for i := 7; i >= 0; i-- {
		hi := r & 0x80
		r <<= 1
		if hi != 0 {
			r ^= 0x1D // x^8 + x^4 + x^3 + x^2 + 1 (0x11D)
		}
		if (y & (1 << i)) != 0 {
			r ^= x
		}
	}
	return r
}

func rsGeneratorPoly(degree int) []byte {
	res := make([]byte, degree)
	res[degree-1] = 1
	var root byte = 1
	for i := 0; i < degree; i++ {
		for j := 0; j < degree; j++ {
			res[j] = gfMul(res[j], root)
			if j+1 < degree {
				res[j] ^= res[j+1]
			}
		}
		root = gfMul(root, 0x02)
	}
	return res
}

func rsRemainder(data, gen []byte) []byte {
	rem := make([]byte, len(gen))
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[len(rem)-1] = 0
		for i, coef := range gen {
			rem[i] ^= gfMul(coef, factor)
		}
	}
	return rem
}

func drawFunctionPatterns(grid, isFunc [][]bool, spec *qrVersionSpec) {
	size := spec.size
	set := func(x, y int, dark bool) {
		if x >= 0 && y >= 0 && x < size && y < size {
			grid[y][x] = dark
			isFunc[y][x] = true
		}
	}

	// Timing patterns
	for i := 0; i < size; i++ {
		set(6, i, i%2 == 0)
		set(i, 6, i%2 == 0)
	}

	// Finder patterns + separators
	drawFinder := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				dist := absInt(dx)
				if ady := absInt(dy); ady > dist {
					dist = ady
				}
				set(cx+dx, cy+dy, dist != 2 && dist != 4)
			}
		}
	}
	drawFinder(3, 3)
	drawFinder(size-4, 3)
	drawFinder(3, size-4)

	// Alignment patterns
	for _, cy := range spec.align {
		for _, cx := range spec.align {
			if (cx == 6 && cy == 6) || (cx == 6 && cy == size-7) || (cx == size-7 && cy == 6) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					dist := absInt(dx)
					if ady := absInt(dy); ady > dist {
						dist = ady
					}
					set(cx+dx, cy+dy, dist != 1)
				}
			}
		}
	}

	// Reservar bits de formato (y módulo oscuro fijo)
	for i := 0; i <= 8; i++ {
		if i != 6 {
			set(8, i, false)
			set(i, 8, false)
		}
	}
	for i := 0; i < 8; i++ {
		set(size-1-i, 8, false)
	}
	for i := 0; i < 7; i++ {
		set(8, size-1-i, false)
	}
	set(8, size-8, true)

	// Reservar bits de versión (V7..V10)
	if spec.version >= 7 {
		for i := 0; i < 6; i++ {
			for j := 0; j < 3; j++ {
				set(size-11+j, i, false)
				set(i, size-11+j, false)
			}
		}
	}
}

func placeDataBits(grid, isFunc [][]bool, codewords []byte) {
	size := len(grid)
	bitIdx := 0
	totalBits := len(codewords) * 8
	upward := true
	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := 0; vert < size; vert++ {
			y := vert
			if upward {
				y = size - 1 - vert
			}
			for j := 0; j < 2; j++ {
				x := right - j
				if !isFunc[y][x] {
					dark := false
					if bitIdx < totalBits {
						dark = ((codewords[bitIdx>>3] >> (7 - (bitIdx & 7))) & 1) != 0
					}
					grid[y][x] = dark
					bitIdx++
				}
			}
		}
		upward = !upward
	}
}

func applyMask(grid, isFunc [][]bool, mask int) {
	size := len(grid)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if isFunc[y][x] {
				continue
			}
			var invert bool
			switch mask {
			case 0:
				invert = (x+y)%2 == 0
			case 1:
				invert = y%2 == 0
			case 2:
				invert = x%3 == 0
			case 3:
				invert = (x+y)%3 == 0
			case 4:
				invert = (y/2+x/3)%2 == 0
			case 5:
				invert = (x*y)%2+(x*y)%3 == 0
			case 6:
				invert = ((x*y)%2+(x*y)%3)%2 == 0
			case 7:
				invert = ((x+y)%2+(x*y)%3)%2 == 0
			}
			if invert {
				grid[y][x] = !grid[y][x]
			}
		}
	}
}

func qrFormatBitsL(mask int) int {
	// ECC Level L = 01 (bits 4..3), mask = bits 2..0
	data := (1 << 3) | (mask & 7)
	rem := data
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	return ((data << 10) | rem) ^ 0x5412
}

func qrVersionBits(version int) int {
	rem := version
	for i := 0; i < 12; i++ {
		rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
	}
	return (version << 12) | rem
}

func drawFormatBits(grid [][]bool, mask int) {
	size := len(grid)
	bits := qrFormatBitsL(mask)
	bit := func(i int) bool { return ((bits >> i) & 1) != 0 }

	// Copia 1 (arriba-izquierda)
	for i := 0; i <= 5; i++ {
		grid[i][8] = bit(i)
	}
	grid[7][8] = bit(6)
	grid[8][8] = bit(7)
	grid[8][7] = bit(8)
	for i := 9; i < 15; i++ {
		grid[8][14-i] = bit(i)
	}

	// Copia 2 (derecha y abajo-izquierda)
	for i := 0; i < 8; i++ {
		grid[8][size-1-i] = bit(i)
	}
	for i := 8; i < 15; i++ {
		grid[size-15+i][8] = bit(i)
	}
	grid[size-8][8] = true
}

func drawVersionBits(grid [][]bool, version int) {
	size := len(grid)
	bits := qrVersionBits(version)
	for i := 0; i < 18; i++ {
		dark := ((bits >> i) & 1) != 0
		a := size - 11 + i%3
		b := i / 3
		grid[b][a] = dark
		grid[a][b] = dark
	}
}

func penaltyScore(grid [][]bool) int {
	size := len(grid)
	score := 0
	// Regla 1: rachas horizontales y verticales >= 5
	for y := 0; y < size; y++ {
		run := 1
		for x := 1; x < size; x++ {
			if grid[y][x] == grid[y][x-1] {
				run++
				if run == 5 {
					score += 3
				} else if run > 5 {
					score++
				}
			} else {
				run = 1
			}
		}
	}
	for x := 0; x < size; x++ {
		run := 1
		for y := 1; y < size; y++ {
			if grid[y][x] == grid[y-1][x] {
				run++
				if run == 5 {
					score += 3
				} else if run > 5 {
					score++
				}
			} else {
				run = 1
			}
		}
	}
	// Regla 2: bloques 2x2 del mismo color
	for y := 0; y < size-1; y++ {
		for x := 0; x < size-1; x++ {
			c := grid[y][x]
			if c == grid[y][x+1] && c == grid[y+1][x] && c == grid[y+1][x+1] {
				score += 3
			}
		}
	}
	return score
}

func cloneGrid(src [][]bool) [][]bool {
	out := make([][]bool, len(src))
	for y := range src {
		out[y] = append([]bool(nil), src[y]...)
	}
	return out
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
