// Package jobs runs unified jobs: a leader-elected dispatcher assigns pending
// jobs to nodes by capacity, and every node claims and runs the jobs assigned
// to it, streaming events into PostgreSQL.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dhc-ch/shevek/internal/api"
	"github.com/dhc-ch/shevek/internal/crypto"
	"github.com/dhc-ch/shevek/internal/metrics"
	"github.com/dhc-ch/shevek/internal/tracing"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
)

// Row holds the raw columns of a unified_jobs row.
type Row map[string]any

func (r Row) ID() int64           { id, _ := api.ID(r["id"]); return id }
func (r Row) Int(k string) int64  { v, _ := api.ID(r[k]); return v }
func (r Row) Str(k string) string { s, _ := r[k].(string); return s }
func (r Row) Bool(k string) bool  { b, _ := r[k].(bool); return b }
func (r Row) Has(k string) bool   { _, ok := api.ID(r[k]); return ok }
func (r Row) Time(k string) time.Time {
	t, _ := r[k].(time.Time)
	return t
}

// Result is what a runner reports when a job ends.
type Result struct {
	Status      string // successful, failed, error, canceled
	Explanation string
	Traceback   string
	// Columns of unified_jobs to update (e.g. scm_revision, artifacts).
	Update map[string]any
}

// RunContext is passed to runners.
type RunContext struct {
	M   *Manager
	Job Row
	Out *Output
	// stopping is closed when the node stops.
	stopping <-chan struct{}
}

// Runner executes a job type.
type Runner interface {
	Run(ctx context.Context, rc *RunContext) Result
}

// RunnerFunc adapts a function to Runner.
type RunnerFunc func(ctx context.Context, rc *RunContext) Result

func (f RunnerFunc) Run(ctx context.Context, rc *RunContext) Result { return f(ctx, rc) }

// TypeSpec describes how a unified job type is scheduled and run.
type TypeSpec struct {
	Type string
	// TemplateType is the unified job template type launching it (for status and concurrency).
	TemplateType string
	Runner       Runner
	// Dependencies creates jobs that must finish first (e.g. project updates).
	Dependencies func(ctx context.Context, m *Manager, job Row) ([]int64, error)
	// Impact is the capacity the job consumes (default 1).
	Impact func(ctx context.Context, m *Manager, job Row) int
	// ControlPlane jobs run on control/hybrid nodes (native tasks like git sync).
	ControlPlane bool
	// InDispatcher jobs (workflows) are driven by the dispatcher, not run on a node.
	InDispatcher bool
	// Serial: one job per template at a time unless allow_simultaneous.
	Serial bool
	// Finished runs after the job reached a final status, inside no transaction.
	Finished func(ctx context.Context, m *Manager, job Row)
}

var (
	specsMu sync.RWMutex
	specs   = map[string]*TypeSpec{}
)

// Register adds or replaces a job type.
func Register(s *TypeSpec) {
	specsMu.Lock()
	specs[s.Type] = s
	specsMu.Unlock()
}

func spec(t string) *TypeSpec {
	specsMu.RLock()
	defer specsMu.RUnlock()
	return specs[t]
}

// Manager coordinates dispatching and running on this node.
type Manager struct {
	App  *api.App
	Node string
	Hub  *Hub

	mu      sync.Mutex
	running map[int64]context.CancelFunc
	wg      sync.WaitGroup

	wakeDispatch chan struct{}
	wakeWork     chan struct{}
	// TickHooks run on every dispatcher tick on the leader (schedules, workflows).
	TickHooks []func(ctx context.Context, m *Manager)
	// MaintainHooks run with the leader's maintenance, every ten minutes
	// (partitions of other logs than job events).
	MaintainHooks []func(ctx context.Context, m *Manager)
	// StartedHooks run when a job starts running on this node; FinishedHooks
	// after it reached a final status (notifications, workflows).
	StartedHooks  []func(ctx context.Context, m *Manager, job Row)
	FinishedHooks []func(ctx context.Context, m *Manager, job Row)
	// Refusal, before a job's first dispatch, says why it must fail without
	// running (a launch policy refused it), or "".
	Refusal func(ctx context.Context, m *Manager, job Row) string
	// Rejoin registers a node again, measured, in its groups: a node another
	// one marked lost whose heartbeats resume, or one deleted as lost.
	Rejoin func(ctx context.Context, node string) error
	leader bool
	// silent is since when this leader has seen nodes silent (see reap), and
	// untracked the jobs FailUntracked found once.
	silent    map[string]time.Time
	untracked map[int64]bool
	// deps counts the dependency work of the current dispatcher pass.
	deps struct {
		jobs int
		secs float64
	}
}

