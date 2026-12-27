package test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// relaunchFixture is a workflow fixture whose "flaky" template fails until
// its step, or its loop's item, is fixed.
type relaunchFixture struct {
	*wfFixture
	flaky, publish, token int64
	dir                   string
}

func newRelaunchFixture(t *testing.T) *relaunchFixture {
	t.Helper()
	dir := t.TempDir()
	f := newJobFixture(t)
	repo := gitRepo(t, map[string]string{
		"show.yml": showPlaybook,
		"flaky.yml": `- hosts: all
  gather_facts: false
  tasks:
    - ansible.builtin.fail: {msg: not fixed yet}
      when: ('` + dir + `/' ~ (region | default(what | default('deploy')))) is not exists
      run_once: true
`,
		"publish.yml": `- hosts: all
  gather_facts: false
  tasks:
    - ansible.builtin.set_stats:
        data: {deployed_version: v2, token: s3cr3t-token}
      run_once: true
`,
		"token.yml": `- hosts: all
  gather_facts: false
  tasks:
    - ansible.builtin.debug:
        msg: "version={{ deployed_version }} token length {{ token | length }}"
      run_once: true
`,
	})
	f.project = must(t, f.a.post("projects/", map[string]any{"name": uniq("wfproj"), "organization": f.org, "scm_type": "git", "scm_url": repo}), 201).id()
	f.waitProject(t)
	r := &relaunchFixture{wfFixture: &wfFixture{jobFixture: f}, dir: dir}
	r.flaky = f.template(t, "flaky.yml", map[string]any{"ask_variables_on_launch": true})
	r.show = f.template(t, "show.yml", nil)
	r.token = f.template(t, "token.yml", nil)
	r.publish = f.template(t, "publish.yml", map[string]any{"outputs": []any{map[string]any{"name": "token", "type": "string", "secret": true}}})
	return r
}

func (f *relaunchFixture) fix(t *testing.T, what string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, what), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f *relaunchFixture) relaunch(t *testing.T, c *client, wj int64, body map[string]any) int64 {
	t.Helper()
	return must(t, c.post(fmt.Sprintf("workflow_jobs/%d/relaunch/", wj), body), 201).id()
}

func (f *relaunchFixture) wait(t *testing.T, wj int64, status string) {
	t.Helper()
	if r := waitJob(t, f.a, fmt.Sprintf("workflow_jobs/%d/", wj)); r.Body["status"] != status {
		t.Fatalf("workflow job %d: %v (%v), want %s", wj, r.Body["status"], r.Body["job_explanation"], status)
	}
}

func stepJob(t *testing.T, nodes map[string]map[string]any, name string) (id int64, status string, kept bool) {
	t.Helper()
	n := nodes[name]
	if job := nodeJob(n); job != nil {
		return int64(job["id"].(float64)), job["status"].(string), n["kept"] == true
	}
	return 0, "", n["kept"] == true
}

