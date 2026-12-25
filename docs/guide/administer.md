# Settings, policies and upkeep

Superusers see **Settings** in the navigation. Each setting has its help and its default. The search
at the top finds a setting by its name, or by its AWX key.

## Sign in with your company account

1. In **Settings**, open the sign-in pages and choose the method: OpenID Connect, SAML, LDAP, GitHub,
   Google or Azure AD.
1. Enter what your identity provider gives you, and give it the callback URL that the page shows.
1. Map the provider's groups to organizations and teams.
1. Sign out, and sign in with the new button. Keep a local superuser until it works.

## Restrict launches with policies

A **launch policy** refuses launches that meet a condition, such as a production job outside working
hours.

1. In **Launch policies**, select **New policy**, and start from an example.
1. Run a **Backtest** to see which past launches it would have refused.
1. Keep it in **Shadow** mode for some days, then change it to **Enforce**.
1. Attach it on the **Policies** tab of a template, an inventory or an organization.

See [Launch policies](../launch-policies.md).

## Declare objects in git

**GitOps** applies templates, inventories and other objects from YAML files in a project. Those objects
are read-only in the web UI. See [GitOps sources](../gitops.md).

## See who changed what

**Activity** lists each change, with who made it and the values before and after.

## Keep the database small

**Management jobs** remove old data: jobs, the activity stream, sessions and events. Each has a
schedule. To change how long data is kept, open the job, then its schedule, and set **Keep data for
(days)**.

## Let an assistant use Shevek

Assistants such as Claude Code can read jobs and launch templates through MCP, with the rights of the
token that you give them.

1. In **Settings**, on the **System** page, turn on the MCP server. Its tools only read until you also
   allow them to write.
1. In **Profile and tokens**, create a token. The page then shows the command that connects Claude
   Code.

See [Assistants (MCP)](../mcp.md).