func New(app *api.App) *Manager {
	m := &Manager{
		App:          app,
		Node:         app.Cfg.NodeName,
		Hub:          NewHub(),
		running:      map[int64]context.CancelFunc{},
		wakeDispatch: make(chan struct{}, 1),
		wakeWork:     make(chan struct{}, 1),
	}
	if app.Settings != nil {
		m.Hub.EventRate = func() int { return app.Settings.Int(context.Background(), "MAX_WEBSOCKET_EVENT_RATE") }
	}
	return m
}

func (m *Manager) DB() *pgxpool.Pool { return m.App.DB }

func poke(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// Start runs the listener, dispatcher election, worker and heartbeat until ctx ends.
func (m *Manager) Start(ctx context.Context) {
	m.FailOrphans(ctx)
	go m.listen(ctx)
	go m.leaderLoop(ctx)
	go m.workerLoop(ctx)
	m.wg.Go(func() { m.heartbeat(ctx) })
}

// Wait blocks, once Start's context has ended, until this node's jobs have
// finished and the other nodes know that it stopped.
func (m *Manager) Wait() { m.wg.Wait() }

// --- notifications ---

const (
	chDispatch = "awx_dispatch"
	chWork     = "awx_work"
	chCancel   = "awx_cancel"
	chStatus   = "awx_status"
	chEvents   = "awx_events"
)

// Notify sends a PostgreSQL notification.
func (m *Manager) Notify(ctx context.Context, channel, payload string) {
	if _, err := m.DB().Exec(ctx, "SELECT pg_notify($1, $2)", channel, payload); err != nil {
		slog.Warn("notify failed", "channel", channel, "err", err)
	}
}

func (m *Manager) listen(ctx context.Context) {
	for ctx.Err() == nil {
		if err := m.listenOnce(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("notification listener restarting", "err", err)
			time.Sleep(2 * time.Second)
		}
	}
}

func (m *Manager) listenOnce(ctx context.Context) error {
	pc, err := m.DB().Acquire(ctx)
	if err != nil {
		return err
	}
	conn := pc.Hijack()
	defer conn.Close(context.Background())
	for _, ch := range []string{chDispatch, chWork, chCancel, chStatus, chEvents, api.GroupChannel} {
		if _, err := conn.Exec(ctx, "LISTEN "+ch); err != nil {
			return err
		}
	}
	// Catch up on anything missed while not listening.
	poke(m.wakeDispatch)
	poke(m.wakeWork)
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		switch n.Channel {
		case chDispatch:
			poke(m.wakeDispatch)
		case chWork:
			poke(m.wakeWork)
		case chCancel:
			if id, err := strconv.ParseInt(n.Payload, 10, 64); err == nil {
				m.cancelLocal(id)
			}
		case chStatus:
			m.Hub.fromNotification(n.Channel, n.Payload, m.Node)
		case chEvents:
			m.relayEvents(ctx, n.Payload)
		case api.GroupChannel:
			if group, body, ok := strings.Cut(n.Payload, "|"); ok {
				m.Hub.Publish(group, []byte(body))
			}
		}
	}
}

// --- leader / dispatcher ---

const leaderLockKey = 727276

func (m *Manager) leaderLoop(ctx context.Context) {
	for ctx.Err() == nil {
		pc, err := m.DB().Acquire(ctx)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		conn := pc.Hijack()
		var got bool
		if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", leaderLockKey).Scan(&got); err != nil || !got {
			conn.Close(context.Background())
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
			continue
		}
		slog.Info("became dispatcher leader", "node", m.Node)
		m.setLeader(true)
		m.dispatchLoop(ctx, conn)
		m.setLeader(false)
		conn.Close(context.Background())
	}
}

func (m *Manager) setLeader(v bool) {
	m.mu.Lock()
	m.leader = v
	m.mu.Unlock()
}

// IsLeader reports whether this node currently runs the dispatcher.
func (m *Manager) IsLeader() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.leader
}

func (m *Manager) dispatchLoop(ctx context.Context, lockConn *pgx.Conn) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	m.silent = nil
	var lastMaint time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-m.wakeDispatch:
		}
		// Losing the lock connection means losing leadership.
		if err := lockConn.Ping(ctx); err != nil {
			slog.Warn("lost dispatcher leadership", "err", err)
			return
		}
		if time.Since(lastMaint) > 10*time.Minute {
			m.maintain(ctx)
			lastMaint = time.Now()
		}
		m.Tick(ctx)
	}
}

