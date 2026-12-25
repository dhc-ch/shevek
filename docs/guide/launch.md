# Launch a template

You need the Execute role on the template.

1. In **Templates**, open the template and select **Launch**. **Operator view**, in your avatar's
   menu, lists only what you can run.
1. Answer the questions. A template asks what its owner chose: survey questions, and values such as
   the inventory, the limit or extra variables.
1. Read **What will happen**, beside the form:
   - the playbook, and the revision of the project;
   - the inventory, and how many hosts your limit leaves;
   - how long it usually takes, and how the last run ended;
   - **Watch out:** for example, hosts that failed in their last run;
   - **Variables this run will see:** each value, and what set it.
1. Select **Launch on N hosts**.

![A launch form, with the questions on the left and what will happen on the right](images/launch.png)

You see the [job's page](follow-a-job.md).

## Limit the hosts

If the template asks for a limit, enter an Ansible host pattern:

| Limit | Runs on |
|---|---|
| `web01,web02` | Two hosts |
| `web` | The group `web` |
| `web:&eu` | The hosts that are in both `web` and `eu` |
| `web:!web03` | The group `web` without `web03` |

## See what would change, without changing it

If the template asks for the job type, choose **Check**. Ansible then reports what it would change.
With **Show changes**, the output also has the differences in files. Tasks that run commands are
skipped in check mode.

## When a launch is refused

- A launch policy refuses it. The message says why, and what to do instead. An administrator
  can change the [policy](administer.md#restrict-launches-with-policies).
- The template needs a value it doesn't ask for. Ask its owner to set the value or to prompt for
  it.
