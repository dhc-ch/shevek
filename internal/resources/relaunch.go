package resources

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/dhc-ch/shevek/internal/api"
	"github.com/dhc-ch/shevek/internal/crypto"
	"github.com/dhc-ch/shevek/internal/vars"
)

// relaunch is a finished job that is to run again, maybe with changes.
type relaunch struct {
	id int64
	// tpl is the job's template as it is now, and prompts the launch fields
	// it may ask for, with the flag that allows each.
	tpl     Obj
	prompts map[string]string
	// values are the launch fields the job runs again with, and vars its
	// variables, their secrets encrypted.
	values Obj
	vars   map[string]any
	// secrets are the names of the variables the job gets decrypted, and
	// typedBy the user who typed them; 0: nobody, or it isn't known.
	secrets map[string]any
	typedBy int64
}

// relaunchChanges is what a relaunch does differently from its job.
type relaunchChanges struct {
	fields Obj
	// vars, when not nil, are the variables and answers someone typed, and
	// keptVars those of the job that its template doesn't ask for.
	vars, keptVars map[string]any
	typedBy        int64
}

func (ch *relaunchChanges) any() bool { return len(ch.fields) > 0 || ch.vars != nil }

func newRelaunch(c *Ctx, tpl, job Obj, prompts map[string]string, values Obj) (*relaunch, error) {
	id, _ := api.ID(job["id"])
	r := &relaunch{id: id, tpl: tpl, prompts: prompts, values: values}
	r.vars, _ = vars.Parse(str(job["extra_vars"]))
	var typedBy *int64
	if err := c.DB().QueryRow(c, "SELECT survey_passwords, secrets_user_id FROM unified_jobs WHERE id = $1", id).Scan(&r.secrets, &typedBy); err != nil {
		return nil, err
	}
	if typedBy != nil {
		r.typedBy = *typedBy
	}
	return r, nil
}

// jobRelaunch is the relaunch of a job, or of the first slice of a sliced one.
func jobRelaunch(c *Ctx, jt, job Obj) (*relaunch, error) {
	id, _ := api.ID(job["id"])
	jtID, _ := api.ID(jt["id"])
	values := Obj{"start_at_task": str(jt["start_at_task"])}
	for _, f := range []string{"inventory", "limit", "job_tags", "skip_tags", "job_type", "verbosity", "diff_mode", "scm_branch",
		"forks", "timeout", "execution_environment", "job_slice_count"} {
		values[f] = job[f]
	}
	creds := []any{}
	for _, cid := range jobCredentialIDs(c, id) {
		creds = append(creds, cid)
	}
	values["credentials"] = creds
	addLaunchChoices(c, values, id, jtID)
	return newRelaunch(c, jt, job, promptable, values)
}

func workflowRelaunch(c *Ctx, wf, job Obj) (*relaunch, error) {
	id, _ := api.ID(job["id"])
	wfID, _ := api.ID(wf["id"])
	values := Obj{}
	for _, f := range []string{"inventory", "limit", "scm_branch", "job_tags", "skip_tags"} {
		values[f] = job[f]
	}
	addLaunchChoices(c, values, id, wfID)
	return newRelaunch(c, wf, job, workflowPrompts, values)
}

// keepsSecrets says whether the user of c may have the job's secrets used
// again with other values, which could send them elsewhere: whoever typed
// them, and superusers.
func (r *relaunch) keepsSecrets(c *Ctx) bool {
	return c.User.Superuser || r.typedBy != 0 && r.typedBy == c.User.UserID
}