// Tick runs one dispatcher pass (exported for tests).
func (m *Manager) Tick(ctx context.Context) {
	start := time.Now()
	defer func() { tickDuration.With().Observe(time.Since(start).Seconds()) }()
	for _, h := range m.TickHooks {
		h(ctx, m)
	}
	// AWX's task manager metrics describe the dispatcher pass.
	pass := time.Now()
	if err := m.dispatchPending(ctx); err != nil && ctx.Err() == nil {
		slog.Error("dispatch failed", "err", err)
	}
	reap := time.Now()
	m.reap(ctx)
	var running float64
	m.DB().QueryRow(ctx, "SELECT count(*) FROM unified_jobs WHERE status IN ('waiting', 'running')").Scan(&running)
	metrics.Sub.Set("task_manager_running_processed", running)
	metrics.Sub.Set("task_manager_process_running_tasks_seconds", time.Since(reap).Seconds())
	metrics.Sub.Set("task_manager__schedule_seconds", time.Since(pass).Seconds())
	metrics.Sub.Add("task_manager__schedule_calls", 1)
	metrics.Sub.Set("task_manager_recorded_timestamp", float64(time.Now().UnixNano())/1e9)
}

// --- worker ---

func (m *Manager) workerLoop(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		m.claim(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-m.wakeWork:
		}
	}
}

func (m *Manager) claim(ctx context.Context) {
	for ctx.Err() == nil {
		var id int64
		err := m.DB().QueryRow(ctx, `UPDATE unified_jobs SET status = 'running', started = now(), modified = now()
			WHERE id = (SELECT id FROM unified_jobs WHERE status = 'waiting' AND controller_node = $1
				ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1)
			RETURNING id`, m.Node).Scan(&id)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
				slog.Error("claiming job", "err", err)
			}
			return
		}
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			m.run(ctx, id)
		}()
	}
}

// secretColumns are the columns of a job that hold ciphertexts.
var secretColumns = map[string]bool{"extra_vars": true, "start_args": true, "artifacts": true}

// LoadRow reads all columns of a unified job.
func LoadRow(ctx context.Context, app *api.App, id int64) (Row, error) {
	rows, err := app.DB.Query(ctx, "SELECT * FROM unified_jobs WHERE id = $1", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, api.ErrNotFound
	}
	vals, err := rows.Values()
	if err != nil {
		return nil, err
	}
	row := Row{}
	for i, fd := range rows.FieldDescriptions() {
		v := vals[i]
		if n, ok := v.(int32); ok {
			v = int64(n)
		}
		if secretColumns[fd.Name] {
			v = crypto.Load(app.Crypto, crypto.At("unified_jobs", fd.Name, id), v)
		}
		row[fd.Name] = v
	}
	return row, rows.Err()
}

