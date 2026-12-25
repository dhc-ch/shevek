# Reports, drift and host history

## How templates do over time

**Reports** has the runs of a period: the success rate, the hours of automation, the templates that
fail most, the hosts that fail most, and who launches what.

1. Choose the **Period**, and filter by organization, template, inventory, project or label.
1. To keep the choice, select **+ Save report**.
1. To take a table elsewhere, select **CSV**.

![A report of the last days](images/reports.png)

A flip is a run whose result differs from the run before. A template with many flips is unstable,
even with a good success rate.

## Hosts that differ from what you set

Drift is what a check finds different on a host after your last real run.

1. Create or copy a template that applies the wanted state. Set **Job type** to **Check**, and turn on
   **Show changes (--diff)**.
1. Add a [schedule](schedules.md) to it, such as every night.

When a run finds a task that would change something, the host and the task show in **Drift**. They stay
until a later run finds nothing to change. To correct a host, run the same playbook on it in **Run**
mode.

## The history of a host

A host's page, from **Hosts**, shows every task that touched it over the last days. Use it to answer
"what changed on this machine?" across all templates.

**Host metrics**, for superusers, counts the hosts that jobs have automated, by month.

See [Changes, drift and reports](../reports.md) for how each is computed.
