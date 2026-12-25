# Job templates and surveys

## Create a job template

You need a role on what it uses: Use on the project, the inventory and the credentials.

1. In **Templates**, select **New template**, then **Job template**.
1. Enter a name that says what it does and where, such as `billing · deploy to staging`. Optional:
   choose a folder. A role granted on the folder applies to the template.
1. Under **What runs**, choose the **Project**, then the **Playbook**.
1. Under **Where and with what access**, choose the **Inventory** and the **Credentials**.
1. Optional: turn on **Ask at launch** beside a field to let the person who launches choose it.
1. Optional: under **Extra variables**, set values for the playbook. They win over the variables of
   the inventory and of roles.
1. Select **Create job template**.

You see the template's page. Select **Launch** to [run it](launch.md).

Useful options:

| Option | When to use it |
|---|---|
| **Privilege escalation (become)** | The playbook needs to be root |
| **Show changes (--diff)** | You want to see what changed in files |
| **Allow concurrent runs** | Two runs at once do no harm |
| **Job slices** | The inventory is large: slices run in parallel, on several nodes |
| **Webhook** | A push or a pull request launches it |

## Ask questions with a survey

A survey asks for values at launch, checks them, and gives them to the playbook as variables.

1. On the template's **Survey** tab, select **Add question**.
1. Enter the **Question**, and the **Answer variable** that the playbook reads.
1. Choose the **Answer type**. For a list, choose where its choices come from: a fixed list, the hosts
   or groups of an inventory, the tags or branches of a project, or another list.
1. Optional: set a default, limits, or a **Format** that the answer has to match.
1. Select **Add question**, then **Save survey**.

![A survey and its preview](images/survey.png)

**Preview** shows the questions as people see them. To show a question only after a certain answer,
and for computed values, see [Survey additions](../surveys.md).

## Take the choices from another system

A choice source lists choices from outside Shevek, such as the VLANs of a NetBox or the applications of a
CMDB.

1. In **Choice sources**, select **New source**. Enter a name and choose the organization.
1. Choose where the list comes from: a URL that returns JSON, or a job template that publishes it.
1. For a URL, choose the **Credential** that signs in to it.
1. Set the expressions that make each choice: **Items**, **Value** and **Label**.
1. Test the source, then select **Create source**.
1. In a survey question that has a list of choices, choose the source.

See [Choice sources](../surveys.md#choice-sources).

## Change a template safely

The **History** tab keeps every version, who made it, and the runs before and after it. To go back,
choose a version and revert to it. Reverting adds a new version, so nothing is lost.

**Copy…**, in the template's menu, makes a new one with the same credentials, labels and survey.