func (m *Manager) run(parent context.Context, id int64) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.mu.Lock()
	m.running[id] = cancel
	m.mu.Unlock()
	jobsRunning.With().Add(1)
	// AWX's dispatcher pool metrics: the jobs this node runs at once.
	metrics.Sub.Add("dispatcher_pool_scale_up_events", 1)
	metrics.Sub.Add("dispatcher_pool_active_task_count", 1)
	if active := metrics.Sub.Get("dispatcher_pool_active_task_count"); active > metrics.Sub.Get("dispatcher_pool_max_worker_count") {
		metrics.Sub.Set("dispatcher_pool_max_worker_count", active)
	}
	defer func() {
		m.mu.Lock()
		delete(m.running, id)
		m.mu.Unlock()
		jobsRunning.With().Add(-1)
		metrics.Sub.Add("dispatcher_pool_active_task_count", -1)
	}()
	// Shutting down the node does not kill jobs abruptly; they are reaped if the node never returns.
	stopping := parent.Done()

	var row Row
	err := whileAway(context.Background(), stopping, "loading a job", id, func() (err error) {
		attempt, cancel := context.WithTimeout(context.Background(), saveTimeout)
		defer cancel()
		row, err = LoadRow(attempt, m.App, id)
		return err
	})
	if err != nil {
		slog.Error("loading job", "job", id, "err", err)
		return
	}
	if row.Bool("cancel_flag") {
		cancel()
	}
	m.publishStatus(ctx, row, "running")
	if ujt := row.Int("unified_job_template_id"); ujt != 0 {
		m.DB().Exec(ctx, "UPDATE unified_job_templates SET current_job_id = $2, status = 'running' WHERE id = $1", ujt, id)
	}
	for _, h := range m.StartedHooks {
		h(ctx, m, row)
	}
	sp := spec(row.Str("type"))
	if sp == nil || sp.Runner == nil {
		_ = m.finish(context.Background(), stopping, row, Result{Status: "error", Explanation: "No runner for job type " + row.Str("type")})
		return
	}
	ctx, span := tracing.StartSpan(tracing.WithTraceparent(ctx, row.Str("trace_parent"), ""), "job "+row.Str("type"), attribute.Int64("awx.job.id", id), attribute.String("awx.job.type", row.Str("type")),
		attribute.String("awx.job.name", row.Str("name")), attribute.Int64("awx.unified_job_template.id", row.Int("unified_job_template_id")))
	defer func() {
		final, _ := LoadRow(context.Background(), m.App, id)
		span.SetAttributes(attribute.String("awx.job.status", final.Str("status")))
		var err error
		if s := final.Str("status"); s != "successful" {
			err = fmt.Errorf("job %s: %s", s, final.Str("job_explanation"))
		}
		tracing.EndSpan(span, err)
	}()
	out := NewOutput(m.DB(), id, row.Time("created"), m.hostIDs(ctx, row), func(e Event) { m.Hub.publishEvent(row, e) },
		func(maxCounter int) {
			// Viewers connected to other nodes fetch stored events when notified.
			m.Notify(context.Background(), chEvents, fmt.Sprintf("%s|%s|%d|%d", m.Node, row.Str("type"), id, maxCounter))
		})
	out.Kind = row.Str("type")
	out.Stopping = stopping
	out.RateLimit = m.App.Settings.Int(ctx, "JOB_EVENT_MAX_RATE")
	if row.Str("type") == "job" && row.Int("unified_job_template_id") != 0 && m.App.Settings.Int(ctx, "HOST_HISTORY_DAYS") > 0 {
		out.History = &HostHistory{Template: row.Int("unified_job_template_id"), Check: row.Str("job_type") == "check"}
	}
	var res Result
	func() {
		defer func() {
			if p := recover(); p != nil {
				res = Result{Status: "error", Explanation: fmt.Sprint(p), Traceback: string(debug.Stack())}
			}
		}()
		res = sp.Runner.Run(WithOutput(ctx, out), &RunContext{M: m, Job: row, Out: out, stopping: stopping})
	}()
	if err := out.Close(); err != nil && res.Status == "successful" {
		res = Result{Status: "error", Explanation: "Failed to store job events: " + err.Error()}
	}
	if ctx.Err() != nil && res.Status != "successful" {
		res.Status = "canceled"
		if res.Explanation == "" {
			res.Explanation = "Job was canceled."
		}
	}
	_ = m.finish(context.Background(), stopping, row, res)
}

func (m *Manager) hostIDs(ctx context.Context, row Row) map[string]int64 {
	out := map[string]int64{}
	inv := row.Int("inventory_id")
	if inv == 0 {
		return out
	}
	rows, err := m.DB().Query(ctx, `SELECT name, id FROM hosts WHERE inventory_id = $1
		UNION ALL SELECT h.name, h.id FROM hosts h WHERE h.id IN (SELECT host_id FROM smart_inventory_hosts($1))`, inv)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var id int64
		rows.Scan(&name, &id)
		out[name] = id
	}
	return out
}

var (
	jobsFinished  = metrics.Default.NewCounter("shevek_jobs_finished_total", "Jobs reaching a final status, by type and status.", "type", "status")
	jobsRunning   = metrics.Default.NewGauge("shevek_jobs_running", "Jobs running on this node.")
	tickDuration  = metrics.Default.NewHistogram("shevek_dispatcher_tick_seconds", "Duration of dispatcher passes on the leader.", nil)
	eventsWritten = metrics.Default.NewCounter("shevek_job_events_written_total", "Job events stored.")
)

// Complete records the final status of a job that is not run by a node
// (workflow jobs, approvals): template status, hooks and websocket updates.
func (m *Manager) Complete(ctx context.Context, id int64, res Result) error {
	row, err := LoadRow(ctx, m.App, id)
	if err != nil {
		return err
	}
	return m.finish(ctx, briefly, row, res)
}

