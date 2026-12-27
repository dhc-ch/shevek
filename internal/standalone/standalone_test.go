//go:build standalone

package standalone

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/jackc/pgx/v5"
)

// folder is a data folder, its path short enough for PostgreSQL's socket.
func folder(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "shevek-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if l, err := net.Listen("unix", filepath.Join(dir, "probe")); err == nil {
		l.Close()
		return dir
	} else if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, tcpPort, _ = net.SplitHostPort(l.Addr().String())
	t.Cleanup(func() { tcpPort = "" })
	return dir
}

func open(t *testing.T, dir string, server bool) *Install {
	t.Helper()
	in, err := Open(t.Context(), dir, server, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(in.Close)
	return in
}

func query[T any](t *testing.T, in *Install, sql string) (v T) {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), in.URL())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	if err := conn.QueryRow(t.Context(), sql).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func TestJoinAndReopen(t *testing.T) {
	dir := folder(t)
	in := open(t, dir, true)
	query[int](t, in, "WITH t AS (SELECT 1) SELECT * FROM t")
	if _, err := Open(t.Context(), dir, true, t.Logf); !errors.Is(err, ErrRunning) {
		t.Fatalf("a second server: %v", err)
	}
	joined := open(t, dir, false)
	if joined.SecretKey != in.SecretKey || len(in.SecretKey) != 64 {
		t.Fatalf("keys %q and %q", in.SecretKey, joined.SecretKey)
	}
	joined.Close()
	if got := query[string](t, in, "SELECT datname FROM pg_database WHERE datname = current_database()"); got != "shevek" {
		t.Fatal(got)
	}
	for _, name := range []string{"secret-key", "database", "logs", "run", "projects", "jobs"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s: others can read it: %v %v", name, info, err)
		}
	}
	in.Close()
	if exists(filepath.Join(dir, "database", "postmaster.pid")) {
		t.Fatal("PostgreSQL still runs")
	}
}

// Text sorts as people expect, whatever the system's locale.
func TestTextOrder(t *testing.T) {
	in := open(t, folder(t), true)
	if got := query[[]string](t, in, "SELECT array_agg(v ORDER BY v) FROM unnest(ARRAY['b','É','a','C','z','e']) v"); !slices.Equal(got, []string{"a", "b", "C", "e", "É", "z"}) {
		t.Fatal(got)
	}
	if got := query[string](t, in, "SELECT lower('ÉCOLE')"); got != "école" {
		t.Fatal(got)
	}
}

// A new version of Shevek brings another PostgreSQL, on the same database.
func TestNewVersionKeepsTheData(t *testing.T) {
	dir := folder(t)
	in := open(t, dir, true)
	conn, err := pgx.Connect(t.Context(), in.URL())
	if err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{"CREATE TABLE kept (v text PRIMARY KEY)", "INSERT INTO kept VALUES ('here')",
		"UPDATE pg_database SET datcollversion = '1' WHERE datname = 'shevek'"} {
		if _, err := conn.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	conn.Close(t.Context())
	before := in.Postgres.dir
	in.Close()

	saved := bundle
	t.Cleanup(func() { bundle = saved })
	bundle = append(slices.Clone(bundle), 0, 0, 0, 0) // xz's padding
	var said []string
	in, err = Open(t.Context(), dir, true, func(format string, _ ...any) { said = append(said, format) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(in.Close)
	if in.Postgres.dir == before || exists(before) {
		t.Fatalf("still the PostgreSQL of %s", before)
	}
	if got := query[string](t, in, "SELECT v FROM kept"); got != "here" {
		t.Fatal(got)
	}
	if len(said) != 1 || !strings.Contains(said[0], "Rebuilding") {
		t.Fatalf("the indexes were not rebuilt: %q", said)
	}
	if !query[bool](t, in, "SELECT datcollversion = pg_database_collation_actual_version(oid) FROM pg_database WHERE datname = 'shevek'") {
		t.Fatal("they would be rebuilt at each start")
	}
}

func TestOtherMajorVersionRefused(t *testing.T) {
	dir := folder(t)
	open(t, dir, true).Close()
	if err := os.WriteFile(filepath.Join(dir, "database", "PG_VERSION"), []byte("15\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), dir, true, t.Logf); err == nil || !strings.Contains(err.Error(), "is PostgreSQL 15's") {
		t.Fatal(err)
	}
}

func TestCrashedPostgresIsNoticed(t *testing.T) {
	in := open(t, folder(t), true)
	if err := in.Postgres.cmd.Process.Signal(syscall.SIGQUIT); err != nil {
		t.Fatal(err)
	}
	<-in.Postgres.Exited()
}

func TestPathTooLong(t *testing.T) {
	folder(t)
	if tcpPort != "" {
		t.Skip("no Unix sockets here")
	}
	_, err := Open(t.Context(), filepath.Join(t.TempDir(), strings.Repeat("x", 100)), true, t.Logf)
	if err == nil || !strings.Contains(err.Error(), "--data") {
		t.Fatal(err)
	}
}
