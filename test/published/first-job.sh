#!/usr/bin/env bash
# docs/guide/first-job.md through the API, against a published Shevek. `create` makes the project, the
# inventory and the template, with a credential whose password must decrypt; `launch` runs the template.
set -euo pipefail

api() {
  curl -sS --fail-with-body -u "admin:${SHEVEK_PASSWORD:-admin}" -H 'Content-Type: application/json' \
    "${SHEVEK_URL:-http://localhost:8052}/api/v2/$1" "${@:2}"
}

wait_for() {
  local status=
  for _ in $(seq 90); do
    status=$(api "$1" | jq -r .status)
    case $status in
      successful) echo "$1 $status"; return ;;
      failed | error | canceled) break ;;
    esac
    sleep 2
  done
  echo "$1 $status"
  api "$(api "$1" | jq -r '.related | .last_update // .self // empty | ltrimstr("/api/v2/")')stdout/?format=txt" || true
  return 1
}

create() {
  local org project inventory type credential template
  org=$(api organizations/ -d '{"name": "Demo"}' | jq .id)
  project=$(api projects/ -d '{"name": "Samples", "organization": '"$org"', "scm_type": "git",
    "scm_url": "https://github.com/ansible/ansible-tower-samples.git"}' | jq .id)
  wait_for "projects/$project/"
  inventory=$(api inventories/ -d '{"name": "Local", "organization": '"$org"',
    "variables": "ansible_connection: local\nansible_python_interpreter: \"{{ ansible_playbook_python }}\""}' | jq .id)
  api "inventories/$inventory/hosts/" -d '{"name": "localhost"}' > /dev/null
  type=$(api 'credential_types/?kind=ssh' | jq '.results[0].id')
  credential=$(api credentials/ -d '{"name": "Hello", "organization": '"$org"', "credential_type": '"$type"',
    "inputs": {"username": "hello", "become_password": "not-used"}}' | jq .id)
  template=$(api job_templates/ -d '{"name": "Hello", "project": '"$project"', "inventory": '"$inventory"',
    "playbook": "hello_world.yml"}' | jq .id)
  api "job_templates/$template/credentials/" -d '{"id": '"$credential"'}'
}

launch() {
  local template job
  template=$(api 'job_templates/?name=Hello' | jq -e '.results[0].id')
  job=$(api "job_templates/$template/launch/" -d '{}' | jq .id)
  wait_for "jobs/$job/"
  api "jobs/$job/stdout/?format=txt" | grep 'Hello World!'
}

"$1"
