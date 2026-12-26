package test

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The people who sign in to a public demo are strangers who share an account.
func TestPublicDemo(t *testing.T) {
	slow(t)
	a := adminClient(t)
	t.Cleanup(func() {
		a.patch("settings/jobs/", map[string]any{"PROJECT_ALLOW_FILE_URLS": false})
		a.patch("settings/authentication/", map[string]any{"SHARED_ACCOUNTS": []string{}})
		a.patch("settings/ui/", map[string]any{"CUSTOM_LOGIN_INFO": ""})
	})
	repo := t.TempDir()
	seed := func(args ...string) {
		t.Helper()
		cmd := exec.Command("python3", append([]string{"-I", "../scripts/seed-demo.py", "--public"}, args...)...)
		cmd.Env = append(os.Environ(), "SHEVEK_URL="+srv.URL, "SHEVEK_AUTH=admin:admin", "SHEVEK_DEMO_REPO="+repo)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("seed-demo --public %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	first := func(c *client, path string) map[string]any {
		t.Helper()
		found := must(t, c.get(path), 200).results()
		if len(found) == 0 {
			t.Fatalf("nothing at %s", path)
		}
		return found[0]
	}

	seed()
	demo := &client{t: t, user: "demo", pass: "demo"}
	me := int64(first(demo, "me/")["id"].(float64))
	must(t, demo.patch(fmt.Sprintf("users/%d/", me), map[string]any{"password": "mine-now"}), 403)
	if r := (&client{t: t, user: "priya", pass: "demo"}).get("me/"); r.Status != 401 {
		t.Errorf("priya signs in with the password demo: %d", r.Status)
	}

	org := first(demo, "organizations/?name=Acme+Infrastructure")["id"]
	project := first(demo, "projects/?name=acme-playbooks")["id"]
	inventory := first(demo, "inventories/?name=staging-eu")["id"]
	machine := first(demo, "credential_types/?namespace=ssh")["id"]
	for path, body := range map[string]map[string]any{
		"projects/":               {"name": "x", "organization": org, "scm_type": "git", "scm_url": "https://example.com/x.git"},
		"inventories/":            {"name": "x", "organization": org},
		"job_templates/":          {"name": "x", "project": project, "inventory": inventory, "playbook": "tests/smoke.yml"},
		"workflow_job_templates/": {"name": "x", "organization": org},
		"organizations/":          {"name": "x"},
		"teams/":                  {"name": "x", "organization": org},
		"users/":                  {"username": "x", "password": "x"},
		"hosts/":                  {"name": "x", "inventory": inventory},
		"execution_environments/": {"name": "x", "image": "example.com/x", "organization": org},
		"notification_templates/": {"name": "x", "organization": org, "notification_type": "webhook"},
		"event_streams/":          {"name": "x", "organization": org, "stream_type": "alertmanager"},
		"ad_hoc_commands/":        {"inventory": inventory, "module_name": "shell", "module_args": "id"},
	} {
		if r := demo.post(path, body); r.Status != 403 {
			t.Errorf("demo adds to %s: %d %s", path, r.Status, r.Raw)
		}
	}
	for owner, id := range map[string]any{"organization": org, "user": me} {
		if r := demo.post("credentials/", map[string]any{"name": "x", "credential_type": machine, owner: id}); r.Status != 403 {
			t.Errorf("demo adds a credential to its %s: %d %s", owner, r.Status, r.Raw)
		}
	}

	runs := 0
	for _, kind := range []string{"job_templates/", "workflow_job_templates/"} {
		for _, tpl := range must(t, demo.get(kind+"?page_size=200"), 200).results() {
			if !tpl["summary_fields"].(map[string]any)["user_capabilities"].(map[string]any)["start"].(bool) {
				continue
			}
			runs++
			for field, value := range tpl {
				if strings.HasPrefix(field, "ask_") && field != "ask_limit_on_launch" && value == true {
					t.Errorf("demo runs %s, which has %s", tpl["name"], field)
				}
			}
		}
	}
	if runs != 6 {
		t.Errorf("demo runs %d templates, not 6", runs)
	}

	smoke := first(demo, "job_templates/?name=checkout+·+smoke+tests")
	launch := fmt.Sprintf("job_templates/%v/launch/", smoke["id"])
	for _, variable := range []string{"ansible_python_interpreter", "fail_hosts"} {
		must(t, demo.post(launch, map[string]any{"extra_vars": map[string]any{variable: "x"}}), 400)
	}
	must(t, demo.post(launch, map[string]any{}), 201)
	item := first(demo, "catalog_items/?name=Linux+VM")
	must(t, demo.post(fmt.Sprintf("catalog_items/%v/request/", item["id"]), map[string]any{
		"answers": map[string]any{"vm_name": "visitor", "size": "small"}}), 201)
	if r := demo.post(fmt.Sprintf("catalog_items/%v/request/", item["id"]), map[string]any{
		"answers": map[string]any{"vm_name": "visitor", "size": "small", "visitors_own": "evil"}}); r.Status != 400 {
		t.Errorf("a request took a variable that the form doesn't have: %d %s", r.Status, r.Raw)
	}

	other := newOrg(t, a)
	seed("--reset")
	must(t, a.get(fmt.Sprintf("organizations/%d/", other)), 200)
	if now := first(demo, "organizations/?name=Acme+Infrastructure")["id"]; now == org {
		t.Error("the reset kept the organization")
	}
	for _, left := range []string{"jobs/?job_template__name=checkout+·+smoke+tests", "catalog_requests/", "deployments/"} {
		if n := must(t, demo.get(left), 200).Body["count"]; n != float64(0) {
			t.Errorf("after the reset, %s has %v", left, n)
		}
	}
	if users := must(t, a.get("users/?username__in=demo,priya,mokafor,lena,jonas,tomas"), 200).Body["count"]; users != float64(6) {
		t.Errorf("the reset left %v of the demo's 6 users", users)
	}
}
