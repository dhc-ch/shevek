# Collections

The collection hub is a private Ansible Galaxy: it keeps your own collections, and copies of the
public ones that you choose.

## Find a collection

**Collections** lists those that you can install, with their versions, signatures and documentation.
A collection's page has the `requirements.yml` lines to install it.

## Publish your own

1. In **Collection namespaces**, select **New namespace**. Its name is the first part of the
   collections' names, such as `acme` for `acme.network`.
1. Create a [token](access.md#create-a-token) with the Write scope.
1. Upload the collection with `ansible-galaxy collection publish`, with the hub's URL and the token.
   The [collection hub](../collection-hub.md#ansible-galaxy) page has the configuration.
1. If the namespace waits for approvals, the upload shows in **Collection approvals**. An approver
   reads the changes since the previous version, then selects **Approve** or **Reject**.

An approved version is signed with the hub's key, and people can install it.

## Sign collections

**Signing keys** has the key that signs each approved version. The hub makes it at the first approval. To
check signatures, install the public key that the page shows. To replace the key, select **Rotate the
key**. See [Signing collections](../collection-hub.md#signing-collections).

## Mirror public collections

1. In **Credentials**, add a credential of the type **Ansible Galaxy/Automation Hub API Token**, with
   the server's URL.
1. In **Remotes**, select **New remote**. Choose the credential, and list the collections as in a
   `requirements.yml`.
1. Select **Create remote**, then **Sync**.

## Use the hub in jobs

On the organization, add the hub to **Galaxy credentials**. Project syncs then install collections
from it, in the order of the list. See [Collection hub](../collection-hub.md#jobs).
