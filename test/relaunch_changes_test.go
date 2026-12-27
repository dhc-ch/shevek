package test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func relaunchDefaults(t *testing.T, c *client, path string) (defaults, extraVars map[string]any) {
	t.Helper()
	defaults, _ = must(t, c.get(path), 200).Body["defaults"].(map[string]any)
	if defaults == nil {
		t.Fatalf("%s has no defaults", path)
	}
	if err := json.Unmarshal([]byte(defaults["extra_vars"].(string)), &extraVars); err != nil {
		t.Fatalf("%v: %v", defaults["extra_vars"], err)
	}
	return defaults, extraVars
}

func wantRefused(t *testing.T, r resp, field, says string) {
	t.Helper()
	if r.Status != 400 || !strings.Contains(fmt.Sprint(r.Body[field]), says) {
		t.Errorf("want a 400 on %s that says %q, got %d %s", field, says, r.Status, r.Raw)
	}
}

// A relaunch can change what the template asks for at launch. What it
// doesn't change stays the job's, whether the template asks for it or not.
func TestRelaunchWithChanges(t *testing.T) {
	f := newLaunchFixture(t)
	a := f.a
	jt := f.template(t, "site.yml", map[string]any{"ask_limit_on_launch": true, "ask_tags_on_launch": true, "ask_verbosity_on_launch": true,
		"ask_inventory_on_launch": true, "ask_job_slice_count_on_launch": true, "ask_start_at_task_on_launch": true, "ask_labels_on_launch": true,
		"job_tags": "always", "survey_enabled": true, "extra_vars": "own: 1"})
	must(t, a.post(fmt.Sprintf("job_templates/%d/survey_spec/", jt), map[string]any{"name": "s", "description": "", "spec": []any{
		map[string]any{"question_name": "Region", "variable": "region", "type": "multiplechoice", "choices": []any{"eu", "us"}, "required": true},
		map[string]any{"question_name": "Note", "variable": "note", "type": "text", "required": false},
		map[string]any{"question_name": "Id", "variable": "run_id", "type": "text", "required": false, "value_from": "answers.region + '-' + now().Format('150405.000000')"},
	}}), 200)
	label := must(t, a.post("labels/", map[string]any{"name": uniq("l"), "organization": f.org}), 201).id()
	job := must(t, a.post(fmt.Sprintf("job_templates/%d/launch/", jt), map[string]any{"limit": "h1", "job_tags": "deploy", "verbosity": 2,
		"start_at_task": "Say", "labels": []int64{label}, "extra_vars": map[string]any{"region": "eu", "note": "first"}}), 201)
	path := fmt.Sprintf("jobs/%d/relaunch/", job.id())
	runID := jobVars(t, job.Body)["run_id"]

	d, ev := relaunchDefaults(t, a, path)
	if d["limit"] != "h1" || d["job_tags"] != "deploy" || d["verbosity"] != 2.0 || d["start_at_task"] != "Say" || d["inventory"].(map[string]any)["id"] != float64(f.inv) ||
		len(d["labels"].([]any)) != 1 || ev["region"] != "eu" || ev["note"] != "first" || ev["own"] != 1.0 {
		t.Errorf("defaults: %v", d)
	}

	relaunch := func(body map[string]any) (resp, map[string]any) {
		t.Helper()
		r := must(t, a.post(path, body), 201)
		if r.Body["launch_type"] != "relaunch" {
			t.Errorf("launch type %v", r.Body["launch_type"])
		}
		return r, jobVars(t, r.Body)
	}

	// Without extra_vars, the variables are the job's, the computed one too.
	r, v := relaunch(map[string]any{"limit": "h2"})
	if r.Body["limit"] != "h2" || r.Body["job_tags"] != "deploy" || r.Body["verbosity"] != 2.0 || v["region"] != "eu" || v["note"] != "first" || v["run_id"] != runID {
		t.Errorf("limit changed: %v", r.Body)
	}
	// Repeating the job's answers is no change.
	r, v = relaunch(map[string]any{"limit": "h2", "extra_vars": map[string]any{"region": "eu", "note": "first"}})
	if r.Body["limit"] != "h2" || v["run_id"] != runID {
		t.Errorf("same answers: %v", r.Body)
	}
	// extra_vars replace the job's answers, and computed ones follow them.
	r, v = relaunch(map[string]any{"extra_vars": map[string]any{"region": "us"}})
	if _, kept := v["note"]; kept || v["region"] != "us" || !strings.HasPrefix(fmt.Sprint(v["run_id"]), "us-") || v["own"] != 1.0 || r.Body["limit"] != "h1" {
		t.Errorf("answers changed: %v", r.Body)
	}
	// null goes back to the template's value; labels are replaced.
	r, _ = relaunch(map[string]any{"job_tags": nil, "labels": []int64{}})
	if r.Body["job_tags"] != "always" || a.get(fmt.Sprintf("jobs/%d/labels/", r.id())).count() != 0 {
		t.Errorf("back to the template's: %v", r.Body)
	}
	if r, _ = relaunch(map[string]any{"start_at_task": "Say"}); r.Body["start_at_task"] != "Say" {
		t.Errorf("start_at_task: %v", r.Body["start_at_task"])
	}

	for _, x := range []struct {
		body        map[string]any
		field, says string
	}{
		{map[string]any{"skip_tags": "x"}, "skip_tags", "not configured to prompt"},
		{map[string]any{"extra_vars": map[string]any{"region": "eu", "other": 1}}, "extra_vars", "other are not allowed"},
		{map[string]any{"extra_vars": map[string]any{"region": "mars"}}, "variables_needed_to_start", "region"},
		{map[string]any{"extra_vars": map[string]any{}}, "variables_needed_to_start", "'region' value missing"},
		{map[string]any{"extra_vars": map[string]any{"region": "eu", "run_id": "mine"}}, "variables_needed_to_start", "computed"},
	} {
		wantRefused(t, a.post(path, x.body), x.field, x.says)
	}

	// Slices: more of them, and a sliced job from its first slice's values.
	sliced := must(t, a.post(path, map[string]any{"job_slice_count": 2, "limit": "all"}), 201)
	if sliced.Body["type"] != "workflow_job" {
		t.Fatalf("not sliced: %v", sliced.Body)
	}
	slicedPath := fmt.Sprintf("workflow_jobs/%d/relaunch/", sliced.id())
	if d, ev = relaunchDefaults(t, a, slicedPath); d["limit"] != "all" || d["job_slice_count"] != 2.0 || ev["region"] != "eu" {
		t.Errorf("a sliced job's defaults: %v", d)
	}
	if r := must(t, a.post(slicedPath, map[string]any{"limit": "h3"}), 201); r.Body["type"] != "workflow_job" || r.Body["limit"] != "h3" {
		t.Errorf("a sliced job relaunched: %v", r.Body)
	}
	if r := must(t, a.post(slicedPath, map[string]any{"job_slice_count": 1}), 201); r.Body["type"] != "job" {
		t.Errorf("a sliced job relaunched whole: %v", r.Body["type"])
	}
	slice := a.get(fmt.Sprintf("workflow_jobs/%d/workflow_nodes/", sliced.id())).results()[0]["job"]
	wantRefused(t, a.post(fmt.Sprintf("jobs/%v/relaunch/", slice), map[string]any{"job_slice_count": 3}), "job_slice_count", "one slice")

	// What the template doesn't ask for stays the job's.
	must(t, a.patch(fmt.Sprintf("job_templates/%d/", jt), map[string]any{"ask_limit_on_launch": false, "ask_variables_on_launch": true}), 200)
	if r, _ = relaunch(map[string]any{"verbosity": 0}); r.Body["limit"] != "h1" || r.Body["verbosity"] != 0.0 {
		t.Errorf("an unasked limit: %v", r.Body)
	}
	wantRefused(t, a.post(path, map[string]any{"limit": ""}), "limit", "not configured to prompt")
	wantRefused(t, a.post(path, map[string]any{"extra_vars": map[string]any{"region": "eu", "ansible_host": "x"}}), "extra_vars", "ansible_host cannot be set")
	withVars := must(t, a.post(path, map[string]any{"extra_vars": map[string]any{"region": "eu", "other": "{{ 1 }}"}}), 201)
	must(t, a.patch(fmt.Sprintf("job_templates/%d/", jt), map[string]any{"ask_variables_on_launch": false}), 200)
	path = fmt.Sprintf("jobs/%d/relaunch/", withVars.id())
	if _, v = relaunch(map[string]any{"extra_vars": map[string]any{"region": "us"}}); v["other"] != "{{ 1 }}" || v["region"] != "us" {
		t.Errorf("an unasked variable: %v", v)
	}

	// Changing the inventory needs its use, as at launch.
	u, uid := newUser(t, a)
	must(t, a.post(fmt.Sprintf("users/%d/roles/", uid), map[string]any{"id": objectRole(t, a, "job_templates", jt, "execute_role")}), 204)
	other := must(t, a.post("inventories/", map[string]any{"name": uniq("other"), "organization": f.org}), 201).id()
	must(t, u.post(path, map[string]any{"verbosity": 1}), 403) // The job has a label that only the organization's members see.
	must(t, a.post(fmt.Sprintf("users/%d/roles/", uid), map[string]any{"id": objectRole(t, a, "organizations", f.org, "member_role")}), 204)
	must(t, u.post(path, map[string]any{"verbosity": 1}), 201)
	must(t, u.post(path, map[string]any{"inventory": other}), 403)
	stranger, _ := newUser(t, a)
	if r := stranger.post(path, map[string]any{"verbosity": 1}); r.Status != 403 && r.Status != 404 {
		t.Errorf("a stranger: %d", r.Status)
	}
}

