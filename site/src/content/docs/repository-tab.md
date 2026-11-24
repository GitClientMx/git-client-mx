---
title: Runs, issues and pull requests (Repository tab)
description: The Repository tab lists the latest CI runs, the open pull requests and the open issues of the forge, and the top bar follows the run of every push.
---

## The problem

You push, and then you wait. Did the CI start? Did it pass? Is there a pull request waiting for you, or a new
issue? The answers live on the forge's website, and looking them up means leaving the app, finding the repository
and clicking through to the right page.

## What it shows

Open **Repository** from the **Look up** menu. It opens as a tab next to your work, and you can leave it again
like any other tab. It reads from the forge behind the remote of the active repository: GitHub, GitLab, Forgejo
or Codeberg. It has three lists:

- **Latest runs**: the last 15 CI runs, newest first. Each line has the result (**Passed**, **Failed** or
  **Running**, or *No verdict* for a cancelled or skipped run), the title, the branch, the short commit hash and
  the start time. A run that failed also has a red edge, so the word is not the only sign.
- **Open pull requests** (on GitLab: merge requests): the number, the title, the branches (`feature → main`), the
  author, and *draft* when it is one.
- **Open issues**: the number, the title, the author and how many comments it has.

Each list shows at most 15 lines.

![The Repository tab with the latest runs, two open pull requests and two open issues, and CI running in the top bar](../../assets/screenshots/repository-tab.png)

Click a run or a pull request to open it on the forge, in your browser. Click an issue to read it in the app (see
below). You can't comment on or merge a pull request from here, but you can create and close issues and create pull
requests. All of that works the same on GitHub, GitLab and Forgejo (and so Gitea and Codeberg); on GitLab the button
says **New merge request…**.

## Reading an issue, and handing it to an agent

Click an issue in **Open issues** and it opens in a dialog: the number and title, whether it is open, who opened it,
how many comments it has, and the description. The description is read from the forge when you open it, so it is
the current text. Headings, lists, code and **bold** are shown as such; anything else (images, links, HTML) stays
plain text.

