package test

import (
	"context"
	"io"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dhc-ch/shevek/internal/jobs"
	"github.com/dhc-ch/shevek/internal/resources"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// dbProxy stands between one node and PostgreSQL, to take the database away
// from that node alone.
type dbProxy struct {
	t       *testing.T
	addr    string
	backend string

	mu    sync.Mutex
	ln    net.Listener
	conns []net.Conn
	deaf  bool
	// onQuery and onAnswer, when set, get the SQL of each query, before it is
	// sent and after its answer.
	onQuery, onAnswer func(sql string)
}

func newDBProxy(t *testing.T) *dbProxy {
	u, err := url.Parse(app.Cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	p := &dbProxy{t: t, addr: "127.0.0.1:0", backend: u.Host}
	if u.Port() == "" {
		p.backend = net.JoinHostPort(u.Hostname(), "5432")
	}
	p.restore()
	t.Cleanup(p.cut)
	return p
}

func (p *dbProxy) restore() {
	p.mu.Lock()
	defer p.mu.Unlock()
	ln, err := net.Listen("tcp", p.addr)
	if err != nil {
		p.t.Error(err)
		return
	}
	p.ln, p.addr, p.deaf = ln, ln.Addr().String(), false
	go func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", p.backend)
			if err != nil {
				client.Close()
				continue
			}
			p.mu.Lock()
			p.conns = append(p.conns, client, server)
			p.mu.Unlock()
			go func() { io.Copy(server, client); server.Close() }()
			go func() { io.Copy(answers{p, client}, server); client.Close() }()
		}
	}()
}

type answers struct {
	p      *dbProxy
	client net.Conn
}

func (a answers) Write(b []byte) (int, error) {
	a.p.mu.Lock()
	deaf := a.p.deaf
	a.p.mu.Unlock()
	if deaf {
		return len(b), nil
	}
	return a.client.Write(b)
}

// cut closes the connections and refuses new ones, as a server that stops.
func (p *dbProxy) cut() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ln.Close()
	for _, c := range p.conns {
		c.Close()
	}
	p.conns = nil
}

// loseAnswers cuts too, but what was just sent still reaches the server.
func (p *dbProxy) loseAnswers() {
	p.mu.Lock()
	p.deaf = true
	p.mu.Unlock()
	time.AfterFunc(300*time.Millisecond, p.cut)
}

type sqlKey struct{}

func (p *dbProxy) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if p.onQuery != nil {
		p.onQuery(d.SQL)
	}
	return context.WithValue(ctx, sqlKey{}, d.SQL)
}

func (p *dbProxy) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	if sql, _ := ctx.Value(sqlKey{}).(string); p.onAnswer != nil && d.CommandTag.RowsAffected() > 0 {
		p.onAnswer(sql)
	}
}

// outageNode is a node whose database is behind a proxy, and which runs the
// jobs that runJob gives it.
type outageNode struct {
	t     *testing.T
	m     *jobs.Manager
	proxy *dbProxy
	kind  string
	start func()
	stop  context.CancelFunc

	mu       sync.Mutex
	finished []string
}

func newOutageNode(t *testing.T, run func(ctx context.Context, rc *jobs.RunContext) jobs.Result) *outageNode {
	t.Helper()
	n := &outageNode{t: t, proxy: newDBProxy(t), kind: uniq("outage")}
	u, _ := url.Parse(app.Cfg.DatabaseURL)
	u.Host = n.proxy.addr
	cfg, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Tracer = n.proxy
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	a := *app
	a.DB = pool
	n.m = jobs.New(&a)
	n.m.Node = uniq("outage-node")
	n.m.FinishedHooks = append(n.m.FinishedHooks, func(_ context.Context, _ *jobs.Manager, job jobs.Row) {
		n.mu.Lock()
		defer n.mu.Unlock()
		n.finished = append(n.finished, job.Str("status"))
	})
	jobs.Register(&jobs.TypeSpec{Type: n.kind, Runner: jobs.RunnerFunc(run)})
	if err := resources.Rejoin(t.Context(), app, n.m.Node); err != nil {
		t.Fatal(err)
	}
	// Alive, but disabled: only this test gives it jobs.
	n.exec("UPDATE instances SET enabled = false WHERE hostname = $1", n.m.Node)
	ctx, stop := context.WithCancel(context.Background())
	n.start = func() { n.m.Start(ctx) }
	n.stop = stop
	t.Cleanup(func() {
		stop()
		n.m.Wait()
		pool.Close()
		n.exec("DELETE FROM unified_jobs WHERE type = $1", n.kind)
		resources.DeprovisionInstance(context.Background(), app, io.Discard, n.m.Node)
	})
	return n
}

func (n *outageNode) exec(sql string, args ...any) {
	n.t.Helper()
	if _, err := app.DB.Exec(context.Background(), sql, args...); err != nil {
		n.t.Fatal(err)
	}
}

