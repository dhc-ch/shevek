package ansible

import (
	"context"
	"strings"
	"testing"
)

func TestFileImportWithoutAnsible(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := loadAndImport(context.Background(), nil, 0, 0, "hosts", FileImport{}, func(string, ...any) {})
	if err == nil || !strings.Contains(err.Error(), "shevek-all-in-one") {
		t.Errorf("got %v", err)
	}
}
