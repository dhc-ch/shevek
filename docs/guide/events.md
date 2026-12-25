# React to events

Shevek can launch a template when something happens elsewhere: an alert fires, a ticket opens, a
branch is pushed.

- An **event stream** has a URL where another system posts its events.
- An **event connector** fetches events instead, from Kafka or a queue, for example.
- An **event rule** reads a stream's events. When its condition holds, it acts.

## Receive events

1. In **Credentials**, add a credential for the sender. **Token Event Stream** fits most of them.
1. In **Event streams**, select **New stream**. Enter a name, and choose the organization, the
   **Sender** and the credential.
1. Turn on **Test mode**. The stream then keeps and shows the events, and rules don't act on them.
1. Select **Create stream**.
1. The **Setup** tab has the URL and an example for the sender. Configure the sender with them, and
   make it send an event.

The event shows in the **Events** tab.

## Write a rule

1. Select the event, then **Write a rule**.
1. Enter a name, and the **Filter**: a condition on `event`. Type a dot after `event` to see its
   fields. For example:

   ```text
   event.type == "alert.firing" && event.data.labels.severity == "critical"
   ```

   The pane **On the latest events** shows which events match.
1. To act once when many events come for the same thing, set the **Key**, such as
   `event.data.labels.instance`, and the **Throttle** to **Once within**.
1. Choose the **Action**. To launch a template, choose it, and give it a limit or variables from the
   event. The template has to ask for them at launch.
1. Select **Create rule**.

![A rule's filter, and the events that match it](images/event-rule.png)

## Let it act

A new rule is in **shadow** mode: it records what it would do, and does nothing.

1. Turn off the stream's test mode.
1. Let the rule read real events for some days. Its **Decisions** tab has each decision and its
   reason, and **Backtest** runs the rule on past events.
1. When the decisions are right, change the mode. In **approval** mode, someone confirms each action.
   In **auto** mode, the rule acts alone.

If the template keeps failing, or the rule fires too often, its circuit breaker stops it. The rule's
page shows it, and resets it.

## Hold back during maintenance

In **Maintenance windows**, select **New window**. While the window is on, the rules that it covers hold
back their actions, or ask for an approval. A **Change freeze** can also refuse portal requests, for
example at the end of the year.

More: [Event streams and connectors](../event-streams.md), [event rules](../event-rules.md), and
[rulebooks](../rulebooks.md) from Event-Driven Ansible.