func TestWorkflowRelaunchFromFailedSteps(t *testing.T) {
	f := newRelaunchFixture(t)
	a := f.a
	named := func(name string, extra map[string]any) map[string]any {
		body := map[string]any{"identifier": name}
		for k, v := range extra {
			body[k] = v
		}
		return body
	}
	inner := f.wfjt(t, nil)
	in1 := f.node(t, inner, f.token, named("inner-first", nil))
	in2 := f.node(t, inner, f.flaky, named("inner-flaky", map[string]any{"extra_data": map[string]any{"what": "inner"}}))
	f.link(t, in1, "success", in2)

	wf := f.wfjt(t, nil)
	build := f.node(t, wf, f.publish, named("build", nil))
	prod := f.node(t, wf, f.show, named("only-prod", map[string]any{"when": "deployed_version == 'prod'"}))
	regions := f.node(t, wf, f.flaky, named("regions", map[string]any{"loop": "['eu', 'us', 'ap']", "loop_var": "region"}))
	nested := f.node(t, wf, inner, named("nested", nil))
	join := f.node(t, wf, f.token, named("join", map[string]any{"all_parents_must_converge": true}))
	last := f.node(t, wf, f.show, named("last", map[string]any{"when": "len(nodes.regions.items) == 3"}))
	for _, to := range []int64{prod, regions, nested} {
		f.link(t, build, "success", to)
	}
	f.link(t, regions, "success", join)
	f.link(t, nested, "success", join)
	f.link(t, join, "always", last)
	f.fix(t, "eu")
	f.fix(t, "ap")

	first := f.launch(t, wf, nil)
	f.wait(t, first, "failed")
	was := f.nodeByID(t, first)
	buildJob, status, _ := stepJob(t, was, "build")
	if status != "successful" {
		t.Fatalf("build: %v", was["build"])
	}
	nestedWas, status, _ := stepJob(t, was, "nested")
	if status != "failed" {
		t.Fatalf("nested: %v", was["nested"])
	}
	if was["join"]["do_not_run"] != true {
		t.Fatalf("join: %v", was["join"])
	}
	iterations := func(nodes map[string]map[string]any) (ids []int64, kept []bool) {
		for _, it := range nodes["regions"]["iterations"].([]any) {
			m := it.(map[string]any)
			ids = append(ids, int64(m["job"].(map[string]any)["id"].(float64)))
			kept = append(kept, m["kept"] == true)
		}
		return ids, kept
	}
	itemsWas, _ := iterations(was)

	// Failing again leaves as much to go on from.
	f.fix(t, "us")
	second := f.relaunch(t, a, first, map[string]any{"nodes": "failed"})
	f.wait(t, second, "failed")
	f.fix(t, "inner")
	third := f.relaunch(t, a, second, map[string]any{"nodes": "failed"})
	f.wait(t, third, "successful")

	mid, now := f.nodeByID(t, second), f.nodeByID(t, third)
	for _, nodes := range []map[string]map[string]any{mid, now} {
		if id, _, kept := stepJob(t, nodes, "build"); id != buildJob || !kept {
			t.Errorf("build ran again: %v", nodes["build"])
		}
		if n := nodes["only-prod"]; n["do_not_run"] != true || n["skip_reason"] == "" || n["kept"] != false {
			t.Errorf("only-prod: %v", n)
		}
	}
	ids, kept := iterations(mid)
	if len(ids) != 3 || ids[0] != itemsWas[0] || ids[1] == itemsWas[1] || ids[2] != itemsWas[2] || fmt.Sprint(kept) != "[true false true]" || mid["regions"]["kept"] != false {
		t.Errorf("the loop ran more than its failed item: %v %v, was %v", ids, kept, itemsWas)
	}
	if last, all := iterations(now); fmt.Sprint(last) != fmt.Sprint(ids) || fmt.Sprint(all) != "[true true true]" || now["regions"]["kept"] != true {
		t.Errorf("the loop that had succeeded ran again: %v %v", last, all)
	}

	// The nested workflow goes on from its own failed step.
	innerWas := f.nodeByID(t, nestedWas)
	firstInner, _, _ := stepJob(t, innerWas, "inner-first")
	nestedNow, status, keptNested := stepJob(t, now, "nested")
	if status != "successful" || keptNested || nestedNow == nestedWas {
		t.Fatalf("nested: %v", now["nested"])
	}
	innerNow := f.nodeByID(t, nestedNow)
	if id, _, kept := stepJob(t, innerNow, "inner-first"); id != firstInner || !kept {
		t.Errorf("the nested workflow's first step ran again: %v", innerNow["inner-first"])
	}
	if _, status, kept := stepJob(t, innerNow, "inner-flaky"); status != "successful" || kept {
		t.Errorf("the nested workflow's failed step: %v", innerNow["inner-flaky"])
	}

	// What the kept steps published, secrets included, reaches the next ones.
	joinJob, status, _ := stepJob(t, now, "join")
	if status != "successful" {
		t.Fatalf("join: %v", now["join"])
	}
	if out := f.stdout(t, joinJob); !strings.Contains(out, "version=v2 token length 12") {
		t.Errorf("join's output:\n%s", out)
	}
	if _, status, _ := stepJob(t, now, "last"); status != "successful" {
		t.Errorf("last: %v", now["last"])
	}
	if n := a.get(fmt.Sprintf("job_templates/%d/jobs/", f.publish)).count(); n != 1 {
		t.Errorf("build ran %d times", n)
	}

	// The kept job still belongs to the run it was launched by.
	src := must(t, a.get(fmt.Sprintf("jobs/%d/", buildJob)), 200).Body["summary_fields"].(map[string]any)["source_workflow_job"].(map[string]any)
	if src["id"] != float64(first) {
		t.Errorf("build's workflow job: %v, want %d", src, first)
	}

	// A plain relaunch still runs everything.
	whole := f.relaunch(t, a, first, map[string]any{})
	f.wait(t, whole, "successful")
	if id, _, kept := stepJob(t, f.nodeByID(t, whole), "build"); id == buildJob || kept {
		t.Error("a plain relaunch kept the build")
	}

	for _, tc := range []struct {
		job   int64
		nodes any
		says  string
	}{
		{third, "failed", "succeeded"},
		{first, "some", "not a valid choice"},
	} {
		if r := must(t, a.post(fmt.Sprintf("workflow_jobs/%d/relaunch/", tc.job), map[string]any{"nodes": tc.nodes}), 400); !strings.Contains(fmt.Sprint(r.Body["nodes"]), tc.says) {
			t.Errorf("relaunching %d with %v: %v", tc.job, tc.nodes, r.Body)
		}
	}
}

