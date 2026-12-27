// Package standalone tests `shevek standalone` from the outside, as someone
// who only has the binary: SHEVEK_TEST_STANDALONE_BIN is the binary, built with
// its PostgreSQL. CI compiles this test, and runs it on several distributions.
package standalone

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type output struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

type install struct {
	t              *testing.T
	bin, dir, addr string
	password       string
	cmd            *exec.Cmd
	out            *output
	exited         chan struct{}
}

func (in *install) command(args ...string) *exec.Cmd {
	return exec.Command(in.bin, append([]string{"standalone", "--data", in.dir}, args...)...)
}

// run runs a command on the install, and returns what it printed.
func (in *install) run(args ...string) (string, error) {
	out, err := in.command(args...).CombinedOutput()
	return string(out), err
}

func (in *install) start() {
	in.t.Helper()
	in.out, in.exited = &output{}, make(chan struct{})
	in.cmd = in.command("--listen", in.addr)
	in.cmd.Stdout, in.cmd.Stderr = in.out, in.out
	if err := in.cmd.Start(); err != nil {
		in.t.Fatal(err)
	}
	go func() { _ = in.cmd.Wait(); close(in.exited) }()
	in.t.Cleanup(func() { in.stop(syscall.SIGINT) })
	// The first start downloads Ansible.
	for deadline := time.Now().Add(6 * time.Minute); !strings.Contains(in.out.String(), "Shevek runs at http://"+in.addr); {
		select {
		case <-in.exited:
			in.t.Fatalf("it stopped:\n%s", in.out)
		case <-time.After(100 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			in.t.Fatalf("it did not start:\n%s", in.out)
		}
	}
	if m := regexp.MustCompile(`Sign in as admin, password (\S+)`).FindStringSubmatch(in.out.String()); m != nil {
		in.password = m[1]
	}
}

func (in *install) stop(s syscall.Signal) {
	in.t.Helper()
	_ = in.cmd.Process.Signal(s)
	select {
	case <-in.exited:
	case <-time.After(time.Minute):
		_ = in.cmd.Process.Kill()
		in.t.Fatalf("it did not stop:\n%s", in.out)
	}
}

func (in *install) call(method, path string, body any) map[string]any {
	in.t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		in.t.Fatal(err)
	}
	req, err := http.NewRequest(method, "http://"+in.addr+"/api/v2/"+path, bytes.NewReader(b))
	if err != nil {
		in.t.Fatal(err)
	}
	req.SetBasicAuth("admin", in.password)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		in.t.Fatalf("%v\n%s", err, in.out)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		in.t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); res.StatusCode >= 300 || err != nil {
		in.t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, raw)
	}
	return m
}

// finish waits for a job, which must succeed.
func (in *install) finish(path string) {
	in.t.Helper()
	for deadline := time.Now().Add(3 * time.Minute); ; time.Sleep(300 * time.Millisecond) {
		job := in.call("GET", path, nil)
		switch job["status"] {
		case "successful":
			return
		case "failed", "error", "canceled":
			in.t.Fatalf("%s: %v %v\n%s\n%s", path, job["status"], job["job_explanation"], in.call("GET", path+"stdout/?format=json", nil)["content"], in.out)
		}
		if time.Now().After(deadline) {
			in.t.Fatalf("%s did not finish: %v\n%s", path, job["status"], in.out)
		}
	}
}

func id(m map[string]any) string { return fmt.Sprint(m["id"]) }

func freeAddr(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return strings.Replace(l.Addr().String(), "127.0.0.1", "localhost", 1)
}

func playbooks(t *testing.T) string {
	dir := t.TempDir()
	site := fmt.Sprintf("- hosts: localhost\n  vars: {ansible_remote_tmp: %s}\n  tasks:\n    - ansible.builtin.command: echo it runs\n", t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "site.yml"), []byte(site), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "site.yml"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "site"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return "file://" + dir
}

