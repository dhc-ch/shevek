package standalone

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ansiblePackages are the all-in-one image's: a test compares them.
var ansiblePackages = []string{"ansible-core==2.20.10", "ansible-runner==2.4.3", "cryptography<51"}

const (
	pythonVersion  = "3.14"
	uvVersion      = "0.14.0"
	uvMaxSize      = 200 << 20
	ansibleTimeout = 15 * time.Minute
)

type download struct{ url, sha256 string }

// uv installs a Python of its own, so that the system's version, or its
// absence, does not matter. These builds are static.
var uvDownloads = map[string]download{
	"amd64": {"https://github.com/astral-sh/uv/releases/download/" + uvVersion + "/uv-x86_64-unknown-linux-musl.tar.gz",
		"faea6f7a44be208b108a0356a889cad02491e558920276c8622cf8c9d2caca08"},
	"arm64": {"https://github.com/astral-sh/uv/releases/download/" + uvVersion + "/uv-aarch64-unknown-linux-musl.tar.gz",
		"b2e6fd5c9810c7a510850c23d53b673c46c38cbdf88c20c20a4e2f2fcc6c699c"},
}

// EnsureAnsible returns the folder to add to the PATH so that jobs find
// Ansible, or nothing when it is on the PATH already. It installs it in the
// data folder on the first start, and when a new Shevek has other versions.
func EnsureAnsible(ctx context.Context, dir string, say func(string, ...any)) (string, error) {
	if onPath("ansible-runner") && onPath("ansible-playbook") {
		return "", nil
	}
	root := filepath.Join(dir, "ansible")
	want := ansibleDir(root)
	if exists(want) {
		removeSiblings(want)
		return filepath.Join(want, "bin"), nil
	}
	say("Installing Ansible in %s, from the internet: this takes a minute", root)
	if err := installAnsible(ctx, root, want); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if old, _ := filepath.Glob(filepath.Join(root, "venv-*")); len(old) > 0 {
			slog.Warn("the new version of Ansible could not be installed: jobs keep the previous one until the next start", "err", err)
			return filepath.Join(old[len(old)-1], "bin"), nil
		}
		return "", fmt.Errorf("installing Ansible: %w\nWithout internet access, install ansible-core and ansible-runner yourself, and start Shevek with both on its PATH", err)
	}
	removeSiblings(want)
	return filepath.Join(want, "bin"), nil
}

func ansibleDir(root string) string {
	sum := sha256.Sum256([]byte(pythonVersion + strings.Join(ansiblePackages, " ")))
	return filepath.Join(root, "venv-"+hex.EncodeToString(sum[:6]))
}

func installAnsible(ctx context.Context, root, want string) error {
	ctx, cancel := context.WithTimeout(ctx, ansibleTimeout)
	defer cancel()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(root, "tmp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	d, ok := uvDownloads[runtime.GOARCH]
	if !ok || runtime.GOOS != "linux" {
		return fmt.Errorf("no build of uv for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	uv := filepath.Join(tmp, "uv")
	if err := fetchUV(ctx, d, uv); err != nil {
		return err
	}
	// A folder that can move: it takes its name once it is complete.
	venv := filepath.Join(tmp, "venv")
	for _, args := range [][]string{
		{"venv", "--relocatable", "--managed-python", "--python", pythonVersion, venv},
		append([]string{"pip", "install", "--python", venv}, ansiblePackages...),
	} {
		cmd := exec.CommandContext(ctx, uv, args...)
		cmd.Env = append(os.Environ(), "UV_NO_CONFIG=1", "UV_CACHE_DIR="+filepath.Join(tmp, "cache"),
			"UV_PYTHON_INSTALL_DIR="+filepath.Join(root, "python"), "UV_PYTHON_INSTALL_BIN=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("uv %s: %w\n%s", args[0], err, bytes.TrimSpace(out))
		}
	}
	return os.Rename(venv, want)
}

func fetchUV(ctx context.Context, d download, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", d.url, resp.Status)
	}
	archive, err := io.ReadAll(io.LimitReader(resp.Body, uvMaxSize))
	if err != nil {
		return fmt.Errorf("%s: %w", d.url, err)
	}
	if sum := sha256.Sum256(archive); hex.EncodeToString(sum[:]) != d.sha256 {
		return fmt.Errorf("%s: not the file expected (SHA-256 %x)", d.url, sum)
	}
	return extractUV(archive, dest)
}

func extractUV(archive []byte, dest string) error {
	z, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	for t := tar.NewReader(z); ; {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("uv's archive has no uv")
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg || path.Base(h.Name) != "uv" {
			continue
		}
		f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, io.LimitReader(t, uvMaxSize))
		return errors.Join(err, f.Close())
	}
}

func onPath(program string) bool {
	_, err := exec.LookPath(program)
	return err == nil
}

// removeSiblings removes the previous versions of Ansible, and what an
// interrupted install left.
func removeSiblings(keep string) {
	for _, pattern := range []string{"venv-*", "tmp-*"} {
		others, _ := filepath.Glob(filepath.Join(filepath.Dir(keep), pattern))
		for _, p := range others {
			if p == keep {
				continue
			}
			if err := os.RemoveAll(p); err != nil {
				slog.Warn("removing the previous Ansible", "err", err)
			}
		}
	}
}
