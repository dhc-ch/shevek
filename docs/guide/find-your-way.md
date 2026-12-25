# Find your way in the web UI

## The home page

**Now** shows what is happening:

- **Fleet · templates × hours:** one row per template and one cell per hour, with the worst result of that hour. To open
  the run, select its cell.
- **Running now:** the jobs that run or wait.
- **Needs attention:** the failures of the last 24 hours, with the task that failed and its message.
- **Coming up:** the next schedules.

![The Now page: the fleet, the running jobs, a failure and the next schedules](images/now.png)

## Search and commands

Press **Ctrl+K**, or select **Jump to template, host, job…**, to search templates, jobs, hosts and
inventories. Type `>` for commands, such as **New job template**.

In a list, these keys work:

| Key | What it does |
|---|---|
| **j**, **k** | Move down and up |
| **x** | Select the row |
| **/** | Go to the filter |
| **l** | Launch the template |
| **r** | Relaunch the job |

To see every shortcut, select your avatar, then **Keyboard shortcuts**.

## Help

Select **Help** to open the page of this guide about what you see. It stays open beside your work while
you follow the steps. In the help:

- To go back to the page you are on, select **This page**.
- To search the guide, select **All topics**.
- To read a page full size, select **Open full size**.

The help is part of the server: it matches your version, and works without internet access.

![The help beside the Templates page](images/help.png)

## Filters

A list's filter takes words, which search names, and `key:value` pairs. For example, in
**Templates**, `status:failed inventory:prod-*` lists the templates whose last run failed and whose
inventory's name starts with `prod-`. The empty filter shows the keys of the list.

In **Templates**, **+ Save view** keeps the current filter and folder as a button.

## Folders

Folders group templates, inventories, projects and credentials. A role granted on a folder applies
to everything in it and in its subfolders. To move templates, select them, then **Move to folder…**.

## Your account

Select your avatar for these entries:

- **Profile and tokens:** your account, and the personal tokens that your scripts use.
- **Language** and **Theme**.
- **Operator view:** the templates that you can run, as large buttons, without the rest.
- **Self-service portal:** the [portal](portal-request.md).
- **API docs:** every endpoint of the API.
- **About Shevek:** the version, which a bug report needs.