// finish records the final status of a job and of its template, then runs
// what waits for it. While the database is away it tries again, briefly once
// stopping is closed. A job that has a final status keeps it, and nothing
// runs again: it was canceled, or failed with its node.
func (m *Manager) finish(ctx context.Context, stopping <-chan struct{}, row Row, res Result) error {
	id := row.ID()
	if res.Status == "" {
		res.Status = "error"
	}
	var saved, again bool
	save := func() (err error) {
		saved, err = m.save(ctx, row, res, again)
		again = true
		return err
	}
	err := whileAway(ctx, stopping, "saving a job's final status", id, save)
	if err != nil && !databaseAway(err) && ctx.Err() == nil {
		// PostgreSQL refuses the result itself, such as a text with a NUL.
		slog.Error("saving a job's result", "job", id, "err", err)
		res = Result{Status: "error", Explanation: "Could not save the job's result: " + err.Error()}
		err = whileAway(ctx, stopping, "saving a job's final status", id, save)
	}
	if err != nil {
		slog.Error("finishing job", "job", id, "err", err)
		return err
	}
	if !saved {
		slog.Warn("a job ended that already had a final status: it keeps it", "job", id, "result", res.Status)
		return nil
	}
	jobsFinished.With(row.Str("type"), res.Status).Inc()
	final, err := LoadRow(ctx, m.App, id)
	if err != nil {
		final = maps.Clone(row)
		maps.Copy(final, res.Update)
		final["status"], final["failed"], final["job_explanation"], final["finished"] = res.Status, res.Status != "successful", res.Explanation, time.Now()
	}
	if sp := spec(row.Str("type")); sp != nil && sp.Finished != nil {
		sp.Finished(ctx, m, final)
	}
	for _, h := range m.FinishedHooks {
		h(ctx, m, final)
	}
	m.publishStatus(ctx, final, res.Status)
	m.Notify(ctx, chDispatch, "")
	return nil
}

// save is one attempt of finish. The job and its template change together:
// who waits for the job finds its template or project up to date. It returns
// false when the job already had a final status; again says that an earlier
// attempt failed.
func (m *Manager) save(ctx context.Context, row Row, res Result, again bool) (saved bool, err error) {
	id := row.ID()
	failed := res.Status != "successful"
	// Its events are all stored by now (or it never ran), as AWX reads
	// event_processing_finished once a job has ended.
	q := `UPDATE unified_jobs SET status = $2, failed = $3, finished = now(), modified = now(), event_processing_finished = true,
		elapsed = coalesce(extract(epoch FROM now() - started), 0), job_explanation = $4, result_traceback = $5`
	args := []any{id, res.Status, failed, res.Explanation, res.Traceback}
	for k, v := range res.Update {
		if secretColumns[k] {
			sealed, err := crypto.Store(m.App.Crypto, crypto.At("unified_jobs", k, id), v)
			if err != nil {
				slog.Error("sealing a job's secrets", "job", id, "column", k, "err", err)
				continue
			}
			v = sealed
		}
		args = append(args, v)
		q += fmt.Sprintf(", %s = $%d", pgx.Identifier{k}.Sanitize(), len(args))
	}
	q += " WHERE id = $1 AND status NOT IN " + finalStatuses
	ctx, cancel := context.WithTimeout(ctx, saveTimeout)
	defer cancel()
	err = pgx.BeginFunc(ctx, m.DB(), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, q, args...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			if !again {
				return nil
			}
			// That attempt may have been saved, and only its answer lost.
			return tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM unified_jobs WHERE id = $1 AND status = $2 AND job_explanation = $3)",
				id, res.Status, res.Explanation).Scan(&saved)
		}
		saved = true
		if ujt := row.Int("unified_job_template_id"); ujt != 0 {
			_, err = tx.Exec(ctx, `UPDATE unified_job_templates SET last_job_id = $2, last_job_failed = $3, last_job_run = now(), status = $4,
				current_job_id = CASE WHEN current_job_id = $2 THEN NULL ELSE current_job_id END WHERE id = $1`, ujt, id, failed, res.Status)
		}
		return err
	})
	return saved, err
}

