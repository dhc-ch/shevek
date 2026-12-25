# Notifications

Shevek can send an email, a Slack or Teams message, or a webhook when a job starts, succeeds or
fails.

## Create a notification

1. In **Notifications**, select **New notification**. Enter a name, choose the organization and the
   **Type**, and fill in its fields.
1. Optional: change the subject and the text of the messages.
1. Select **Create notification**.
1. On its page, select **Send test**, and check that the message arrives.

## Attach it

A notification does nothing until you attach it.

1. Open what it's about: a template, a project, an organization, or an inventory source.
1. On its **Notifications** tab, choose the events:

   | Event | When it's sent |
   |---|---|
   | **Start**, **Success**, **Failure** | On each run |
   | **Approval** | A workflow waits for a decision |
   | **First failure** | A failure after a success |
   | **Recovered** | A success after a failure |
   | **Slow** | More than twice the usual time |

To be told of problems without a message for each run, use **First failure** and **Recovered**.

Attached to an organization, a notification covers all its templates.

## When a message doesn't arrive

Open the notification: its page lists each delivery with its error. Shevek tries again after a
temporary error. See [Notifications](../notifications.md#delivery-and-retries).
