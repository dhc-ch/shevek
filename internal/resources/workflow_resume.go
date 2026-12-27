package resources

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/dhc-ch/shevek/internal/api"
	"github.com/dhc-ch/shevek/internal/jobs"
)

// resumePlan says what a relaunch from the failed steps does with each node
// of the workflow job it goes on from. The nodes in neither list run again
// from scratch: they had not run, or come after one that runs again.
type resumePlan struct {
	// keep are the nodes whose outcome stands, skipped ones included.
	keep []int64
	// stopped are the nodes that stopped the workflow. They run again, but
	// not a loop's successful items, nor a nested workflow's kept nodes.
	stopped []int64
	// passed are the jobs that ran before the nodes to run again, where an
	// approval already given may be.
	passed []int64
}

// resume decides which nodes of a finished workflow job a relaunch keeps.
func (d *dag) resume() *resumePlan {
	p := &resumePlan{keep: []int64{}, stopped: []int64{}, passed: []int64{}}
	again := map[int64]bool{}
	for _, id := range d.topological() {
		n := d.nodes[id]
		after := false
		for _, parent := range n.parents {
			after = after || again[parent]
		}
		switch {
		case after, !n.decided() && n.job == 0:
			again[id] = true
		case !n.decided() || d.stoppedAt(n):
			again[id] = true
			p.stopped = append(p.stopped, id)
			p.passed = append(p.passed, n.jobIDs()...)
		default:
			p.keep = append(p.keep, id)
		}
	}
	seen := map[int64]bool{}
	var before func(id int64)
	before = func(id int64) {
		for _, parent := range d.nodes[id].parents {
			if !again[parent] && !seen[parent] {
				seen[parent] = true
				p.passed = append(p.passed, d.nodes[parent].jobIDs()...)
				before(parent)
			}
		}
	}
	for _, id := range d.order {
		if again[id] {
			before(id)
		}
	}
	return p
}

// stoppedAt: n failed and the workflow didn't go on from it. A failure or
// always path takes over from a node that failed, but not from one that was
// canceled with the workflow, before that path was taken.
func (d *dag) stoppedAt(n *wfNode) bool {
	if n.dnr || n.job == 0 || !failedStatus(n.jobStatus) {
		return false
	}
	paths := append(append([]int64{}, n.children["failure"]...), n.children["always"]...)
	if len(paths) == 0 {
		return true
	}
	canceled := n.jobStatus == "canceled"
	for _, it := range n.iters {
		canceled = canceled || it.status == "canceled"
	}
	if !canceled {
		return false
	}
	for _, id := range paths {
		if child := d.nodes[id]; child.dnr || child.job != 0 {
			return false
		}
	}
	return true
}

// jobIDs are the jobs a node ran: its own, or its loop's.
func (n *wfNode) jobIDs() []int64 {
	if n.job > 0 {
		return []int64{n.job}
	}
	var ids []int64
	for idx := range n.items {
		if it := n.iters[idx]; it.job != 0 {
			ids = append(ids, it.job)
		}
	}
	return ids
}

// planResume prepares a relaunch of a finished workflow job from its failed
// steps.
func planResume(c *Ctx, job Obj) (*resumePlan, error) {
	if boolv(job["is_sliced_job"]) {
		return nil, api.FieldError("nodes", "A sliced job has no steps: relaunch it whole.")
	}
	switch str(job["status"]) {
	case "failed", "error", "canceled":
	case "successful":
		return nil, api.FieldError("nodes", "This workflow job succeeded: it has no failed step to relaunch from.")
	default:
		return nil, api.FieldError("nodes", "This workflow job hasn't finished.")
	}
	id, _ := api.ID(job["id"])
	p, err := loadResume(c, id)
	if err == nil && p == nil {
		err = api.FieldError("nodes", "Every step of this workflow job has finished: there is none to run again. Relaunch it whole.")
	}
	return p, err
}