func (m *Manager) publishStatus(ctx context.Context, row Row, status string) {
	msg := map[string]any{
		"group_name":              "jobs",
		"type":                    row.Str("type"),
		"unified_job_id":          row.ID(),
		"unified_job_template_id": row["unified_job_template_id"],
		"status":                  status,
		"finished":                row["finished"],
	}
	// Jobs spawned by a workflow also update viewers of that workflow.
	var wfJob, wfNode int64
	if err := m.DB().QueryRow(ctx, "SELECT workflow_job_id, node_id FROM workflow_node_jobs WHERE job_id = $1", row.ID()).Scan(&wfJob, &wfNode); err == nil {
		msg["workflow_job_id"], msg["workflow_node_id"] = wfJob, wfNode
	}
	b, _ := json.Marshal(msg)
	m.Hub.Publish("jobs-status_changed", b)
	m.Hub.publishWorkflow(b)
	m.Notify(ctx, chStatus, m.Node+"|"+string(b))
}

// --- cancel ---

// Cancel requests cancellation. Pending and waiting jobs are canceled immediately.
func (m *Manager) Cancel(ctx context.Context, id int64) error {
	var status string
	err := m.DB().QueryRow(ctx, `UPDATE unified_jobs SET cancel_flag = true WHERE id = $1 RETURNING status`, id).Scan(&status)
	if err != nil {
		return err
	}
	switch status {
	case "new", "pending", "waiting":
		row, err := LoadRow(ctx, m.App, id)
		if err != nil {
			return err
		}
		tag, err := m.DB().Exec(ctx, `UPDATE unified_jobs SET status = 'canceled', canceled_on = now(), finished = now(), failed = true,
			event_processing_finished = true WHERE id = $1 AND status IN ('new', 'pending', 'waiting')`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			if ujt := row.Int("unified_job_template_id"); ujt != 0 {
				m.DB().Exec(ctx, `UPDATE unified_job_templates SET last_job_id = $2, last_job_failed = true, status = 'canceled',
					current_job_id = CASE WHEN current_job_id = $2 THEN NULL ELSE current_job_id END WHERE id = $1`, ujt, id)
			}
			if final, err := LoadRow(ctx, m.App, id); err == nil {
				row = final
			}
			for _, h := range m.FinishedHooks {
				h(ctx, m, row)
			}
			m.publishStatus(ctx, row, "canceled")
			m.Notify(ctx, chDispatch, "")
			return nil
		}
	}
	m.DB().Exec(ctx, "UPDATE unified_jobs SET canceled_on = now() WHERE id = $1", id)
	m.cancelLocal(id)
	m.Notify(ctx, chCancel, strconv.FormatInt(id, 10))
	return nil
}

func (m *Manager) cancelLocal(id int64) {
	m.mu.Lock()
	cancel := m.running[id]
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// --- liveness ---

// publishMetrics stores this node's subsystem metrics for /api/v2/metrics/
// on every node, as AWX sends them to Redis.
func (m *Manager) publishMetrics(ctx context.Context) {
	start := time.Now()
	metrics.Sub.Set("dispatcher_availability", 1)
	if _, err := m.DB().Exec(ctx, `INSERT INTO subsystem_metrics (node, data, updated) VALUES ($1, $2, now())
		ON CONFLICT (node) DO UPDATE SET data = EXCLUDED.data, updated = now()`, m.Node, metrics.Sub.Snapshot()); err != nil {
		return
	}
	secs := time.Since(start).Seconds()
	metrics.Sub.Add("subsystem_metrics_pipe_execute_seconds", secs)
	metrics.Sub.Add("subsystem_metrics_pipe_execute_calls", 1)
	metrics.Sub.Add("subsystem_metrics_send_metrics_seconds", secs)
	// The highest count is per collection interval.
	metrics.Sub.Set("dispatcher_pool_max_worker_count", metrics.Sub.Get("dispatcher_pool_active_task_count"))
}

func (m *Manager) heartbeat(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		m.Beat(ctx, m.Node, m.App.Cfg.AutoDeprovisionInstances)
		m.FailUntracked(ctx)
		m.publishMetrics(ctx)
		select {
		case <-ctx.Done():
			m.signOff()
			m.beatWhileRunning(t.C)
			return
		case <-t.C:
		}
	}
}

// LostError is AWX's error on a node another one found silent.
const LostError = "Another cluster node has determined this instance to be unresponsive"

// StoppedError is the error on a node that was shut down.
const StoppedError = "The node was stopped."

// signOff marks this node unavailable as it stops. The others would
// otherwise send it jobs until they miss its heartbeats, 2 minutes later.
func (m *Manager) signOff() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := m.DB().Exec(ctx, `UPDATE instances SET node_state = 'unavailable', capacity = 0, cpu_capacity = 0, mem_capacity = 0, errors = $2
		WHERE hostname = $1 AND node_state = 'ready'`, m.Node, StoppedError); err != nil {
		slog.Warn("the other nodes don't know that this one stops: they may send it jobs for 2 minutes", "node", m.Node, "err", err)
		return
	}
	m.Notify(ctx, chDispatch, "")
}

