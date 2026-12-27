package test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dhc-ch/shevek/internal/jobs"
	"github.com/dhc-ch/shevek/internal/runners/ansible"
)

// A job placed in a container group doesn't run on the server's node when
// its group can't be read.
func TestRunWithoutItsInstanceGroup(t *testing.T) {
	adminClient(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for name, c := range map[string]struct {
		ctx   context.Context
		group int64
	}{"deleted": {context.Background(), 1 << 40}, "unreadable": {ctx, 1}} {
		t.Run(name, func(t *testing.T) {
			run, err := ansible.NewRunFor(c.ctx, app, uniq("nogroup"), jobs.Row{"id": int64(1), "instance_group_id": c.group})
			if err == nil {
				run.Cleanup()
				t.Fatal("the run was placed on this node")
			}
			if !strings.Contains(err.Error(), "instance group") {
				t.Fatalf("error %q doesn't name the instance group", err)
			}
		})
	}
}

// Launch passwords that can't be read stop the job, without being quoted.
func TestUnreadableLaunchPasswords(t *testing.T) {
	adminClient(t)
	enc, err := app.Crypto.Encrypt(`{"credential_passwords": {"ssh_password": 73194}}`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ansible.LoadStartArgs(app, jobs.Row{"start_args": enc})
	if err == nil || strings.Contains(err.Error(), "73194") {
		t.Fatalf("got %v, want an error that doesn't quote the password", err)
	}
}

// When a job's files can't be sent to its worker, the job says so.
func TestJobFilesThatCannotBeSent(t *testing.T) {
	adminClient(t)
	runner := filepath.Join(t.TempDir(), "runner")
	if err := os.WriteFile(runner, []byte("#!/bin/sh\ncat > /dev/null\necho no input >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := *app.Cfg
	cfg.RunnerCommand, cfg.ContainerRuntime, cfg.JobsRoot = runner, "none", t.TempDir()
	a := *app
	a.Cfg = &cfg
	run, err := ansible.NewRun(&a, uniq("unsent"))
	if err != nil {
		t.Fatal(err)
	}
	defer run.Cleanup()
	run.Mounts = []ansible.Mount{{Prefix: "project", Path: filepath.Join(t.TempDir(), "missing")}}
	out := jobs.NewOutput(app.DB, 0, time.Now(), nil, nil, nil)
	_, err = run.Execute(context.Background(), &a, out)
	if err == nil || !strings.Contains(err.Error(), "packing the job's files") || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("got %v, want the error of the missing directory", err)
	}
}
