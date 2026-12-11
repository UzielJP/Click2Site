package cloudflare

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const DefaultAPIBaseURL = "https://api.cloudflare.com/client/v4"

// Client interactúa con la API pública de Cloudflare usando un API Token con
// permisos mínimos (nunca Global API Key) para CS-6 y DN-4.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

// NewClient crea un cliente apuntando a la API oficial de Cloudflare.
func NewClient() *Client {
	return &Client{
		BaseURL:    DefaultAPIBaseURL,
		HTTPClient: &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *Client) baseURL() string {
	if strings.TrimSpace(c.BaseURL) == "" {
		return DefaultAPIBaseURL
	}
	return strings.TrimRight(c.BaseURL, "/")
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient == nil {
		return &http.Client{Timeout: 15 * time.Second}
	}
	return c.HTTPClient
}

type cfEnvelope struct {
	Success bool            `json:"success"`
	Errors  []cfAPIError    `json:"errors"`
	Result  json.RawMessage `json:"result"`
}

type cfAPIError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (c *Client) doJSON(ctx context.Context, apiToken, method, path string, body any, out any) error {
	if LooksLikeGlobalAPIKey(apiToken) {
		return errors.New("se rechazó el token porque tiene formato de Global API Key; usá un API Token acotado con permisos mínimos")
	}
	if strings.TrimSpace(apiToken) == "" {
		return errors.New("falta el API Token de Cloudflare")
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL()+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiToken))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("cloudflare api: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return fmt.Errorf("cloudflare api: error leyendo respuesta: %w", err)
	}
	var env cfEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("cloudflare api: respuesta inesperada (HTTP %d)", resp.StatusCode)
	}
	if !env.Success || resp.StatusCode >= 400 {
		if len(env.Errors) > 0 {
			return fmt.Errorf("cloudflare api (%d): %s", env.Errors[0].Code, env.Errors[0].Message)
		}
		return fmt.Errorf("cloudflare api: error HTTP %d", resp.StatusCode)
	}
	if out != nil && len(env.Result) > 0 {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return fmt.Errorf("cloudflare api: decodificando resultado: %w", err)
		}
	}
	return nil
}

// APITokenVerification resume la verificación de un API Token acotado.
type APITokenVerification struct {
	Valid   bool   `json:"valid"`
	TokenID string `json:"tokenId,omitempty"`
	Status  string `json:"status,omitempty"`
}

// VerifyAPIToken verifica el API Token con `/user/tokens/verify` antes de guardarlo.
func (c *Client) VerifyAPIToken(ctx context.Context, apiToken string) (APITokenVerification, error) {
	if LooksLikeGlobalAPIKey(apiToken) {
		return APITokenVerification{}, errors.New("lo que pegaste tiene formato de Global API Key; creá un API Token acotado con permisos mínimos (Cloudflare Tunnel:Edit y Zone DNS:Edit)")
	}
	var res struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := c.doJSON(ctx, apiToken, http.MethodGet, "/user/tokens/verify", nil, &res); err != nil {
		return APITokenVerification{}, err
	}
	if strings.ToLower(res.Status) != "active" {
		return APITokenVerification{Valid: false, TokenID: res.ID, Status: res.Status},
			fmt.Errorf("el API Token de Cloudflare no está activo (estado: %s)", res.Status)
	}
	return APITokenVerification{Valid: true, TokenID: res.ID, Status: res.Status}, nil
}

// TunnelCreateRequest especifica el túnel y la ruta DNS a crear por API (CS-6).
type TunnelCreateRequest struct {
	AccountID  string `json:"accountId"`
	ZoneID     string `json:"zoneId"`
	TunnelName string `json:"tunnelName"`
	Hostname   string `json:"hostname"`
	Port       int    `json:"port"`
}

// CreationPlan detalla cada recurso que se creará antes de pedir confirmación.
type CreationPlan struct {
	RequiresConfirmation bool         `json:"requiresConfirmation"`
	TunnelName           string       `json:"tunnelName"`
	Mapping              PanelMapping `json:"mapping"`
	RequiredPermissions  []string     `json:"requiredPermissions"`
	Actions              []string     `json:"actions"`
}

