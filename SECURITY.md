# Security policy

Shevek stores credentials (SSH keys, cloud and vault secrets, tokens) and runs playbooks on the
hosts it manages. A flaw in it can expose those secrets, or let someone run code on those hosts
or on Shevek's own servers. Please report one privately, as below.

## Supported versions

The [latest release](https://github.com/dhc-ch/shevek/releases/latest) is supported. Fixes go into the
next release; older ones are not patched. Between releases, a fix is first in the images built from
`main` (`ghcr.io/dhc-ch/shevek:main`). Check that a flaw is still there in the latest release before
reporting it, if you can.

## Reporting a vulnerability

Report it through GitHub: the repository's **Security** tab, then **Report a vulnerability**
(<https://github.com/dhc-ch/shevek/security/advisories/new>). Only the maintainer sees the
report. Please do not open a public issue, pull request or discussion about it.

Include what you can of:

- the version (the image tag, or the commit);
- what an attacker needs (a user account and its roles, network access, a crafted project or
  inventory...) and what they gain;
- the steps to reproduce it, or a proof of concept;
- a fix, if you have one in mind.

## What to expect

- **Acknowledgement within 7 days.**
- An assessment, and a fix or the reason there will be none, in the same private advisory, where
  we can discuss it with you.
- Once the fix is in an image from `main`, the advisory is published, with credit to you unless
  you prefer otherwise, and a CVE when the flaw warrants one.

Please give us the time to ship the fix before disclosing the flaw yourself.

## Out of scope

- Vulnerabilities in AWX itself, Ansible, ansible-runner or an execution environment image:
  report them to their projects. A way through Shevek to reach them is in scope.
- What a user can already do with the rights they were given: running a playbook on the hosts
  of an inventory they may use, or reading the output of a job they may see.
- Known vulnerabilities in dependencies that Shevek's code does not reach: Dependabot
  watches for them and proposes the upgrades (docs/security-scanning.md).
