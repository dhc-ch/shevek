package kind

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dhc-ch/shevek/test/galaxytest"
)

// The server's image has no Ansible: the inventory update and the install of
// the project's roles and collections run in pods.
func TestProjectWithRequirements(t *testing.T) {
	repo := os.Getenv("SHEVEK_TEST_KIND_PROJECT")
	if repo == "" {
		t.Skip("SHEVEK_TEST_KIND_PROJECT is not set (CI's helm job): a checkout of test/kind/project on the server")
	}
	galaxytest.SkipIfDown(t)
	a := connect(t, "SHEVEK_TEST_KIND_DEFAULT_URL")
	if status, _, raw := a.call("PATCH", "settings/jobs/", map[string]any{"PROJECT_ALLOW_FILE_URLS": true}); status != 200 {
		t.Fatalf("settings: %d %s", status, raw)
	}
	_, orgs, raw := a.call("GET", "organizations/?name="+url.QueryEscape("Default"), nil)
	results, _ := orgs["results"].([]any)
	if len(results) != 1 {
		t.Fatalf("organization Default: %s", raw)
	}
	org := results[0].(map[string]any)["id"]
	name := "requirements-" + fmt.Sprint(time.Now().UnixNano())
	project := a.create("projects/", map[string]any{"name": name, "organization": org, "scm_type": "git", "scm_url": "file://" + repo})
	for deadline := time.Now().Add(2 * time.Minute); ; time.Sleep(time.Second) {
		_, p, _ := a.call("GET", fmt.Sprintf("projects/%d/", project), nil)
		if p["status"] == "successful" {
			break
		}
		if p["status"] == "failed" || p["status"] == "error" || time.Now().After(deadline) {
			t.Fatalf("project sync: %v", p["status"])
		}
	}
	inv := a.create("inventories/", map[string]any{"name": name, "organization": org})
	source := a.create("inventory_sources/", map[string]any{"name": name, "inventory": inv, "source": "scm",
		"source_project": project, "source_path": "inventory.yml"})
	status, m, raw := a.call("POST", fmt.Sprintf("inventory_sources/%d/update/", source), map[string]any{})
	if status != 202 {
		t.Fatalf("inventory update: %d %s", status, raw)
	}
	path := fmt.Sprintf("inventory_updates/%v/", m["id"])
	update := a.wait(path, 5*time.Minute)
	if _, _, stdout := a.call("GET", path+"stdout/?format=txt", nil); update["status"] != "successful" || update["execution_node"] != "" {
		t.Fatalf("inventory update: %v on %q: %v\n%s", update["status"], update["execution_node"], update["job_explanation"], stdout)
	}
	jt := a.create("job_templates/", map[string]any{"name": name, "inventory": inv, "project": project, "playbook": "site.yml"})
	id := a.create(fmt.Sprintf("job_templates/%d/launch/", jt), map[string]any{})
	job := a.wait(fmt.Sprintf("jobs/%d/", id), 10*time.Minute)
	_, _, stdout := a.call("GET", fmt.Sprintf("jobs/%d/stdout/?format=txt", id), nil)
	if job["status"] != "successful" || !strings.Contains(stdout, "requirements found, synced from the project") {
		t.Fatalf("job: %v %v\n%s", job["status"], job["job_explanation"], stdout)
	}
}