// Policies check a relaunch's changes, and relaunch_check says so before.
func TestRelaunchChangesPolicies(t *testing.T) {
	f := newLaunchFixture(t)
	a := f.a
	jt := f.template(t, "site.yml", map[string]any{"ask_verbosity_on_launch": true})
	wf := must(t, a.post("workflow_job_templates/", map[string]any{"name": uniq("wf"), "organization": f.org, "ask_limit_on_launch": true}), 201).id()
	job := must(t, a.post(fmt.Sprintf("job_templates/%d/launch/", jt), map[string]any{}), 201).id()
	run := must(t, a.post(fmt.Sprintf("workflow_job_templates/%d/launch/", wf), map[string]any{"limit": "h1"}), 201).id()
	name := uniq("quiet")
	must(t, a.post(fmt.Sprintf("organizations/%d/launch_policies/", f.org), map[string]any{"id": must(t, a.post("launch_policies/", map[string]any{
		"name": name, "organization": f.org, "mode": "enforce", "condition": "launch.launch_type == 'relaunch' && (launch.verbosity >= 3 || launch.limit == 'all')"}), 201).id()}), 204)

	for _, x := range []struct {
		path    string
		ok, bad map[string]any
	}{
		{fmt.Sprintf("jobs/%d/", job), map[string]any{"verbosity": 1}, map[string]any{"verbosity": 3}},
		{fmt.Sprintf("workflow_jobs/%d/", run), map[string]any{"limit": "h2"}, map[string]any{"limit": "all"}},
	} {
		if c := must(t, a.post(x.path+"relaunch_check/", x.bad), 200).Body; c["refused"] != true {
			t.Errorf("%s: %v", x.path, c)
		}
		for _, body := range []map[string]any{x.ok, {}} {
			if c := must(t, a.post(x.path+"relaunch_check/", body), 200).Body; c["refused"] != false || len(c["launch_policies"].([]any)) != 1 {
				t.Errorf("%s: %v", x.path, c)
			}
		}
		refusedBy(t, a.post(x.path+"relaunch/", x.bad), name)
		must(t, a.post(x.path+"relaunch/", x.ok), 201)
	}
}

