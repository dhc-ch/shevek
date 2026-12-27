# Workflows

A workflow runs templates one after the other, or at the same time, and chooses what comes next by
how each one ends.

## Build a workflow

1. In **Templates**, select **New template**, then **Workflow template**. Enter a name, choose the
   organization, and create it.
1. On the **Visualizer** tab, select **Add the first step**.
1. Choose what the step runs: a job template, another workflow, a project sync, an inventory sync, a
   management job, or an approval. Then select **Add step**.
1. To add what comes next, select the step, then add a step after it. Choose the link:
   - **On success,** if the step succeeded;
   - **On failure,** if it failed;
   - **Always.**
1. Select **Launch** to try it.

Steps that start from the same step run at the same time. A step with several links into it waits
for the steps before it to finish, and runs if at least one of them leads to it. To run it only if all of
them do, turn on **Wait for all parents**.

The page of the run shows the same graph, with the state of each step. Select a step to open its job.

![A workflow in the visualizer, with an approval step selected](images/workflow.png)

## Wait for a person

Add a step of the type **Approval**. Enter a name and the instructions that approvers see. With
**Time out after (minutes)**, the step fails if nobody decides in time. People with the Approve role
on the workflow decide in [Approvals](approvals.md).

## Pass a value to the next step

A playbook publishes a value with `set_stats`:

```yaml
- ansible.builtin.set_stats:
    data:
      version: "1.4.2"
```

The next steps get `version` as an extra variable.

## Run a step only when, or once per item

In a step's settings:

- **Run only when** takes a condition, such as `env == 'prod'` or
  `nodes.build.artifacts.version != nil`. When it's false, the step is skipped.
- **Repeat for each item of a list** runs the template once per item. **At most at once** limits how
  many run together.

## Go on after a failure

When a workflow failed or was canceled, open its run:

- **Relaunch from where it stopped** runs the step that failed and those after it. The steps that
  succeeded aren't run again: the graph marks them as kept. After an approval, only someone who can
  approve it can do this.
- **Relaunch** runs the whole workflow again.

For the expressions, typed outputs and more examples, see
[Workflow conditions, loops and outputs](../workflows.md).
