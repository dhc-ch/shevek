package standalone

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSameAnsibleAsTheImage(t *testing.T) {
	b, err := os.ReadFile("../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ansiblePackages {
		if !strings.Contains(string(b), p) {
			t.Errorf("the Dockerfile does not install %s", p)
		}
	}
	for _, want := range []string{"astral-sh/uv:" + uvVersion + " ", "FROM python:" + pythonVersion + "-"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the Dockerfile has no %q", want)
		}
	}
}

func TestExtractUV(t *testing.T) {
	archive := func(names ...string) []byte {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		w := tar.NewWriter(z)
		for _, n := range names {
			if err := w.WriteHeader(&tar.Header{Name: n, Mode: 0o755, Size: 2, Typeflag: tar.TypeReg}); err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte("ok")); err != nil {
				t.Fatal(err)
			}
		}
		w.Close()
		z.Close()
		return b.Bytes()
	}
	dest := filepath.Join(t.TempDir(), "uv")
	if err := extractUV(archive("uv-x/uvx", "uv-x/uv"), dest); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(dest); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("%v %v", info, err)
	}
	if err := extractUV(archive("uv-x/uvx"), dest+"2"); err == nil {
		t.Fatal("an archive without uv was accepted")
	}
}

func TestAnsibleKeptWhenItsUpdateFails(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	saved := uvDownloads
	t.Cleanup(func() { uvDownloads = saved })
	uvDownloads = nil
	dir := t.TempDir()
	quiet := func(string, ...any) {}
	if _, err := EnsureAnsible(t.Context(), dir, quiet); err == nil || !strings.Contains(err.Error(), "install ansible-core and ansible-runner yourself") {
		t.Fatalf("no Ansible at all: %v", err)
	}
	old := filepath.Join(dir, "ansible", "venv-old")
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	if bin, err := EnsureAnsible(t.Context(), dir, quiet); err != nil || bin != filepath.Join(old, "bin") {
		t.Fatalf("%q %v", bin, err)
	}
	current := ansibleDir(filepath.Join(dir, "ansible"))
	if err := os.MkdirAll(current, 0o700); err != nil {
		t.Fatal(err)
	}
	if bin, err := EnsureAnsible(t.Context(), dir, quiet); err != nil || bin != filepath.Join(current, "bin") {
		t.Fatalf("%q %v", bin, err)
	}
	if exists(old) {
		t.Fatal("the previous version is still there")
	}
}
