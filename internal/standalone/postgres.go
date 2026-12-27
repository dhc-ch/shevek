package standalone

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/ulikunitz/xz"
)

const (
	pgUser = "shevek"
	pgPort = "5432"
	// A Unix socket's path has at most 107 bytes, "/.s.PGSQL.5432" included.
	maxRunPath = 107 - len("/.s.PGSQL.5432")
)

// Text sorts and folds case as people expect in most languages, the same on
// every system: with the C library's rules, an upgrade of the system could
// change the order, and break the indexes.
var initOptions = []string{"--locale=C", "--locale-provider=icu", "--icu-locale=und", "--auth-host=reject"}

// tcpPort makes the server listen on this port of 127.0.0.1 instead of a
// socket. Only tests set it (also with -ldflags -X), where the sandbox they
// run in forbids Unix sockets: any user of the machine could connect.
var tcpPort string

// Postgres is the server the binary holds. It listens on a socket in a folder
// that only its user can open, so it has no password.
type Postgres struct {
	dir, data, run, logs string
	cmd                  *exec.Cmd
	exited               chan struct{}
	stderr               bytes.Buffer
}

// Tool is the path of a program of PostgreSQL.
func (p *Postgres) Tool(name string) string { return filepath.Join(p.dir, "bin", name) }

// Exited is closed when the server that Start started has stopped.
func (p *Postgres) Exited() <-chan struct{} { return p.exited }

// Logs is the folder of the server's log files, one per day of the week.
func (p *Postgres) Logs() string { return p.logs }

// URL is the connection URL of a database.
func (p *Postgres) URL(database string) string {
	host, port := p.run, pgPort
	if tcpPort != "" {
		host, port = "127.0.0.1", tcpPort
	}
	return "postgres:///" + database + "?" + url.Values{"host": {host}, "port": {port}, "user": {pgUser}, "sslmode": {"disable"}}.Encode()
}

// unpack puts the programs in a folder of root named after what the binary
// holds, so a new version of Shevek brings its own beside the old ones.
func (p *Postgres) unpack(root string) error {
	sum := sha256.Sum256(bundle)
	p.dir = filepath.Join(root, hex.EncodeToString(sum[:8]))
	if exists(p.dir) {
		return nil
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(root, "new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := unpack(bytes.NewReader(bundle), tmp); err != nil {
		return fmt.Errorf("unpacking PostgreSQL: %w", err)
	}
	// Another command can have been faster.
	if err := os.Rename(tmp, p.dir); err != nil && !exists(p.dir) {
		return err
	}
	return nil
}

func unpack(r io.Reader, dir string) error {
	x, err := xz.NewReader(r)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for t := tar.NewReader(x); ; {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = root.MkdirAll(filepath.Clean(h.Name), 0o755)
		case tar.TypeReg:
			err = unpackFile(root, h, t)
		default:
			err = fmt.Errorf("%s is neither a file nor a folder", h.Name)
		}
		if err != nil {
			return err
		}
	}
}

func unpackFile(root *os.Root, h *tar.Header, r io.Reader) error {
	f, err := root.OpenFile(filepath.Clean(h.Name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, h.FileInfo().Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return errors.Join(err, f.Close())
}

// removeOthers removes the programs of other versions of Shevek.
func (p *Postgres) removeOthers() {
	root := filepath.Dir(p.dir)
	entries, err := os.ReadDir(root)
	if err != nil {
		slog.Warn("removing the previous PostgreSQL", "err", err)
		return
	}
	for _, e := range entries {
		if path := filepath.Join(root, e.Name()); path != p.dir {
			if err := os.RemoveAll(path); err != nil {
				slog.Warn("removing the previous PostgreSQL", "err", err)
			}
		}
	}
}

// env leaves the user's PostgreSQL variables out: PGPORT or PGOPTIONS would
// change the server.
func env() []string {
	return []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "LC_ALL=C"}
}

// initialize makes the database's files, in a folder that takes its name only
// once they are complete.
func (p *Postgres) initialize(ctx context.Context) error {
	tmp := p.data + ".new"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	args := append([]string{"-D", tmp, "--username=" + pgUser, "--encoding=UTF8", "--auth-local=trust", "--data-checksums", "--no-instructions"}, initOptions...)
	if tcpPort != "" {
		args = append(args, "--auth-host=trust")
	}
	cmd := exec.CommandContext(ctx, p.Tool("initdb"), args...)
	cmd.Env = env()
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("making the database: %w\n%s", err, bytes.TrimSpace(out))
	}
	return os.Rename(tmp, p.data)
}

