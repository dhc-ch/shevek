package jobs

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// saveTimeout bounds one attempt to save something: a server that vanished
// without closing its connections doesn't answer at all.
const saveTimeout = 30 * time.Second

// patience is how long what can't wait for the end of an outage still tries:
// a node that stops, an API request, the dispatcher.
const patience = 5 * time.Second

// briefly, as whileAway's stopping, gives up after patience.
var briefly = func() <-chan struct{} {
	c := make(chan struct{})
	close(c)
	return c
}()

// databaseAway reports whether err means that the database didn't answer, or
// can't work for now, rather than that it refused a statement.
func databaseAway(err error) bool {
	var connect *pgconn.ConnectError
	var refused *pgconn.PgError
	var network net.Error
	switch {
	case err == nil, errors.Is(err, context.Canceled):
		return false
	case errors.As(err, &connect):
		return true
	case errors.As(err, &refused):
		if len(refused.Code) < 2 {
			return false
		}
		switch refused.Code[:2] {
		case "08", // connection exception
			"40", // deadlock, serialization failure
			"53", // out of connections, memory or disk
			"57": // shutting down or starting
			return true
		}
		// A standby that a failover hasn't promoted yet is read-only.
		return refused.Code == "25006"
	}
	return errors.As(err, &network) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, pgconn.ErrConnClosed) || pgconn.SafeToRetry(err)
}

// whileAway calls f again for as long as the database is away, and returns
// its last error. Once stopping is closed, it gives up after patience.
func whileAway(ctx context.Context, stopping <-chan struct{}, what string, job int64, f func() error) error {
	var since time.Time
	for wait := 250 * time.Millisecond; ; wait = min(2*wait, 2*time.Second) {
		err := f()
		if !databaseAway(err) || ctx.Err() != nil {
			return err
		}
		if since.IsZero() {
			since = time.Now()
			slog.Warn(what+": the database is away, trying again", "job", job, "err", err)
		}
		select {
		case <-stopping:
			if time.Since(since) >= patience {
				return err
			}
		default:
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(wait):
		}
	}
}

// AwaitDatabase returns once the database answers: what a long run leaves can
// then be saved, even when it ended during an outage.
func (rc *RunContext) AwaitDatabase(ctx context.Context) {
	_ = whileAway(ctx, rc.stopping, "saving what a job leaves", rc.Job.ID(), func() error {
		attempt, cancel := context.WithTimeout(ctx, saveTimeout)
		defer cancel()
		return rc.M.DB().Ping(attempt)
	})
}