func TestStandalone(t *testing.T) {
	bin := os.Getenv("SHEVEK_TEST_STANDALONE_BIN")
	if bin == "" {
		t.Skip("SHEVEK_TEST_STANDALONE_BIN is not set")
	}
	// A short path: PostgreSQL's socket is in it.
	root, err := os.MkdirTemp("", "shevek-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	in := &install{t: t, bin: bin, dir: filepath.Join(root, "data"), addr: freeAddr(t)}

	in.start()
	if in.password == "" {
		t.Fatalf("no password on the first start:\n%s", in.out)
	}
	in.call("PATCH", "settings/all/", map[string]any{"PROJECT_ALLOW_FILE_URLS": true})
	project := in.call("POST", "projects/", map[string]any{"name": "Demo", "organization": 1, "scm_type": "git", "scm_url": playbooks(t)})
	in.finish("project_updates/" + id(in.call("POST", "projects/"+id(project)+"/update/", nil)) + "/")
	inventory := in.call("POST", "inventories/", map[string]any{"name": "Demo", "organization": 1})
	template := in.call("POST", "job_templates/", map[string]any{"name": "Demo", "project": project["id"], "inventory": inventory["id"], "playbook": "site.yml"})
	launch := func() string {
		t.Helper()
		job := in.call("POST", "job_templates/"+id(template)+"/launch/", nil)
		in.finish("jobs/" + id(job) + "/")
		return id(job)
	}
	job := launch()

	t.Run("one server on a data folder", func(t *testing.T) {
		out, err := in.run("--listen", freeAddr(t))
		if err == nil || !strings.Contains(out, "already runs on this data folder") {
			t.Fatalf("a second server: %v\n%s", err, out)
		}
	})

	passphrase, backup := filepath.Join(root, "pass"), filepath.Join(root, "backup.tar.gz")
	if err := os.WriteFile(passphrase, []byte("a long enough passphrase"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := in.run("backup", "-o", backup, "--passphrase-file", passphrase); err != nil {
		t.Fatalf("backup while it runs: %v\n%s", err, out)
	}

	in.stop(syscall.SIGINT)
	if code := in.cmd.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit code %d:\n%s", code, in.out)
	}
	if _, err := os.Stat(filepath.Join(in.dir, "database", "postmaster.pid")); !os.IsNotExist(err) {
		t.Fatalf("PostgreSQL did not stop with it: %v", err)
	}
	if out, err := in.run("list-instances", "--no-color"); err != nil || !strings.Contains(out, "shevek") {
		t.Fatalf("a command while it is stopped: %v\n%s", err, out)
	}

	in.start()
	if strings.Contains(in.out.String(), "Sign in as") || strings.Contains(in.out.String(), "Installing Ansible") {
		t.Fatalf("the second start is not a first one:\n%s", in.out)
	}
	in.call("GET", "jobs/"+job+"/", nil)

	in.stop(syscall.SIGKILL)
	in.start()
	launch()
	in.stop(syscall.SIGTERM)

	restored := &install{t: t, bin: bin, dir: filepath.Join(root, "restored"), addr: freeAddr(t), password: in.password}
	if out, err := restored.run("restore", "--passphrase-file", passphrase, backup); err != nil {
		t.Fatalf("restore: %v\n%s", err, out)
	}
	restored.start()
	if strings.Contains(restored.out.String(), "Sign in as") {
		t.Fatalf("a new password for a restored install:\n%s", restored.out)
	}
	restored.call("GET", "jobs/"+job+"/", nil)
}

// Without its key, the stored secrets are lost: a new one must not hide that.
func TestMissingSecretKey(t *testing.T) {
	bin := os.Getenv("SHEVEK_TEST_STANDALONE_BIN")
	if bin == "" {
		t.Skip("SHEVEK_TEST_STANDALONE_BIN is not set")
	}
	root, err := os.MkdirTemp("", "shevek-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	in := &install{t: t, bin: bin, dir: filepath.Join(root, "data")}
	if out, err := in.run("migrate"); err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}
	if err := os.Remove(filepath.Join(in.dir, "secret-key")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := in.command("migrate")
	out, err := exec.CommandContext(ctx, cmd.Path, cmd.Args[1:]...).CombinedOutput()
	if err == nil || !strings.Contains(string(out), "secret-key is missing") {
		t.Fatalf("%v\n%s", err, out)
	}
}