// loadResume is the plan of a finished workflow job, nil when it has nothing
// left to run.
func loadResume(c *Ctx, wfID int64) (*resumePlan, error) {
	d, err := loadDAG(c, wfID)
	if err != nil {
		return nil, err
	}
	if len(d.unfinishedJobs()) > 0 {
		return nil, api.BadRequest("Some steps of this workflow job are still running: wait for them, or cancel them.")
	}
	p := d.resume()
	if len(p.keep) == len(d.nodes) {
		return nil, nil
	}
	return p, nil
}

// checkApprovals refuses to reuse an approval for someone who couldn't have
// given it: what comes after it may have changed since, and would run
// unseen.
func (p *resumePlan) checkApprovals(c *Ctx) error {
	if c.User.Superuser {
		return nil
	}
	rows, err := c.DB().Query(c, `WITH RECURSIVE ran(id) AS (
			SELECT unnest($1::bigint[])
			UNION SELECT r.job_id FROM workflow_result_jobs r JOIN ran ON r.workflow_job_id = ran.id)
		SELECT j.id, j.name FROM ran JOIN unified_jobs j ON j.id = ran.id
		WHERE j.type = 'workflow_approval' AND j.status = 'successful' ORDER BY j.id`, p.passed)
	if err != nil {
		return err
	}
	type approval struct {
		ID   int64
		Name string
	}
	given, err := pgx.CollectRows(rows, pgx.RowToStructByPos[approval])
	if err != nil {
		return err
	}
	var names []string
	for _, a := range given {
		err := canApprove(c, Obj{"id": a.ID})
		if errors.Is(err, api.ErrForbidden) {
			names = append(names, fmt.Sprintf("%q", a.Name))
		} else if err != nil {
			return err
		}
	}
	if len(names) > 0 {
		return api.Detail(403, "Relaunching from the failed steps keeps the approvals already given, so only someone who can approve "+
			strings.Join(names, " and ")+" can do it. Relaunch the whole workflow to ask for them again.")
	}
	return nil
}

// resumedWorkflow is the nested workflow job that a node's own, for its
// loop's item idx if it has a loop, goes on from; its plan is nil when the
// node launches a new one.
func resumedWorkflow(c *Ctx, node int64, idx int) (Obj, *resumePlan, error) {
	var id int64
	err := c.DB().QueryRow(c, `SELECT j.id FROM workflow_job_nodes n JOIN workflow_job_nodes o ON o.id = n.resumes_node_id
		LEFT JOIN workflow_job_node_iterations i ON i.node_id = o.id AND i.idx = $2
		JOIN unified_jobs j ON j.id = coalesce(o.job_id, i.job_id)
		WHERE n.id = $1 AND j.type = 'workflow_job' AND NOT j.is_sliced_job AND j.unified_job_template_id = n.unified_job_template_id
		AND j.status IN ('failed', 'error', 'canceled')`, node, idx).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	job, err := api.Get(c, api.Lookup("workflow_jobs"), id)
	if err != nil {
		return nil, nil, err
	}
	p, err := loadResume(c, id)
	return job, p, err
}

