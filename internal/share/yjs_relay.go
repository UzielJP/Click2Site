package share

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultYjsMaxUpdateBytes limita el tamaño de cada actualización CRDT opaca (1 MiB).
	DefaultYjsMaxUpdateBytes = 1 << 20
	// DefaultYjsMaxDocBytes limita la memoria acumulada por documento CRDT (16 MiB).
	DefaultYjsMaxDocBytes = 16 << 20
	// DefaultYjsMaxUpdates limita la cantidad de actualizaciones retenidas por documento.
	DefaultYjsMaxUpdates = 4096
	// DefaultYjsMaxDocs limita la cantidad de documentos simultáneos por relay.
	DefaultYjsMaxDocs = 64
	// DefaultYjsPollTimeout es el tiempo máximo de espera del long-poll de Yjs.
	DefaultYjsPollTimeout = 25 * time.Second
)

var (
	// ErrInvalidYjsDoc indica que el identificador de documento no cumple el formato seguro.
	ErrInvalidYjsDoc = errors.New("yjs: identificador de documento inválido")
	// ErrYjsUpdateTooLarge indica que la actualización supera el tope permitido.
	ErrYjsUpdateTooLarge = errors.New("yjs: la actualización supera el tamaño máximo permitido")
	// ErrYjsDocQuota indica que el documento alcanzó el cupo máximo de bytes o entradas.
	ErrYjsDocQuota = errors.New("yjs: cupo máximo del documento alcanzado")
	// ErrYjsRelayClosed indica que el relay fue cerrado.
	ErrYjsRelayClosed = errors.New("yjs: el relay está cerrado")

	yjsDocIDRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)
)

// YjsRelayOptions configura el relay binario opaco de actualizaciones Yjs en Go stdlib.
type YjsRelayOptions struct {
	MaxUpdateBytes int64
	MaxDocBytes    int64
	MaxUpdates     int
	MaxDocs        int
	LogDir         string        // opcional: carpeta para registro append-only .yjslog
	PollTimeout    time.Duration // 0 => 25s
}

// YjsUpdate representa una actualización binaria opaca con secuencia monotónica.
// Go nunca interpreta el contenido interno de Yjs: los navegadores fusionan el CRDT.
type YjsUpdate struct {
	Seq       uint64 `json:"seq"`
	Data      string `json:"data"` // base64 estándar de los bytes opacos
	Size      int    `json:"size"`
	Author    string `json:"author,omitempty"`
	CreatedAt string `json:"createdAt"`
	raw       []byte
}

// YjsUpdatesResponse es la respuesta JSON de GET /yjs/updates.
type YjsUpdatesResponse struct {
	Doc     string      `json:"doc"`
	LastSeq uint64      `json:"lastSeq"`
	Updates []YjsUpdate `json:"updates"`
}

// YjsDocSummary resume un documento activo en el relay.
type YjsDocSummary struct {
	Doc        string `json:"doc"`
	LastSeq    uint64 `json:"lastSeq"`
	Count      int    `json:"count"`
	TotalBytes int64  `json:"totalBytes"`
	UpdatedAt  string `json:"updatedAt"`
}

type yjsDoc struct {
	id         string
	lastSeq    uint64
	totalBytes int64
	updatedAt  string
	updates    []YjsUpdate
	notifyCh   chan struct{}
}

// YjsRelay almacena y retransmite actualizaciones binarias opacas de Yjs
// usando únicamente la biblioteca estándar de Go (cero dependencias externas).
type YjsRelay struct {
	maxUpdateBytes int64
	maxDocBytes    int64
	maxUpdates     int
	maxDocs        int
	logDir         string
	pollTimeout    time.Duration

	mu     sync.Mutex
	closed bool
	docs   map[string]*yjsDoc
}

