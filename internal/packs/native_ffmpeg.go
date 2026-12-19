package packs

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ffmpegTimeRe     = regexp.MustCompile(`^(?:\d+(?:\.\d{1,3})?|\d{1,2}:\d{2}(?::\d{2}(?:\.\d{1,3})?)?)$`)
	ffmpegDurationRe = regexp.MustCompile(`Duration:\s*(\d{2}):(\d{2}):(\d{2}(?:\.\d+)?)`)
)

// FFmpegStatus informa si existe un binario nativo ffmpeg utilizable en la PC.
type FFmpegStatus struct {
	Available bool   `json:"available"`
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
	Error     string `json:"error,omitempty"`
}

// FFmpegRequest describe una operación multimedia segura y enjaulada en RootDir.
type FFmpegRequest struct {
	RootDir     string `json:"root"`
	Operation   string `json:"operation"` // trim | extract-audio | gif | compress | convert
	InputRel    string `json:"inputRel"`
	OutputRel   string `json:"outputRel,omitempty"`
	StartTime   string `json:"startTime,omitempty"`
	Duration    string `json:"duration,omitempty"`
	EndTime     string `json:"endTime,omitempty"`
	Format      string `json:"format,omitempty"`
	AudioFormat string `json:"audioFormat,omitempty"`
	FPS         int    `json:"fps,omitempty"`
	Width       int    `json:"width,omitempty"`
	CRF         int    `json:"crf,omitempty"`
	Preset      string `json:"preset,omitempty"`
}

// FFmpegProgress representa un evento parseado del flujo -progress de ffmpeg.
type FFmpegProgress struct {
	OutTimeSec float64 `json:"outTimeSec"`
	Duration   float64 `json:"durationSec,omitempty"`
	Percent    float64 `json:"percent,omitempty"`
	Speed      string  `json:"speed,omitempty"`
	State      string  `json:"state,omitempty"` // continue | end
}

// FFmpegResult resume el resultado de una ejecución completada de ffmpeg.
type FFmpegResult struct {
	Operation   string           `json:"operation"`
	InputRel    string           `json:"inputRel"`
	OutputRel   string           `json:"outputRel"`
	OutputBytes int64            `json:"outputBytes"`
	DurationSec float64          `json:"durationSec,omitempty"`
	ElapsedMs   int64            `json:"elapsedMs"`
	Progress    []FFmpegProgress `json:"progress,omitempty"`
	Engine      string           `json:"engine"`
}

// DetectNativeFFmpeg detecta ffmpeg instalado localmente en PC (sin instalar ni descargar nada).
func DetectNativeFFmpeg(ctx context.Context) FFmpegStatus {
	if ctx == nil {
		ctx = context.Background()
	}
	bin := findNativeFFmpegBinary()
	if bin == "" {
		return FFmpegStatus{Available: false}
	}
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, bin, "-version")
	hideCmdWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return FFmpegStatus{
			Available: false,
			Path:      bin,
			Error:     fmt.Sprintf("ffmpeg encontrado pero no respondió -version: %v", err),
		}
	}
	firstLine := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	return FFmpegStatus{
		Available: true,
		Path:      bin,
		Version:   firstLine,
	}
}

func findNativeFFmpegBinary() string {
	if p, err := exec.LookPath("ffmpeg"); err == nil && p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		candidates := []string{
			`C:\ffmpeg\bin\ffmpeg.exe`,
		}
		if pf := os.Getenv("ProgramFiles"); pf != "" {
			candidates = append(candidates, filepath.Join(pf, "ffmpeg", "bin", "ffmpeg.exe"))
		}
		if lad := os.Getenv("LOCALAPPDATA"); lad != "" {
			candidates = append(candidates, filepath.Join(lad, "Microsoft", "WinGet", "Links", "ffmpeg.exe"))
		}
		for _, c := range candidates {
			if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
				return c
			}
		}
	}
	return ""
}

