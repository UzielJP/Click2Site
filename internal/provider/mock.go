package provider

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"click2site/internal/release"
)

// MockProvider es una implementación simulada en memoria para pruebas del
// contrato EX-3 (HE-0), verificando escáner, resumen R11, fallos parciales y rollback.
type MockProvider struct {
	mu              sync.Mutex
	ValidToken      string
	FailOnFile      string // si coincide, falla a mitad de subida sin cambiar el sitio activo
	RateLimitOnce   bool
	Sites           map[string]SiteInfo
	Deploys         map[string][]DeployRecord
	ActiveDeployID  map[string]string
	DeployedContent map[string]map[string][]byte // deployID -> path -> bytes
	nextID          int
}

func NewMockProvider(validToken string) *MockProvider {
	return &MockProvider{
		ValidToken:      validToken,
		Sites:           make(map[string]SiteInfo),
		Deploys:         make(map[string][]DeployRecord),
		ActiveDeployID:  make(map[string]string),
		DeployedContent: make(map[string]map[string][]byte),
	}
}

func (m *MockProvider) Name() string        { return "mock" }
func (m *MockProvider) DisplayName() string { return "Proveedor Simulado" }

func (m *MockProvider) Guide() ConnectionGuide {
	return ConnectionGuide{
		Provider:         "mock",
		DisplayName:      "Proveedor Simulado",
		TokenURL:         "https://mock.example.invalid/tokens",
		RevokeURL:        "https://mock.example.invalid/tokens",
		Steps:            []string{"Usá el token de prueba configurado en MockProvider."},
		ScopeWarning:     "Token simulado solo para pruebas unitarias.",
		FreeTierNotice:   "Entorno simulado sin red.",
		ThirdPartyNotice: ThirdPartyNotice("Proveedor Simulado"),
		SecretKeyName:    SecretName("mock"),
	}
}

func (m *MockProvider) Capabilities() Capabilities {
	return Capabilities{
		Mode:                   "mock",
		DisplayName:            "Proveedor Simulado",
		Kind:                   "static-hosting",
		PasswordProtection:     PasswordPaidPlanOnly,
		PasswordProtectionNote: "Simulado: no disponible en plan gratuito.",
		SupportsRollback:       true,
		PreservesURLOnUpdate:   true,
		ThirdPartyHosted:       true,
	}
}

func (m *MockProvider) ValidateTokenFormat(token string) error {
	if len(strings.TrimSpace(token)) < 8 {
		return &ProviderError{Provider: "mock", Code: ErrCodeInvalidToken, Message: "el token es demasiado corto"}
	}
	return nil
}

func (m *MockProvider) ValidateCredential(_ context.Context, token string) (*CredentialInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if token != m.ValidToken {
		return nil, &ProviderError{Provider: "mock", Code: ErrCodeAuthInvalid, StatusCode: 401, Message: "credencial rechazada"}
	}
	return &CredentialInfo{Provider: "mock", AccountID: "acct-mock", AccountName: "Tester", Verified: true}, nil
}

func (m *MockProvider) EnsureSite(_ context.Context, token string, req SiteRequest) (*SiteInfo, error) {
	if err := ValidateSiteName("mock", req.Name); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if token != m.ValidToken {
		return nil, &ProviderError{Provider: "mock", Code: ErrCodeAuthInvalid, StatusCode: 401, Message: "credencial rechazada"}
	}
	if existing, ok := m.Sites[req.Name]; ok {
		return &existing, nil
	}
	s := SiteInfo{
		ID:   "site-" + req.Name,
		Name: req.Name,
		URL:  "https://" + req.Name + ".mock.example.invalid",
	}
	m.Sites[req.Name] = s
	return &s, nil
}

func (m *MockProvider) Deploy(_ context.Context, token string, site SiteInfo, releaseDir string, manifest []release.FileEntry) (*DeployResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if token != m.ValidToken {
		return nil, &ProviderError{Provider: "mock", Code: ErrCodeAuthInvalid, StatusCode: 401, Message: "credencial rechazada"}
	}
	if m.RateLimitOnce {
		m.RateLimitOnce = false
		return nil, &ProviderError{Provider: "mock", Code: ErrCodeRateLimited, StatusCode: 429, Message: "límite de uso alcanzado"}
	}
	staged := make(map[string][]byte, len(manifest))
	for _, f := range manifest {
		if m.FailOnFile != "" && f.Path == m.FailOnFile {
			// Fallo a medias: el sitio publicado anterior NO cambia.
			return nil, &ProviderError{Provider: "mock", Code: ErrCodeFileRejected, StatusCode: 422, Message: "archivo rechazado: " + f.Path}
		}
		raw, err := os.ReadFile(filepath.Join(releaseDir, filepath.FromSlash(f.Path)))
		if err != nil {
			return nil, err
		}
		staged[f.Path] = raw
	}
	m.nextID++
	depID := fmt.Sprintf("dep-%03d", m.nextID)
	m.DeployedContent[depID] = staged
	prev := m.Deploys[site.ID]
	for i := range prev {
		prev[i].Active = false
	}
	rec := DeployRecord{
		ID:        depID,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		State:     "ready",
		URL:       site.URL,
		Active:    true,
	}
	m.Deploys[site.ID] = append([]DeployRecord{rec}, prev...)
	m.ActiveDeployID[site.ID] = depID
	return &DeployResult{
		Provider:      "mock",
		SiteID:        site.ID,
		SiteName:      site.Name,
		DeployID:      depID,
		URL:           site.URL,
		UploadedFiles: len(manifest),
		TotalFiles:    len(manifest),
		PreservedURL:  true,
	}, nil
}

func (m *MockProvider) ListDeploys(_ context.Context, token string, site SiteInfo) ([]DeployRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if token != m.ValidToken {
		return nil, &ProviderError{Provider: "mock", Code: ErrCodeAuthInvalid, StatusCode: 401, Message: "credencial rechazada"}
	}
	out := make([]DeployRecord, len(m.Deploys[site.ID]))
	copy(out, m.Deploys[site.ID])
	return out, nil
}

func (m *MockProvider) ActivateDeploy(_ context.Context, token string, site SiteInfo, deployID string) (*DeployResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if token != m.ValidToken {
		return nil, &ProviderError{Provider: "mock", Code: ErrCodeAuthInvalid, StatusCode: 401, Message: "credencial rechazada"}
	}
	list := m.Deploys[site.ID]
	found := false
	for i := range list {
		if list[i].ID == deployID {
			found = true
			list[i].Active = true
		} else {
			list[i].Active = false
		}
	}
	if !found {
		return nil, &ProviderError{Provider: "mock", Code: ErrCodeNotFound, StatusCode: 404, Message: "despliegue no encontrado: " + deployID}
	}
	m.Deploys[site.ID] = list
	m.ActiveDeployID[site.ID] = deployID
	return &DeployResult{
		Provider:     "mock",
		SiteID:       site.ID,
		SiteName:     site.Name,
		DeployID:     deployID,
		URL:          site.URL,
		PreservedURL: true,
	}, nil
}