// NewYjsRelay crea un relay CRDT opaco en memoria con registro append-only opcional.
func NewYjsRelay(opts YjsRelayOptions) (*YjsRelay, error) {
	if opts.MaxUpdateBytes <= 0 {
		opts.MaxUpdateBytes = DefaultYjsMaxUpdateBytes
	}
	if opts.MaxDocBytes <= 0 {
		opts.MaxDocBytes = DefaultYjsMaxDocBytes
	}
	if opts.MaxUpdates <= 0 {
		opts.MaxUpdates = DefaultYjsMaxUpdates
	}
	if opts.MaxDocs <= 0 {
		opts.MaxDocs = DefaultYjsMaxDocs
	}
	if opts.PollTimeout <= 0 {
		opts.PollTimeout = DefaultYjsPollTimeout
	}
	r := &YjsRelay{
		maxUpdateBytes: opts.MaxUpdateBytes,
		maxDocBytes:    opts.MaxDocBytes,
		maxUpdates:     opts.MaxUpdates,
		maxDocs:        opts.MaxDocs,
		logDir:         strings.TrimSpace(opts.LogDir),
		pollTimeout:    opts.PollTimeout,
		docs:           make(map[string]*yjsDoc),
	}
	if r.logDir != "" {
		if err := r.loadFromLogDir(); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// ValidateYjsDocID verifica que el identificador de documento sea seguro.
func ValidateYjsDocID(docID string) (string, error) {
	id := strings.TrimSpace(docID)
	if id == "" || strings.Contains(id, "..") || !yjsDocIDRe.MatchString(id) {
		return "", ErrInvalidYjsDoc
	}
	return id, nil
}

// Close cierra el relay y despierta a todos los clientes en long-poll.
func (r *YjsRelay) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.closed = true
	for _, doc := range r.docs {
		close(doc.notifyCh)
		doc.notifyCh = make(chan struct{})
	}
}

// Append registra una actualización binaria opaca y despierta a los suscriptores.
func (r *YjsRelay) Append(docID string, raw []byte, author string) (YjsUpdate, error) {
	cleanID, err := ValidateYjsDocID(docID)
	if err != nil {
		return YjsUpdate{}, err
	}
	if len(raw) == 0 {
		return YjsUpdate{}, errors.New("yjs: actualización vacía")
	}
	if int64(len(raw)) > r.maxUpdateBytes {
		return YjsUpdate{}, ErrYjsUpdateTooLarge
	}

	buf := make([]byte, len(raw))
	copy(buf, raw)
	author = strings.TrimSpace(author)
	if len([]rune(author)) > 48 {
		author = string([]rune(author)[:48])
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return YjsUpdate{}, ErrYjsRelayClosed
	}
	doc, ok := r.docs[cleanID]
	if !ok {
		if len(r.docs) >= r.maxDocs {
			return YjsUpdate{}, ErrYjsDocQuota
		}
		doc = &yjsDoc{
			id:       cleanID,
			notifyCh: make(chan struct{}),
		}
		r.docs[cleanID] = doc
	}
	if len(doc.updates) >= r.maxUpdates || doc.totalBytes+int64(len(buf)) > r.maxDocBytes {
		return YjsUpdate{}, ErrYjsDocQuota
	}

	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	nextSeq := doc.lastSeq + 1
	if r.logDir != "" {
		if err := r.appendLogFrame(cleanID, nextSeq, buf); err != nil {
			return YjsUpdate{}, err
		}
	}

	upd := YjsUpdate{
		Seq:       nextSeq,
		Data:      base64.StdEncoding.EncodeToString(buf),
		Size:      len(buf),
		Author:    author,
		CreatedAt: nowStr,
		raw:       buf,
	}
	doc.lastSeq = nextSeq
	doc.totalBytes += int64(len(buf))
	doc.updatedAt = nowStr
	doc.updates = append(doc.updates, upd)
	close(doc.notifyCh)
	doc.notifyCh = make(chan struct{})
	return upd, nil
}

// UpdatesSince devuelve inmediatamente actualizaciones posteriores a since o espera
// en long-polling hasta timeout/cancelación.
func (r *YjsRelay) UpdatesSince(ctx context.Context, docID string, since uint64, timeout time.Duration) (YjsUpdatesResponse, error) {
	cleanID, err := ValidateYjsDocID(docID)
	if err != nil {
		return YjsUpdatesResponse{}, err
	}
	if timeout <= 0 || timeout > 30*time.Second {
		timeout = r.pollTimeout
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return YjsUpdatesResponse{}, ErrYjsRelayClosed
	}
	doc, ok := r.docs[cleanID]
	if !ok {
		if len(r.docs) >= r.maxDocs {
			r.mu.Unlock()
			return YjsUpdatesResponse{}, ErrYjsDocQuota
		}
		doc = &yjsDoc{
			id:       cleanID,
			notifyCh: make(chan struct{}),
		}
		r.docs[cleanID] = doc
	}
	if doc.lastSeq > since {
		resp := r.collectSinceLocked(doc, since)
		r.mu.Unlock()
		return resp, nil
	}
	ch := doc.notifyCh
	r.mu.Unlock()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ch:
	case <-timer.C:
	case <-ctx.Done():
		return YjsUpdatesResponse{Doc: cleanID, LastSeq: since, Updates: []YjsUpdate{}}, ctx.Err()
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return YjsUpdatesResponse{}, ErrYjsRelayClosed
	}
	return r.collectSinceLocked(doc, since), nil
}

