# Run your first job

## The ideas

| Name | What it is |
|---|---|
| Organization | Owns everything else, and has members and teams |
| Project | A copy of a git repository that holds your playbooks |
| Inventory | The hosts that playbooks run on, in groups |
| Credential | A secret that a job needs: an SSH key, a cloud login, a token |
| Job template | A playbook, with its inventory, its credentials and its options, ready to launch |
| Job | One run of a template, with its output |

## Run a job

This job runs on the server itself, so it needs no host and no credential. To follow the steps, you
need to be a superuser or an administrator of the organization.

1. In **Organizations**, select **New organization**, enter the name `Demo`, and select **Create
   organization**. If you already have an organization, use that one.
1. In **Projects**, select **New project**. Enter the name `Samples`, choose the organization, set
   **Repository URL** to `https://github.com/ansible/ansible-tower-samples.git`, and select **Create
   project**. The project syncs at once. When its status is **Successful**, its page lists its
   playbooks.
1. In **Inventories**, select **New inventory**, then **Inventory**. Enter the name `Local`, choose
   the organization, and paste this in **Variables**, so that Ansible runs on the server instead of
   connecting with SSH:

   ```yaml
   ansible_connection: local
   ansible_python_interpreter: "{{ ansible_playbook_python }}"
   ```

   Then select **Create inventory**.
1. On the inventory's **Hosts** tab, select **Add host**, enter the name `localhost`, and select
   **Add host**.
1. In **Templates**, select **New template**, then **Job template**. Enter the name `Hello`, choose
   the project `Samples`, the playbook `hello_world.yml` and the inventory `Local`, and select
   **Create job template**.
1. On the template's page, select **Launch**, then **Launch on 1 host**.

You see the job's page, and its output as it arrives. The job ends as **Successful**, and the output
has the message `Hello World!`.

## Next

- To run on real hosts, add them to an [inventory](inventories.md) and add a machine
  [credential](credentials.md) to the template.
- To ask for values at launch, add a [survey](job-templates.md#ask-questions-with-a-survey).
- To run it every night, add a [schedule](schedules.md).
