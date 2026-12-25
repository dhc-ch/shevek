# Projects

A project is a copy of a git repository, or of an archive, that holds playbooks. Templates pick their
playbook from it.

## Add a project

You need the Admin or Project Admin role on the organization.

1. For a private repository, first add a [credential](credentials.md) of the type **Source Control**,
   with an SSH key, or with a user name and a token.
1. In **Projects**, select **New project**. Enter a name and choose the organization.
1. Under **Where the content lives**, choose **Git repository**, and enter the **Repository URL**.
1. Optional: set a **Branch, tag or commit**. Without one, the project follows the default branch.
1. For a private repository, choose the **Source control credential**.
1. Choose the sync behaviour. With **Sync before each job**, jobs always run the latest commit.
1. Select **Create project**.

The first sync starts at once. When it's **Successful**, the page lists the playbooks it found.

## Update it

Select **Sync now**. The **Syncs** tab has the output of each sync, and **Schedules** syncs at set
times.

## When a playbook isn't in the list

- The project hasn't synced since the playbook was pushed: select **Sync now**.
- The file isn't a playbook: it has to be a YAML file with a list of plays that have `hosts`, or
  `import_playbook`.

## Collections and roles

A sync installs what `collections/requirements.yml` and `roles/requirements.yml` list. Collections
come from the organization's **Galaxy credentials**. To check the signatures of projects and
collections, see [Signed projects](../projects.md).
