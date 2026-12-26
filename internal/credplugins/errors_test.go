package credplugins

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestLookupErrorsHideTheSecretInputs(t *testing.T) {
	const app = "Ansible App/1"
	inputs := func(at string) map[string]any { return map[string]any{"url": at, "app_id": app} }
	find := map[string]any{"object_query": "Safe=Linux"}

	srv := newStore(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		w.Write([]byte("Application " + r.URL.Query().Get("AppId") + " is not authorized"))
	})
	_, refused := Lookup(context.Background(), local, "aim", inputs(srv.URL), find)
	srv.Close()
	_, unreachable := Lookup(context.Background(), local, "aim", inputs(srv.URL), find)

	for err, says := range map[error]string{refused: "Application $encrypted$ is not authorized", unreachable: "AppId=$encrypted$&"} {
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%v doesn't say %q", err, says)
			continue
		}
		for _, form := range []string{app, pyQuote(app), url.QueryEscape(app)} {
			if strings.Contains(err.Error(), form) {
				t.Errorf("%v has the application ID", err)
			}
		}
	}
	var ue *url.Error
	if !errors.As(unreachable, &ue) {
		t.Errorf("%T no longer wraps the connection's error", unreachable)
	}
}

func TestEveryLookupKnowsItsSecretInputs(t *testing.T) {
	for _, ns := range []string{"hashivault_kv", "hashivault_ssh", "azure_kv", "aim", "conjur", "centrify_vault_kv",
		"thycotic_dsv", "thycotic_tss", "aws_secretsmanager_credential", "github_app_lookup"} {
		if len(secretInputs(ns)) == 0 {
			t.Errorf("%s has no secret input", ns)
		}
	}
}
