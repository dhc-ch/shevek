package auth

import (
	"bytes"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRefusedSignInIsLoggedOnOneShortLine(t *testing.T) {
	var out bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	defer slog.SetDefault(old)

	r := httptest.NewRequest("POST", "/api/login/", nil)
	r.Header.Set("X-Forwarded-For", "203.0.113.7")
	logRefused(r, "eve\nlevel=INFO msg=forged"+strings.Repeat("x", 10000))

	line := out.String()
	if strings.Count(line, "\n") != 1 || len(line) > 600 {
		t.Errorf("not one short line: %.700q", line)
	}
	for _, want := range []string{"sign-in refused", "eve", "peer=192.0.2.1", "forwarded_for=203.0.113.7"} {
		if !strings.Contains(line, want) {
			t.Errorf("no %q in %q", want, line)
		}
	}
}
