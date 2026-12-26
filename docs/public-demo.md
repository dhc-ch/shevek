# Run a public demo

Let people try Shevek on the Internet, with an account that they share. `seed-demo --public` fills
an instance with the demo content and creates that account: the user `demo`, with the password
`demo`.

Use an instance of its own, with nothing real in it: no credential, inventory or project of yours.

## What a visitor can do

| `demo` can | `demo` can't |
|---|---|
| See everything in the demo's organization | See the secrets: they come back as `$encrypted$` |
| Run five job templates and the release workflow, and schedule them | Give a job a variable that its survey doesn't ask for |
| Request items in the portal, and approve the workflow's step | Create or change a project, a template, an inventory, a credential or a user |
| Create a personal token, to try the API or an [assistant](mcp.md) | Change the account's password or profile |

The demo's other users get random passwords, which nobody knows. Jobs run four at a time; the rest
wait. The sign-in page shows how to sign in, and that everyone shares the account.

`demo` is listed in the setting `SHARED_ACCOUNTS`, which refuses it a password of its own and
personal credentials. You can list other accounts there.

## Fill the instance

The project of the demo needs its playbooks in a git repository that Shevek can clone. The branch
[`demo-playbooks`](https://github.com/dhc-ch/shevek/tree/demo-playbooks) has them:

```sh
export SHEVEK_URL=https://demo.example.com SHEVEK_ADMIN_PASSWORD='...'
export SHEVEK_DEMO_REPO_URL=https://github.com/dhc-ch/shevek.git SHEVEK_DEMO_REPO_BRANCH=demo-playbooks
uv run --no-project scripts/seed-demo.py --public --jobs
```

`--jobs` also launches jobs, one of which fails, so visitors find something to read.

## Reset it every night

With `--reset`, the script first deletes the demo's users, jobs and organizations, and what visitors
made of them. It leaves everything else. On Kubernetes, a CronJob does it with the all-in-one image,
which has the script:

```yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: shevek-demo
spec:
  schedule: "30 3 * * *"
  concurrencyPolicy: Forbid
  jobTemplate:
    spec:
      backoffLimit: 2
      template:
        spec:
          restartPolicy: Never
          automountServiceAccountToken: false
          containers:
            - name: seed-demo
              image: ghcr.io/dhc-ch/shevek-all-in-one:main
              command: [seed-demo, --public, --jobs, --reset]
              env:
                - {name: SHEVEK_URL, value: "http://shevek:8052"}
                - {name: SHEVEK_DEMO_REPO_URL, value: "https://github.com/dhc-ch/shevek.git"}
                - {name: SHEVEK_DEMO_REPO_BRANCH, value: demo-playbooks}
                - name: SHEVEK_ADMIN_PASSWORD
                  valueFrom: {secretKeyRef: {name: shevek-secrets, key: admin-password}}
```

To fill the instance without waiting for the night:

```sh
kubectl create job --from=cronjob/shevek-demo shevek-demo-now
```

## Keep the jobs off the network

The demo's playbooks need no network. A policy keeps their pods to Shevek and DNS, so that a mistake
in a template opens nothing. It works only if your cluster's network enforces policies, and if no
other policy selects the same pods: policies add up.

```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: shevek-jobs
spec:
  podSelector:
    matchExpressions:
      - {key: ansible-awx-job-id, operator: Exists}
  policyTypes: [Ingress, Egress]
  egress:
    - to:
        - podSelector: {matchLabels: {app.kubernetes.io/name: shevek, app.kubernetes.io/component: control}}
      ports: [{protocol: TCP, port: 8052}]
    - to:
        - namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: kube-system}}
      ports: [{protocol: UDP, port: 53}, {protocol: TCP, port: 53}]
```

Also follow the [hardening checklist](security.md#hardening-checklist), above all the limit on
sign-in attempts.

## Change the playbooks

The playbooks are in `scripts/seed-demo.py`. After a change, publish the branch again:

```sh
SHEVEK_DEMO_REPO=/tmp/demo-playbooks uv run --no-project scripts/seed-demo.py --write-repo
git -C /tmp/demo-playbooks push --force https://github.com/dhc-ch/shevek.git main:demo-playbooks
```