// BuildFFmpegArgs valida la solicitud dentro de la jaula RootDir, garantiza que
// nunca sobrescribe el archivo original ni uno existente y construye argumentos
// seguros de ffmpeg (sin shell ni inyección de flags).
func BuildFFmpegArgs(req FFmpegRequest) (args []string, absInput string, absOutput string, outRel string, err error) {
	root := strings.TrimSpace(req.RootDir)
	if root == "" {
		return nil, "", "", "", errors.New("packs: root es obligatorio para ffmpeg")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, "", "", "", fmt.Errorf("packs: resolviendo root: %w", err)
	}
	rootInfo, err := os.Stat(absRoot)
	if err != nil || !rootInfo.IsDir() {
		return nil, "", "", "", errors.New("packs: root no es una carpeta válida")
	}
	evalRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		evalRoot = absRoot
	}

	inClean, err := cleanPackRelPath(req.InputRel)
	if err != nil {
		return nil, "", "", "", fmt.Errorf("%w: inputRel inválido", ErrUnsafePath)
	}
	absInput = filepath.Join(absRoot, filepath.FromSlash(inClean))
	if !isWithinRoot(absRoot, absInput) {
		return nil, "", "", "", fmt.Errorf("%w: input fuera de root", ErrUnsafePath)
	}
	inInfo, err := os.Lstat(absInput)
	if err != nil {
		return nil, "", "", "", fmt.Errorf("packs: archivo de entrada no encontrado: %w", err)
	}
	if inInfo.Mode()&os.ModeSymlink != 0 || !inInfo.Mode().IsRegular() {
		return nil, "", "", "", fmt.Errorf("%w: la entrada debe ser un archivo regular (sin symlinks)", ErrUnsafePath)
	}
	evalInput, err := filepath.EvalSymlinks(absInput)
	if err != nil || !isWithinRoot(evalRoot, evalInput) {
		return nil, "", "", "", fmt.Errorf("%w: input escapa de root vía symlink", ErrUnsafePath)
	}

	op := strings.TrimSpace(strings.ToLower(req.Operation))
	var defaultExt string
	var opArgs []string

	switch op {
	case "trim":
		start := strings.TrimSpace(req.StartTime)
		dur := strings.TrimSpace(req.Duration)
		end := strings.TrimSpace(req.EndTime)
		if start == "" && dur == "" && end == "" {
			return nil, "", "", "", errors.New("packs: trim requiere startTime, duration o endTime")
		}
		if start != "" {
			if !ffmpegTimeRe.MatchString(start) {
				return nil, "", "", "", fmt.Errorf("packs: startTime inválido %q", start)
			}
			opArgs = append(opArgs, "-ss", start)
		}
		if dur != "" {
			if !ffmpegTimeRe.MatchString(dur) {
				return nil, "", "", "", fmt.Errorf("packs: duration inválido %q", dur)
			}
			opArgs = append(opArgs, "-t", dur)
		} else if end != "" {
			if !ffmpegTimeRe.MatchString(end) {
				return nil, "", "", "", fmt.Errorf("packs: endTime inválido %q", end)
			}
			opArgs = append(opArgs, "-to", end)
		}
		opArgs = append(opArgs, "-c", "copy")
		defaultExt = strings.TrimPrefix(strings.ToLower(filepath.Ext(inClean)), ".")
		if defaultExt == "" {
			defaultExt = "mp4"
		}

	case "extract-audio":
		afmt := strings.TrimSpace(strings.ToLower(req.AudioFormat))
		if afmt == "" {
			afmt = strings.TrimSpace(strings.ToLower(req.Format))
		}
		if afmt == "" {
			afmt = "mp3"
		}
		switch afmt {
		case "mp3":
			opArgs = []string{"-vn", "-c:a", "libmp3lame", "-q:a", "2"}
		case "wav":
			opArgs = []string{"-vn", "-c:a", "pcm_s16le"}
		case "ogg":
			opArgs = []string{"-vn", "-c:a", "libvorbis", "-q:a", "4"}
		case "aac", "m4a":
			opArgs = []string{"-vn", "-c:a", "aac", "-b:a", "192k"}
		case "flac":
			opArgs = []string{"-vn", "-c:a", "flac"}
		default:
			return nil, "", "", "", fmt.Errorf("packs: formato de audio no permitido %q", afmt)
		}
		defaultExt = afmt

	case "gif":
		fps := req.FPS
		if fps == 0 {
			fps = 12
		}
		if fps < 1 || fps > 30 {
			return nil, "", "", "", fmt.Errorf("packs: fps fuera de rango (1..30): %d", fps)
		}
		width := req.Width
		if width == 0 {
			width = 480
		}
		if width < 64 || width > 1920 {
			return nil, "", "", "", fmt.Errorf("packs: width fuera de rango (64..1920): %d", width)
		}
		if start := strings.TrimSpace(req.StartTime); start != "" {
			if !ffmpegTimeRe.MatchString(start) {
				return nil, "", "", "", fmt.Errorf("packs: startTime inválido %q", start)
			}
			opArgs = append(opArgs, "-ss", start)
		}
		if dur := strings.TrimSpace(req.Duration); dur != "" {
			if !ffmpegTimeRe.MatchString(dur) {
				return nil, "", "", "", fmt.Errorf("packs: duration inválido %q", dur)
			}
			opArgs = append(opArgs, "-t", dur)
		}
		vf := fmt.Sprintf("fps=%d,scale=%d:-1:flags=lanczos", fps, width)
		opArgs = append(opArgs, "-vf", vf, "-loop", "0")
		defaultExt = "gif"

	case "compress":
		crf := req.CRF
		if crf == 0 {
			crf = 28
		}
		if crf < 18 || crf > 40 {
			return nil, "", "", "", fmt.Errorf("packs: crf fuera de rango (18..40): %d", crf)
		}
		preset := strings.TrimSpace(strings.ToLower(req.Preset))
		if preset == "" {
			preset = "fast"
		}
		switch preset {
		case "ultrafast", "veryfast", "faster", "fast", "medium":
		default:
			return nil, "", "", "", fmt.Errorf("packs: preset inválido %q", preset)
		}
		opArgs = append(opArgs, "-c:v", "libx264", "-crf", strconv.Itoa(crf), "-preset", preset, "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart")
		if req.Width > 0 {
			if req.Width < 160 || req.Width > 3840 {
				return nil, "", "", "", fmt.Errorf("packs: width fuera de rango (160..3840): %d", req.Width)
			}
			opArgs = append(opArgs, "-vf", fmt.Sprintf("scale='min(%d,iw)':-2", req.Width))
		}
		defaultExt = "mp4"

	case "convert":
		fmtName := strings.TrimSpace(strings.ToLower(req.Format))
		switch fmtName {
		case "mp4":
			opArgs = []string{"-c:v", "libx264", "-preset", "fast", "-c:a", "aac", "-movflags", "+faststart"}
		case "webm":
			opArgs = []string{"-c:v", "libvpx-vp9", "-crf", "32", "-b:v", "0", "-c:a", "libopus"}
		case "mkv":
			opArgs = []string{"-c", "copy"}
		case "mp3":
			opArgs = []string{"-vn", "-c:a", "libmp3lame", "-q:a", "2"}
		case "wav":
			opArgs = []string{"-vn", "-c:a", "pcm_s16le"}
		case "ogg":
			opArgs = []string{"-vn", "-c:a", "libvorbis", "-q:a", "4"}
		case "m4a":
			opArgs = []string{"-vn", "-c:a", "aac", "-b:a", "192k"}
		case "gif":
			opArgs = []string{"-vf", "fps=12,scale=480:-1:flags=lanczos", "-loop", "0"}
		default:
			return nil, "", "", "", fmt.Errorf("packs: formato de conversión no permitido %q", fmtName)
		}
		defaultExt = fmtName

	default:
		return nil, "", "", "", fmt.Errorf("packs: operación ffmpeg no soportada %q", req.Operation)
	}

	// Resolver ruta de salida enjaulada y sin sobrescritura.
	if strings.TrimSpace(req.OutputRel) != "" {
		outRel, err = cleanPackRelPath(req.OutputRel)
		if err != nil {
			return nil, "", "", "", fmt.Errorf("%w: outputRel inválido", ErrUnsafePath)
		}
		absOutput = filepath.Join(absRoot, filepath.FromSlash(outRel))
		if !isWithinRoot(absRoot, absOutput) {
			return nil, "", "", "", fmt.Errorf("%w: output fuera de root", ErrUnsafePath)
		}
		if samePath(absInput, absOutput) {
			return nil, "", "", "", fmt.Errorf("%w: la salida no puede sobrescribir el archivo original", ErrOutputExists)
		}
		if _, statErr := os.Lstat(absOutput); statErr == nil {
			return nil, "", "", "", fmt.Errorf("%w: %s", ErrOutputExists, outRel)
		}
	} else {
		outRel, absOutput, err = nextSafeOutputPath(absRoot, inClean, op, defaultExt)
		if err != nil {
			return nil, "", "", "", err
		}
	}

	// Validar que el directorio padre existente de la salida tampoco escape vía symlink.
	if err := checkOutputParentWithinRoot(absRoot, evalRoot, absOutput); err != nil {
		return nil, "", "", "", err
	}

	// Construir argumentos seguros: -nostdin -n (jamás sobrescribir) -progress pipe:1
	// Las opciones -ss antes de -i en trim/gif aceleran búsqueda, o después de -i; mantener -i explícito.
	args = make([]string, 0, len(opArgs)+10)
	args = append(args, "-nostdin", "-hide_banner", "-n", "-i", absInput)
	args = append(args, opArgs...)
	args = append(args, "-progress", "pipe:1", "-nostats", absOutput)
	return args, absInput, absOutput, outRel, nil
}