// PlanTunnelCreation construye el resumen de recursos a crear sin ejecutar nada.
func PlanTunnelCreation(req TunnelCreateRequest) (CreationPlan, error) {
	if strings.TrimSpace(req.AccountID) == "" {
		return CreationPlan{}, errors.New("falta accountId de Cloudflare")
	}
	if strings.TrimSpace(req.ZoneID) == "" {
		return CreationPlan{}, errors.New("falta zoneId de Cloudflare")
	}
	if strings.TrimSpace(req.TunnelName) == "" {
		return CreationPlan{}, errors.New("falta el nombre del túnel")
	}
	mapping, err := BuildPanelMapping(req.Hostname, req.Port)
	if err != nil {
		return CreationPlan{}, err
	}
	return CreationPlan{
		RequiresConfirmation: true,
		TunnelName:           strings.TrimSpace(req.TunnelName),
		Mapping:              mapping,
		RequiredPermissions: []string{
			"Account > Cloudflare Tunnel: Edit",
			"Zone > DNS: Edit (solo en la zona seleccionada)",
		},
		Actions: []string{
			fmt.Sprintf("Crear túnel %q en la cuenta %s", strings.TrimSpace(req.TunnelName), req.AccountID),
			fmt.Sprintf("Configurar ruta de ingreso %s -> %s", mapping.Hostname, mapping.ServiceURL),
			fmt.Sprintf("Crear registro DNS CNAME %s -> <tunnel-id>.cfargotunnel.com (proxied) en la zona %s", mapping.Hostname, req.ZoneID),
		},
	}, nil
}

// CreatedResources registra todo lo creado en Cloudflare para poder mostrarlo y
// borrarlo si falla a mitad de camino (CS-6).
type CreatedResources struct {
	AccountID   string `json:"accountId,omitempty"`
	ZoneID      string `json:"zoneId,omitempty"`
	TunnelID    string `json:"tunnelId,omitempty"`
	TunnelName  string `json:"tunnelName,omitempty"`
	RouteSet    bool   `json:"routeSet,omitempty"`
	DNSRecordID string `json:"dnsRecordId,omitempty"`
	Hostname    string `json:"hostname,omitempty"`
}

// TunnelCreateResult contiene el resultado exitoso (el token nunca se serializa
// en logs; el llamador lo guarda inmediatamente en el almacén CS-1).
type TunnelCreateResult struct {
	Resources   CreatedResources `json:"resources"`
	Mapping     PanelMapping     `json:"mapping"`
	TunnelToken string           `json:"-"`
}

// CreateTunnelWithRoute ejecuta los 3 pasos de creación de túnel, ruta y CNAME.
// Si falla a mitad, devuelve el error junto con los recursos ya creados para
// que el usuario pueda verlos y limpiarlos explícitamente.
func (c *Client) CreateTunnelWithRoute(ctx context.Context, apiToken string, req TunnelCreateRequest) (TunnelCreateResult, error) {
	plan, err := PlanTunnelCreation(req)
	if err != nil {
		return TunnelCreateResult{}, err
	}
	if _, err := c.VerifyAPIToken(ctx, apiToken); err != nil {
		return TunnelCreateResult{}, err
	}

	res := TunnelCreateResult{
		Mapping: plan.Mapping,
		Resources: CreatedResources{
			AccountID:  req.AccountID,
			ZoneID:     req.ZoneID,
			TunnelName: plan.TunnelName,
			Hostname:   plan.Mapping.Hostname,
		},
	}

	secretBuf := make([]byte, 32)
	if _, err := rand.Read(secretBuf); err != nil {
		return res, err
	}
	tunnelSecret := base64.StdEncoding.EncodeToString(secretBuf)

	// Paso 1: crear el túnel.
	var createdTun struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}
	createPath := fmt.Sprintf("/accounts/%s/cfd_tunnel", req.AccountID)
	err = c.doJSON(ctx, apiToken, http.MethodPost, createPath, map[string]any{
		"name":          plan.TunnelName,
		"tunnel_secret": tunnelSecret,
		"config_src":    "cloudflare",
	}, &createdTun)
	if err != nil {
		return res, fmt.Errorf("paso 1 (crear túnel): %w", err)
	}
	res.Resources.TunnelID = createdTun.ID

	// Construir o tomar el token del túnel.
	if createdTun.Token != "" {
		res.TunnelToken = createdTun.Token
	} else {
		tokJSON, _ := json.Marshal(map[string]string{
			"a": req.AccountID,
			"t": createdTun.ID,
			"s": tunnelSecret,
		})
		res.TunnelToken = base64.StdEncoding.EncodeToString(tokJSON)
	}

	// Paso 2: configurar la ruta de ingreso.
	cfgPath := fmt.Sprintf("/accounts/%s/cfd_tunnel/%s/configurations", req.AccountID, createdTun.ID)
	err = c.doJSON(ctx, apiToken, http.MethodPut, cfgPath, map[string]any{
		"config": map[string]any{
			"ingress": []map[string]any{
				{
					"hostname": plan.Mapping.Hostname,
					"service":  plan.Mapping.ServiceURL,
				},
				{
					"service": "http_status:404",
				},
			},
		},
	}, nil)
	if err != nil {
		return res, fmt.Errorf("paso 2 (configurar ruta de ingreso): %w", err)
	}
	res.Resources.RouteSet = true

	// Paso 3: crear registro CNAME hacia <tunnelId>.cfargotunnel.com.
	var dnsRes struct {
		ID string `json:"id"`
	}
	dnsPath := fmt.Sprintf("/zones/%s/dns_records", req.ZoneID)
	err = c.doJSON(ctx, apiToken, http.MethodPost, dnsPath, map[string]any{
		"type":    "CNAME",
		"name":    plan.Mapping.Hostname,
		"content": createdTun.ID + ".cfargotunnel.com",
		"proxied": true,
	}, &dnsRes)
	if err != nil {
		return res, fmt.Errorf("paso 3 (crear registro DNS CNAME): %w", err)
	}
	res.Resources.DNSRecordID = dnsRes.ID
	return res, nil
}