// A job's secret answers never reach the browser. Whoever typed them can
// have them used again with other values; anyone else types them again, as
// other values could send them elsewhere.
func TestRelaunchChangesSecrets(t *testing.T) {
	requireAnsible(t)
	f := newRepoFixture(t, map[string]string{"pw.yml": `- hosts: all
  gather_facts: false
  tasks:
    - ansible.builtin.debug:
        msg: "to={{ url }} length={{ pw | length }}"
      run_once: true
`})
	a := f.a
	jt := f.template(t, "pw.yml", map[string]any{"survey_enabled": true, "ask_verbosity_on_launch": true})
	must(t, a.post(fmt.Sprintf("job_templates/%d/survey_spec/", jt), map[string]any{"name": "s", "description": "", "spec": []any{
		map[string]any{"question_name": "URL", "variable": "url", "type": "text", "required": true},
		map[string]any{"question_name": "Password", "variable": "pw", "type": "password", "required": true},
	}}), 200)
	user := func() *client {
		u, uid := newUser(t, a)
		must(t, a.post(fmt.Sprintf("users/%d/roles/", uid), map[string]any{"id": objectRole(t, a, "job_templates", jt, "execute_role")}), 204)
		return u
	}
	alice, bob := user(), user()
	said := func(r resp, want string) string {
		t.Helper()
		job := waitJob(t, a, fmt.Sprintf("jobs/%d/", must(t, r, 201).id()))
		mustStatus(t, f, job, "successful")
		if out := f.stdout(t, job.id()); !strings.Contains(out, want) {
			t.Errorf("want %q in:\n%s", want, out)
		}
		return fmt.Sprintf("jobs/%d/relaunch/", job.id())
	}
	type m = map[string]any
	first := said(alice.post(fmt.Sprintf("job_templates/%d/launch/", jt), m{"extra_vars": m{"url": "a", "pw": "s3cr3t-pass"}}), "to=a length=11")

	if r := alice.get(first); strings.Contains(r.Raw, "s3cr3t") || strings.Contains(r.Raw, "$encrypted$v1") {
		t.Errorf("the secret is shown: %s", r.Raw)
	}
	if _, ev := relaunchDefaults(t, alice, first); ev["pw"] != "$encrypted$" || ev["url"] != "a" {
		t.Errorf("alice's defaults: %v", ev)
	}
	if _, ev := relaunchDefaults(t, bob, first); ev["pw"] != nil || ev["url"] != "a" {
		t.Errorf("bob's defaults: %v", ev)
	}

	// Alice keeps the password, also from her own relaunch, or types another.
	second := said(alice.post(first, m{"extra_vars": m{"url": "b", "pw": "$encrypted$"}}), "to=b length=11")
	said(alice.post(second, m{"extra_vars": m{"url": "c", "pw": "$encrypted$"}}), "to=c length=11")
	said(alice.post(second, m{"verbosity": 1}), "to=b length=11")
	said(alice.post(first, m{"extra_vars": m{"url": "a", "pw": "new"}}), "to=a length=3")

	// Bob runs it again as it was, but changes nothing around her password,
	// not even from the relaunch he made.
	again := said(bob.post(first, m{}), "to=a length=11")
	for _, path := range []string{first, again} {
		wantRefused(t, bob.post(path, m{"extra_vars": m{"url": "evil", "pw": "$encrypted$"}}), "variables_needed_to_start", "'pw' value missing")
		wantRefused(t, bob.post(path, m{"extra_vars": m{"url": "evil"}}), "variables_needed_to_start", "'pw' value missing")
		wantRefused(t, bob.post(path, m{"verbosity": 1}), "extra_vars", "didn't type")
	}
	bobs := said(bob.post(first, m{"extra_vars": m{"url": "d", "pw": "bobs"}}), "to=d length=4")
	said(bob.post(bobs, m{"extra_vars": m{"url": "e", "pw": "$encrypted$"}}), "to=e length=4")
	wantRefused(t, alice.post(bobs, m{"verbosity": 1}), "extra_vars", "didn't type")

	// A superuser may keep it; it stays Alice's.
	admins := said(a.post(first, m{"extra_vars": m{"url": "f", "pw": "$encrypted$"}}), "to=f length=11")
	wantRefused(t, bob.post(admins, m{"verbosity": 1}), "extra_vars", "didn't type")
	if n := a.get(fmt.Sprintf("jobs/?unified_job_template=%d&extra_vars__icontains=evil", jt)); n.Status == 200 && n.count() != 0 {
		t.Errorf("a refused relaunch made jobs: %s", n.Raw)
	}
}