// relaunchWorkflowJob runs a workflow job again, as it was; with a plan,
// from its failed steps.
func relaunchWorkflowJob(c *Ctx, job Obj, plan *resumePlan, launchType string, ov *LaunchOverrides) (int64, error) {
	jid, _ := api.ID(job["id"])
	ujt, _ := api.ID(job["unified_job_template"])
	values := map[string]any{}
	for _, k := range []string{"name", "description", "extra_vars", "limit", "scm_branch", "job_tags", "skip_tags", "allow_simultaneous", "webhook_service"} {
		values[k] = job[k]
	}
	values["type"], values["unified_job_template_id"], values["organization_id"] = "workflow_job", nullID(ujt), job["organization"]
	values["inventory_id"], values["launch_type"], values["is_bulk_job"] = job["inventory"], launchType, boolv(job["is_bulk_job"])
	if !c.User.Anonymous() {
		values["created_by_id"], values["modified_by_id"] = c.User.UserID, c.User.UserID
	}
	var secretAnswers map[string]any
	var secretsUser *int64
	var templateBranch string
	if err := c.DB().QueryRow(c, `SELECT j.survey_passwords, j.secrets_user_id, coalesce(t.scm_branch, '') FROM unified_jobs j
		LEFT JOIN unified_job_templates t ON t.id = j.unified_job_template_id WHERE j.id = $1`, jid).Scan(&secretAnswers, &secretsUser, &templateBranch); err != nil {
		return 0, err
	}
	values["survey_passwords"], values["secrets_user_id"] = secretAnswers, secretsUser
	var verdict *policyVerdict
	if !boolv(job["is_bulk_job"]) {
		facts := &launchFacts{typ: "workflow_job", cols: values, templateCT: "workflowjobtemplate",
			labels: idsQuery(c, "SELECT label_id FROM unified_job_labels WHERE unified_job_id = $1", jid),
			user:   launchUser(c, values, ov), workflow: launchWorkflow(ov)}
		if b := str(job["scm_branch"]); b != templateBranch {
			facts.branch = b
		}
		var err error
		if verdict, err = gateLaunch(c, facts, ov); err != nil {
			return 0, err
		}
	}
	var newID int64
	err := c.WithTx(func(c *Ctx) error {
		var err error
		if newID, err = jobs.Create(c, c.App, c.DB(), values); err != nil {
			return err
		}
		if err := copyJobNodes(c, jid, newID, plan); err != nil {
			return err
		}
		if _, err := c.DB().Exec(c, "INSERT INTO unified_job_labels (unified_job_id, label_id) SELECT $1, label_id FROM unified_job_labels WHERE unified_job_id = $2", newID, jid); err != nil {
			return err
		}
		if err := jobLaunched(c, "workflow_jobs", newID); err != nil {
			return err
		}
		if err := recordDecisions(c, c.DB(), verdict, newID); err != nil {
			return err
		}
		jobs.Wake(c, c.DB())
		return nil
	})
	return newID, err
}

// copyJobNodes snapshots the DAG of a previous workflow job, and what the
// plan, if any, keeps of its run.
func copyJobNodes(c *Ctx, oldJob, newJob int64, plan *resumePlan) error {
	// resumes_node_id maps the rows here; only the nodes the plan goes on from keep it.
	_, err := c.DB().Exec(c, `
		WITH m AS (
			INSERT INTO workflow_job_nodes (workflow_job_id, resumes_node_id, unified_job_template_id, identifier, all_parents_must_converge, extra_data,
				inventory_id, execution_environment_id, scm_branch, job_type, job_tags, skip_tags, "limit", diff_mode, verbosity, forks,
				job_slice_count, timeout, when_expr, loop_expr, loop_var, loop_concurrency)
			SELECT $2, id, unified_job_template_id, identifier, all_parents_must_converge, extra_data, inventory_id,
				execution_environment_id, scm_branch, job_type, job_tags, skip_tags, "limit", diff_mode, verbosity, forks, job_slice_count, timeout,
				when_expr, loop_expr, loop_var, loop_concurrency
			FROM workflow_job_nodes WHERE workflow_job_id = $1 ORDER BY id RETURNING resumes_node_id AS old_id, id AS new_id),
		e AS (INSERT INTO workflow_job_node_edges (from_node_id, to_node_id, kind)
			SELECT mf.new_id, mt.new_id, x.kind FROM workflow_job_node_edges x
			JOIN m mf ON mf.old_id = x.from_node_id JOIN m mt ON mt.old_id = x.to_node_id),
		cr AS (INSERT INTO workflow_job_node_credentials (node_id, credential_id)
			SELECT m.new_id, x.credential_id FROM workflow_job_node_credentials x JOIN m ON m.old_id = x.node_id),
		lb AS (INSERT INTO workflow_job_node_labels (node_id, label_id)
			SELECT m.new_id, x.label_id FROM workflow_job_node_labels x JOIN m ON m.old_id = x.node_id)
		INSERT INTO workflow_job_node_instance_groups (node_id, instance_group_id, position)
			SELECT m.new_id, x.instance_group_id, x.position FROM workflow_job_node_instance_groups x JOIN m ON m.old_id = x.node_id`, oldJob, newJob)
	if err != nil {
		return err
	}
	if err := moveNodeSecrets(c, "workflow_job_nodes", "extra_data", `SELECT resumes_node_id, id FROM workflow_job_nodes
		WHERE workflow_job_id = $1 AND strpos(extra_data::text, '$encrypted$') > 0`, newJob); err != nil {
		return err
	}
	stopped := []int64{}
	if plan != nil {
		stopped = plan.stopped
		if err := copyOutcomes(c, newJob, plan); err != nil {
			return err
		}
	}
	_, err = c.DB().Exec(c, "UPDATE workflow_job_nodes SET resumes_node_id = NULL WHERE workflow_job_id = $1 AND resumes_node_id <> ALL($2)", newJob, stopped)
	return err
}