// defaults are what the launch form shows: the job's values, in the shape
// of a template's launch defaults. Its secrets are left out when the user
// has to type them again.
func (r *relaunch) defaults(c *Ctx, job Obj) (Obj, error) {
	out := Obj{}
	var err error
	for field := range r.prompts {
		switch field {
		case "inventory":
			out[field], err = named(c, "inventories", r.values[field])
		case "execution_environment":
			if _, ok := api.ID(r.values[field]); ok {
				out[field], err = named(c, "execution_environments", r.values[field])
			}
		case "credentials":
			out[field], err = credentialDefaults(c, idsOf(r.values[field]))
		case "labels", "instance_groups":
			list := []Obj{}
			for _, id := range idsOf(r.values[field]) {
				var o Obj
				if o, err = named(c, field, id); err != nil {
					return nil, err
				}
				list = append(list, o)
			}
			out[field] = list
		default:
			out[field] = job[field]
		}
		if err != nil {
			return nil, err
		}
	}
	shown := maps.Clone(r.vars)
	if !r.keepsSecrets(c) {
		for k := range r.secrets {
			delete(shown, k)
		}
	}
	out["extra_vars"] = vars.PyJSON(api.MaskSecrets(shown))
	return out, nil
}

// changes reads the launch fields of body. One that repeats the job's own
// value changes nothing, and null goes back to the template's. The others are
// checked as a launch's: the template has to ask for them.
func (r *relaunch) changes(c *Ctx, body Obj) (*relaunchChanges, error) {
	ch := &relaunchChanges{fields: Obj{}, typedBy: r.typedBy}
	ignore := c.App.Settings.Bool(c, "IGNORE_UNPROMPTED_LAUNCH_FIELDS")
	fe := api.FieldErrors{}
	for field, flag := range r.prompts {
		v, given := body[field]
		switch {
		case !given || sameField(field, v, r.values[field]):
		case boolv(r.tpl[flag]):
			ch.fields[field] = v
		case v != nil && !ignore:
			fe.Add(field, "Field is not configured to prompt on launch.")
		}
	}
	if err := r.changeVars(c, body, ch, ignore, fe); err != nil {
		return nil, err
	}
	if err := fe.Err(); err != nil {
		return nil, err
	}
	if !ch.any() {
		return ch, nil
	}
	return ch, r.checkSecrets(c, ch)
}

// changeVars reads the variables of body, which replace those the job was
// launched with. $encrypted$ stands for the job's own secret.
func (r *relaunch) changeVars(c *Ctx, body Obj, ch *relaunchChanges, ignore bool, fe api.FieldErrors) error {
	given, ok := body["extra_vars"].(map[string]any)
	if s, isText := body["extra_vars"].(string); isText {
		var err error
		if given, err = vars.Parse(s); err != nil {
			fe.Add("extra_vars", err.Error())
			return nil
		}
	} else if !ok {
		return nil
	}
	own, _ := vars.Parse(str(r.tpl["extra_vars"]))
	asksVars := boolv(r.tpl["ask_variables_on_launch"])
	questions := map[string]map[string]any{}
	if boolv(r.tpl["survey_enabled"]) {
		id, _ := api.ID(r.tpl["id"])
		qs, _ := templateSurvey(c, id)["spec"].([]any)
		for _, q := range qs {
			if qm, ok := q.(map[string]any); ok {
				questions[str(qm["variable"])] = qm
			}
		}
	}
	computed := func(k string) bool { return questions[k]["value_from"] != nil }

	before, kept := map[string]any{}, map[string]any{}
	for k, v := range r.vars {
		switch {
		case computed(k), repeatsVar(own, k, v):
		case asksVars || questions[k] != nil:
			before[k] = v
		default:
			kept[k] = v
		}
	}
	typed := map[string]any{}
	var unasked, foreign []string
	for k, v := range given {
		if stored := r.vars[k]; v == crypto.Placeholder && isCiphertext(stored) {
			switch {
			case computed(k):
				continue
			case r.keepsSecrets(c):
				v = stored
			case questions[k] == nil:
				foreign = append(foreign, k)
				continue
			}
		}
		switch {
		case repeatsVar(own, k, v), computed(k) && repeatsVar(r.vars, k, v):
		case asksVars || questions[k] != nil:
			typed[k] = v
		case !ignore && !repeatsVar(r.vars, k, v):
			unasked = append(unasked, k)
		}
	}
	if len(foreign) > 0 {
		return foreignSecrets(foreign)
	}
	if len(unasked) > 0 {
		fe.Add("extra_vars", unpromptedVars(unasked))
	}
	if vars.MustJSON(typed) != vars.MustJSON(before) {
		ch.vars, ch.keptVars = typed, kept
	}
	return nil
}

