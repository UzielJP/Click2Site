package provider

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const providerUserAgent = "Suiso/1.0"

func defaultHTTPClient() *http.Client {
	return &http.Client{Timeout: 120 * time.Second}
}

func mapHTTPError(providerName string, status int, body []byte) error {
	msg := extractAPIErrorMessage(body)
	if msg == "" {
		msg = fmt.Sprintf("HTTP %d", status)
	}
	code := ErrCodeAPI
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		code = ErrCodeAuthInvalid
	case http.StatusTooManyRequests, http.StatusPaymentRequired:
		code = ErrCodeRateLimited
		if status == http.StatusPaymentRequired && !strings.Contains(strings.ToLower(msg), "cuota") {
			msg = "límite del plan gratuito alcanzado (" + msg + ")"
		}
	case http.StatusNotFound:
		code = ErrCodeNotFound
	case http.StatusConflict:
		code = ErrCodeSiteConflict
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		code = ErrCodeFileRejected
	}
	return &ProviderError{
		Provider:   providerName,
		Code:       code,
		StatusCode: status,
		Message:    msg,
	}
}

func extractAPIErrorMessage(body []byte) string {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return ""
	}
	var obj map[string]any
	if json.Unmarshal(body, &obj) == nil {
		if m, ok := obj["message"].(string); ok && m != "" {
			return m
		}
		if e, ok := obj["error"].(map[string]any); ok {
			if m, ok := e["message"].(string); ok && m != "" {
				return m
			}
		}
		if e, ok := obj["error"].(string); ok && e != "" {
			return e
		}
		if errs, ok := obj["errors"].([]any); ok && len(errs) > 0 {
			if first, ok := errs[0].(map[string]any); ok {
				if m, ok := first["message"].(string); ok && m != "" {
					return m
				}
			}
		}
	}
	if len(trimmed) > 220 {
		return trimmed[:220] + "…"
	}
	return trimmed
}

func doJSONRequest(ctx context.Context, hc *http.Client, providerName, method, rawURL, token string, reqBody, respOut any) error {
	var body io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return &ProviderError{Provider: providerName, Code: ErrCodeNetwork, Message: err.Error(), Cause: err}
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", providerUserAgent)

	if hc == nil {
		hc = defaultHTTPClient()
	}
	resp, err := hc.Do(req)
	if err != nil {
		return &ProviderError{Provider: providerName, Code: ErrCodeNetwork, Message: "error de red al contactar al proveedor", Cause: err}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return &ProviderError{Provider: providerName, Code: ErrCodeNetwork, Message: err.Error(), Cause: err}
	}
	if resp.StatusCode >= 300 {
		return mapHTTPError(providerName, resp.StatusCode, data)
	}
	if respOut != nil && len(data) > 0 {
		if err := json.Unmarshal(data, respOut); err != nil {
			return &ProviderError{Provider: providerName, Code: ErrCodeAPI, Message: "respuesta JSON inesperada del proveedor", Cause: err}
		}
	}
	return nil
}

func sha1File(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha1.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}
