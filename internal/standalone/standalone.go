// Package standalone runs Shevek on one machine without Docker, Kubernetes or
// a database to install: a PostgreSQL that the binary holds, a secret key and
// Ansible, all kept in one data folder.
package standalone

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/jackc/pgx/v5"

	"github.com/dhc-ch/shevek/internal/db"
)

const database = "shevek"

// ErrRunning is returned to a server whose data folder another one uses.
var ErrRunning = errors.New("Shevek already runs on this data folder")

// Install is a data folder whose PostgreSQL runs.
type Install struct {
	Dir string
	// SecretKey is the key that the stored secrets' master key is derived from.
	SecretKey string
	Postgres  *Postgres
	// lock is held by the process that started PostgreSQL. Other commands
	// find it taken, and use the server that is running.
	lock *os.File
}

// DefaultDir is the data folder of a user who names none.
func DefaultDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "shevek")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "share", "shevek")
}

// Open starts the PostgreSQL of a data folder, which it makes on the first
// start, or joins the one another process started. A server cannot join.
func Open(ctx context.Context, dir string, server bool, say func(string, ...any)) (*Install, error) {
	if dir == "" {
		return nil, errors.New("this user has no home folder: name a data folder with --data")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	switch {
	case len(bundle) == 0:
		return nil, errors.New("this build of Shevek has no PostgreSQL inside: use the binary of a release's archive (https://github.com/dhc-ch/shevek/releases), or `shevek serve` with a PostgreSQL of yours")
	case os.Geteuid() == 0:
		return nil, errors.New("PostgreSQL refuses to run as root: start Shevek as another user (docs/install.md has a systemd service)")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	pg := &Postgres{data: filepath.Join(dir, "database"), run: filepath.Join(dir, "run"), logs: filepath.Join(dir, "logs")}
	in := &Install{Dir: dir, Postgres: pg}
	if in.lock, err = os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600); err != nil {
		return nil, err
	}
	switch err := syscall.Flock(int(in.lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); {
	case errors.Is(err, syscall.EWOULDBLOCK):
		in.lock.Close()
		in.lock = nil
		if server {
			return nil, fmt.Errorf("%w: %s", ErrRunning, dir)
		}
		if in.SecretKey, err = secretKey(dir); err != nil {
			return nil, err
		}
		return in, pg.unpack(filepath.Join(dir, "postgres"))
	case err != nil:
		in.lock.Close()
		return nil, fmt.Errorf("locking %s: %w", dir, err)
	}
	if err := in.start(ctx, say); err != nil {
		in.Close()
		return nil, err
	}
	return in, nil
}

func (in *Install) start(ctx context.Context, say func(string, ...any)) error {
	pg := in.Postgres
	key, err := secretKey(in.Dir)
	if err != nil {
		return err
	}
	in.SecretKey = key
	// Private even in a data folder that others can open.
	for _, name := range []string{"projects", "jobs"} {
		if err := os.MkdirAll(filepath.Join(in.Dir, name), 0o700); err != nil {
			return err
		}
	}
	if !exists(pg.data) {
		say("Making a database in %s", in.Dir)
	}
	if err := pg.unpack(filepath.Join(in.Dir, "postgres")); err != nil {
		return err
	}
	if err := pg.Start(ctx); err != nil {
		return err
	}
	if err := db.EnsureDatabase(ctx, pg.URL(database)); err != nil {
		return fmt.Errorf("creating the database: %w", err)
	}
	if err := in.refreshCollation(ctx, say); err != nil {
		return fmt.Errorf("rebuilding the indexes: %w", err)
	}
	pg.removeOthers()
	return nil
}

// refreshCollation rebuilds the indexes when the PostgreSQL that made them
// sorted text with another version of ICU: they would miss rows.
func (in *Install) refreshCollation(ctx context.Context, say func(string, ...any)) error {
	conn, err := pgx.Connect(ctx, in.URL())
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	var changed bool
	if err := conn.QueryRow(ctx, `SELECT datcollversion IS DISTINCT FROM pg_database_collation_actual_version(oid)
		FROM pg_database WHERE datname = current_database()`).Scan(&changed); err != nil || !changed {
		return err
	}
	say("Rebuilding the database's indexes, for its new version")
	if _, err := conn.Exec(ctx, "REINDEX DATABASE "+database); err != nil {
		return err
	}
	_, err = conn.Exec(ctx, "ALTER DATABASE "+database+" REFRESH COLLATION VERSION")
	return err
}

// URL is the database's connection URL.
func (in *Install) URL() string { return in.Postgres.URL(database) }

// Close stops the PostgreSQL that Open started.
func (in *Install) Close() {
	if in.lock == nil {
		return
	}
	in.Postgres.Stop()
	in.lock.Close()
}

// secretKey reads the folder's key, or makes it before the database. A database
// without its key is refused: a new key could not read the stored secrets.
func secretKey(dir string) (string, error) {
	if os.Getenv("SHEVEK_SECRET_KEY") != "" || !slices.Contains([]string{"", "local"}, os.Getenv("SHEVEK_KMS")) {
		return os.Getenv("SHEVEK_SECRET_KEY"), nil
	}
	path := filepath.Join(dir, "secret-key")
	b, err := os.ReadFile(path)
	if err == nil {
		if key := strings.TrimSpace(string(b)); key != "" {
			return key, nil
		}
		return "", fmt.Errorf("%s is empty: put the key back, or set SHEVEK_SECRET_KEY", path)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if exists(filepath.Join(dir, "database")) {
		return "", fmt.Errorf("%s is missing, and the stored secrets can't be read without it: put it back, or set SHEVEK_SECRET_KEY to the key this database was made with", path)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	key := hex.EncodeToString(raw)
	return key, writeSynced(path, key+"\n")
}

// writeSynced writes a new file and waits until the disk has it.
func writeSynced(path, content string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(content)
	return errors.Join(err, f.Sync(), f.Close())
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