// copyOutcomes gives a relaunched workflow job's nodes what the plan keeps.
func copyOutcomes(c *Ctx, newJob int64, plan *resumePlan) error {
	if _, err := c.DB().Exec(c, `UPDATE workflow_job_nodes n SET kept = o.job_id IS NOT NULL OR o.loop_items IS NOT NULL, job_id = o.job_id,
		do_not_run = o.do_not_run, skip_reason = o.skip_reason, ancestor_artifacts = o.ancestor_artifacts, loop_items = o.loop_items
		FROM workflow_job_nodes o WHERE n.workflow_job_id = $1 AND o.id = n.resumes_node_id AND o.id = ANY($2)`, newJob, plan.keep); err != nil {
		return err
	}
	if _, err := c.DB().Exec(c, `UPDATE workflow_job_nodes n SET ancestor_artifacts = o.ancestor_artifacts, loop_items = o.loop_items
		FROM workflow_job_nodes o WHERE n.workflow_job_id = $1 AND o.id = n.resumes_node_id AND o.id = ANY($2)
		AND o.job_id IS NULL AND o.loop_items IS NOT NULL`, newJob, plan.stopped); err != nil {
		return err
	}
	if _, err := c.DB().Exec(c, `INSERT INTO workflow_job_node_iterations (node_id, idx, job_id, kept)
		SELECT n.id, i.idx, i.job_id, true FROM workflow_job_nodes n JOIN workflow_job_node_iterations i ON i.node_id = n.resumes_node_id
		LEFT JOIN unified_jobs j ON j.id = i.job_id
		WHERE n.workflow_job_id = $1 AND (i.node_id = ANY($2) OR i.node_id = ANY($3) AND j.status = 'successful')`, newJob, plan.keep, plan.stopped); err != nil {
		return err
	}
	for _, col := range []string{"ancestor_artifacts", "loop_items"} {
		if err := moveNodeSecrets(c, "workflow_job_nodes", col, `SELECT resumes_node_id, id FROM workflow_job_nodes
			WHERE workflow_job_id = $1 AND strpos(`+col+`::text, '$encrypted$') > 0`, newJob); err != nil {
			return err
		}
	}
	return nil
}

// usedByRunningWorkflow reports whether job is a step of a workflow job still
// to finish: without it, the step would run again.
func usedByRunningWorkflow(c *Ctx, job any) (bool, error) {
	var used bool
	err := c.DB().QueryRow(c, `SELECT EXISTS (SELECT 1 FROM workflow_result_jobs r JOIN unified_jobs w ON w.id = r.workflow_job_id
		WHERE r.job_id = $1 AND w.status NOT IN ('successful', 'failed', 'error', 'canceled'))`, job).Scan(&used)
	return used, err
}