// job gives the node a job with this status.
func (n *outageNode) job(status string, values map[string]any) int64 {
	n.t.Helper()
	all := map[string]any{"type": n.kind, "name": n.kind, "status": status, "controller_node": n.m.Node, "execution_node": n.m.Node}
	for k, v := range values {
		all[k] = v
	}
	id, err := jobs.Create(context.Background(), app, app.DB, all)
	if err != nil {
		n.t.Fatal(err)
	}
	n.exec("SELECT pg_notify('awx_work', '')")
	return id
}

func (n *outageNode) status(id int64) (status, explanation string) {
	n.t.Helper()
	if err := app.DB.QueryRow(context.Background(), "SELECT status, job_explanation FROM unified_jobs WHERE id = $1", id).Scan(&status, &explanation); err != nil {
		n.t.Fatal(err)
	}
	return status, explanation
}

func (n *outageNode) want(id int64, when, status, explanation string) {
	n.t.Helper()
	if s, e := n.status(id); s != status || !strings.Contains(e, explanation) {
		n.t.Errorf("%s: %s %q, want %s %q", when, s, e, status, explanation)
	}
}

func (n *outageNode) wait(id int64, status string, timeout time.Duration) {
	n.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		s, e := n.status(id)
		if s == status {
			return
		}
		if time.Now().After(deadline) {
			n.t.Fatalf("still %s %q, want %s", s, e, status)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (n *outageNode) wantFinished(want ...string) {
	n.t.Helper()
	n.mu.Lock()
	defer n.mu.Unlock()
	if !slices.Equal(n.finished, want) {
		n.t.Errorf("the finished hooks ran for %v, want %v", n.finished, want)
	}
}

// onceFor calls do for the first SQL that matches.
func onceFor(matches func(sql string) bool, do func()) func(string) {
	once := sync.OnceFunc(do)
	return func(sql string) {
		if matches(sql) {
			once()
		}
	}
}

func within(t *testing.T, c <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(15 * time.Second):
		t.Fatal("timed out: " + what)
	}
}

// A job that ends while the database is away has its result and all of its
// output once the database is back.
func TestJobEndsWithoutDatabase(t *testing.T) {
	ended := make(chan struct{})
	var n *outageNode
	n = newOutageNode(t, func(ctx context.Context, rc *jobs.RunContext) jobs.Result {
		rc.Out.Line("before")
		time.Sleep(500 * time.Millisecond)
		n.proxy.cut()
		rc.Out.Emit(jobs.Event{Event: "verbose", UUID: "during", Stdout: "during"})
		time.Sleep(500 * time.Millisecond)
		rc.Out.Line("after")
		close(ended)
		return jobs.Result{Status: "successful", Update: map[string]any{"job_args": "kept"}}
	})
	n.start()
	a := adminClient(t)
	project := must(t, a.post("projects/", map[string]any{"name": uniq("proj"), "organization": newOrg(t, a)}), 201).id()
	id := n.job("waiting", map[string]any{"unified_job_template_id": project})
	within(t, ended, "the job never ran")
	// As if the node had stored this event, and only missed the answer.
	n.exec(`INSERT INTO job_events (job_id, job_created, counter, event, uuid, stdout)
		SELECT id, created, 2, 'verbose', 'during', 'during' FROM unified_jobs WHERE id = $1`, id)
	time.Sleep(time.Second)
	n.want(id, "during the outage", "running", "")
	n.wantFinished()
	n.proxy.restore()
	n.wait(id, "successful", 15*time.Second)

	rows, _ := app.DB.Query(t.Context(), "SELECT counter || ' ' || stdout FROM job_events WHERE job_id = $1 ORDER BY counter, id", id)
	events, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if want := []string{"1 before", "2 during", "3 after"}; err != nil || !slices.Equal(events, want) {
		t.Errorf("events %v (%v), want %v", events, err, want)
	}
	var args, template string
	var last int64
	if err := app.DB.QueryRow(t.Context(), `SELECT j.job_args, t.status, t.last_job_id FROM unified_jobs j JOIN unified_job_templates t ON t.id = j.unified_job_template_id
		WHERE j.id = $1`, id).Scan(&args, &template, &last); err != nil || args != "kept" || template != "successful" || last != id {
		t.Errorf("job_args %q, template %s, its last job %d (%v)", args, template, last, err)
	}
	n.stop()
	n.m.Wait()
	n.wantFinished("successful")
}

// The database can go right after a claim, before the job is read.
func TestJobClaimedThenNoDatabase(t *testing.T) {
	n := newOutageNode(t, func(context.Context, *jobs.RunContext) jobs.Result { return jobs.Result{Status: "successful"} })
	claimed := make(chan struct{})
	n.proxy.onAnswer = onceFor(func(sql string) bool { return strings.HasPrefix(sql, "UPDATE unified_jobs SET status = 'running'") }, func() {
		n.proxy.cut()
		close(claimed)
	})
	n.start()
	id := n.job("waiting", nil)
	within(t, claimed, "the job was never claimed")
	time.Sleep(time.Second)
	n.want(id, "during the outage", "running", "")
	n.proxy.restore()
	n.wait(id, "successful", 15*time.Second)
}

// A final status can be saved and its answer lost: what follows still runs,
// once.
func TestFinalStatusAnswerLost(t *testing.T) {
	n := newOutageNode(t, func(context.Context, *jobs.RunContext) jobs.Result { return jobs.Result{Status: "successful"} })
	lost := make(chan struct{})
	n.proxy.onQuery = onceFor(func(sql string) bool { return sql == "commit" }, func() {
		n.proxy.loseAnswers()
		close(lost)
	})
	n.start()
	id := n.job("waiting", nil)
	within(t, lost, "nothing was committed")
	n.wait(id, "successful", 5*time.Second)
	time.Sleep(500 * time.Millisecond)
	n.wantFinished()
	n.proxy.restore()
	n.stop()
	n.m.Wait()
	n.wantFinished("successful")
}

// PostgreSQL refuses a text with a NUL: the job must still end.
func TestFinalStatusRefused(t *testing.T) {
	n := newOutageNode(t, func(context.Context, *jobs.RunContext) jobs.Result {
		return jobs.Result{Status: "successful", Explanation: "a\x00b"}
	})
	n.start()
	id := n.job("waiting", nil)
	n.wait(id, "error", 10*time.Second)
	n.want(id, "refused", "error", "Could not save the job's result")
}

// A node that looks silent at the end of an outage keeps its jobs, and a job
// that was failed anyway isn't finished twice.
func TestSilentNodeKeepsItsJobs(t *testing.T) {
	started, end := make(chan struct{}), make(chan struct{})
	n := newOutageNode(t, func(context.Context, *jobs.RunContext) jobs.Result {
		close(started)
		<-end
		return jobs.Result{Status: "successful"}
	})
	release := sync.OnceFunc(func() { close(end) })
	t.Cleanup(release)
	n.start()
	id := n.job("waiting", nil)
	within(t, started, "the job never ran")
	n.exec("UPDATE instances SET last_seen = now() - interval '3 minutes' WHERE hostname = $1", n.m.Node)
	for range 3 {
		n.m.Tick(t.Context())
		n.m.FailUntracked(t.Context())
	}
	n.want(id, "as the leader's own job", "running", "")
	time.Sleep(2500 * time.Millisecond)
	n.want(id, "right after an outage", "running", "")

	n.exec("UPDATE unified_jobs SET status = 'failed', job_explanation = 'node loss', finished = now() WHERE id = $1", id)
	release()
	n.stop()
	n.m.Wait()
	n.want(id, "ended after it was failed", "failed", "node loss")
	n.wantFinished()
}

// A job that the database has running here, and that isn't, fails.
func TestUntrackedJob(t *testing.T) {
	n := newOutageNode(t, nil)
	id := n.job("running", nil)
	n.m.FailUntracked(t.Context())
	n.want(id, "seen once", "running", "")
	n.m.FailUntracked(t.Context())
	n.want(id, "seen twice", "failed", "was not present in the job queue")
	n.wantFinished("failed")
}

// The jobs of a node that is really lost fail; those of a node that is
// stopping run to their end.
func TestLostAndStoppingNodes(t *testing.T) {
	slow(t)
	started, end := make(chan struct{}), make(chan struct{})
	stopping := newOutageNode(t, func(context.Context, *jobs.RunContext) jobs.Result {
		close(started)
		<-end
		return jobs.Result{Status: "successful"}
	})
	release := sync.OnceFunc(func() { close(end) })
	t.Cleanup(release)
	stopping.start()
	kept := stopping.job("waiting", nil)
	within(t, started, "the job never ran")
	stopping.stop()

	lost := newOutageNode(t, nil)
	failed := lost.job("running", nil)
	for _, n := range []*outageNode{lost, stopping} {
		n.exec("UPDATE instances SET last_seen = now() - interval '3 minutes' WHERE hostname = $1", n.m.Node)
	}
	lost.wait(failed, "failed", 45*time.Second)
	lost.want(failed, "on the lost node", "failed", "Job terminated due to node loss: "+lost.m.Node)
	stopping.want(kept, "on the stopping node", "running", "")
	var state string
	if err := app.DB.QueryRow(t.Context(), "SELECT node_state FROM instances WHERE hostname = $1", stopping.m.Node).Scan(&state); err != nil || state != "unavailable" {
		t.Errorf("the stopping node is %s (%v)", state, err)
	}
	release()
	stopping.wait(kept, "successful", 5*time.Second)
}