// beatWhileRunning keeps the heartbeats of a node that stops, without making
// it ready again, until its last jobs end: silent, they would be failed.
func (m *Manager) beatWhileRunning(tick <-chan time.Time) {
	poll := time.NewTicker(100 * time.Millisecond)
	defer poll.Stop()
	for {
		m.mu.Lock()
		n := len(m.running)
		m.mu.Unlock()
		if n == 0 {
			return
		}
		select {
		case <-poll.C:
		case <-tick:
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if _, err := m.DB().Exec(ctx, "UPDATE instances SET last_seen = now() WHERE hostname = $1", m.Node); err != nil {
				slog.Error("heartbeat", "node", m.Node, "err", err)
			}
			cancel()
		}
	}
}

// Beat is one heartbeat of node (this node's, every 15 s; tests beat for
// others). As AWX's cluster_node_heartbeat, a node marked lost rejoins,
// measured again, and a node deleted as lost registers again when
// reregister (auto-deprovisioning) is on.
func (m *Manager) Beat(ctx context.Context, node string, reregister bool) {
	var lost bool
	err := m.DB().QueryRow(ctx, "UPDATE instances SET last_seen = now(), node_state = 'ready' WHERE hostname = $1 RETURNING errors = $2",
		node, LostError).Scan(&lost)
	switch {
	case ctx.Err() != nil:
		return
	case errors.Is(err, pgx.ErrNoRows) && !reregister:
		slog.Error("this node is not registered: deprovisioned while running; restart it to register it again", "node", node)
		return
	case errors.Is(err, pgx.ErrNoRows):
		slog.Warn("registering this node again, after it was deprovisioned as lost", "node", node)
	case err != nil:
		slog.Error("heartbeat", "node", node, "err", err)
		return
	case !lost:
		return
	default:
		slog.Warn("rejoining the cluster after being marked lost", "node", node)
	}
	if m.Rejoin != nil {
		if err := m.Rejoin(ctx, node); err != nil && ctx.Err() == nil {
			slog.Error("rejoining the cluster", "node", node, "err", err)
		}
	}
}

// Processless lists job types without a process (workflows): a restart or a
// lost node does not interrupt them, the dispatcher keeps driving them.
func Processless() []string {
	specsMu.RLock()
	defer specsMu.RUnlock()
	out := []string{}
	for t, s := range specs {
		if s.InDispatcher {
			out = append(out, t)
		}
	}
	return out
}

// FailOrphans fails the jobs this node was running before it restarted, and
// queues again those it had not started.
func (m *Manager) FailOrphans(ctx context.Context) {
	m.requeue(ctx, "j.controller_node = $2", m.Node)
	rows, err := m.DB().Query(ctx, `SELECT id FROM unified_jobs WHERE controller_node = $1 AND status = 'running'
		AND type <> ALL($2)`, m.Node, Processless())
	if err != nil {
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if row, err := LoadRow(ctx, m.App, id); err == nil {
			_ = m.finish(ctx, briefly, row, Result{Status: "failed", Explanation: "Task was marked as running at system start up. The system must have not shut down properly, so it has been marked as failed."})
		}
	}
}

// FailUntracked fails, with AWX's explanation, the jobs that the database has
// running on this node and that it doesn't run: an outage can hide the answer
// to a claim, for example. It takes two calls in a row to fail one, as a job
// that was just claimed isn't in m.running yet.
func (m *Manager) FailUntracked(ctx context.Context) {
	rows, err := m.DB().Query(ctx, "SELECT id FROM unified_jobs WHERE controller_node = $1 AND status = 'running' AND type <> ALL($2)", m.Node, Processless())
	if err != nil {
		return
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return
	}
	var lost []int64
	m.mu.Lock()
	found := map[int64]bool{}
	for _, id := range ids {
		if _, ok := m.running[id]; ok {
			continue
		}
		found[id] = true
		if m.untracked[id] {
			lost = append(lost, id)
		}
	}
	m.untracked = found
	m.mu.Unlock()
	for _, id := range lost {
		if row, err := LoadRow(ctx, m.App, id); err == nil {
			_ = m.finish(ctx, briefly, row, Result{Status: "failed", Explanation: "Task was marked as running but was not present in the job queue, so it has been marked as failed."})
		}
	}
}

