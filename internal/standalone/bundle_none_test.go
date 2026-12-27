//go:build !standalone

package standalone

import (
	"strings"
	"testing"
)

func TestNoPostgresInside(t *testing.T) {
	_, err := Open(t.Context(), t.TempDir(), true, t.Logf)
	if err == nil || !strings.Contains(err.Error(), "has no PostgreSQL inside") {
		t.Fatal(err)
	}
}
