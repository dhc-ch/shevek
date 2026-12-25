package server

import (
	"context"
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