// requeue makes pending again the jobs that a node was given and never
// started. Its claim and this both need the job waiting, so only one gets it.
func (m *Manager) requeue(ctx context.Context, where string, args ...any) {
	rows, err := m.DB().Query(ctx, `UPDATE unified_jobs j SET status = 'pending', controller_node = '', execution_node = '', modified = now()
		WHERE j.status = 'waiting' AND j.type <> ALL($1) AND `+where+` RETURNING j.id`, append([]any{Processless()}, args...)...)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("queueing jobs again", "err", err)
		}
		return
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("queueing jobs again", "err", err)
		}
		return
	}
	for _, id := range ids {
		slog.Info("job queued again: its node stopped before it started", "job", id)
		if row, err := LoadRow(ctx, m.App, id); err == nil {
			m.publishStatus(ctx, row, "pending")
		}
	}
	if len(ids) > 0 {
		poke(m.wakeDispatch)
	}
}

// reapGrace is how long the leader itself sees a node silent before it fails
// the node's jobs: two heartbeats. After an outage of the database, every node
// looks silent until its next heartbeat.
const reapGrace = 30 * time.Second

// reap fails the jobs running on a node that stopped sending heartbeats, and
// queues again those that a stopped or lost node had not started. The
// leader's own jobs are safe: it runs.
func (m *Manager) reap(ctx context.Context) {
	m.requeue(ctx, `NOT EXISTS (SELECT 1 FROM instances i WHERE i.hostname = j.controller_node
		AND i.node_state = 'ready' AND i.last_seen > now() - interval '2 minutes')`)
	// Seen from 90 seconds on, a node that dies is lost after 2 minutes.
	rows, err := m.DB().Query(ctx, `SELECT hostname, last_seen < now() - interval '2 minutes' FROM instances
		WHERE hostname <> $1 AND last_seen < now() - interval '90 seconds'`, m.Node)
	if err != nil {
		m.silent = nil
		return
	}
	silent := map[string]bool{}
	var host string
	var expired bool
	if _, err := pgx.ForEachRow(rows, []any{&host, &expired}, func() error { silent[host] = expired; return nil }); err != nil {
		m.silent = nil
		return
	}
	lost := m.lostSince(silent, time.Now())
	if len(lost) == 0 {
		return
	}
	jobs, err := m.DB().Query(ctx, "SELECT id FROM unified_jobs WHERE status = 'running' AND controller_node = ANY($1) AND type <> ALL($2)", lost, Processless())
	if err != nil {
		return
	}
	ids, err := pgx.CollectRows(jobs, pgx.RowTo[int64])
	if err != nil {
		return
	}
	for _, id := range ids {
		if row, err := LoadRow(ctx, m.App, id); err == nil {
			_ = m.finish(ctx, briefly, row, Result{Status: "failed", Explanation: "Job terminated due to node loss: " + row.Str("controller_node") + " stopped responding."})
		}
	}
}

// lostSince takes the nodes that are silent now, and whether for more than 2
// minutes, and returns those whose jobs to fail: this leader has also seen
// them silent for reapGrace, without a heartbeat in between.
func (m *Manager) lostSince(silent map[string]bool, now time.Time) []string {
	seen := map[string]time.Time{}
	var lost []string
	for host, expired := range silent {
		since, ok := m.silent[host]
		if !ok {
			since = now
		}
		seen[host] = since
		if expired && now.Sub(since) >= reapGrace {
			lost = append(lost, host)
		}
	}
	m.silent = seen
	return lost
}

// maintain creates upcoming daily partitions for job events and archives old ones.
func (m *Manager) maintain(ctx context.Context) {
	now := time.Now().UTC()
	for d := 0; d < 3; d++ {
		day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, d)
		name := "job_events_" + day.Format("20060102")
		_, err := m.DB().Exec(ctx, fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s PARTITION OF job_events FOR VALUES FROM ('%s') TO ('%s')`,
			name, day.Format(time.RFC3339), day.AddDate(0, 0, 1).Format(time.RFC3339)))
		if err != nil {
			// Rows for this day already landed in the default partition; keep using it.
			slog.Debug("event partition", "name", name, "err", err)
		}
	}
	for _, h := range m.MaintainHooks {
		h(ctx, m)
	}
	if err := m.ArchiveEvents(ctx, m.App.Settings.Int(ctx, "JOB_EVENTS_HOT_DAYS")); err != nil && ctx.Err() == nil {
		slog.Error("archiving job events", "err", err)
	}
}