// An approval already given stands only for those who could give it.
func TestWorkflowRelaunchApprovals(t *testing.T) {
	f := newRelaunchFixture(t)
	a := f.a
	wf := f.wfjt(t, nil)
	build := f.node(t, wf, f.publish, map[string]any{"identifier": "build"})
	gate := f.approval(t, wf, "Go live", 0)
	deploy := f.node(t, wf, f.flaky, map[string]any{"identifier": "deploy"})
	f.link(t, build, "success", gate)
	f.link(t, gate, "success", deploy)
	dev, devID := newUser(t, a)
	grant(t, a, "WorkflowJobTemplate Execute", devID, wf)
	ops, opsID := newUser(t, a)
	grant(t, a, "WorkflowJobTemplate Execute", opsID, wf)
	grant(t, a, "WorkflowJobTemplate Approve", opsID, wf)

	first := int64(must(t, dev.post(fmt.Sprintf("workflow_job_templates/%d/launch/", wf), nil), 201).Body["workflow_job"].(float64))
	approval := int64(waitApproval(t, a, first)["id"].(float64))
	must(t, ops.post(fmt.Sprintf("workflow_approvals/%d/approve/", approval), nil), 204)
	f.wait(t, first, "failed")

	failed := map[string]any{"nodes": "failed"}
	if r := must(t, dev.post(fmt.Sprintf("workflow_jobs/%d/relaunch/", first), failed), 403); !strings.Contains(fmt.Sprint(r.Body["detail"]), `"Go live"`) {
		t.Errorf("refusal: %v", r.Body)
	}

	// Canceled while it waits: the approval is asked for again.
	whole := f.relaunch(t, dev, first, nil)
	waitApproval(t, a, whole)
	must(t, a.post(fmt.Sprintf("workflow_jobs/%d/cancel/", whole), nil), 202)
	f.wait(t, whole, "canceled")
	again := f.relaunch(t, dev, whole, failed)
	waitApproval(t, a, again)
	buildJob, _, kept := stepJob(t, f.nodeByID(t, again), "build")
	if !kept {
		t.Error("the build ran again")
	}
	// The run would build again without the job it keeps.
	must(t, a.delete(fmt.Sprintf("jobs/%d/", buildJob)), 403)
	must(t, a.post(fmt.Sprintf("workflow_jobs/%d/cancel/", again), nil), 202)
	f.wait(t, again, "canceled")

	f.fix(t, "deploy")
	done := f.relaunch(t, ops, first, failed)
	f.wait(t, done, "successful")
	pending := 0
	for _, n := range f.jobNodes(t, done) {
		if job := nodeJob(n); job["type"] == "workflow_approval" && job["id"] != float64(approval) {
			pending++
		}
	}
	if pending != 0 {
		t.Error("the approval already given was asked for again")
	}
	must(t, a.delete(fmt.Sprintf("jobs/%d/", buildJob)), 204)
}