// A workflow relaunched with changes runs its template as it is now.
func TestRelaunchWorkflowWithChanges(t *testing.T) {
	f := newWorkflowFixture(t)
	a := f.a
	wf := f.wfjt(t, map[string]any{"ask_variables_on_launch": true, "ask_limit_on_launch": true, "inventory": f.inv, "survey_enabled": true})
	f.node(t, wf, f.show, map[string]any{"identifier": "first"})
	must(t, a.post(fmt.Sprintf("workflow_job_templates/%d/survey_spec/", wf), map[string]any{"name": "s", "description": "", "spec": []any{
		map[string]any{"question_name": "Token", "variable": "token", "type": "password", "required": true}}}), 200)
	run := waitJob(t, a, fmt.Sprintf("workflow_jobs/%d/", must(t, a.post(fmt.Sprintf("workflow_job_templates/%d/launch/", wf), map[string]any{
		"limit": "h1", "extra_vars": map[string]any{"color": "blue", "token": "t0ken"}}), 201).id()))
	path := fmt.Sprintf("workflow_jobs/%d/relaunch/", run.id())
	f.node(t, wf, f.show, map[string]any{"identifier": "added"})

	d, ev := relaunchDefaults(t, a, path)
	if d["limit"] != "h1" || ev["color"] != "blue" || ev["token"] != "$encrypted$" || d["inventory"].(map[string]any)["id"] != float64(f.inv) {
		t.Errorf("defaults: %v", d)
	}
	nodes := func(r resp) int {
		t.Helper()
		return a.get(fmt.Sprintf("workflow_jobs/%d/workflow_nodes/", r.id())).count()
	}
	if r := must(t, a.post(path, map[string]any{}), 201); nodes(r) != 1 {
		t.Errorf("a plain relaunch runs %d nodes, not the job's", nodes(r))
	}
	r := must(t, a.post(path, map[string]any{"extra_vars": map[string]any{"color": "red", "token": "$encrypted$"}}), 201)
	if v := jobVars(t, r.Body); v["color"] != "red" || v["token"] != "$encrypted$" || r.Body["limit"] != "h1" || r.Body["launch_type"] != "relaunch" || nodes(r) != 2 {
		t.Errorf("variables changed: %v, %d nodes", r.Body, nodes(r))
	}
	if r = must(t, a.post(path, map[string]any{"limit": "h2"}), 201); r.Body["limit"] != "h2" || jobVars(t, r.Body)["color"] != "blue" {
		t.Errorf("limit changed: %v", r.Body)
	}
	wantRefused(t, a.post(path, map[string]any{"job_tags": "x"}), "job_tags", "not configured to prompt")
	wantRefused(t, a.post(path, map[string]any{"nodes": "failed", "limit": "h2"}), "nodes", "Relaunch it whole")

	// Running the template is enough for its own inventory.
	u, uid := newUser(t, a)
	must(t, a.post(fmt.Sprintf("users/%d/roles/", uid), map[string]any{"id": objectRole(t, a, "workflow_job_templates", wf, "execute_role")}), 204)
	wantRefused(t, u.post(path, map[string]any{"limit": "h2"}), "extra_vars", "didn't type")
	must(t, u.post(path, map[string]any{"limit": "h2", "extra_vars": map[string]any{"token": "mine"}}), 201)
}
