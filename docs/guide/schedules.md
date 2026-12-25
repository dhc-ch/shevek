# Schedule a job

You need the Execute role on what the schedule runs.

1. In **Schedules**, select **New schedule**. Or open a template, a project or an inventory source,
   and use its **Schedules** tab.
1. Under **Runs**, choose the template, and enter a name.
1. Choose how often it **Repeats**, when it starts and its time zone. The schedule keeps that time
   zone's hour through daylight saving changes.
1. Optional: under **Ends**, set a last day or a number of runs. Under **Skip these dates**, add
   holidays.
1. Read **Next runs** to check the result.
1. Optional: under **Launch with**, set the values that the template would ask for. A schedule can't
   answer questions, so a required survey question needs a value here or a default.
1. Select **Create schedule**.

The schedule is in the list, with its next run in your own time zone.

![The schedule form, with a monthly rule and its next runs](images/schedule.png)

## Pause a schedule

In **Schedules**, turn off **Enabled**. The schedule keeps its rule, and launches nothing until you
turn it on again. The runs of the pause aren't made up. If the server was down when a run was due, it
launches once when the server is back.

## Write the rule yourself

For what the form can't say, select **Edit as text** and write an iCalendar rule. For example, the
last weekday of each month at 6:00 in Zurich:

```text
DTSTART;TZID=Europe/Zurich:20270104T060000 RRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1
```

The schedules whose names start with `Cleanup` belong to Shevek. They remove old jobs, events and
sessions. See [Settings, policies and upkeep](administer.md#keep-the-database-small).
