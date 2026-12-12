package secrets

import (
	"fmt"
	"strings"

	"click2site/internal/state"
)

// NamedTokenKey devuelve el identificador de secreto asociado a un sitio named.
func NamedTokenKey(siteName string) string {
	return "named:" + siteName
}

// AffectedSites devuelve los nombres de sitios registrados en state.json que
// dejarían de funcionar o actualizarse si se elimina la credencial name (CS-2, HE-1).
func AffectedSites(st *state.File, name string) []string {
	if st == nil || name == "" {
		return nil
	}
	var affected []string
	if strings.HasPrefix(name, "provider:") {
		prov := strings.TrimPrefix(name, "provider:")
		for _, s := range st.Sites {
			if s.Provider == prov || s.Mode == prov {
				affected = append(affected, s.Name)
			}
		}
		return affected
	}
	for _, s := range st.Sites {
		if s.Mode != "named" && s.TunnelTokenRef == "" {
			continue
		}
		ref := s.TunnelTokenRef
		if ref == "" && s.Mode == "named" {
			ref = NamedTokenKey(s.Name)
		}
		if ref == name {
			affected = append(affected, s.Name)
		}
	}
	return affected
}

// MigrateStateTokens migra los tokens en texto plano que aún existan en
// state.json al almacén seguro y los borra inmediatamente de state.json (CS-1).
func MigrateStateTokens(st *state.File, store *Store) (int, error) {
	if st == nil || store == nil {
		return 0, nil
	}
	migrated := 0
	for i := range st.Sites {
		s := &st.Sites[i]
		if s.TunnelToken == "" {
			continue
		}
		key := s.TunnelTokenRef
		if key == "" {
			key = NamedTokenKey(s.Name)
		}
		if err := store.Set(key, "cloudflare-named-tunnel", s.TunnelToken); err != nil {
			return migrated, fmt.Errorf("migrando token de %q: %w", s.Name, err)
		}
		s.TunnelTokenRef = key
		s.TunnelToken = ""
		migrated++
	}
	if migrated > 0 {
		if err := st.Save(); err != nil {
			return migrated, err
		}
	}
	return migrated, nil
}
