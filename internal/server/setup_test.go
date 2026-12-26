package server

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/dhc-ch/shevek/internal/config"
)

func TestSetupRefusesAMissingOrExampleKey(t *testing.T) {
	t.Setenv("SHEVEK_KMS", "")
	for _, key := range []string{"", "change-me"} {
		_, err := Setup(context.Background(), &config.Config{SecretKey: key, DatabaseURL: "postgres://127.0.0.1:1/none"})
		if err == nil || !strings.Contains(err.Error(), "SHEVEK_SECRET_KEY") {
			t.Errorf("key %q: %v", key, err)
		}
	}
}

func TestSetupWarnsOfAShortKey(t *testing.T) {
	t.Setenv("SHEVEK_KMS", "")
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })
	for key, warns := range map[string]bool{"correct-horse": true, strings.Repeat("k", 32): false} {
		var logs bytes.Buffer
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		if _, err := Setup(context.Background(), &config.Config{SecretKey: key, DatabaseURL: "postgres://127.0.0.1:1/none"}); err == nil {
			t.Fatal("connected to no database")
		}
		if got := strings.Contains(logs.String(), "SHEVEK_SECRET_KEY is short"); got != warns {
			t.Errorf("key of %d characters: warned %v\n%s", len(key), got, logs.String())
		}
		if strings.Contains(logs.String(), key) {
			t.Error("the log has the key")
		}
	}
}
