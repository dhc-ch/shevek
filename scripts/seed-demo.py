#!/usr/bin/env python3
"""Fill a development Shevek with demo content for UI work.

    SHEVEK_URL=http://localhost:8052 uv run --no-project scripts/seed-demo.py [--jobs] [--public] [--reset]

or, with the Docker Compose install (the script is in the image):

    docker compose exec shevek seed-demo --jobs

Creates an organization with folders, teams, users, a git project (a local
repository of small playbooks that run with ansible_connection=local),
inventories, job templates with surveys, a workflow with an approval,
schedules, portal items and an event rule. With --jobs it also launches a
handful of jobs, some failing, sends alerts, and requests two databases as
priya (password: demo), who sees only the portal.
Only uses the public API; safe to run twice (existing objects are reused).

With --public, for an instance on the Internet: visitors sign in as demo
(password: demo), who sees the organization and runs only what can't be given
variables; the other people get random passwords. --reset first deletes what a
previous run created, and what visitors made of it. See docs/public-demo.md.

Signs in as SHEVEK_AUTH ("user:password"), or SHEVEK_ADMIN_USER and
SHEVEK_ADMIN_PASSWORD, or admin:admin. The playbook repository is created
in SHEVEK_DEMO_REPO (default: a directory in the system temp dir); it must
be on the machine that runs Shevek, since the project clones it by path.
Where it can't be, push it somewhere (--write-repo creates it and stops), and
set SHEVEK_DEMO_REPO_URL, and SHEVEK_DEMO_REPO_BRANCH for its branch.
"""
import argparse
import base64
import json
import os
import secrets
import subprocess
import tempfile
import time
import urllib.error
import urllib.request

URL = os.environ.get("SHEVEK_URL", "http://localhost:8052").rstrip("/")
_creds = os.environ.get("SHEVEK_AUTH") or "%s:%s" % (os.environ.get("SHEVEK_ADMIN_USER") or "admin", os.environ.get("SHEVEK_ADMIN_PASSWORD") or "admin")
def basic(creds):
    return "Basic " + base64.b64encode(creds.encode()).decode()


AUTH = basic(_creds)

ORGANIZATIONS = {"Acme Infrastructure": "Platform, apps and network automation", "Acme Retail": "Store systems"}
PEOPLE = {"priya": ("Priya", "Raman"), "mokafor": ("Mehmet", "Okafor"), "lena": ("Lena", "Brandt"),
          "jonas": ("Jonas", "Weber"), "tomas": ("Tomás", "Ferreira")}
VISITOR = "demo"
WELCOME = ("This is a public demo: sign in as demo, with the password demo. Everyone shares this account, "
           "so enter nothing private. Its content is reset every night.")
PUBLIC_TEMPLATES = ["checkout-api · rolling deploy", "checkout-api · staging deploy", "checkout-api · rollback",
                    "checkout · smoke tests", "checkout-worker · scale out"]
PUBLIC_JOBS_AT_ONCE = 4