// checkVersion refuses a database that this PostgreSQL can't open.
func (p *Postgres) checkVersion() error {
	have, err := os.ReadFile(filepath.Join(p.data, "PG_VERSION"))
	if err != nil {
		return fmt.Errorf("%s is not a PostgreSQL database: %w", p.data, err)
	}
	mine, err := os.ReadFile(filepath.Join(p.dir, "VERSION"))
	if err != nil {
		return err
	}
	major, _, _ := strings.Cut(strings.TrimSpace(string(mine)), ".")
	if v := strings.TrimSpace(string(have)); v != major {
		return fmt.Errorf("the database in %s is PostgreSQL %s's, and this Shevek has PostgreSQL %s: back it up with the Shevek that made it, and restore it in a new data folder (docs/backup.md)", p.data, v, major)
	}
	return nil
}

// Start starts the server, and waits until it answers.
func (p *Postgres) Start(ctx context.Context) error {
	if tcpPort == "" && len(p.run) > maxRunPath {
		return fmt.Errorf("the path of the data folder is too long for PostgreSQL's socket: %s has %d characters, and can have %d. Choose another with --data", p.run, len(p.run), maxRunPath)
	}
	if !exists(p.data) {
		if err := p.initialize(ctx); err != nil {
			return err
		}
	}
	if err := p.checkVersion(); err != nil {
		return err
	}
	for _, d := range []string{p.run, p.logs} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	// A server that was killed leaves its PostgreSQL stopping.
	for deadline := time.Now().Add(30 * time.Second); ; {
		if err := p.launch(); err != nil {
			return err
		}
		err := p.wait(ctx)
		if err == nil {
			return nil
		}
		p.Stop()
		if !strings.Contains(p.stderr.String(), "already exists") || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (p *Postgres) args() []string {
	args := []string{"-D", p.data}
	settings := []string{
		"listen_addresses=", "unix_socket_directories=" + p.run, "unix_socket_permissions=0700", "port=" + pgPort,
		"logging_collector=on", "log_directory=" + p.logs, "log_filename=postgresql-%a.log", "log_file_mode=0600",
		"log_rotation_age=1d", "log_rotation_size=0", "log_truncate_on_rotation=on",
	}
	if tcpPort != "" {
		settings = append(settings, "listen_addresses=127.0.0.1", "unix_socket_directories=", "port="+tcpPort)
	}
	for _, s := range settings {
		args = append(args, "-c", s)
	}
	return args
}

func (p *Postgres) launch() error {
	p.stderr.Reset()
	p.cmd = exec.Command(p.Tool("postgres"), p.args()...)
	p.cmd.Env = env()
	p.cmd.Stderr = &p.stderr
	p.cmd.SysProcAttr = ownGroup()
	p.exited = make(chan struct{})
	started := make(chan error, 1)
	go func() {
		// Linux sends Pdeathsig when the thread that started the process
		// ends: this one stays until PostgreSQL does.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		err := p.cmd.Start()
		started <- err
		if err == nil {
			_ = p.cmd.Wait()
		}
		close(p.exited)
	}()
	if err := <-started; err != nil {
		return fmt.Errorf("starting PostgreSQL: %w", err)
	}
	return nil
}

// wait waits until the server answers. After a crash it first replays its
// journal, however long that takes.
func (p *Postgres) wait(ctx context.Context) error {
	slow := time.NewTicker(15 * time.Second)
	defer slow.Stop()
	for {
		conn, err := pgx.Connect(ctx, p.URL("postgres"))
		if err == nil {
			return conn.Close(ctx)
		}
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code != "57P03" {
			return fmt.Errorf("connecting to PostgreSQL: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-p.exited:
			return fmt.Errorf("PostgreSQL did not start (%s). Its log is in %s\n%s", p.cmd.ProcessState, p.logs, strings.TrimSpace(p.stderr.String()))
		case <-slow.C:
			slog.Info("waiting for PostgreSQL to be ready", "log", p.logs)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// Stop ends the connections, writes everything to disk and stops the server.
func (p *Postgres) Stop() {
	if p.cmd == nil || p.cmd.Process == nil {
		return
	}
	for _, s := range []struct {
		signal syscall.Signal
		wait   time.Duration
	}{{syscall.SIGINT, time.Minute}, {syscall.SIGQUIT, 10 * time.Second}, {syscall.SIGKILL, 10 * time.Second}} {
		if err := p.cmd.Process.Signal(s.signal); err != nil && !errors.Is(err, os.ErrProcessDone) {
			slog.Error("stopping PostgreSQL", "err", err)
		}
		select {
		case <-p.exited:
			return
		case <-time.After(s.wait):
			slog.Warn("PostgreSQL is slow to stop", "signal", s.signal.String(), "log", p.logs)
		}
	}
}