// RunNativeFFmpeg valida la solicitud enjaulada y ejecuta la operación usando el
// ffmpeg nativo detectado, con soporte de cancelación por contexto, ocultamiento
// de ventana en Windows, parseo de progreso en vivo y limpieza segura si falla.
func RunNativeFFmpeg(ctx context.Context, req FFmpegRequest, onProgress func(FFmpegProgress)) (FFmpegResult, error) {
	if _, _, _, _, err := BuildFFmpegArgs(req); err != nil {
		return FFmpegResult{}, err
	}
	status := DetectNativeFFmpeg(ctx)
	if !status.Available || status.Path == "" {
		return FFmpegResult{}, ErrFFmpegUnavailable
	}
	return runFFmpegWithBinary(ctx, status.Path, req, onProgress)
}

func runFFmpegWithBinary(ctx context.Context, binPath string, req FFmpegRequest, onProgress func(FFmpegProgress)) (FFmpegResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	args, _, absOutput, outRel, err := BuildFFmpegArgs(req)
	if err != nil {
		return FFmpegResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(absOutput), 0o755); err != nil {
		return FFmpegResult{}, err
	}

	start := time.Now()
	cmd := exec.CommandContext(ctx, binPath, args...)
	hideCmdWindow(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return FFmpegResult{}, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return FFmpegResult{}, err
	}
	if err := cmd.Start(); err != nil {
		return FFmpegResult{}, fmt.Errorf("packs: iniciando ffmpeg: %w", err)
	}

	var (
		mu          sync.Mutex
		totalDurSec float64
		stderrTail  bytes.Buffer
		events      []FFmpegProgress
		wg          sync.WaitGroup
	)

	wg.Add(2)
	// Leer stderr para detectar duración total y conservar diagnóstico si falla.
	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(stderr)
		sc.Buffer(make([]byte, 4096), 256*1024)
		for sc.Scan() {
			line := sc.Text()
			if d, ok := ParseFFmpegDuration(line); ok {
				mu.Lock()
				if totalDurSec == 0 {
					totalDurSec = d
				}
				mu.Unlock()
			}
			mu.Lock()
			if stderrTail.Len() < 8192 {
				stderrTail.WriteString(line)
				stderrTail.WriteByte('\n')
			}
			mu.Unlock()
		}
	}()

	// Leer stdout (-progress pipe:1) para emitir eventos de progreso.
	go func() {
		defer wg.Done()
		var cur FFmpegProgress
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 4096), 128*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			completed := ParseFFmpegProgressLine(line, &cur)
			if completed {
				mu.Lock()
				dur := totalDurSec
				mu.Unlock()
				if dur > 0 {
					cur.Duration = dur
					pct := (cur.OutTimeSec / dur) * 100
					if pct < 0 {
						pct = 0
					}
					if pct > 100 {
						pct = 100
					}
					cur.Percent = pct
				}
				ev := cur
				mu.Lock()
				if len(events) < 200 {
					events = append(events, ev)
				}
				mu.Unlock()
				if onProgress != nil {
					onProgress(ev)
				}
				cur = FFmpegProgress{}
			}
		}
	}()

	wg.Wait()
	waitErr := cmd.Wait()
	if waitErr != nil {
		// Si falló o se canceló, eliminar salida parcial (nunca dejar basura ni tocar original).
		_ = os.Remove(absOutput)
		if ctx.Err() != nil {
			return FFmpegResult{}, fmt.Errorf("packs: ffmpeg cancelado: %w", ctx.Err())
		}
		return FFmpegResult{}, fmt.Errorf("packs: ffmpeg falló (%v): %s", waitErr, strings.TrimSpace(stderrTail.String()))
	}

	fi, err := os.Stat(absOutput)
	if err != nil {
		return FFmpegResult{}, fmt.Errorf("packs: salida ffmpeg no encontrada: %w", err)
	}
	return FFmpegResult{
		Operation:   strings.ToLower(strings.TrimSpace(req.Operation)),
		InputRel:    req.InputRel,
		OutputRel:   outRel,
		OutputBytes: fi.Size(),
		DurationSec: totalDurSec,
		ElapsedMs:   time.Since(start).Milliseconds(),
		Progress:    events,
		Engine:      "native-ffmpeg",
	}, nil
}