// checkSecrets refuses changes that keep a secret someone else typed, and
// says who typed those of the new job.
func (r *relaunch) checkSecrets(c *Ctx, ch *relaunchChanges) error {
	used := r.vars
	if ch.vars != nil {
		used = maps.Clone(ch.keptVars)
		maps.Copy(used, ch.vars)
	}
	var kept []string
	for k := range r.secrets {
		if v, ok := used[k]; ok && isCiphertext(v) {
			kept = append(kept, k)
		}
	}
	if len(kept) > 0 && !r.keepsSecrets(c) {
		return foreignSecrets(kept)
	}
	switch {
	case ch.vars == nil:
	case len(kept) == 0 || r.typedBy == c.User.UserID:
		ch.typedBy = c.User.UserID
	default:
		// Secrets of two people: only a superuser may have them all used again.
		ch.typedBy = 0
	}
	return nil
}

func foreignSecrets(names []string) error {
	sort.Strings(names)
	return api.FieldError("extra_vars", fmt.Sprintf("Variables %s hold secrets that you didn't type: they can't be used with other values. Give new ones, or launch the template.", strings.Join(names, ", ")))
}

func isCiphertext(v any) bool {
	s, ok := v.(string)
	return ok && crypto.IsEncrypted(s)
}

// sameField reports whether a launch field has the value the job had.
func sameField(field string, v, had any) bool {
	switch field {
	case "inventory", "execution_environment":
		a, aok := api.ID(v)
		b, bok := api.ID(had)
		return aok == bok && a == b
	case "credentials", "labels", "instance_groups":
		if _, isList := v.([]any); !isList && v != nil {
			return false
		}
		a, b := idsOf(v), idsOf(had)
		if field != "instance_groups" {
			slices.Sort(a)
			slices.Sort(b)
		}
		return slices.Equal(a, b)
	}
	if (v == nil || v == "") && (had == nil || had == "") {
		return true
	}
	return vars.MustJSON(v) == vars.MustJSON(had)
}

// launch prepares the launch of the relaunch: its context, which opens the
// job's secrets, its template, body and overrides.
func (r *relaunch) launch(c *Ctx, ch *relaunchChanges, passwords Obj, check **policyVerdict) (*Ctx, Obj, Obj, *LaunchOverrides, error) {
	kept := maps.Clone(r.values)
	delete(kept, "credentials")
	body := passwords
	for f, v := range ch.fields {
		delete(kept, f)
		if v != nil {
			body[f] = v
		}
	}
	ov := &LaunchOverrides{Trusted: kept, PolicyCheck: check, ExtraJob: map[string]any{}}
	if ch.typedBy != 0 {
		ov.ExtraJob["secrets_user_id"] = ch.typedBy
	}
	tpl, replayed := r.tpl, r.vars
	if ch.vars != nil {
		replayed = ch.keptVars
		body["extra_vars"], ov.CheckVars, ov.KeptVars = ch.vars, true, ch.keptVars
	} else {
		body["extra_vars"], tpl = r.vars, answeredTemplate(tpl, r.vars)
	}
	// The variables the job got at launch are checked again; its template's
	// are the template's own.
	own, _ := vars.Parse(str(r.tpl["extra_vars"]))
	launched := map[string]any{}
	for k, v := range replayed {
		if _, ok := own[k]; !ok {
			launched[k] = v
		}
	}
	if err := refuseAnsibleVars(c, "extra_vars", launched); err != nil {
		return nil, nil, nil, nil, err
	}
	if ch.vars == nil || r.keepsSecrets(c) {
		c = withJobSecrets(c, r.id)
	}
	return c, tpl, body, ov, nil
}

