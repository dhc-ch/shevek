# Troubleshooting

## A job waits and doesn't start

Its page says what it waits for.

| Cause | What to do |
|---|---|
| Another run of the same template | Wait, or turn on **Allow concurrent runs** on the template |
| A project sync or an inventory update | Wait for it. If it fails, the job fails too: open the sync |
| No node has room | See **Instances**. Lower the template's **Forks**, or add a node |
| Its instance group has no node | See the group in **Instances**, or remove the group from the template |

## A job fails

| Message | Cause and fix |
|---|---|
| `Failed to connect to the host via ssh: Permission denied` | The template has no **Machine** credential, or the host refuses its key or its user |
| `Host key verification failed` | The host's key changed, or was never accepted. Check the host, then its key |
| `Could not resolve hostname` | The host's name isn't in DNS as the node sees it. Set `ansible_host` on the host |
| `Missing sudo password` | Add the privilege escalation password to the **Machine** credential |
| `couldn't resolve module/action` | The collection isn't installed. Add it to `collections/requirements.yml`, or to the execution environment |
| `Attempting to decrypt but no vault secrets found` | Add a **Vault** credential to the template |
| `provided hosts list is empty` or `no hosts matched` | The limit or the playbook's `hosts` matches nothing in the inventory |
| `is undefined` | A variable is missing. The job's **Variables** tab has what the job got |

## A job has the status Error

Ansible couldn't start or was stopped. **Details** has the **Explanation**: for example, the image
couldn't be pulled, the node was lost, or the job ran past its **Timeout**.

## A project doesn't sync

Open the project, then the failed sync in **Syncs**.

- `Authentication failed` or `Repository not found`: the repository is private and the project has no
  **Source control credential**, or the token has expired.
- `Could not resolve host`: the server has no way out to the git server. Behind a proxy, set the
  project's **Proxy**.
- A collection can't be installed: check the organization's **Galaxy credentials**.

## I can't see or do something

- An object isn't in the list: the **Organization** menu at the top can be set to another one, or
  you have no role on the object.
- A button isn't there: you don't have the role. Ask someone with Admin on the object, on its
  folder or on its organization.
- You can't edit the object: it says that it's managed by a git repository. Change it there.

## I can't sign in

A superuser can set a new password in **Users**. If nobody can sign in, set one on the server:

```sh
shevek createsuperuser --username admin
```

It reads the password from `SHEVEK_ADMIN_PASSWORD`. With Docker Compose, change that variable in `.env`
and start again with `docker compose up -d`.

## Report a bug

Select your avatar, then **About Shevek**, then **Copy details**, and open an
[issue](https://github.com/dhc-ch/shevek/issues/new/choose). Leave out passwords and the names of your
hosts.