func (r *YjsRelay) collectSinceLocked(doc *yjsDoc, since uint64) YjsUpdatesResponse {
	resp := YjsUpdatesResponse{
		Doc:     doc.id,
		LastSeq: doc.lastSeq,
		Updates: []YjsUpdate{},
	}
	for _, u := range doc.updates {
		if u.Seq > since {
			resp.Updates = append(resp.Updates, u)
		}
	}
	return resp
}

// ListDocs resume los documentos activos en el relay.
func (r *YjsRelay) ListDocs() []YjsDocSummary {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]YjsDocSummary, 0, len(r.docs))
	for _, doc := range r.docs {
		if doc.lastSeq == 0 {
			continue
		}
		out = append(out, YjsDocSummary{
			Doc:        doc.id,
			LastSeq:    doc.lastSeq,
			Count:      len(doc.updates),
			TotalBytes: doc.totalBytes,
			UpdatedAt:  doc.updatedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Doc < out[j].Doc })
	return out
}

// HandleUpdate procesa POST /yjs/update?doc=<id> aceptando bytes opacos crudos o JSON base64.
func (r *YjsRelay) HandleUpdate(w http.ResponseWriter, req *http.Request, author string) {
	if req.Method != http.MethodPost {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	docID := req.URL.Query().Get("doc")
	ct := strings.ToLower(strings.TrimSpace(req.Header.Get("Content-Type")))

	// Límite de cuerpo considerando sobrecarga base64 cuando llega como JSON.
	bodyLimit := r.maxUpdateBytes + 1024
	if strings.Contains(ct, "application/json") {
		bodyLimit = (r.maxUpdateBytes*4)/3 + 4096
	}
	req.Body = http.MaxBytesReader(w, req.Body, bodyLimit)
	rawBody, err := io.ReadAll(req.Body)
	if err != nil {
		http.Error(w, ErrYjsUpdateTooLarge.Error(), http.StatusRequestEntityTooLarge)
		return
	}

	var payload []byte
	if strings.Contains(ct, "application/json") {
		var body struct {
			Doc    string `json:"doc"`
			Data   string `json:"data"`
			Update string `json:"update"`
		}
		if err := json.Unmarshal(rawBody, &body); err != nil {
			http.Error(w, "JSON de actualización Yjs inválido", http.StatusBadRequest)
			return
		}
		if docID == "" {
			docID = body.Doc
		}
		b64 := strings.TrimSpace(body.Data)
		if b64 == "" {
			b64 = strings.TrimSpace(body.Update)
		}
		decoded, decErr := base64.StdEncoding.DecodeString(b64)
		if decErr != nil {
			decoded, decErr = base64.RawStdEncoding.DecodeString(b64)
		}
		if decErr != nil {
			http.Error(w, "base64 de actualización Yjs inválido", http.StatusBadRequest)
			return
		}
		payload = decoded
	} else {
		payload = rawBody
	}

	upd, err := r.Append(docID, payload, author)
	if err != nil {
		switch {
		case errors.Is(err, ErrYjsUpdateTooLarge), errors.Is(err, ErrYjsDocQuota):
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		case errors.Is(err, ErrYjsRelayClosed):
			http.Error(w, err.Error(), http.StatusGone)
		default:
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
		return
	}
	writeShareJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"doc":       docID,
		"seq":       upd.Seq,
		"size":      upd.Size,
		"createdAt": upd.CreatedAt,
	})
}