![Issue #31 opened from the Repository tab: open, by jo, 4 comments on the forge, the description with a numbered list of steps, and the buttons Close issue…, Close, Open on the forge and New agent from this issue…](../../assets/screenshots/repository-issue.png)

The dialog has four buttons:

- **New agent from this issue…** opens the New agent dialog with the name `issue-12` and the title, description and
  address of the issue as the task, just like **New agent from issue…** in the command palette (see
  [History](../history/)). You choose there how the agent starts. Read the task before you start it: the text comes
  from the issue, so anyone who can edit the issue can influence what the agent is asked to do.
- **Open on the forge** opens the issue in your browser. That is where the comments are; the dialog only counts them.
- **Close issue…** closes the issue on the forge, after you confirm (see below). It is not there for an issue that is
  closed already.
- **Close** closes the dialog and leaves everything as it was.

If the forge does not give the description (the app has no access, or the forge did not answer), the dialog says so.
You can still hand the issue to an agent: the task then has the title and the address, and you add the rest.

## Closing an issue

**Close issue…** asks you to confirm, and lets you add a comment, for example why the issue is closed or in which
commit it was fixed (Ctrl+Enter confirms). With a comment the button says **Comment and close**: the comment goes on
the issue first, and then the issue is closed, so everyone who follows it reads why. If the forge refuses the comment
(comments locked, for example), the issue stays open and the tab shows what the forge said. Without a comment the
issue is just closed.

Afterwards the tab says *Closed issue #31.* with a link, and the issue leaves the list. Closing can be undone on the
forge: open the issue there and press **Reopen**.

## Creating a pull request

**New pull request…** in the top bar (on GitLab **New merge request…**) creates a request for any local branch, not
only for an agent's worktree:

1. **From branch** lists your local branches except the base. The branch you are on is chosen already.
2. **Title** starts as the subject of the last commit on that branch. Choose another branch and the title follows,
   until you type a title yourself.
3. **Into branch** is `main` (or `master`) when there is one; type another branch if the request should go there.
4. The description, **Create as a draft**, labels and reviewers work as in [the agent cockpit](../agent-cockpit/).

**Push and create** pushes the branch to the remote and asks the forge for the request. The app doesn't force a push:
if the branch on the remote has commits you don't have, the push is refused and nothing is created. If there already
is an open request for the branch and base, the tab says so and links to that one instead of making a second.

![The Create a pull request dialog from the Repository tab, with feature/station-search chosen, its last commit as the title and main as the base](../../assets/screenshots/repository-pull-request.png)

## Creating an issue

**New issue…** in the top bar asks for a title and an optional description (Ctrl+Enter in the description confirms).
The app creates the issue on the forge (GitHub, GitLab, Forgejo, Gitea or Codeberg), shows its number with a link to
open it, and refreshes the list. Labels, assignees and milestones stay on the forge, where they belong.

It needs a login for the forge, like creating a pull request does: a token under
[Forge tokens](../logins-and-privacy/#forge-tokens-for-ssh-remotes-and-your-own-server), or, for an HTTPS remote, the
login git has stored. An SSH remote has no login the app can use, so there you need a token, even when the lists
show without one. Closing an issue and **New pull request…** need the same login. Without one, **New issue…**
doesn't ask for a title (and the other two ask nothing either): the tab says a token is needed, and
**Add a token…** takes you to Forge tokens, where the forge of this repository is already listed. The note goes
away by itself once the token is there. On a forge that doesn't support it (Bitbucket, Azure DevOps), the app says
so and creates nothing.

At the top, a line counts what is there, and says **CI running** while a run is still going. **Refresh** asks the
forge now.

## Following a push

After a successful **Push** (or **Publish**) the top bar, next to the sync buttons, follows the run that your commit
starts on the forge:

1. **Waiting for CI…**: the forge has not started a run for this commit yet. The app asks every few seconds.
2. **CI running…**: the run is going. The app asks every 15 seconds.
3. **CI passed** or **CI failed**: the run is done. The note stays for half a minute, or until you click it.

Click the note to open the **Repository** tab, where the run is listed. This works with the tab closed, and
nothing else on your screen changes. Press it once the run is done to dismiss it.

Some things to know:

- If no run shows up within three minutes, the app stops waiting. Many repositories have no CI at all, and then
  there is nothing to follow.
- The app follows only the commit you pushed. A run on another commit of the same branch is shown in the list but
  is not the one in the bar.
- If the app restarts while it is waiting, it picks the push up again when you open the same repository, as long as
  the push is less than half an hour old. The forge knows how far the run is, so nothing else needs to be saved.
- Fetch and pull never start following; only a push does.

## How often it asks

The app asks the forge only while the tab is open or a push is being followed: every 15 seconds while a run is going,
otherwise every 90 seconds. Right after a push it asks every 5 seconds for a few minutes, to catch the run as it
starts. If the forge says you are asking too often, or does not answer, the tab shows a note and slows down by itself;
the lists you already have stay on screen.

Without a token the forges allow very few requests (GitHub: 60 an hour). If the tab says the forge did not let
the app in, or asks you to slow down, add a token: see [Forge tokens](../logins-and-privacy/#forge-tokens-for-ssh-remotes-and-your-own-server).
For an HTTPS remote the app uses the login git already has.

## When the lists are empty

The page says why, in one line, instead of showing a blank list:

- **No forge**: the remote is not on a forge the app knows (for example a plain SSH server, or Bitbucket). Add the
  server under **Forge tokens** and pick its kind if it is your own GitHub, GitLab or Forgejo.
- **The forge did not let the app in**: the repository is private and there is no token, or the token is missing a
  right. See [Forge tokens](../logins-and-privacy/#forge-tokens-for-ssh-remotes-and-your-own-server).
- **Asked to slow down**: you reached the limit. It tries again by itself.
- **Did not answer in time**: the forge was slow or gave an error. A big repository on a busy forge can take half a
  minute to list its pull requests. The lists that did arrive are shown, and the others keep what they had.

## What the app does

Everything goes through the forge's web API, with the same login or token as pull requests and CI status. There
is no `git` command in this tab, so nothing shows in the [Command log](../command-log/).
The tab never stores anything on your computer, except the commit of the push it is following.
