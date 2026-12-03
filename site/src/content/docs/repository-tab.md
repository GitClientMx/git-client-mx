---
title: Runs, issues and pull requests (Repository tab)
description: The Repository tab lists the latest CI runs, the open pull requests and the open issues of the forge, and the top bar follows the run of every push.
---

## The problem

You push, and then you wait. Did the CI start? Did it pass? Is there a pull request waiting for you, or a new
issue? The answers live on the forge's website, and looking them up means leaving the app, finding the repository
and clicking through to the right page.

## What it shows

Open the **Repository** tab: it is always there, next to **History**. It reads from the forge behind the remote
of the active repository: GitHub, GitLab, Bitbucket Cloud, Forgejo or Codeberg.

- **The header** names the repository and the forge, and says in one line how things stand: *main is green since
  13:00 · 2 open issues · no open pull requests*, or *main is red: CI failed on c1fa3b9*. A chip says whether the
  app has a token (**✓ Token**) or can only read (**Read-only · Add token…**). On the right are **Refresh**,
  **New issue…** and **New pull request…** (on GitLab **New merge request…**).
- **CI per branch**, under the header: for each branch and tag with runs, the workflows of its newest commit
  (*CI ✓ · Site ✓ · 54ca2c5 · 13:21*). Click one to see that commit.
- **On the left** the lists, with a switch between **Everything**, **Issues**, **Pull requests** and **Runs**:
  - **Open issues**: the title, the number, the author and how many comments it has.
  - **Open pull requests**: the title, the number, the branches (`feature → main`), the author, and **Draft**.
  - **Runs by commit**: the latest 30 runs, one line per commit, with each workflow as a chip (**✓ CI**, **✕ Site**), so a commit with
    three workflows is one line instead of three. A failed commit has a ring instead of a dot, and the word in its
    chip, so colour is not the only sign. **Only failed** keeps the commits with a failed run.
- **On the right** what you picked, with what you can do with it. When you pick nothing, it shows the first item
  of the list.

![The Repository tab with the header sentence, CI per branch, the open issues and the runs by commit on the left, and an issue on the right](../../assets/screenshots/repository-tab.png)

You can't comment on or merge a pull request from here, but you can create and close issues and create pull requests.
All of that works the same on GitHub, GitLab and Forgejo (and so Gitea and Codeberg).

Bitbucket Cloud no longer has issues (Atlassian removed them in August 2026), so there the tab has no **Issues** list and
no **New issue…** button. Its runs are the Bitbucket Pipelines; without the `read:pipeline:bitbucket` right, or with
Pipelines switched off, the list of runs is simply empty.

## An issue

Pick an issue and the right side shows it: the title and number, whether it is open, who opened it, how many comments
it has, and the description. The description is read from the forge when you pick the issue, so it is the current
text. Headings, lists, code and **bold** are shown as such; anything else (images, links, HTML) stays plain text.
Below it, **In this repository** lists the commits whose message mentions the issue (`#12`).

![Issue #31 in the Repository tab: open, by jo, 4 comments, the description, the commits that mention it, and the buttons New agent on #31…, Close issue…, Copy link and Copy as task](../../assets/screenshots/repository-issue.png)

- **New agent on #12…** opens the New agent dialog with the name `issue-12` and the title, description and address
  of the issue as the task, just like **New agent from issue…** in the command palette (see [History](../history/)).
  You choose there how the agent starts. Read the task before you start it: the text comes from the issue, so anyone
  who can edit the issue can influence what the agent is asked to do.
- **Close issue…** closes the issue on the forge, after you confirm (see below). It is not there for an issue that is
  closed already.
- **Open on the forge** opens the issue in your browser. That is where the comments are; the tab only counts them.
- **Copy link** copies its address; **Copy as task** copies the same task text that New agent starts with.

If the forge does not give the description (the app has no access, or the forge did not answer), the tab says so.
You can still hand the issue to an agent: the task then has the title and the address, and you add the rest.

## A pull request

Pick a pull request to see its branches, whether it is a draft, who opened it, and the runs on its branch. **Open on
the forge** opens it in your browser; **Compare feature with main** opens [Compare](../compare/) with what the branch
adds.

## The runs of a commit

Pick a commit under **Runs by commit** (or a branch under the header) to see each workflow with its result, its start
time and **Open the log**. For a failed commit the tab also says whether a later commit on the same branch passed the
same workflows (*Fixed since: a later commit on main, 54ca2c5, passed at 13:00*), or that nothing has fixed it yet.
**Open the failed log** opens the log of the workflow that failed; **Show commit in History** and **Compare with
54ca2c5** (from the failed commit to the one that fixed it) stay in the app.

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
away by itself once the token is there. On a forge that doesn't support it (Azure DevOps), the app says
so and creates nothing.

**Refresh** in the header asks the forge now.

## Remotes

The switch **Activity | Remotes** in the header shows the remotes of the repository instead of what happens on the forge.
Every remote is a card with its forge, address and what depends on it here; on the right you change the chosen one. The
header then has **Fetch all** and **Add remote…**. See [Remotes](../getting-started/#remotes) for the details. The tab
remembers which of the two you looked at last.

## Following a push

After a successful **Push** (or **Publish**) the top bar, next to the sync buttons, follows the run that your commit
starts on the forge:

1. **Waiting for CI…**: the forge has not started a run for this commit yet. The app asks every few seconds.
2. **CI running…**: the run is going. The app asks every 15 seconds.
3. **CI passed** or **CI failed**: the run is done. The note stays for half a minute, or until you click it.

Click the note to open the **Repository** tab, where the commit is listed under **Runs by commit**. This works with the tab closed, and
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

## When the forge does not show everything

The tab says why, in a note under the header with a way out, instead of showing a blank list:

- **No forge**: the remote is not on a forge the app knows (for example a plain SSH server, or Azure DevOps). **Remotes…**
  switches to the Remotes view, which shows where the remotes point. Add the server under **Forge tokens** and pick its kind if it is your own GitHub,
  GitLab or Forgejo.
- **The forge did not let the app in**: the repository is private and there is no token, or the token is missing a
  right. See [Forge tokens](../logins-and-privacy/#forge-tokens-for-ssh-remotes-and-your-own-server).
- **Asked to slow down**: you reached the limit. It tries again by itself.
- **Did not answer**: the forge was slow or gave an error. A big repository on a busy forge can take half a
  minute to list its pull requests. The lists that did arrive are shown, and the others keep what they had.
  **Try again** asks right away.

## What the app does

Everything goes through the forge's web API, with the same login or token as pull requests and CI status. There
is no `git` command in this tab, so nothing shows in the [Command log](../command-log/).
The tab never stores anything on your computer, except the commit of the push it is following.
