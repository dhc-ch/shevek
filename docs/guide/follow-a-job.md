# Follow a job and understand a failure

**Jobs** lists every run: playbooks, workflows, project syncs, inventory updates and commands. To
open a job, select its name.

## Read a job

- **Hosts × tasks** has one row per host and one column per task. Select a cell to see the task's
  result on that host.
- **Output** follows the job while it runs. **Failed only** and **Changed** filter it, and
  **↓ First failure** jumps to the first error.
- **Full result** shows everything that a task returned on a host, even what Ansible didn't print:
  all the facts of a Gathering Facts task, the answer of a web service, or the output of a command.
  To open it, select the host's line in the output, such as `ok: [web1]`, or the link under the grid.
  With the keyboard, press Tab to reach the lines, the arrows to move and Enter to open one.
- **Hosts** has the result of each host.
- **Variables** has the values the job got.
- **Changes** compares the job with the last successful one.
- **Artifacts** has the values that the playbook published with `set_stats`.
- **Details** has the rest: the credentials, the environment, the node, and who launched it.

![A failed job: the grid of hosts and tasks, and the first failed task](images/failed-job.png)

## Find why it failed

1. Open the job. The title says how many hosts failed, and the panel beside the grid shows the first
   failed task, with its message and its line in the playbook.
1. Read whether other hosts failed on the same task. One host out of many is often a problem of that
   host. All hosts at once is often the playbook, a credential or the network.
1. Read what changed since the last success: a variable, the project's
   revision, the inventory.
1. For the history of one host, select **Open host →**.

If the job has the status **Error** instead of **Failed**, Ansible didn't run to its end. **Details**
has an **Explanation**. See [Troubleshooting](troubleshooting.md).

## Run it again

- **Relaunch** starts the job again with the same values.
- **Relaunch on N failed hosts** starts it on those hosts only.
- **Relaunch from where it stopped**, on a workflow, starts the step that failed and those after it.
  See [Go on after a failure](workflows.md#go-on-after-a-failure).
- **Relaunch with changes**, under **More actions**, opens the launch form filled in with the values
  the job ran with: its inventory, limit, answers, variables, credentials. Change what you need, then
  select **Relaunch**. You can change what the template asks for at launch; the rest stays the job's.

A password that someone else typed isn't kept when you change something: its field is empty, for you
to type one.

If the job used a password that Shevek doesn't store, it asks for it again.

## Stop it

Select **Cancel**. Ansible stops, and a host can be left part-way through a task.
