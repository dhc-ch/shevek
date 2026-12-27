// Package ansible runs playbooks, ad hoc commands and inventory imports with
// ansible-runner. It implements ansible-runner's streaming protocol
// (transmit / worker / process), so the same byte stream drives a local
// process, an execution environment container or a remote node.
package ansible

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Mount adds a directory to the transmitted private data dir under Prefix
// (e.g. a shared project checkout as "project") without copying it first.
type Mount struct {
	Prefix string
	Path   string
}

// errPacking marks Transmit's errors in reading the job's files, rather than
// in sending them, which also fails when the worker ends early.
var errPacking = errors.New("packing the job's files")

// Transmit writes the stream ansible-runner worker expects on stdin:
// {"kwargs": ...}, {"zipfile": N} followed by the base64 zip of the private
// data directory, then {"eof": true}.
func Transmit(w io.Writer, kwargs map[string]any, privateDataDir string, mounts ...Mount) error {
	bw := bufio.NewWriter(w)
	b, err := json.Marshal(map[string]any{"kwargs": kwargs})
	if err != nil {
		return err
	}
	if _, err := bw.Write(append(b, '\n')); err != nil {
		return err
	}
	if privateDataDir != "" {
		var zbuf bytes.Buffer
		if err := zipDirs(&zbuf, append([]Mount{{Path: privateDataDir}}, mounts...)); err != nil {
			return fmt.Errorf("%w: %w", errPacking, err)
		}
		fmt.Fprintf(bw, "{\"zipfile\": %d}\n", zbuf.Len())
		enc := base64.NewEncoder(base64.StdEncoding, bw)
		if _, err := enc.Write(zbuf.Bytes()); err != nil {
			return err
		}
		if err := enc.Close(); err != nil {
			return err
		}
	}
	if _, err := bw.WriteString("{\"eof\": true}\n"); err != nil {
		return err
	}
	return bw.Flush()
}

func zipDirs(w io.Writer, mounts []Mount) error {
	zw := zip.NewWriter(w)
	for _, m := range mounts {
		if err := zipDir(zw, m.Path, m.Prefix); err != nil {
			return err
		}
	}
	return zw.Close()
}

// zipDir reads dir through an os.Root, so a file swapped for a symlink
// between the walk and the read cannot make it read outside dir (damhau/awxnext#142).
func zipDir(zw *zip.Writer, dir, prefix string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".git" && name != "." {
			// Project checkouts carry a .git file/dir that jobs do not need.
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if name == "." && prefix == "" {
			return nil
		}
		info, err := root.Lstat(name)
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = path.Join(prefix, name)
		if d.IsDir() {
			hdr.Name += "/"
			_, err := zw.CreateHeader(hdr)
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			// Store symlinks as links (ansible-runner restores them).
			target, err := root.Readlink(name)
			if err != nil {
				return err
			}
			hdr.Method = zip.Store
			fw, err := zw.CreateHeader(hdr)
			if err != nil {
				return err
			}
			_, err = fw.Write([]byte(target))
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		hdr.Method = zip.Deflate
		fw, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		f, err := root.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(fw, f)
		return err
	})
}

// StreamMessage is one decoded line of ansible-runner worker output.
type StreamMessage struct {
	// Status messages: {"status": "...", "runner_ident": ...}
	Status string
	RC     *int
	// Event is set for job events.
	Event map[string]any
}

// A job writes this stream, and can write anything in it: these keep it from
// filling the server's memory or disk.
var (
	maxStreamLine int   = 256 << 20
	maxArtifacts  int64 = 4 << 30
)

func readLine(br *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		part, err := br.ReadSlice('\n')
		if len(line)+len(part) > maxStreamLine {
			return nil, fmt.Errorf("the job's output has a line of more than %d bytes", maxStreamLine)
		}
		line = append(line, part...)
		if !errors.Is(err, bufio.ErrBufferFull) {
			return line, err
		}
	}
}

// Process reads ansible-runner worker output, calling onMsg for statuses and
// events, and unpacks the returned artifacts zip into artifactsDir.
func Process(r io.Reader, artifactsDir string, onMsg func(StreamMessage)) error {
	br := bufio.NewReaderSize(r, 1<<20)
	for {
		line, err := readLine(br)
		if len(bytes.TrimSpace(line)) > 0 {
			var data map[string]any
			if jerr := json.Unmarshal(line, &data); jerr != nil {
				// Non-JSON output (e.g. container runtime noise): surface it as verbose output.
				onMsg(StreamMessage{Event: map[string]any{"event": "verbose", "stdout": strings.TrimRight(string(line), "\r\n")}})
			} else if size, ok := data["zipfile"]; ok {
				n, _ := size.(float64)
				if err := unzipStream(br, int64(n), artifactsDir); err != nil {
					return fmt.Errorf("reading artifacts: %w", err)
				}
			} else if _, ok := data["eof"]; ok {
				return nil
			} else if st, ok := data["status"].(string); ok {
				msg := StreamMessage{Status: st}
				if rc, ok := data["rc"].(float64); ok {
					v := int(rc)
					msg.RC = &v
				}
				onMsg(msg)
			} else if ev, ok := data["event"]; ok && ev != "keepalive" {
				// Keepalives (AWX_RUNNER_KEEPALIVE_SECONDS) only keep the stream open.
				onMsg(StreamMessage{Event: data})
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func unzipStream(r io.Reader, size int64, dest string) error {
	if size < 0 || size > maxArtifacts {
		return fmt.Errorf("a zip of %d bytes, when at most %d are accepted", size, maxArtifacts)
	}
	// size is the decoded zip length; base64 text is 4 bytes per 3 decoded (padded).
	encLen := ((size + 2) / 3) * 4
	content := base64.NewDecoder(base64.StdEncoding, io.LimitReader(r, encLen))
	if dest == "" {
		_, err := io.Copy(io.Discard, content)
		return err
	}
	spool, err := os.CreateTemp(filepath.Dir(dest), "artifacts-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(spool.Name())
	defer spool.Close()
	n, err := io.Copy(spool, content)
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(spool, n)
	if err != nil {
		return err
	}
	left := maxArtifacts
	for _, f := range zr.File {
		name := filepath.Clean(f.Name)
		if strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			continue
		}
		target := filepath.Join(dest, name)
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode().Perm()|0o600)
		if err != nil {
			rc.Close()
			return err
		}
		n, err := io.Copy(out, io.LimitReader(rc, left+1))
		rc.Close()
		out.Close()
		if err != nil {
			return err
		}
		if left -= n; left < 0 {
			return fmt.Errorf("more than %d bytes of files", maxArtifacts)
		}
	}
	return nil
}
