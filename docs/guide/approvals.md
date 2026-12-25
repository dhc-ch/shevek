# Approve or deny a step

A workflow can wait for someone to decide. The number beside **Approvals** in the navigation says
how many are waiting.

1. In **Approvals**, find the request. The list has the workflow, when it asked, and the time left.
1. To see what ran before and what comes next, select the workflow.
1. Select **Approve** or **Deny**, add a comment if you want, and confirm.

If you approve, the workflow continues. If you deny, or if nobody decides in time, it takes the
step's failure path. **Decided** keeps the past decisions, and who made them.

To decide on several requests, select them with **x**, then press **a** to approve or **d** to deny.

If the buttons don't show, you don't have the Approve role on the workflow. Ask an administrator of
the workflow.

![The approvals that wait, with their time left](images/approvals.png)

Requests made in the self-service portal are approved in the portal, under **Approvals**. See
[Request something in the portal](portal-request.md#approve-a-request).