// HandleUpdates procesa GET /yjs/updates?doc=<id>&since=<seq> con long-polling.
func (r *YjsRelay) HandleUpdates(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}
	docID := req.URL.Query().Get("doc")
	since, _ := strconv.ParseUint(req.URL.Query().Get("since"), 10, 64)
	timeout := r.pollTimeout
	if tms, err := strconv.Atoi(req.URL.Query().Get("timeoutMs")); err == nil && tms > 0 {
		if tms < 50 {
			tms = 50
		}
		if tms > 30000 {
			tms = 30000
		}
		timeout = time.Duration(tms) * time.Millisecond
	}

	resp, err := r.UpdatesSince(req.Context(), docID, since, timeout)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		switch {
		case errors.Is(err, ErrYjsRelayClosed):
			http.Error(w, err.Error(), http.StatusGone)
		case errors.Is(err, ErrYjsDocQuota):
			http.Error(w, err.Error(), http.StatusTooManyRequests)
		default:
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
		return
	}

	wantBinary := strings.EqualFold(req.URL.Query().Get("format"), "binary") ||
		strings.Contains(strings.ToLower(req.Header.Get("Accept")), "application/octet-stream")
	if wantBinary {
		var buf bytes.Buffer
		var hdr [12]byte
		for _, u := range resp.Updates {
			raw := u.raw
			if len(raw) == 0 && u.Data != "" {
				raw, _ = base64.StdEncoding.DecodeString(u.Data)
			}
			binary.BigEndian.PutUint64(hdr[0:8], u.Seq)
			binary.BigEndian.PutUint32(hdr[8:12], uint32(len(raw)))
			buf.Write(hdr[:])
			buf.Write(raw)
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Yjs-Last-Seq", strconv.FormatUint(resp.LastSeq, 10))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
		return
	}

	writeShareJSON(w, http.StatusOK, resp)
}

func (r *YjsRelay) appendLogFrame(docID string, seq uint64, raw []byte) error {
	if err := os.MkdirAll(r.logDir, 0o700); err != nil {
		return err
	}
	logPath := filepath.Join(r.logDir, docID+".yjslog")
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	var hdr [12]byte
	binary.BigEndian.PutUint64(hdr[0:8], seq)
	binary.BigEndian.PutUint32(hdr[8:12], uint32(len(raw)))
	if _, err := f.Write(hdr[:]); err != nil {
		return err
	}
	if _, err := f.Write(raw); err != nil {
		return err
	}
	return nil
}

func (r *YjsRelay) loadFromLogDir() error {
	entries, err := os.ReadDir(r.logDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yjslog") {
			continue
		}
		docID := strings.TrimSuffix(e.Name(), ".yjslog")
		if _, verr := ValidateYjsDocID(docID); verr != nil {
			continue
		}
		if len(r.docs) >= r.maxDocs {
			break
		}
		raw, rerr := os.ReadFile(filepath.Join(r.logDir, e.Name()))
		if rerr != nil {
			continue
		}
		doc := &yjsDoc{id: docID, notifyCh: make(chan struct{})}
		pos := 0
		for pos+12 <= len(raw) {
			seq := binary.BigEndian.Uint64(raw[pos : pos+8])
			sz := int(binary.BigEndian.Uint32(raw[pos+8 : pos+12]))
			pos += 12
			if sz <= 0 || int64(sz) > r.maxUpdateBytes || pos+sz > len(raw) {
				break
			}
			if len(doc.updates) >= r.maxUpdates || doc.totalBytes+int64(sz) > r.maxDocBytes {
				break
			}
			chunk := make([]byte, sz)
			copy(chunk, raw[pos:pos+sz])
			pos += sz
			if seq <= doc.lastSeq {
				seq = doc.lastSeq + 1
			}
			doc.lastSeq = seq
			doc.totalBytes += int64(sz)
			doc.updates = append(doc.updates, YjsUpdate{
				Seq:  seq,
				Data: base64.StdEncoding.EncodeToString(chunk),
				Size: sz,
				raw:  chunk,
			})
		}
		if doc.lastSeq > 0 {
			doc.updatedAt = time.Now().UTC().Format(time.RFC3339)
			r.docs[docID] = doc
		}
	}
	return nil
}

// DecodeYjsBinaryFrames decodifica el formato binario [uint64 seq][uint32 len][bytes] (helper/tests).
func DecodeYjsBinaryFrames(data []byte) ([]YjsUpdate, error) {
	var out []YjsUpdate
	pos := 0
	for pos < len(data) {
		if pos+12 > len(data) {
			return nil, fmt.Errorf("yjs: cabecera truncada en byte %d", pos)
		}
		seq := binary.BigEndian.Uint64(data[pos : pos+8])
		sz := int(binary.BigEndian.Uint32(data[pos+8 : pos+12]))
		pos += 12
		if pos+sz > len(data) {
			return nil, fmt.Errorf("yjs: frame truncado para seq %d", seq)
		}
		buf := make([]byte, sz)
		copy(buf, data[pos:pos+sz])
		pos += sz
		out = append(out, YjsUpdate{
			Seq:  seq,
			Data: base64.StdEncoding.EncodeToString(buf),
			Size: sz,
			raw:  buf,
		})
	}
	return out, nil
}