// CleanupResult resume qué recursos parciales se borraron en Cloudflare.
type CleanupResult struct {
	DeletedDNSRecord bool     `json:"deletedDnsRecord"`
	DeletedTunnel    bool     `json:"deletedTunnel"`
	Errors           []string `json:"errors,omitempty"`
}

// CleanupResources elimina los recursos creados parcialmente en Cloudflare (CS-6).
func (c *Client) CleanupResources(ctx context.Context, apiToken string, created CreatedResources) CleanupResult {
	var out CleanupResult
	if created.ZoneID != "" && created.DNSRecordID != "" {
		path := fmt.Sprintf("/zones/%s/dns_records/%s", created.ZoneID, created.DNSRecordID)
		if err := c.doJSON(ctx, apiToken, http.MethodDelete, path, nil, nil); err != nil {
			out.Errors = append(out.Errors, "DNS: "+err.Error())
		} else {
			out.DeletedDNSRecord = true
		}
	}
	if created.AccountID != "" && created.TunnelID != "" {
		path := fmt.Sprintf("/accounts/%s/cfd_tunnel/%s", created.AccountID, created.TunnelID)
		if err := c.doJSON(ctx, apiToken, http.MethodDelete, path, nil, nil); err != nil {
			out.Errors = append(out.Errors, "Túnel: "+err.Error())
		} else {
			out.DeletedTunnel = true
		}
	}
	return out
}

// DNSRecordRequest representa un registro DNS a crear en Cloudflare (DN-4).
type DNSRecordRequest struct {
	ZoneID  string `json:"zoneId"`
	Type    string `json:"type"` // A, AAAA o CNAME
	Name    string `json:"name"`
	Content string `json:"content"`
	Proxied bool   `json:"proxied"`
	TTL     int    `json:"ttl,omitempty"`
}

// DNSRecordCreated guarda el identificador del registro para permitir deshacerlo.
type DNSRecordCreated struct {
	ID      string `json:"id"`
	ZoneID  string `json:"zoneId"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Proxied bool   `json:"proxied"`
}

// CreateDNSRecord crea un registro DNS en Cloudflare usando un token acotado (DN-4).
func (c *Client) CreateDNSRecord(ctx context.Context, apiToken string, req DNSRecordRequest) (DNSRecordCreated, error) {
	recType := strings.ToUpper(strings.TrimSpace(req.Type))
	switch recType {
	case "A", "AAAA", "CNAME":
	default:
		return DNSRecordCreated{}, fmt.Errorf("tipo de registro DNS inválido %q (usá A, AAAA o CNAME)", req.Type)
	}
	if strings.TrimSpace(req.ZoneID) == "" || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Content) == "" {
		return DNSRecordCreated{}, errors.New("zoneId, name y content son obligatorios")
	}
	ttl := req.TTL
	if ttl <= 0 {
		ttl = 1 // automático en Cloudflare
	}
	var created struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Name    string `json:"name"`
		Content string `json:"content"`
		Proxied bool   `json:"proxied"`
	}
	path := fmt.Sprintf("/zones/%s/dns_records", req.ZoneID)
	err := c.doJSON(ctx, apiToken, http.MethodPost, path, map[string]any{
		"type":    recType,
		"name":    strings.TrimSpace(req.Name),
		"content": strings.TrimSpace(req.Content),
		"proxied": req.Proxied,
		"ttl":     ttl,
	}, &created)
	if err != nil {
		return DNSRecordCreated{}, err
	}
	return DNSRecordCreated{
		ID:      created.ID,
		ZoneID:  req.ZoneID,
		Type:    created.Type,
		Name:    created.Name,
		Content: created.Content,
		Proxied: created.Proxied,
	}, nil
}

// DeleteDNSRecord elimina un registro DNS creado previamente (deshacer en DN-4).
func (c *Client) DeleteDNSRecord(ctx context.Context, apiToken, zoneID, recordID string) error {
	if strings.TrimSpace(zoneID) == "" || strings.TrimSpace(recordID) == "" {
		return errors.New("zoneId y recordId son obligatorios")
	}
	path := fmt.Sprintf("/zones/%s/dns_records/%s", zoneID, recordID)
	return c.doJSON(ctx, apiToken, http.MethodDelete, path, nil, nil)
}