// A workflow's relaunch is checked by the launch policies, a nested one's too.
func TestWorkflowRelaunchPolicies(t *testing.T) {
	f := newRelaunchFixture(t)
	a := f.a
	inner := f.wfjt(t, map[string]any{"name": uniq("inner")})
	f.node(t, inner, f.flaky, map[string]any{"identifier": "flaky", "extra_data": map[string]any{"what": "inner"}})
	wf := f.wfjt(t, map[string]any{"name": uniq("outer")})
	must(t, a.post(fmt.Sprintf("workflow_job_templates/%d/survey_spec/", wf), map[string]any{"name": "s", "description": "", "spec": []any{
		map[string]any{"question_name": "Token", "variable": "api_token", "type": "password", "required": true, "default": ""}}}), 200)
	must(t, a.patch(fmt.Sprintf("workflow_job_templates/%d/", wf), map[string]any{"survey_enabled": true}), 200)
	first := f.node(t, wf, f.show, map[string]any{"identifier": "first"})
	f.link(t, first, "success", f.node(t, wf, inner, map[string]any{"identifier": "nested"}))

	policy := func(template int64, name, mode, condition string) int64 {
		id := must(t, a.post("launch_policies/", map[string]any{"name": name, "organization": f.org, "mode": mode, "condition": condition}), 201).id()
		must(t, a.post(fmt.Sprintf("workflow_job_templates/%d/launch_policies/", template), map[string]any{"id": id}), 204)
		return id
	}
	noRelaunch, sees, noInner := uniq("no-relaunch"), uniq("sees-the-token"), uniq("no-inner")
	outerPolicy := policy(wf, noRelaunch, "enforce", `launch.launch_type == "relaunch"`)
	policy(wf, sees, "shadow", `launch.extra_vars.api_token != "$encrypted$"`)

	run := f.launch(t, wf, map[string]any{"extra_vars": map[string]any{"api_token": "s3cr3t-answer"}})
	f.wait(t, run, "failed")
	for _, body := range []map[string]any{{}, {"nodes": "failed"}} {
		refusedBy(t, a.post(fmt.Sprintf("workflow_jobs/%d/relaunch/", run), body), noRelaunch)
	}
	if n := must(t, a.get(fmt.Sprintf("workflow_job_templates/%d/workflow_jobs/", wf)), 200).count(); n != 1 {
		t.Fatalf("a refused relaunch made a job: %d in all", n)
	}

	must(t, a.patch(fmt.Sprintf("launch_policies/%d/", outerPolicy), map[string]any{"mode": "shadow"}), 200)
	innerPolicy := policy(inner, noInner, "enforce", fmt.Sprintf("launch.template.id == %d && launch.workflow.id != 0", inner))
	f.fix(t, "inner")
	second := f.relaunch(t, a, run, map[string]any{"nodes": "failed"})
	f.wait(t, second, "failed")
	got := policyOutcomes(t, a, fmt.Sprintf("workflow_jobs/%d/launch_policy_decisions/", second))
	wantPolicyOutcome(t, got, noRelaunch, "would_refuse")
	wantPolicyOutcome(t, got, sees, "allowed")
	refused, status, _ := stepJob(t, f.nodeByID(t, second), "nested")
	if r := a.get(fmt.Sprintf("workflow_jobs/%d/", refused)); status != "failed" || !strings.Contains(fmt.Sprint(r.Body["job_explanation"]), noInner) {
		t.Fatalf("the nested workflow: %s %v", status, r.Body["job_explanation"])
	}

	must(t, a.delete(fmt.Sprintf("launch_policies/%d/", innerPolicy)), 204)
	third := f.relaunch(t, a, second, map[string]any{"nodes": "failed"})
	f.wait(t, third, "successful")
	if _, _, kept := stepJob(t, f.nodeByID(t, third), "first"); !kept {
		t.Error("the first step ran again")
	}
}