// ParseFFmpegDuration extrae la duración total en segundos de una línea de stderr de ffmpeg.
func ParseFFmpegDuration(line string) (float64, bool) {
	m := ffmpegDurationRe.FindStringSubmatch(line)
	if len(m) != 4 {
		return 0, false
	}
	hh, err1 := strconv.ParseFloat(m[1], 64)
	mm, err2 := strconv.ParseFloat(m[2], 64)
	ss, err3 := strconv.ParseFloat(m[3], 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false
	}
	return hh*3600 + mm*60 + ss, true
}

// ParseFFmpegProgressLine parsea una línea `key=value` de `-progress pipe:1`.
// Devuelve true cuando llega `progress=continue` o `progress=end`, indicando bloque completo.
func ParseFFmpegProgressLine(line string, cur *FFmpegProgress) bool {
	k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
	if !ok {
		return false
	}
	k = strings.TrimSpace(k)
	v = strings.TrimSpace(v)
	switch k {
	case "out_time_us", "out_time_ms":
		if n, err := strconv.ParseFloat(v, 64); err == nil && n >= 0 {
			// Nota histórica de ffmpeg: out_time_ms también se emite en microsegundos.
			cur.OutTimeSec = n / 1_000_000.0
		}
	case "out_time":
		if sec, ok := parseHMS(v); ok {
			cur.OutTimeSec = sec
		}
	case "speed":
		cur.Speed = v
	case "progress":
		cur.State = v
		return true
	}
	return false
}