def call(method, path, body=None, ok=(200, 201, 202, 204), auth=AUTH):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(URL + "/api/v2/" + path.lstrip("/"), data=data, method=method,
                                 headers={"Authorization": auth, "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req) as r:
            raw = r.read()
            return json.loads(raw) if raw else {}
    except urllib.error.HTTPError as e:
        raw = e.read().decode()
        if e.code in ok:
            return json.loads(raw) if raw else {}
        raise SystemExit(f"{method} {path}: {e.code} {raw}")


def find(res, **params):
    q = "&".join(f"{k}={urllib.request.quote(str(v))}" for k, v in params.items())
    r = call("GET", f"{res}/?{q}")
    return r["results"][0] if r["count"] else None


def ensure(res, lookup, body):
    found = find(res, **lookup)
    if found:
        return found
    return call("POST", f"{res}/", body)


PLAYS = {
    "README.md": """# Shevek's demo playbooks

The playbooks of [Shevek](https://github.com/dhc-ch/shevek)'s demo content. They change nothing:
they wait and print. `seed-demo --write-repo` creates this branch from `scripts/seed-demo.py`:
change them there.
""",
    "deploy/rolling.yml": """- name: Rolling deploy {{ app_name | default('app') }}
  hosts: "{{ 'checkout-' ~ region ~ '-*' if region is defined else 'all' }}"
  gather_facts: false
  serial: "{{ batch_size | default(8) }}"
  max_fail_percentage: 25
  tasks:
    - name: Pull image
      ansible.builtin.command: "sleep 0.{{ 3 + (inventory_hostname | length) % 5 }}"
    - name: Drain from load balancer
      ansible.builtin.command: "true"
    - name: Render config
      ansible.builtin.copy:
        content: "version={{ app_version | default('v1') }}\\n"
        # The job's own temporary directory: jobs run as job users of their
        # own and cannot replace each other's files in /tmp.
        dest: "{{ lookup('env', 'TMPDIR') | default('/tmp', true) }}/shevek-demo-{{ inventory_hostname }}.conf"
    - name: Wait for /healthz
      ansible.builtin.assert:
        that: inventory_hostname not in (fail_hosts | default([]))
        fail_msg: "Status code was 503 and not [200]: HTTP Error 503: Service Unavailable"
    - name: Enable in load balancer
      ansible.builtin.debug:
        msg: "{{ inventory_hostname }} back in rotation"
""",
    "deploy/rollback.yml": """- hosts: all
  gather_facts: false
  tasks:
    - name: Roll back to previous release
      ansible.builtin.debug:
        msg: rolled back
""",
    "tests/smoke.yml": """- hosts: all
  gather_facts: false
  tasks:
    - name: GET /healthz
      ansible.builtin.debug:
        msg: ok
    - name: Checkout flow
      ansible.builtin.command: "true"
      changed_when: false
""",
    "ops/scale_workers.yml": """- hosts: all
  gather_facts: false
  tasks:
    - name: Scale workers
      ansible.builtin.debug:
        msg: "replicas={{ replicas | default(4) }}"
""",
    "db/pg_minor_upgrade.yml": """- hosts: all
  gather_facts: false
  tasks:
    - name: Upgrade postgres packages
      ansible.builtin.command: "sleep 0.2"
""",
    "edge/reload_certs.yml": """- hosts: all
  gather_facts: false
  tasks:
    - name: Reload nginx
      ansible.builtin.command: "true"
""",
    "cache/flush.yml": """- hosts: all
  gather_facts: false
  tasks:
    - name: FLUSHALL
      ansible.builtin.debug:
        msg: flushed
""",
    "ops/restart.yml": """- hosts: all
  gather_facts: false
  tasks:
    - name: Restart the service
      ansible.builtin.command: "sleep 0.3"
""",
    "portal/database.yml": """- name: Create the database
  hosts: localhost
  gather_facts: false
  tasks:
    - name: Create {{ db_name }} and its owner
      ansible.builtin.command: "sleep 0.5"
- name: Schedule the backups
  hosts: localhost
  gather_facts: false
  tasks:
    - name: Add {{ db_name }} to the nightly backup
      ansible.builtin.command: "sleep 0.3"
- name: Hand it over
  hosts: localhost
  gather_facts: false
  tasks:
    - name: Publish how to connect
      ansible.builtin.set_stats:
        data:
          host: "{{ db_name }}.{{ env }}.db.acme.example"
          port: 5432
          db_user: "{{ db_name }}_owner"
          db_password: "{{ lookup('ansible.builtin.password', '/dev/null', length=20) }}"
""",
    "portal/vm.yml": """- name: Create the VM
  hosts: localhost
  gather_facts: false
  tasks:
    - name: Create {{ vm_name }}
      ansible.builtin.command: "sleep 0.5"
- name: Hand it over
  hosts: localhost
  gather_facts: false
  tasks:
    - name: Publish how to connect
      ansible.builtin.set_stats:
        data:
          host: "{{ vm_name }}.vm.acme.example"
""",
    "portal/delete.yml": """- name: Delete it
  hosts: localhost
  gather_facts: false
  tasks:
    - name: Delete {{ host }}
      ansible.builtin.command: "sleep 0.3"
""",
    "portal/firewall_rule.yml": """- name: Open the port
  hosts: localhost
  gather_facts: false
  tasks:
    - name: Allow {{ source }} to reach {{ destination }} on port {{ port }}
      ansible.builtin.command: "sleep 0.3"
""",
    "patching/patch.yml": """- hosts: all
  gather_facts: false
  tasks:
    - name: Apply updates
      ansible.builtin.command: "sleep 0.1"
    - name: Reboot if needed
      ansible.builtin.debug:
        msg: no reboot needed
""",
}


def make_repo():
    base = os.environ.get("SHEVEK_DEMO_REPO") or os.path.join(tempfile.gettempdir(), "shevek-demo-repo")
    os.makedirs(base, exist_ok=True)
    for name, content in PLAYS.items():
        p = os.path.join(base, name)
        os.makedirs(os.path.dirname(p), exist_ok=True)
        with open(p, "w") as f:
            f.write(content)
    git = ["git", "-c", "user.name=Demo", "-c", "user.email=demo@example.com", "-c", "init.defaultBranch=main"]
    subprocess.run(git + ["init", "-q"], cwd=base, check=True)
    subprocess.run(git + ["add", "-A"], cwd=base, check=True)
    if subprocess.run(git + ["diff", "--cached", "--quiet"], cwd=base).returncode:
        subprocess.run(git + ["commit", "-q", "-m", "Demo playbooks"], cwd=base, check=True)
    return base


def wait(path, field="status", done=("successful", "failed", "error", "canceled"), timeout=120):
    end = time.time() + timeout
    while time.time() < end:
        obj = call("GET", path)
        if obj.get(field) in done:
            return obj
        time.sleep(0.5)
    raise SystemExit(f"timeout waiting for {path}")


def wait_for_server(timeout=90):
    """Waits until the API answers, so the script can run right after a start."""
    end = time.time() + timeout
    while True:
        try:
            with urllib.request.urlopen(URL + "/api/v2/ping/", timeout=5):
                return
        except (urllib.error.URLError, OSError) as e:
            if time.time() > end:
                raise SystemExit(f"Shevek is not answering at {URL}: {e}")
            time.sleep(2)


def every(path):
    while path:
        page = call("GET", path)
        yield from page["results"]
        path = (page["next"] or "").removeprefix("/api/v2/")


def reset():
    """Deletes the demo's users, then its jobs, then its organizations with all they hold."""
    for username in [VISITOR, *PEOPLE]:
        user = find("users", username=username)
        if user:
            call("DELETE", f"users/{user['id']}/")
    for name in ORGANIZATIONS:
        org = find("organizations", name=name)
        if not org:
            continue
        for schedule in list(every(f"schedules/?enabled=true&unified_job_template__organization={org['id']}&page_size=200")):
            call("PATCH", f"schedules/{schedule['id']}/", {"enabled": False})
        jobs = f"unified_jobs/?organization={org['id']}&page_size=200"
        active = f"{jobs}&status__in=new,pending,waiting,running"
        end = time.time() + 300
        while running := list(every(active)):
            if time.time() > end:
                raise SystemExit(f"{len(running)} jobs of {name} are still running")
            for job in running:
                call("POST", job["url"].removeprefix("/api/v2/") + "cancel/", ok=(202, 404, 405))
            time.sleep(1)
        for job in list(every(jobs)):
            call("DELETE", job["url"].removeprefix("/api/v2/"), ok=(204, 404))
        call("DELETE", f"organizations/{org['id']}/")


def main():
    parser = argparse.ArgumentParser(description="Fill Shevek with demo content.")
    parser.add_argument("--jobs", action="store_true", help="launch jobs, send alerts and request databases")
    parser.add_argument("--public", action="store_true", help="for an instance on the Internet: visitors share the account demo")
    parser.add_argument("--reset", action="store_true", help="first delete the demo content, and its jobs")
    parser.add_argument("--write-repo", action="store_true", help="only create the playbook repository, and print its path")
    args = parser.parse_args()
    if args.write_repo:
        print(make_repo())
        return

    wait_for_server()
    if args.reset:
        reset()
    if args.public:
        # Before the account exists: nobody signs in to it unprotected.
        call("PATCH", "settings/authentication/", {"SHARED_ACCOUNTS": [VISITOR]})
        call("PATCH", "settings/ui/", {"CUSTOM_LOGIN_INFO": WELCOME})
        group = find("instance_groups", name="default")
        if group:
            call("PATCH", f"instance_groups/{group['id']}/", {"max_concurrent_jobs": PUBLIC_JOBS_AT_ONCE})
    for name, description in ORGANIZATIONS.items():
        ensure("organizations", {"name": name}, {"name": name, "description": description})
    org = find("organizations", name="Acme Infrastructure")
    oid = org["id"]

    folders = {}
    tree = [("apps", None), ("checkout", "apps"), ("billing", "apps"), ("search", "apps"),
            ("network", None), ("core-switches", "network"), ("firewalls", "network"),
            ("platform", None), ("security", None), ("patching", "security"), ("cis-hardening", "security"), ("sandbox", None)]
    for name, parent in tree:
        body = {"name": name, "organization": oid}
        look = {"name": name, "organization": oid}
        if parent:
            body["parent"] = folders[parent]
            look["parent"] = folders[parent]
        folders[name] = ensure("folders", look, body)["id"]

    users, passwords = {}, {}
    for username, (first, last) in PEOPLE.items():
        passwords[username] = secrets.token_urlsafe(24) if args.public else "demo"
        users[username] = ensure("users", {"username": username}, {"username": username, "first_name": first, "last_name": last,
                                                                    "email": f"{username}@acme.example", "password": passwords[username]})["id"]
        if args.public:
            call("PATCH", f"users/{users[username]}/", {"password": passwords[username]})
    teams = {}
    for name, members in [("Payments SRE", ["priya", "mokafor"]), ("Network team", ["jonas"]), ("Release managers", ["lena", "tomas"])]:
        teams[name] = ensure("teams", {"name": name, "organization": oid}, {"name": name, "organization": oid})["id"]
        for m in members:
            call("POST", f"users/{users[m]}/roles/", {"id": find_role(teams[name], "member_role")}, ok=(204, 400))

    for label in ["prod-critical", "eu", "web", "db", "network"]:
        ensure("labels", {"name": label, "organization": oid}, {"name": label, "organization": oid})

    source = {"scm_url": os.environ.get("SHEVEK_DEMO_REPO_URL"), "scm_branch": os.environ.get("SHEVEK_DEMO_REPO_BRANCH") or ""}
    if not source["scm_url"]:
        call("PATCH", "settings/jobs/", {"PROJECT_ALLOW_FILE_URLS": True})
        source = {"scm_url": "file://" + make_repo()}
    known = find("projects", name="acme-playbooks", organization=oid)
    if known:
        update = call("POST", f"projects/{known['id']}/update/")
        wait(f"project_updates/{update['id']}/")
    proj = ensure("projects", {"name": "acme-playbooks", "organization": oid},
                  {"name": "acme-playbooks", "organization": oid, "scm_type": "git", **source,
                   "description": "Deploy, ops and patching playbooks", "folder": folders["platform"]})
    synced = wait(f"projects/{proj['id']}/", done=("successful", "failed", "error"))
    if synced["status"] != "successful":
        update = synced.get("summary_fields", {}).get("last_job", {}).get("id")
        raise SystemExit(f"project sync {synced['status']}; see /jobs/project_update/{update} in the UI. "
                         "Is git installed where Shevek runs, and can it read " + source["scm_url"] + "?")

    local = "ansible_connection: local\nansible_python_interpreter: '{{ ansible_playbook_python }}'\n"
    invs = {}
    for name, hosts, group, desc in [
        ("prod-eu-west", [f"checkout-eu1-{i:02d}" for i in range(1, 4)] + [f"checkout-eu2-{i:02d}" for i in range(1, 9)], "checkout_api", "Checkout API hosts, EU west"),
        ("staging-eu", ["checkout-stg-01", "checkout-stg-02"], "checkout_api", "Staging"),
        ("prod-edge", ["edge-01", "edge-02", "edge-03"], "nginx", "Edge proxies"),
        ("prod-eu-db", ["pg-eu-01", "pg-eu-02"], "postgres", "Postgres primaries and replicas"),
        ("prod-eu-cache", ["redis-eu-01"], "redis", "Redis"),
    ]:
        inv = ensure("inventories", {"name": name, "organization": oid}, {"name": name, "organization": oid, "variables": local, "description": desc})
        invs[name] = inv["id"]
        g = ensure("groups", {"name": group, "inventory": inv["id"]}, {"name": group, "inventory": inv["id"]})
        for h in hosts:
            host = ensure("hosts", {"name": h, "inventory": inv["id"]}, {"name": h, "inventory": inv["id"]})
            call("POST", f"groups/{g['id']}/hosts/", {"id": host["id"]}, ok=(204, 400))

    survey_deploy = {"name": "Deploy", "description": "", "spec": [
        {"question_name": "Version", "variable": "app_version", "type": "text", "required": True, "default": "v2.14.3"},
        {"question_name": "Strategy", "variable": "deploy_strategy", "type": "multiplechoice", "choices": ["rolling", "canary"], "default": "rolling", "required": True},
        {"question_name": "Change ticket", "variable": "change_ticket", "type": "text", "required": False, "min": 0, "max": 20},
    ]}
    jts = {}
    for name, play, inv, folder, extra in [
        ("checkout-api · rolling deploy", "deploy/rolling.yml", "prod-eu-west", "checkout", {"survey_enabled": True, "extra_vars": "app_name: checkout-api\nbatch_size: 8\n", "ask_limit_on_launch": True, "ask_variables_on_launch": not args.public}),
        ("checkout-api · rollback", "deploy/rollback.yml", "prod-eu-west", "checkout", {}),
        ("checkout-worker · scale out", "ops/scale_workers.yml", "prod-eu-west", "checkout", {}),
        ("checkout-db · minor version upgrade", "db/pg_minor_upgrade.yml", "prod-eu-db", "checkout", {}),
        ("checkout · smoke tests", "tests/smoke.yml", "prod-eu-west", "checkout", {}),
        ("nginx edge · reload certificates", "edge/reload_certs.yml", "prod-edge", "checkout", {}),
        ("redis cache · flush (manual only)", "cache/flush.yml", "prod-eu-cache", "checkout", {}),
        ("checkout-api · staging deploy", "deploy/rolling.yml", "staging-eu", "checkout", {"extra_vars": "app_name: checkout-api\n"}),
        ("billing · invoice workers deploy", "deploy/rolling.yml", "staging-eu", "billing", {}),
        ("monthly patching · EU", "patching/patch.yml", "prod-eu-west", "patching", {}),
        ("core switches · backup configs", "ops/scale_workers.yml", "prod-edge", "core-switches", {}),
    ]:
        body = {"name": name, "project": proj["id"], "playbook": play, "inventory": invs[inv], "folder": folders[folder]}
        body.update(extra)
        jt = ensure("job_templates", {"name": name, "organization": oid}, body)
        jts[name] = jt["id"]
        if extra.get("survey_enabled"):
            call("POST", f"job_templates/{jt['id']}/survey_spec/", survey_deploy)
    rolling = jts["checkout-api · rolling deploy"]
    for lab in ["prod-critical", "eu", "web"]:
        call("POST", f"job_templates/{rolling}/labels/", {"id": find("labels", name=lab, organization=oid)["id"]}, ok=(204, 400))

    wf = ensure("workflow_job_templates", {"name": "checkout release train", "organization": oid},
                {"name": "checkout release train", "organization": oid, "folder": folders["checkout"], "description": "Staging, smoke, approval, prod",
                 "extra_vars": "extra_workers: 2\n"})
    if call("GET", f"workflow_job_templates/{wf['id']}/workflow_nodes/")["count"] == 0:
        n1 = call("POST", f"workflow_job_templates/{wf['id']}/workflow_nodes/", {"unified_job_template": jts["checkout-api · staging deploy"], "identifier": "staging"})
        n2 = call("POST", f"workflow_job_template_nodes/{n1['id']}/success_nodes/", {"unified_job_template": jts["checkout · smoke tests"], "identifier": "smoke"})
        appr = call("POST", f"workflow_job_template_nodes/{n2['id']}/success_nodes/", {"identifier": "approve"})
        call("POST", f"workflow_job_template_nodes/{appr['id']}/create_approval_template/", {"name": "Release manager sign-off", "timeout": 3600})
        prod = call("POST", f"workflow_job_template_nodes/{appr['id']}/success_nodes/", {
            "unified_job_template": rolling, "identifier": "prod", "loop": "['eu1', 'eu2']", "loop_var": "region", "loop_concurrency": 1})
        call("POST", f"workflow_job_template_nodes/{prod['id']}/success_nodes/", {
            "unified_job_template": jts["checkout-worker · scale out"], "identifier": "workers", "when": "extra_workers > 0"})
        call("POST", f"workflow_job_template_nodes/{n1['id']}/failure_nodes/", {"unified_job_template": jts["checkout-api · rollback"], "identifier": "rollback"})

    seed_portal(oid, proj["id"], invs["staging-eu"], folders["platform"], teams)
    seed_events(oid, proj["id"], invs["prod-eu-west"], folders["checkout"], args.jobs)

    for name, ujt, rrule in [
        ("Nightly smoke", jts["checkout · smoke tests"], "DTSTART:20250101T020000Z RRULE:FREQ=DAILY;INTERVAL=1"),
        ("Thursday release window", wf["id"], "DTSTART;TZID=Europe/Zurich:20250102T060000 RRULE:FREQ=WEEKLY;BYDAY=TH"),
        ("Edge certificates", jts["nginx edge · reload certificates"], "DTSTART:20250106T020000Z RRULE:FREQ=WEEKLY;BYDAY=MO"),
    ]:
        if not find("schedules", name=name):
            path = "workflow_job_templates" if ujt == wf["id"] else "job_templates"
            call("POST", f"{path}/{ujt}/schedules/", {"name": name, "rrule": rrule})

    if args.jobs:
        def run(jt, **variables):
            job = call("POST", f"job_templates/{jt}/launch/", {"extra_vars": variables} if variables else {})
            wait(f"jobs/{job['id']}/", timeout=600)

        for _ in range(3):
            run(jts["checkout · smoke tests"])
        run(rolling, app_version="v2.14.2")
        run(jts["checkout-worker · scale out"])
        run(jts["checkout-db · minor version upgrade"])
        # The hosts that fail are the template's variable for this run: in
        # public, the template takes none at launch.
        saved = call("GET", f"job_templates/{rolling}/")["extra_vars"]
        call("PATCH", f"job_templates/{rolling}/", {"extra_vars": saved + "fail_hosts: [checkout-eu2-03, checkout-eu2-06, checkout-eu2-07]\n"})
        run(rolling, app_version="v2.14.3")
        call("PATCH", f"job_templates/{rolling}/", {"extra_vars": saved})
        run(jts["checkout-api · staging deploy"])
        wj = call("POST", f"workflow_job_templates/{wf['id']}/launch/", {})
        print("launched workflow job", wj.get("id"))
        request_databases(basic("priya:" + passwords["priya"]))
    if args.public:
        welcome_visitors(oid, jts, wf["id"])
    print("demo content ready in", org["name"])


def welcome_visitors(oid, jts, workflow):
    """Creates the account visitors share. It comes last: they find the demo ready."""
    visitor = ensure("users", {"username": VISITOR}, {"username": VISITOR, "first_name": "Demo", "last_name": "Visitor", "password": VISITOR})["id"]
    grants = [("Organization Audit", oid), ("Organization CatalogItem Requester", oid),
              ("WorkflowJobTemplate Execute", workflow), ("WorkflowJobTemplate Approve", workflow)]
    grants += [("JobTemplate Execute", jts[name]) for name in PUBLIC_TEMPLATES]
    for role, target in grants:
        grant = {"role_definition": find("role_definitions", name=role)["id"], "user": visitor, "object_id": target}
        if not find("role_user_assignments", **grant):
            call("POST", "role_user_assignments/", grant)


def seed_portal(oid, project, inventory, folder, teams):
    def template(name, playbook, spec=None, outputs=()):
        jt = ensure("job_templates", {"name": name, "organization": oid},
                    {"name": name, "project": project, "playbook": playbook, "inventory": inventory, "folder": folder,
                     "survey_enabled": bool(spec), "outputs": list(outputs), "ask_variables_on_launch": True})
        if spec:
            call("POST", f"job_templates/{jt['id']}/survey_spec/", {"name": name, "description": "", "spec": spec})
        return jt["id"]

    def text(name, variable, default=""):
        return {"question_name": name, "variable": variable, "type": "text", "required": True, "default": default}

    def choice(name, variable, choices):
        return {"question_name": name, "variable": variable, "type": "multiplechoice", "required": True, "choices": choices, "default": choices[0]}

    def output(name, kind="string", secret=False):
        return {"name": name, "type": kind, "required": True, "secret": secret}

    delete = template("portal · delete", "portal/delete.yml")
    items = [
        {"name": "PostgreSQL database", "category": "Data", "icon": "inventory", "kind": "deployment",
         "description": "A database with nightly backups, and an owner account for your team.",
         "unified_job_template": template("portal · create a database", "portal/database.yml",
                                          [text("Database name", "db_name", "orders"), choice("Environment", "env", ["staging", "prod"]), choice("Size", "size", ["small", "large"])],
                                          [output("host"), output("port", "integer"), output("db_user"), output("db_password", secret=True)]),
         "deployment_name": "answers.db_name", "teardown_template": delete,
         "default_lifetime_days": 30, "max_lifetime_days": 90, "extension_days": [7, 30], "max_extensions": 2, "max_deployments": 5,
         "connection": [{"label": "Host", "value": "host"}, {"label": "Port", "value": "port"},
                        {"label": "User", "value": "db_user"}, {"label": "Password", "value": "db_password"}],
         "approval_rules": [{"name": "Production", "condition": 'env == "prod"', "approvers": "team", "team": teams["Release managers"]}]},
        {"name": "Linux VM", "category": "Servers", "icon": "server", "kind": "deployment",
         "description": "A virtual machine that is deleted when its time is up, unless you extend it.",
         "unified_job_template": template("portal · create a VM", "portal/vm.yml",
                                          [text("VM name", "vm_name", "test-01"), choice("Size", "size", ["small", "medium", "large"])], [output("host")]),
         "deployment_name": "answers.vm_name", "teardown_template": delete,
         "default_lifetime_days": 7, "max_lifetime_days": 30, "extension_days": [7], "max_deployments": 3,
         "approval_rules": [{"name": "Large VMs", "condition": 'size == "large"', "approvers": "team", "team": teams["Release managers"]}]},
        {"name": "Firewall rule", "category": "Network", "icon": "shield", "kind": "run_once",
         "description": "Open a port between two systems. The network team approves each request.",
         "unified_job_template": template("portal · open a port", "portal/firewall_rule.yml",
                                          [text("From", "source"), text("To", "destination"), text("Port", "port", "443")]),
         "approval_rules": [{"name": "Network team", "condition": "", "approvers": "team", "team": teams["Network team"]}]},
    ]
    for item in items:
        ensure("catalog_items", {"name": item["name"], "organization": oid}, item)

    role = find("role_definitions", name="Organization CatalogItem Requester")["id"]
    grant = {"role_definition": role, "team": teams["Payments SRE"], "object_id": oid}
    if not find("role_team_assignments", **grant):
        call("POST", "role_team_assignments/", grant)


def request_databases(priya):
    item = find("catalog_items", name="PostgreSQL database")
    if item and not find("catalog_requests", catalog_item=item["id"]):
        for name, env, reason in [("orders", "staging", "Load test of the new checkout"), ("payments", "prod", "The payments service goes live in January")]:
            call("POST", f"catalog_items/{item['id']}/request/", {"answers": {"db_name": name, "env": env, "size": "small"}, "reason": reason}, auth=priya)


def seed_events(oid, project, inventory, folder, send_alerts):
    restart = ensure("job_templates", {"name": "checkout-api · restart", "organization": oid},
                     {"name": "checkout-api · restart", "project": project, "playbook": "ops/restart.yml", "inventory": inventory,
                      "folder": folder, "ask_limit_on_launch": True})
    if find("event_streams", name="Alertmanager", organization=oid):
        return
    token = secrets.token_hex(16)
    kind = find("credential_types", name="Token Event Stream")["id"]
    credential = call("POST", "credentials/", {"name": "Alertmanager token", "organization": oid, "credential_type": kind, "inputs": {"token": token}})
    stream = call("POST", "event_streams/", {"name": "Alertmanager", "organization": oid, "stream_type": "alertmanager", "credential": credential["id"]})
    call("POST", "event_rules/", {
        "name": "Restart an API that stops answering", "organization": oid, "streams": [stream["id"]],
        "description": "In shadow mode: it records what it would do, and restarts nothing.",
        "filter": 'event.type == "alert.firing" && event.data.labels.alertname == "ApiDown"',
        "key": "event.data.labels.instance", "throttle": "once_within", "throttle_window": 3600,
        "unified_job_template": restart["id"], "limit": 'event.data.labels.instance.split(":")[0]', "max_group_share": 25})
    if not send_alerts:
        return
    now = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
    alerts = [("ApiDown", f"checkout-eu2-{n}:8080", "critical") for n in ("03", "06", "07")] + [("DiskAlmostFull", "pg-eu-01:9100", "warning")]
    call("POST", stream["receiver_url"].split("/api/v2/", 1)[1], {
        "version": "4", "groupKey": "demo", "status": "firing", "receiver": "shevek", "groupLabels": {}, "commonLabels": {}, "commonAnnotations": {},
        "externalURL": "https://alertmanager.acme.example", "truncatedAlerts": 0,
        "alerts": [{"status": "firing", "labels": {"alertname": name, "instance": instance, "severity": severity},
                    "annotations": {"summary": f"{name} on {instance}"}, "startsAt": now, "endsAt": "0001-01-01T00:00:00Z",
                    "generatorURL": "", "fingerprint": f"demo{i}"} for i, (name, instance, severity) in enumerate(alerts)],
    }, auth=f"Bearer {token}")


def find_role(team_id, field):
    team = call("GET", f"teams/{team_id}/")
    return team["summary_fields"]["object_roles"][field]["id"]


if __name__ == "__main__":
    main()
