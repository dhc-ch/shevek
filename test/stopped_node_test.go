package test

import (
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/dhc-ch/shevek/internal/jobs"
	"github.com/dhc-ch/shevek/internal/resources"
)

// Each upgrade in Kubernetes replaces the replicas: a job launched right
// after must not go to the one that has just stopped.
func TestStoppedNode(t *testing.T) {
	a := adminClient(t)
	ctx := t.Context()
	// Before "test-node" in the alphabet, and idle: the one a container
	// group's job would go to.
	host := uniq("a-stopped-node")
	t.Cleanup(func() { resources.DeprovisionInstance(context.Background(), app, io.Discard, host) })
	if err := resources.Rejoin(ctx, app, host); err != nil {
		t.Fatal(err)
	}
	node := func() map[string]any {
		t.Helper()
		return must(t, a.get("instances/?hostname="+host), 200).results()[0]
	}
	if n := node(); n["node_state"] != "ready" || n["capacity"].(float64) <= 0 {
		t.Fatalf("started: %v", n)
	}

	m := jobs.New(app)
	m.Node = host
	running, stop := context.WithCancel(ctx)
	m.Start(running)
	stop()
	m.Wait()
	if n := node(); n["node_state"] != "unavailable" || n["capacity"] != float64(0) || n["errors"] != jobs.StoppedError {
		t.Errorf("stopped: state %v, capacity %v, errors %v", n["node_state"], n["capacity"], n["errors"])
	}

	org := newOrg(t, a)
	inv := must(t, a.post("inventories/", map[string]any{"name": uniq("inv"), "organization": org}), 201).id()
	must(t, a.post("hosts/", map[string]any{"name": "h1", "inventory": inv}), 201)
	cred := must(t, a.post("credentials/", map[string]any{"name": uniq("ssh"), "organization": org, "credential_type": credType(t, a, "ssh"),
		"inputs": map[string]any{"username": "u"}}), 201).id()
	pods := must(t, a.post("instance_groups/", map[string]any{"name": uniq("pods"), "is_container_group": true}), 201).id()
	must(t, a.post(fmt.Sprintf("inventories/%d/instance_groups/", inv), map[string]any{"id": pods}), 204)
	cmd := must(t, a.post("ad_hoc_commands/", map[string]any{"inventory": inv, "credential": cred, "module_name": "ping"}), 201).id()
	// It fails, as there is no Kubernetes here. What counts is which node took it.
	job := waitJobFor(t, a, fmt.Sprintf("ad_hoc_commands/%d/", cmd), 30*time.Second)
	if job.Body["controller_node"] != "test-node" {
		t.Errorf("a container group's job went to %v: %v, %v", job.Body["controller_node"], job.Body["status"], job.Body["job_explanation"])
	}
}

// A job that a node was given and never started runs on another one.
func TestJobOfAStoppedNodeRunsElsewhere(t *testing.T) {
	a := adminClient(t)
	ctx := t.Context()
	host := uniq("gone-node")
	t.Cleanup(func() { resources.DeprovisionInstance(context.Background(), app, io.Discard, host) })
	if err := resources.Rejoin(ctx, app, host); err != nil {
		t.Fatal(err)
	}
	// Alive, but disabled: only this test gives it a job.
	if _, err := app.DB.Exec(ctx, "UPDATE instances SET enabled = false WHERE hostname = $1", host); err != nil {
		t.Fatal(err)
	}
	st := must(t, a.get("system_job_templates/?job_type=cleanup_tokens"), 200).results()
	if len(st) != 1 {
		t.Fatalf("system job templates: %v", st)
	}
	id := must(t, a.post(fmt.Sprintf("system_job_templates/%d/launch/", int64(st[0]["id"].(float64))), nil), 201).id()
	path := fmt.Sprintf("system_jobs/%d/", id)
	if s := waitJob(t, a, path).Body["status"]; s != "successful" {
		t.Fatalf("the job: %v", s)
	}
	// given makes it a job that host was given and has not started.
	given := func() {
		t.Helper()
		if _, err := app.DB.Exec(ctx, `UPDATE unified_jobs SET status = 'waiting', controller_node = $2, execution_node = $2, started = NULL, finished = NULL
			WHERE id = $1`, id, host); err != nil {
			t.Fatal(err)
		}
	}
	ranElsewhere := func(when string) {
		t.Helper()
		j := waitJobFor(t, a, path, 20*time.Second).Body
		if j["status"] != "successful" || j["controller_node"] != "test-node" {
			t.Errorf("%s: %v on %v: %v", when, j["status"], j["controller_node"], j["job_explanation"])
		}
	}

	given()
	time.Sleep(2500 * time.Millisecond)
	if s := must(t, a.get(path), 200).Body["status"]; s != "waiting" {
		t.Errorf("its node is there: %v", s)
	}
	if _, err := app.DB.Exec(ctx, "UPDATE instances SET last_seen = now() - interval '3 minutes' WHERE hostname = $1", host); err != nil {
		t.Fatal(err)
	}
	ranElsewhere("its node is lost")

	if _, err := app.DB.Exec(ctx, "UPDATE instances SET last_seen = now(), node_state = 'unavailable' WHERE hostname = $1", host); err != nil {
		t.Fatal(err)
	}
	given()
	ranElsewhere("its node has stopped")

	if _, err := app.DB.Exec(ctx, "UPDATE instances SET node_state = 'ready' WHERE hostname = $1", host); err != nil {
		t.Fatal(err)
	}
	given()
	restarted := jobs.New(app)
	restarted.Node = host
	restarted.FailOrphans(ctx)
	j := must(t, a.get(path), 200).Body
	if j["status"] == "failed" {
		t.Errorf("its node restarted: %v", j["job_explanation"])
	}
	waitJobFor(t, a, path, 20*time.Second)
}