// ParseFFmpegProgressStream parsea un flujo completo de líneas `-progress pipe:1`.
func ParseFFmpegProgressStream(r io.Reader, totalDurationSec float64) []FFmpegProgress {
	var out []FFmpegProgress
	var cur FFmpegProgress
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		if ParseFFmpegProgressLine(sc.Text(), &cur) {
			if totalDurationSec > 0 {
				cur.Duration = totalDurationSec
				pct := (cur.OutTimeSec / totalDurationSec) * 100
				if pct < 0 {
					pct = 0
				}
				if pct > 100 {
					pct = 100
				}
				cur.Percent = pct
			}
			out = append(out, cur)
			cur = FFmpegProgress{}
		}
	}
	return out
}

func parseHMS(s string) (float64, bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 3 {
		return 0, false
	}
	h, e1 := strconv.ParseFloat(parts[0], 64)
	m, e2 := strconv.ParseFloat(parts[1], 64)
	sec, e3 := strconv.ParseFloat(parts[2], 64)
	if e1 != nil || e2 != nil || e3 != nil {
		return 0, false
	}
	return h*3600 + m*60 + sec, true
}

func nextSafeOutputPath(absRoot, inClean, op, ext string) (string, string, error) {
	dir := filepath.ToSlash(filepath.Dir(filepath.FromSlash(inClean)))
	base := filepath.Base(filepath.FromSlash(inClean))
	oldExt := filepath.Ext(base)
	stem := strings.TrimSuffix(base, oldExt)
	if stem == "" {
		stem = "media"
	}
	suffix := strings.ReplaceAll(op, "-", "_")
	ext = strings.TrimPrefix(strings.ToLower(ext), ".")

	for i := 0; i < 1000; i++ {
		var name string
		if i == 0 {
			name = fmt.Sprintf("%s.%s.%s", stem, suffix, ext)
		} else {
			name = fmt.Sprintf("%s.%s-%d.%s", stem, suffix, i, ext)
		}
		rel := name
		if dir != "." && dir != "" {
			rel = dir + "/" + name
		}
		abs := filepath.Join(absRoot, filepath.FromSlash(rel))
		if !isWithinRoot(absRoot, abs) {
			return "", "", fmt.Errorf("%w: salida generada fuera de root", ErrUnsafePath)
		}
		if _, err := os.Lstat(abs); os.IsNotExist(err) {
			return rel, abs, nil
		}
	}
	return "", "", errors.New("packs: no se pudo encontrar un nombre libre para el archivo de salida")
}

func checkOutputParentWithinRoot(absRoot, evalRoot, absOutput string) error {
	dir := filepath.Dir(absOutput)
	for {
		if fi, err := os.Lstat(dir); err == nil {
			if fi.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("%w: directorio destino es symlink", ErrUnsafePath)
			}
			evalDir, err := filepath.EvalSymlinks(dir)
			if err != nil {
				return fmt.Errorf("%w: resolviendo destino: %v", ErrUnsafePath, err)
			}
			if evalDir != evalRoot && !isWithinRoot(evalRoot, evalDir) {
				return fmt.Errorf("%w: destino escapa de root vía symlink", ErrUnsafePath)
			}
			return nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return fmt.Errorf("%w: directorio destino inválido", ErrUnsafePath)
		}
		dir = parent
	}
}

func samePath(a, b string) bool {
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}
