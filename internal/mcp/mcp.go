package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
)

// Server implementa el servidor MCP sobre stdio (JSON-RPC 2.0).
type Server struct {
	in  *bufio.Reader
	out *json.Encoder
	log *log.Logger

	// Callbacks opcionales para inyección en tests o desde la CLI.
	PublishFunc  func(args PublishSiteParams) (any, error)
	StatusFunc   func() (any, error)
	StopFunc     func(args StopSiteParams) (any, error)
	PreviewFunc  func(args PreviewSiteParams) (any, error)
	RollbackFunc func(args RollbackSiteParams) (any, error)
	UpdateFunc   func(args UpdateSiteParams) (any, error)
}

// New crea una nueva instancia del servidor MCP leyendo de in, escribiendo
// respuestas JSON-RPC en out y registrando diagnósticos en errLog.
func New(in io.Reader, out io.Writer, errLog io.Writer) *Server {
	if errLog == nil {
		errLog = io.Discard
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	return &Server{
		in:  bufio.NewReader(in),
		out: enc,
		log: log.New(errLog, "[click2site-mcp] ", log.LstdFlags),
	}
}

// Run ejecuta el bucle principal de lectura y despacho de mensajes JSON-RPC
// hasta que se cierre stdin o se cancele el contexto.
func (s *Server) Run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		line, err := s.in.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			s.handleLine(ctx, bytes.TrimSpace(line))
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func (s *Server) handleLine(ctx context.Context, raw []byte) {
	var req Request
	if err := json.Unmarshal(raw, &req); err != nil {
		s.log.Printf("error de parseo JSON-RPC: %v", err)
		_ = s.out.Encode(Response{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error: &RPCError{
				Code:    ErrCodeParseError,
				Message: "Parse error: JSON malformado",
			},
		})
		return
	}

	if req.JSONRPC != "2.0" || req.Method == "" {
		id := req.ID
		if len(id) == 0 {
			id = json.RawMessage("null")
		}
		_ = s.out.Encode(Response{
			JSONRPC: "2.0",
			ID:      id,
			Error: &RPCError{
				Code:    ErrCodeInvalidRequest,
				Message: "Invalid Request",
			},
		})
		return
	}

	// Las notificaciones (sin id) no llevan respuesta en stdout.
	if len(req.ID) == 0 {
		s.log.Printf("notificación recibida: %s", req.Method)
		return
	}

	resp := s.dispatch(ctx, req)
	if err := s.out.Encode(resp); err != nil {
		s.log.Printf("error escribiendo respuesta: %v", err)
	}
}

func (s *Server) dispatch(ctx context.Context, req Request) Response {
	switch req.Method {
	case "initialize":
		return Response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "click2site",
					"version": "1.0.0",
				},
			},
		}

	case "ping":
		return Response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{},
		}

	case "tools/list":
		return Response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": toolDefinitions(),
			},
		}

	case "tools/call":
		var params CallToolParams
		if len(req.Params) == 0 {
			return Response{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error: &RPCError{
					Code:    ErrCodeInvalidParams,
					Message: "faltan parámetros en tools/call",
				},
			}
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || params.Name == "" {
			return Response{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error: &RPCError{
					Code:    ErrCodeInvalidParams,
					Message: "parámetros inválidos en tools/call",
				},
			}
		}
		res, rpcErr := s.callTool(ctx, params)
		if rpcErr != nil {
			return Response{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   rpcErr,
			}
		}
		return Response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  res,
		}

	default:
		return Response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &RPCError{
				Code:    ErrCodeMethodNotFound,
				Message: "Method not found: " + req.Method,
			},
		}
	}
}
