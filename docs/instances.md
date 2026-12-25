# Instances and capacity

## Capacity

Capacity follows AWX's formula: 4 forks per CPU and one fork per 100 MB of memory after 2 GiB
(none set aside in Kubernetes). AWX's `SYSTEM_TASK_FORKS_CPU` and `SYSTEM_TASK_FORKS_MEM` change
these ratios, and `SYSTEM_TASK_ABS_CPU` (`2`, `1500m`) and `SYSTEM_TASK_ABS_MEM` (`8Gi`) replace a
control node's measured CPU and memory. An instance's `capacity_adjustment` goes from the smaller of
its CPU and memory capacities (0) to the larger (1).

## Commands

awx-manage's instance commands, with their options and output, under their names with dashes or
underscores. Control nodes register themselves when they start; these are for other nodes and
for groups:

```bash
shevek provision-instance --hostname exec-1.example.com --node_type execution   # or --uuid U
shevek deprovision-instance --hostname exec-1.example.com
shevek register-queue --queuename dmz --hostnames exec-1.example.com,exec-2.example.com \
  --instance_minimum 1 --instance_percent 0       # also --is_container_group, --pod_spec_override,
                                                  # --max_forks, --max_concurrent_jobs
shevek remove-from-queue --queuename dmz --hostname exec-2.example.com
shevek unregister-queue --queuename dmz
shevek list-instances --no-color
```

As in AWX, `register-queue` only adds instances, and sets the percentage and minimum (0 when not
given); the group's policies then choose its members. `default` and `controlplane` cannot be
unregistered.
