# Execution environments, instances and instance groups

## Execution environments

An execution environment is a container image with Ansible, collections and Python packages. A job
runs in the one that its template names, then its project's, its organization's, and the default one.

To add one:

1. If the image is in a private registry, add a [credential](credentials.md) of the type **Container
   Registry**.
1. In **Execution environments**, select **New environment**. Enter a name and the image, with its
   tag.
1. Optional: choose the organization that can use it, and when to pull the image.

Build images with `ansible-builder`, as for AWX. The all-in-one image that Docker Compose starts runs
jobs with its own Ansible, and doesn't use execution environments. See
[Job isolation](../job-isolation.md).

## Instances

**Instances** lists the nodes that run jobs, and how full they are. A job waits when no node has room
for it.

To run jobs on another machine, such as one in another network:

1. Select **Add execution node**, and enter a name.
1. Run the command that it shows on the machine. The machine connects to Shevek over HTTPS, so it needs
   no open port.

To empty a node before maintenance, select **Disable (drain)** in its menu. Its jobs finish, and no new
one starts.

## Instance groups

A group sends jobs to certain nodes. Templates, inventories and organizations list the groups to try,
in order.

- An instance group has nodes. Add them by hand, or let its policy take a share of them.
- A container group starts a Kubernetes pod for each job. With Helm, the chart makes one, and jobs
  use it.

See [Instances and capacity](../instances.md).