// addLaunchChoices adds to a relaunch's prompts the labels and instance
// groups its original job was launched with: the job's labels the template
// does not have (now), and the instance groups chosen at launch, in order.
// As prompts, they are checked like a launch's (see checkPromptedLabelsAndGroups).
func addLaunchChoices(c *Ctx, trusted Obj, job, template int64) {
	ids := func(sql string, args ...any) []any {
		rows, err := c.DB().Query(c, sql, args...)
		if err != nil {
			return nil
		}
		defer rows.Close()
		var out []any
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				out = append(out, id)
			}
		}
		return out
	}
	if l := ids(`SELECT label_id FROM unified_job_labels WHERE unified_job_id = $1 AND label_id NOT IN
		(SELECT label_id FROM unified_job_template_labels WHERE unified_job_template_id = $2) ORDER BY label_id`, job, template); len(l) > 0 {
		trusted["labels"] = l
	}
	if g := ids("SELECT instance_group_id FROM instance_group_links WHERE content_type = 'unifiedjob' AND object_id = $1 ORDER BY position", job); len(g) > 0 {
		trusted["instance_groups"] = g
	}
}

// checkReplayedCredentials requires, to run a job again with its credentials,
// the use of those that aren't its template's: whoever launched it chose
// them, and had to be allowed to.
func checkReplayedCredentials(c *Ctx, template int64, creds []int64) error {
	own := templateCredentials(c, template)
	for _, id := range creds {
		if slices.Contains(own, id) {
			continue
		}
		if err := api.RequirePermID(c, "credentials", "credentials", id, "use"); err != nil {
			if errors.Is(err, api.ErrForbidden) {
				return &api.Error{Status: http.StatusForbidden, Body: Obj{"detail": "Job was launched with a credential you do not have access to."}}
			}
			return err
		}
	}
	return nil
}

// relaunchJob runs a job of jt again, or a sliced job from its first slice,
// with the values it ran with but those body changes. hosts, when set, is
// the limit it runs on.
func relaunchJob(c *Ctx, jt, job Obj, sliced bool, hosts string, body Obj, check **policyVerdict) (int64, error) {
	jtID, _ := api.ID(jt["id"])
	r, err := jobRelaunch(c, jt, job)
	if err != nil {
		return 0, err
	}
	if hosts != "" {
		if body["limit"] != nil {
			return 0, api.FieldError("hosts", "Give either hosts or limit.")
		}
		r.values["limit"] = hosts
	}
	ch, err := r.changes(c, body)
	if err != nil {
		return 0, err
	}
	_, reslice := ch.fields["job_slice_count"]
	if n, _ := api.ID(job["job_slice_number"]); reslice && !sliced && n > 0 {
		return 0, api.FieldError("job_slice_count", "This job is one slice of a sliced job: relaunch the sliced job to change it.")
	}
	lc, tpl, launchBody, ov, err := r.launch(c, ch, passwordFields(body), check)
	if err != nil {
		return 0, err
	}
	if !sliced && !reslice {
		ov.ExtraJob["job_slice_number"], ov.ExtraJob["job_slice_count"] = job["job_slice_number"], job["job_slice_count"]
	}
	if _, changed := ch.fields["credentials"]; !changed {
		creds := idsOf(r.values["credentials"])
		if err := checkReplayedCredentials(c, jtID, creds); err != nil {
			return 0, err
		}
		if len(creds) > 0 {
			ov.Credentials = creds
		}
	}
	id, _, err := LaunchJobTemplate(lc, tpl, launchBody, "relaunch", ov)
	return id, err
}

// relaunchable is the template of a job, for someone who may launch it.
func relaunchable(c *Ctx, resource string, id any, deleted string) (Obj, error) {
	tplID, ok := api.ID(id)
	if !ok {
		return nil, api.BadRequest(deleted)
	}
	tpl, err := api.Get(c, api.Lookup(resource), tplID)
	if err != nil {
		return nil, api.BadRequest(deleted)
	}
	return tpl, allowed(api.HasPerm(c, api.Lookup(resource), tpl, "execute"))
}

