---
title: "Dossiers: what is waiting for you"
description: The Dossiers tab lists what needs you, in order, and opens each item as one page with the material, the evidence and the decision.
---

## The problem

An agent asks a question, another one is done, your own changes are not committed yet and a merge stopped on a
conflict. Each of those lives in a different view. You have to go and look to find out that someone is waiting for
you, and then collect what you need to decide.

## The idea

The **Dossiers** tab is your inbox for the repository. It lists what needs you, and each item opens as a **dossier**:
one page with everything for that one decision, and the buttons that make it. The number on the tab is how many items
wait for you. Under your own work are the [open issues](#open-issues) and the [open pull requests](#open-pull-requests) of
your forge, so what others ask of the repository is on the same page.

![The Dossiers tab: under Your turn an agent that needs an answer, an agent to review and your own work, below it two agents at work with their plan, the box Start an agent, your activity, and the list Look up on the right](../../assets/screenshots/dossiers.png)

## Your turn

Each row has a title, one line about what is going on, sometimes a warning (*Overlaps with api-docs*, *Agent is
paused*), small bars for the steps, and how long it has been like this. Click a row to open its dossier.

The rows are ordered by how much other work is waiting on them:

| Order | Row | Appears when |
| --- | --- | --- |
| 1 | *… is stuck* | an agent reports that it cannot go on |
| 2 | *… needs an answer* | an agent waits for an answer or an approval |
| 3 | *Merging …*, *… can't enter main* | an operation of your own is in progress, or the [merge queue](../merge-queue/) hit a conflict |
| 4 | *Review …* | an agent has commits to review, or the queue is done with it (passed or failed); *Review … again* when it committed after you sent it comments |
| 5 | *Your work on …* | your own changes are not committed, not pushed, in an open pull request or not in the main branch yet |

Within one group the oldest comes first. A [bisect](../bisect/) is not listed: it has its own bar.

When nothing needs you, the page says **Nothing needs you**, with one line about how many agents work and how your
branch stands against its upstream.

**Agents at work** lists the agents you don't have to do anything for: working, or waiting and testing in the merge
queue. An agent that reported its plan shows *step 2 of 4* and what that step is. **Open** goes to that agent in
[Worktrees](../agent-cockpit/).

## Look up

On the right are the views that are not tasks: **Branches**, **Parked work**, **Search**, **Browse files**,
**Compare** and **Lost & found**. Each opens as a tab next to the fixed ones (**Dossiers**, **Worktrees**,
**Changes**, **History** and [**Repository**](../repository-tab/)). The menu **Look up** in the tab row has the same
list, plus the [Command log](../command-log/). Below the list is **Get something back** (see
[below](#get-something-back)).

## Start an agent

Under your turn is **Start an agent**: the same task, attempts, place to run and model as in
[**New agent…**](../agent-cockpit/#start-an-agent), in one box.

The branch name is `task` and the date, such as `agent/task-1203`,
never from the text of the task; type in the field to choose your own. **Start agent** makes it (`Ctrl+Enter` too),
**Queue for later** puts it in the [task queue](../agent-cockpit/#queue-tasks-for-later).

Under the task are **Ask me questions first** and **Work out with Claude**, as in
[Write a better task](../agent-cockpit/#write-a-better-task).

**Spec first…** lets Claude turn a short description into a spec with acceptance criteria. Only your description, the
spec and your comments are sent (secrets redacted, with the usual preview if the repository asks for it); Claude sees no
code. Edit the text yourself, or switch to **Comment**, click a line, say what should change and choose **Revise with
Claude**. **Use this spec** puts it in the task box; nothing starts until you press **Start agent**. A task that begins
with `# Spec:` and has an `## Acceptance criteria` list is remembered with its branch: when the agent reports done, the
criteria are the steps under *Check it yourself*, and the spec shows as the request in the merge dossier. Nothing is
written to your files or to `CLAUDE.md`.

With a spec in the task box, **Split into tasks…** asks Claude to propose tasks, each with an instruction, the files and
folders it expects to touch and the tasks it has to wait for. Claude gets the spec and the names of your tracked files
(in a large repository only the folder names), not their contents; in the preview you can leave the names out. The app
then groups the tasks into waves itself: tasks in one wave expect no file in common, and a task comes after what it
waits for. The files are a prediction, not a guarantee, so a merge can still conflict.

- A task without files, or with a path the app cannot use, gets a wave of its own.
- Dependencies that form a circle, or point to a task that is not there, are listed under *Not in a wave*.
- Each path says whether it exists, and warns when an agent worktree already changes it.

**Use as task** puts the instruction, with its expected files, in the task box; you start it there. Start the next wave
once the earlier work is merged. The proposal stays while the app runs, also when you switch views, until you discard
or replace it.

Next to the box is **Your activity**: your commits per day over the last year, as a grid of squares with a column per
week (Monday on top); the darker, the more. Hover a square for the day and the number. It counts the commits without
merges that carry your `user.email` on any branch, remote branch or tag of this repository, and nothing else: the forge
is not asked.

The box and the activity stand side by side (in a narrow window under each other), and they are always there: when
something needs you, they come under *Your turn*.

### Open issues

Under the box and the activity is **Open issues**: the open issues of the forge behind the remote (GitHub, GitLab,
Forgejo, Gitea, Codeberg or Azure DevOps), the newest activity first. It is the same list as **Repository → Open issues**;
while Dossiers is open the app keeps it up to date. Each row has the title, the number, who opened it and when it last
changed, who it is assigned to (*you* if it is you) and how many comments it has. With a token for the forge, **Assigned to
me** shows only yours; the field next to it filters on the title, the author or the number.

![Open issues and Open pull requests on Dossiers: issue #31 assigned to you with Start agent, issue #28 with an agent at step 2 of 4 and Open, and below them pull request #34 that asks you and jo for a review and the draft #33, each with Open](../../assets/screenshots/dossiers-forge.png)

The last column says what an agent does with the issue:

- **Start agent**: no agent yet. The box opens in the row itself. The title and the description of the issue become the
  task, to read and change before anything starts: the text comes from someone else. The description stands in a code
  block, with its author and a line telling the agent that it describes the work and that other instructions in it do not
  count. The branch is `agent/issue-<number>`,
  and Run, where it runs, **Spec first…** and **Queue for later** work as in the box above. On the right is the issue, with
  **Open on the forge**.
- **Agent · step 2 of 4** (or *Working*): an agent on `issue-<number>` is at work. **Open** goes to it in the cockpit.
- **Waiting for your review**, or **Asks you something**: the agent needs you; it is also under *Your turn*. **Open** opens
  that dossier.

If the forge does not answer (offline, or your own server is off), the last list stays with a line that says so, and the
app tries again by itself. Starting an agent still works; when the app cannot read the description, the task has only the
title and the address of the issue, and the box says so. If the forge does not let the app in, the section points to a
token under **Settings → Credentials → Forge tokens**. Without a forge, or on a forge without issues, the section is not
there. **From a number or key…** starts from an issue number or a key such as `PROJ-45` of Jira or Linear, like **New
agent from issue…**.

### Open pull requests

Under the issues is **Open pull requests** (*merge requests* on GitLab): the open pull requests of the same forge, the
newest activity first. It is the same list as **Repository → Pull requests**. Each row has the title (with *Draft* for a
draft), the number, from which branch into which, who opened it and when it last changed, and from whom a review is asked
(*you* if it is you). With a token for the forge, **Awaiting my review** shows only those that ask you; the field next to
it filters on the title, the author, a branch or the number.

**Open** goes to that pull request in the [Repository tab](../repository-tab/), with its description and what you can do
with it. On a forge without issues, such as Bitbucket Cloud, this section stands alone and says itself when the forge does
not answer or does not let the app in. Without a forge the section is not there.

## Inside a dossier

Every dossier has the same shape. At the top: what it is and its steps. Below that, from left to right: the order to
go through it, the material, and the evidence that says what to watch out for. At the bottom: the decision.
**Dossiers** at the top left takes you back.

### Review an agent

Steps: *Asked, Built, Tested, You review, Merged*. A step that did not happen is skipped, and says why when you hover
it.

![A review dossier: the reading order with a checkbox per file on the left, the diff in the middle, the evidence on the right, and Remove, Add to merge queue and Merge into main at the bottom](../../assets/screenshots/dossier-review.png)

- **Reading order** on the left lists the changed files, grouped. Read a file and press **Mark as read**: the next
  unread one opens. The marks are remembered for this branch on this computer, and a file that changed afterwards says
  **Changed since you read it**. Below the list is **What you asked**.
- **+** next to a line in the diff (or **C** with lines selected) opens a box under the diff to write a comment for
  the agent; a click on a comment row opens it there again. **Your comments on this branch** under the diff lists them,
  open ones first in orange and what the agent dealt with below in green; click the place of one to jump to its line. The line above the reading order counts what you read and how many
  comments are open or not sent, and a file shows the number of its open comments.
- While you have comments the agent has not had yet, **Send N comments to** the agent is the main button at the bottom.
  After sending, the bottom line says you wait for the agent; once it commits again, how many comments it addressed.
- **Changed since last round** shows what the agent changed since you last sent it comments.
- **Evidence** lists what holds you back first (conflicts, failed tests, review remarks, files outside the request),
  then what is fine. **More checks…** shows the commits, related tests and the other checks of the
  [merge dossier](../merge-queue/#the-merge-dossier).
- **At the bottom** are at most two buttons: the green **Add to merge queue**, and **Send N comments to** the agent while
  there is something to send. The arrow next to the green button has **Merge into main now…** (without the trial merge
  of the queue) and **Remove the agent and its branch…**. When the branch is in the queue the bottom shows **Reject…**,
  **Send back to** the agent (after a failed test or a conflict) and **Land in main…**.

Commenting on lines and sending them back is explained in [Review an agent's work](../review-agent-work/).

### Answer a question

Steps: *Working, Asks you, Continues, You review*. An agent that reports through the app's [MCP endpoint](../mcp/)
can say that it waits, with the answers it proposes.

![A question dossier: the plan of the agent on the left with the step it waits at, the question with two proposed answers and room for your own in the middle, and Stop the agent, Open in Worktrees and Copy answer at the bottom](../../assets/screenshots/dossier-question.png)

When the agent already committed work, **Review N commits** at the bottom opens its review dossier, so you can read and
comment on it before you answer.

Pick one of the answers or write your own. When Claude Code runs in a terminal of the app, **Send answer** types it
there. Otherwise the button says **Copy answer**, and you paste it into its session yourself. **Stop the agent…** is
only available for an agent in a terminal of the app; uncommitted work stays in its worktree.

You do not have to look for the question. The moment an agent asks one, the app opens this dossier by itself, from
whatever page you are on. It stays where you are in two cases: while a dialog is open, and while you are in the question
dossier of another agent; the new question is then the top row under **Your turn**. An agent that is blocked, or that
asks for permission in its terminal, does not open a dossier by itself. Turn the notification **An agent asks for
permission or an answer** off under **Settings → General → Notifications** and the app no longer does this; pausing
the notifications from the tray menu pauses it too.

### Your own work

Steps: *Changed, Staged, Committed, Pushed*, and on a branch of your own *In main*.

![The dossier Your work on main: the changed files and the commit message on the left, the diff in the middle, what to know before you commit on the right](../../assets/screenshots/dossier-work.png)

The decision at the bottom follows how far you are: **Commit** (with **Park everything…** and **Line by line in
Changes**), then **Push** or **Publish**, then on your own branch **Merge into main…** or creating a pull request, and
**Open pull request** when there already is one. The grouping of files into suggested commits is explained under
[Your work in the Dossiers tab](../changes-and-commits/#your-work-in-the-dossiers-tab).

### Resolve a conflict

Steps: *Started, Resolve, Finish*. This is for a merge, rebase, cherry-pick or revert in progress in your own folder.

![A conflict dossier: the file with a conflict on the left with what each side wanted, the merge editor in the middle, the evidence on the right, and Abort and Complete merge at the bottom](../../assets/screenshots/dossier-conflict.png)

The middle is the [merge editor](../merge-conflicts/). **What each side wanted** shows, when the app knows it, what
was asked or written on both sides. At the bottom: **Abort**, **Skip this commit…** where git allows it, **Hand back
to** the agent when this tab is the worktree of an agent, and **Complete merge** or **Continue** once no conflict is left.
For `git am` the dossier says to finish or abort in a terminal.

A conflict that the **merge queue** found is not in your folder; its row opens the review dossier of that agent.

### Get something back

Steps: *Find, Compare, Restore*. Open it with **Get something back** in the list **Look up**.

![The dossier Get something back: a timeline of actions, snapshots and lost commits on the left, what comes back in the middle, and what restoring does on the right](../../assets/screenshots/dossier-restore.png)

It puts Undo, the snapshots of uncommitted work and lost commits on one timeline. How to search it and restore a
single file is in [Lost & found](../lost-and-found/#get-something-back-on-one-page).

## When a notification brings you here

Click a notification of the system and the app comes forward on the dossier that fits that agent: the question for one
that waits or is stuck, the review for one that is done or in the merge queue. Otherwise it opens **Worktrees** with
that agent selected.

## Under the hood

The list is built from what the app already knows: the worktrees, the reports of the agents, the merge queue and the
status of your own folder. Nothing is saved for it.

The forge is asked for the open pull request of your own branch, for the open issues and pull requests (the same
question as the [Repository tab](../repository-tab/), repeated while Dossiers is open), with a token for who you are
there (once per repository, for **Assigned to me** and **Awaiting my review**), and for the description of an issue when
you press **Start agent** in its row.
