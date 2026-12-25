# Changes, drift and reports

What changed before a failure, what each host went through, and how jobs do over time.

## What changed since the last good run

A failed job's page answers the first question after a failure: what differs from the last
run that worked. Under **Last success of this template**, the host × task grid's detail and the
**Why it failed** panel list up to three changes, each linked to the job's **Changes** tab,
which lists them all. When nothing changed, they say so. The cause is then outside Shevek,
such as the target hosts, the network or a cloud API.

The **Changes** tab shows for every finished run of a job or workflow template, successful runs
too. It compares the run with:

- **the last success:** the template's latest successful run that finished before this one,
  ordered by when runs finished, then by ID, as [Notify when a result changes](notifications.md#notify-when-a-result-changes)
  compares;
- **the previous run,** when the template never succeeded before;
- **a run you choose** with **Compare with**, or `?since=<job id>` in the API.

Only runs of the same template and kind count, and a slice of a sliced job compares with the
same slice of earlier runs. A run you can't see is skipped.

| Section | What it lists |
| --- | --- |
| Project | The revisions both runs checked out, and the commits between them: at most 50, with their total. |
| Template, inventory and credentials | Who edited each one between the runs and when, and its fields before and after, from the version history. A template's section links to its **History** page. |
| Launch inputs | The prompted values that differ, one extra variable at a time. A difference the template's edit explains shows with the template. |
| Execution environment | Its edits, and the image and digest each run ran in. "Same tag, new image" means a tag such as `:latest` now names another image. |
| Hosts | The hosts one run had and the other didn't, when both ran on hosts. |
| Nodes | For a workflow, the nodes added, removed or running another template, and each node's two jobs, with a link to the node job's own changes. |

Through the API, read `jobs/N/changes/` or `workflow_jobs/N/changes/`, with `?since=` to choose
the run. `compared_with` names the run and its `reason`: `last_success`, `previous` or `chosen`.
`count` is the number of changes. A template's first run has `compared_with: null`.

- **Secrets:** a secret field, a credential's secret input or a survey password says only that
  it changed. Its values stay `$encrypted$`.
- **Rights:** an inventory, credential or project you can't read shows that it changed, without
  its fields, its editors or its commits.
- **Commits** come from the node's own copy of the project's repository. A node that has no copy,
  such as a chart replica that never synced the project, or a copy without the newer revision,
  says so; sync the project to list them. When the older revision is gone, the history was
  rewritten by a force push. Commits are listed for git projects only.
- **Image digests** are recorded from this version on, for jobs that run in a container: podman
  or docker on a node, and container groups. A job run directly by ansible-runner, without a
  container, has none. Older jobs have no digest, so their image compares by name only.

## Host history and drift

A host's page shows under **Task history** every task that touched the host in the last 5 days,
grouped by template, one column per 4 hours, oldest on the left. Each cell is the task's worst
result in those hours, ranked as on the job page's matrix: unreachable, failed, changed, ok,
skipped. A dashed cell is a check-mode run. Click a cell to open its run.

The column on the right flags a row, and **What the matrix is telling you** explains each flag,
with the run to open:

| Flag | When |
| --- | --- |
| changes every run | The task reported changed on every run in the window, 3 at least, check-mode runs aside. It probably isn't idempotent: it writes a timestamp, or runs a command without `changed_when`. |
| new failure | Its latest result failed, or the host was unreachable, after a success. The host's title then says **Failing since #N**, the first of those failed runs. |
| drift *when* | It changed in a run between two ok runs, check-mode runs aside, with nothing changed between the ok run and that one: the same project revision, the same extra variables, and no edit to the template. Someone changed the host outside Ansible, and the run put it back. Inventory and host variables aren't compared. |
| drifted | A check-mode run found that it would change the host. |

Skipped results don't count. Rows that fail or change on every run are tinted. Through the API,
read `hosts/N/task_history/`, Shevek's, with `?days=` for a longer window, up to the retention.
It returns each template's tasks with their results and flags, from the jobs you can see.

### Find drift with check mode

To find drift, run a template in check mode (job type **Check**) with diff mode. When a
check-mode run reports a task changed on a host, the host is drifted for that task, with the
diff the task returned. With a schedule, the template becomes a drift report.

The **Drift** page, under **Resources**, lists the drifted tasks of the hosts in the inventories
you can read, from the job templates you can read, since a diff is job output: since when, the run that found each one and the latest that still did, and the
diff. Through the API, read `host_drift/`, Shevek's, filtered as other lists, such as
`?inventory=` or `?host__name__icontains=`.

A drift stays until a later run of the same template, in check mode or not, reports the task
unchanged on the host:

- A run that puts the host back reports changed, so the drift stays. The next run, which finds
  nothing to change, clears it.
- A drift belongs to its template and task. Another template's runs don't clear it.
- A diff larger than 256 KiB isn't kept: the run's output has it. A diff is masked as the job's
  output is, and a `no_log` task has none.

### Retention

Each host's task results are stored as the job's events are, in a table of their own, so they
outlive job events (`JOB_EVENTS_HOT_DAYS`). `HOST_HISTORY_DAYS`, 30 by default in the job
settings, is how long they're kept. The management job **Cleanup Host History**
(`cleanup_host_history`, daily by default) deletes older ones, and with `dry_run` counts them.
`days` takes no part, and open drift stays. `0` turns the history off: no results are stored,
drift isn't tracked, and the cleanup deletes every result.

- Results come from jobs of job templates, not from ad hoc commands. A task that ran more than
  once on a host in a job keeps its worst result.
- Deleting a job, as **Cleanup Job Details** does, deletes its results. Deleting a host or a
  template deletes its drift.

## Reports

The **Reports** page, under **Automation**, shows how the runs of job templates did over a
period: totals, each template's success rate and durations, trends, the hosts automated and
failing, and who launches what. Through the API, read `reports/`, Shevek's: `reports/totals/`,
`reports/templates/`, `reports/trends/`, `reports/hosts/` and `reports/launches/`.

### Period and filters

- **Period:** 7, 30 or 90 days up to today (`period=`, 30 by default), or **Dates** (`from=` and
  `to=`, `YYYY-MM-DD`, both included, `to` today by default), at most 3,650 days. Days are UTC
  days.
- **Filters:** organization, template, inventory, project and label (`organization=`,
  `template=`, `inventory=`, `project=` and `label=`, each an ID), and the launch type
  (`launch_type=`). Without an organization in its URL, the page starts from the organization
  chosen in the top bar.
- Each report returns its `period`: its days, the previous period of the same length that the
  templates compare with (`previous_from` and `previous_to`), the first day of the history
  (`kept_since`) and `cut_short`.

### What each report counts

The reports count the runs of job templates that finished: successful, failed (`failed` or
`error`) and canceled. A workflow's runs count through its nodes' jobs. A canceled run counts
as a run, but not in success rates, durations or flips. A success rate is the successful runs
divided by the successful and failed ones.

| Report | What it shows |
| --- | --- |
| Totals | Runs, success rate, hours of automation (the runs' total duration), host runs (a host in a run) and hosts, and the 5 projects with the most runs. |
| Templates | Each template's runs and success rate, the rate's change against the previous period, the median and 95th percentile duration, flips (runs whose result, success or failure, differs from the run before), and the last failure. Worst first: the lowest success rate, then the most failures. `order_by=` sorts by `name`, `runs`, `failed`, `success_rate`, `success_rate_change`, `median_duration`, `p95_duration`, `flips` or `last_failure`, with `-` to reverse, and rows without a value come last. A deleted template keeps its name. |
| Trends | Runs, the failure rate and the median duration, per day or per week from Monday: per day for periods of up to 31 days, per week otherwise, or as `interval=day` or `week` says. The page charts the median duration once you choose a template. |
| Hosts | The hosts automated per organization and month, and the 50 hosts that failed most: runs in which the host failed a task or couldn't be reached. |
| Launches | Runs by user, by team and by launch type. A team counts the runs its members launched, so a user in two teams counts in both. Runs that no user launched, such as a schedule's, count under no user. |

Each table links to what's behind it: a template's jobs, a run, a host, or a user's or launch
type's jobs.

A launch type is AWX's `launch_type` (`manual`, `relaunch`, `callback`, `scheduled`,
`dependency`, `workflow`, `webhook`, `sync` or `scm`), except two of Shevek's: `portal` for the
runs of a portal request and `event_rule` for those of an event rule.

### Who sees what

A report counts only the runs you may read as jobs:

- The runs of the job templates you may read, through a role on the template or on its
  organization, also after the template is deleted.
- The runs you launched, except a portal request's: its requester follows the request, not its
  jobs.

Superusers and system auditors see every run. The rights apply as long as the history keeps a
run, after its job is deleted too.

### CSV and saved reports

**CSV**, on each table, downloads the rows the API returns. The columns are the API's fields,
with `last_failure.job` and `last_failure.finished` for a template's last failure, in RFC 4180
with CRLF line ends. A text that starts with `=`, `+`, `-`, `@`, a tab or a carriage return gets
a leading `'`, so that a spreadsheet doesn't run it as a formula. The file is named
`shevek-<report>-<from>-to-<to>.csv`.

**+ Save report** keeps the period, the filters and the interval as a chip above the report. The
chips are kept with your account, in every browser you sign in to.

### Report history

The reports read a history of their own, not the jobs: a short row per finished run, and a row
per host, day and kind of run. Jobs fill it as they finish and their host summaries are stored,
and the upgrade to this version fills it from the jobs already there. It outlives the jobs that
**Cleanup Job Details** deletes.

`REPORT_HISTORY_DAYS`, 400 by default in the job settings, is how long the history is kept.
**Cleanup Job Details** (`cleanup_jobs`) also deletes the history older than that, whatever its
`days`, and with `dry_run` counts it. A period that starts before the history says that it's
cut short. [benchmarks.md](benchmarks.md#reports) measures the reports on a history of a
million runs.