// handleRelaunch implements /jobs/N/relaunch/.
func handleRelaunch(c *Ctx, w http.ResponseWriter, r *http.Request, job Obj) {
	if r.Method == "GET" {
		jid, _ := api.ID(job["id"])
		total := countQuery(c, "SELECT count(*) FROM job_host_summaries WHERE job_id = $1", jid)
		out := Obj{"passwords_needed_to_start": nonNil(passwordsNeeded(c, jobCredentialIDs(c, jid))),
			"retry_counts": Obj{"all": total, "failed": len(failedHosts(c, jid))}}
		if err := addRelaunchDefaults(c, out, "job_templates", job["job_template"], job, jobRelaunch); err != nil {
			api.WriteError(w, err)
			return
		}
		api.WriteJSON(w, 200, out)
		return
	}
	serveRelaunch(c, w, r, func(body Obj) (int64, error) { return relaunchPlaybook(c, job, body, nil) })
}

// addRelaunchDefaults adds the values of a relaunch's form to out. A job
// whose template was deleted has none.
func addRelaunchDefaults(c *Ctx, out Obj, resource string, template any, job Obj, of func(c *Ctx, tpl, job Obj) (*relaunch, error)) error {
	id, ok := api.ID(template)
	if !ok {
		return nil
	}
	tpl, err := api.Get(c, api.Lookup(resource), id)
	if errors.Is(err, api.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	r, err := of(c, tpl, job)
	if err != nil {
		return err
	}
	out["defaults"], err = r.defaults(c, job)
	return err
}

func failedHosts(c *Ctx, job int64) []string {
	var out []string
	rows, err := c.DB().Query(c, "SELECT host_name FROM job_host_summaries WHERE job_id = $1 AND failed ORDER BY host_name", job)
	if err != nil {
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		var h string
		if rows.Scan(&h) == nil {
			out = append(out, h)
		}
	}
	return out
}

func relaunchPlaybook(c *Ctx, job, body Obj, check **policyVerdict) (int64, error) {
	jt, err := relaunchable(c, "job_templates", job["job_template"], "Job Template for this job has been deleted.")
	if err != nil {
		return 0, err
	}
	hosts := ""
	if str(body["hosts"]) == "failed" {
		jid, _ := api.ID(job["id"])
		if hosts = strings.Join(failedHosts(c, jid), ","); hosts == "" {
			return 0, api.FieldError("hosts", "No failed hosts to relaunch on.")
		}
	}
	return relaunchJob(c, jt, job, false, hosts, body, check)
}

func serveRelaunch(c *Ctx, w http.ResponseWriter, r *http.Request, run func(body Obj) (int64, error)) {
	body, err := api.ReadBody(r)
	if err != nil {
		api.WriteError(w, err)
		return
	}
	id, err := run(normalizeObj(body))
	if err != nil {
		api.WriteError(w, err)
		return
	}
	writeLaunched(c, w, id, nil)
}

// relaunchCheckView serves jobs/N/relaunch_check/ and
// workflow_jobs/N/relaunch_check/: what the launch policies would decide of
// a relaunch with this body, as launch_check does of a launch.
func relaunchCheckView(run func(c *Ctx, job, body Obj, check **policyVerdict) (int64, error)) func(*Ctx, http.ResponseWriter, *http.Request, Obj) {
	return func(c *Ctx, w http.ResponseWriter, r *http.Request, job Obj) {
		body, err := api.ReadBody(r)
		if err != nil {
			api.WriteError(w, err)
			return
		}
		var v *policyVerdict
		if _, err = run(c, job, normalizeObj(body), &v); err == nil {
			err = errors.New("the relaunch wasn't checked")
		}
		if !errors.Is(err, errLaunchChecked) {
			api.WriteError(w, err)
			return
		}
		api.WriteJSON(w, 200, verdictJSON(v))
	}
}

// firstSlice is the job whose values a sliced job runs again with: its
// slices share one launch.
func firstSlice(c *Ctx, workflowJob int64) (Obj, error) {
	var id int64
	if err := c.DB().QueryRow(c, "SELECT job_id FROM workflow_job_nodes WHERE workflow_job_id = $1 AND job_id IS NOT NULL ORDER BY id LIMIT 1", workflowJob).Scan(&id); err != nil {
		return nil, api.BadRequest("Slices of this job have been deleted.")
	}
	slice, err := api.Get(c, api.Lookup("jobs"), id)
	if err != nil {
		return nil, api.BadRequest("Slices of this job have been deleted.")
	}
	return slice, nil
}

// handleWorkflowRelaunch implements /workflow_jobs/N/relaunch/.
func handleWorkflowRelaunch(c *Ctx, w http.ResponseWriter, r *http.Request, job Obj) {
	if r.Method == "GET" {
		// Only a sliced job replays a template that may ask for passwords.
		out := Obj{"passwords_needed_to_start": []string{}}
		var err error
		if boolv(job["is_sliced_job"]) {
			jid, _ := api.ID(job["id"])
			if slice, gone := firstSlice(c, jid); gone == nil {
				sid, _ := api.ID(slice["id"])
				out["passwords_needed_to_start"] = nonNil(passwordsNeeded(c, jobCredentialIDs(c, sid)))
				err = addRelaunchDefaults(c, out, "job_templates", job["unified_job_template"], slice, jobRelaunch)
			}
		} else {
			err = addRelaunchDefaults(c, out, "workflow_job_templates", job["unified_job_template"], job, workflowRelaunch)
		}
		if err != nil {
			api.WriteError(w, err)
			return
		}
		api.WriteJSON(w, 200, out)
		return
	}
	serveRelaunch(c, w, r, func(body Obj) (int64, error) { return relaunchWorkflow(c, job, body, nil) })
}

func relaunchWorkflow(c *Ctx, job, body Obj, check **policyVerdict) (int64, error) {
	jid, _ := api.ID(job["id"])
	failedOnly := false
	switch v := body["nodes"]; v {
	case nil, "", "all":
	case "failed":
		failedOnly = true
	default:
		return 0, api.FieldError("nodes", fmt.Sprintf("\"%v\" is not a valid choice: all or failed.", v))
	}
	ujt, hasTemplate := api.ID(job["unified_job_template"])
	switch {
	case !hasTemplate && boolv(job["is_bulk_job"]):
		// A bulk job has no template: as in AWX, only superusers relaunch it.
		if !c.User.Superuser {
			return 0, api.ErrForbidden
		}
		for _, f := range append(slices.Collect(maps.Keys(workflowPrompts)), "extra_vars") {
			if body[f] != nil {
				return 0, api.FieldError(f, "A bulk job has no template that asks for it: it runs again as it was.")
			}
		}
	case boolv(job["is_sliced_job"]) && !failedOnly:
		jt, err := relaunchable(c, "job_templates", ujt, "Job template for this sliced job has been deleted.")
		if err != nil {
			return 0, err
		}
		slice, err := firstSlice(c, jid)
		if err != nil {
			return 0, err
		}
		return relaunchJob(c, jt, slice, true, "", body, check)
	case boolv(job["is_sliced_job"]):
		if err := allowed(ujtPerm(c, ujt, "execute")); err != nil {
			return 0, err
		}
	default:
		wf, err := relaunchable(c, "workflow_job_templates", job["unified_job_template"], "Cannot relaunch workflow job: its template has been deleted.")
		if err != nil {
			return 0, err
		}
		r, err := workflowRelaunch(c, wf, job)
		if err != nil {
			return 0, err
		}
		ch, err := r.changes(c, body)
		switch {
		case err != nil:
			return 0, err
		case ch.any() && failedOnly:
			return 0, api.FieldError("nodes", "Going on from where a workflow stopped uses the values it ran with. Relaunch it whole to change them.")
		case ch.any():
			lc, tpl, launchBody, ov, err := r.launch(c, ch, Obj{}, check)
			if err != nil {
				return 0, err
			}
			id, _, err := LaunchWorkflowJobTemplate(lc, tpl, launchBody, "relaunch", ov)
			return id, err
		}
	}
	var plan *resumePlan
	if failedOnly {
		var err error
		if plan, err = planResume(c, job); err == nil {
			err = plan.checkApprovals(c)
		}
		if err != nil {
			return 0, err
		}
	}
	return relaunchWorkflowJob(c, job, plan, "relaunch", &LaunchOverrides{PolicyCheck: check})
}
