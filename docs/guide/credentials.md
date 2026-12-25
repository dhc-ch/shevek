# Credentials

A credential holds a secret that jobs use. Shevek encrypts it, and never shows it again: people use
a credential without reading it.

## Add a credential

1. In **Credentials**, select **New credential**.
1. Enter a name and choose the **Type**. The form then shows the type's fields.

   | To | Use the type |
   |---|---|
   | Connect to hosts with SSH or WinRM | **Machine** |
   | Read a private git repository | **Source Control** |
   | Decrypt files with Ansible Vault | **Vault** |
   | Sign in to a cloud | The cloud's name, such as **Microsoft Azure Resource Manager** |
   | Pull images from a private registry | **Container Registry** |

1. Optional: choose the **Organization**. Its members can use the credential if they have a role on
   it. Without an organization, only you and administrators can.
1. Fill in the fields, and select **Create credential**.
1. On a [template](job-templates.md), add the credential under **Credentials**.

To check the fields of a type that supports it, select **Test**.

A field that already has a value shows it as set, not the value. To keep it, leave the field alone.
To change it, replace it.

## Let others use it

On the credential's **Access** tab, select **Grant access**. With the Use role, someone can add the
credential to their templates and run jobs with it. They still can't read the secret. A playbook that
they write can use it, though, so grant Use only to people you trust with the access it gives.

Someone who only launches a template doesn't need a role on its credentials.

## Read secrets from a vault

A field can read its value from HashiCorp Vault, Azure Key Vault, AWS Secrets Manager, CyberArk and
others each time a job starts. See [Secrets](../secrets.md#secret-lookups).

If no type has the fields you need, an administrator can add one in **Credential types**.
