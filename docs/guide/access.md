# Users, teams and roles

People get access through roles. A role is granted to a user or a team, on one object, or on an
organization or a folder for everything in it.

## Add people

1. In **Organizations**, create an organization if you have none.
1. In **Users**, select **New user**. Enter the name and a password, choose the organization, and keep
   the type **Normal**.
1. In **Teams**, select **New team**, then **Add members**.

With [single sign-on](administer.md#sign-in-with-your-company-account), people get their account at
their first sign-in, and their teams can come from their groups.

A **System auditor** sees everything and changes nothing. A **Superuser** can do everything: keep them
few.

## Give access

1. Open the object: a template, an inventory, a credential, a folder.
1. On its **Access** tab, select **Grant access**.
1. Choose the users or the teams, and the role.

Common roles:

| Role | What it allows |
|---|---|
| Execute, on a template | Launch it, and see its jobs |
| Use, on a project, an inventory or a credential | Choose it in a template |
| Approve, on a workflow | Decide its approvals |
| Admin, on an object | Change it, and give others access to it |
| Read | See it |

Grant roles to teams rather than to people, and on folders rather than on each template: a new
template in the folder is then covered.

The **Access** tab has who has access, with which role and where it comes from. A user's **Roles** tab
has everything that they can do. For your own sets of permissions, see **Roles**.

## Create a token

Scripts, the `awx` command and assistants sign in with a token instead of a password.

1. Select your avatar, then **Profile and tokens**.
1. On the **Tokens** tab, select **New token**. Choose the scope, to read only or to write too, and say what it's for.
1. Copy the token now. It is shown only once.

A token can do what you can do. To stop it, select **Revoke**.
