# Inventories and hosts

An inventory lists the hosts that jobs run on, their groups and their variables.

## Create an inventory

1. In **Inventories**, select **New inventory** and choose its kind:
   - **Inventory:** you add the hosts, or sources import them;
   - **Smart inventory:** the hosts of the organization that match a filter;
   - **Constructed inventory:** hosts of other inventories, with groups and variables computed from
     theirs.
1. Enter a name and choose the organization.
1. Optional: under **Variables**, set what every host shares, in YAML.
1. Select **Create inventory**.

## Add hosts by hand

1. On the inventory's **Hosts** tab, select **Add host**.
1. Enter the name: a host name or an IP address. To connect to another address, set `ansible_host` in
   **Host variables**.
1. Select **Add host**.

On the **Groups** tab, create the groups and put hosts in them. A host can be in several groups.

## Import hosts from a source

A source keeps the inventory up to date from a cloud, or from a file in a project.

1. If the cloud needs a login, add its [credential](credentials.md).
1. On the inventory's **Sources** tab, select **New source**, and choose where the hosts come from.
1. Choose the credential, or the project and its file.
1. Choose the behaviour. **Overwrite hosts and groups** removes hosts that the source no longer has. **Update on
   launch** imports before jobs.
1. Select **Create source**, then **Sync**.

The hosts and groups show in their tabs. The host's variables come from the source, and a sync
replaces them.

## Look at one host

Select a host in **Hosts** for its history: every task that touched it over the last days, across
templates. The page also has its variables, its facts and its last jobs.

To run one Ansible module on hosts without a playbook, select them, then **Run command…**.

A disabled host stays in the inventory, and jobs skip it.
