package jobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestDatabaseAway(t *testing.T) {
	_, refused := pgx.Connect(t.Context(), "postgres://u@127.0.0.1:1/x?sslmode=disable")
	for _, c := range []struct {
		err  error
		away bool
	}{
		{nil, false},
		{refused, true},
		{fmt.Errorf("saving: %w", io.ErrUnexpectedEOF), true},
		{&net.OpError{Op: "read", Err: errors.New("connection reset by peer")}, true},
		{context.DeadlineExceeded, true},
		{fmt.Errorf("rollback: %w", pgconn.ErrConnClosed), true},
		{&pgconn.PgError{Code: "57P01"}, true},
		{&pgconn.PgError{Code: "53300"}, true},
		{&pgconn.PgError{Code: "25006"}, true},
		{&pgconn.PgError{Code: "22021"}, false},
		{&pgconn.PgError{Code: "23505"}, false},
		{pgx.ErrNoRows, false},
		{context.Canceled, false},
		{errors.New("unable to encode"), false},
	} {
		if got := databaseAway(c.err); got != c.away {
			t.Errorf("%v: %v, want %v", c.err, got, c.away)
		}
	}
}

func TestLostSince(t *testing.T) {
	var m Manager
	start := time.Now()
	at := func(seconds int, silent map[string]bool, want ...string) {
		t.Helper()
		if got := m.lostSince(silent, start.Add(time.Duration(seconds)*time.Second)); !slices.Equal(got, want) {
			t.Errorf("after %d s: %v, want %v", seconds, got, want)
		}
	}
	// a dies while the leader watches: its jobs fail 2 minutes later.
	at(90, map[string]bool{"a": false})
	at(119, map[string]bool{"a": false})
	at(120, map[string]bool{"a": true}, "a")
	// b looks silent at the end of an outage, then beats again.
	at(200, map[string]bool{"b": true})
	at(214, map[string]bool{"b": true})
	at(215, nil)
	// It is silent again: the leader starts over.
	at(300, map[string]bool{"b": true})
	at(329, map[string]bool{"b": true})
	at(330, map[string]bool{"b": true}, "b")
}

func TestHeldEventsAreBounded(t *testing.T) {
	o := &Output{retrying: true}
	batch := []Event{{Stdout: string(make([]byte, heldMax/20))}}
	for range 12 {
		o.hold(batch)
	}
	if o.err != errHeldMax || len(o.held) < 2 || len(o.held) > 11 || o.heldBytes > heldMax {
		t.Errorf("%d batches, %d bytes, error %v", len(o.held), o.heldBytes, o.err)
	}
}
