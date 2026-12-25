# Publish a template in the portal

A catalog item puts a template in the self-service portal. People request it without any role on the
template, its inventory or its credentials.

To publish a template, you need the Admin role on it.

1. Prepare the template. Its [survey](job-templates.md#ask-questions-with-a-survey) is what the
   request asks, so give each question a clear name and help text.
1. On the template's page, select **Publish to the portal**.
1. Under **The item**, enter a name, a description and a category in the requesters' words. Choose
   what a request does:
   - **Runs once,** for something with an end, such as a firewall rule;
   - **Creates a deployment,** for something that its owner keeps, such as a virtual machine.
1. Under **Questions**, choose for each one whether the requester answers it, doesn't see it, or gets
   a fixed answer.
1. Optional: under **Approvals**, add a rule. A request that meets its condition waits for its
   approvers. Without a rule, requests run at once.
1. For a deployment, choose how long it is kept, and the **teardown** template that removes it.
1. Optional: under **Quotas**, limit what each team can have and ask for.
1. Select **Publish**.
1. On the item's **Access** tab, grant **CatalogItem Requester** to the people or the teams who may
   request it.

**Open the portal** shows the item to them. On the item's page, **Open in the portal** shows it to you
as they see it.

## Follow the requests

In the navigation, under **Portal**:

- **Requests:** who asked for what, with the job of each;
- **Deployments:** what exists, its owner, and when it expires;
- **Catalog quotas:** what each team uses.

For approval rules, connection details, actions and lifetimes, see
[Self-service portal](../portal.md).
