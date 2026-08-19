package book

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadWithLimitUsesCallerSizeLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(path, []byte("1234"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	_, err := New().ReadWithLimit(context.Background(), path, 3)
	if err == nil || !strings.Contains(err.Error(), "book exceeds") {
		t.Fatalf("expected configured size limit error, got %v", err)
	}
}
