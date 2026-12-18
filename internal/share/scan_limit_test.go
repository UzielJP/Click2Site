package share

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestScanBeforeShareContextRespectsCancellation(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 5; i++ {
		if err := os.WriteFile(filepath.Join(dir, "f"+string(rune('0'+i))+".txt"), []byte("hola"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rep, err := ScanBeforeShareContext(ctx, dir)
	if err != nil {
		t.Fatalf("ScanBeforeShareContext devolvió error en cancelación: %v", err)
	}
	if !rep.Truncated || rep.TruncatedReason == "" {
		t.Fatalf("esperaba Truncated=true con motivo al cancelar contexto: %+v", rep)
	}
}
