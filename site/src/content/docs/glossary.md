---
title: Glossary
description: Plain-language explanations of the git words you will meet in Git Client MX.
---

You can read this page top to bottom, or follow a link from another page. Words in *italics* have
their own entry.

## Everyday words

### Commit
A saved snapshot of your project, with a message saying what changed and why. Commits form a chain:
each one points to the one before it. That chain is your history.

### Branch
A movable label on a commit. Making a branch costs nothing and lets you work on something without
touching the main line, like a draft next to the finished text.

### Merge
Combining the work of one branch into another. If both changed the same lines you get a
*conflict*.

### Conflict
Git can't decide how to combine two changes to the same lines and asks you to choose. The app
opens a merge editor: the editable result, with each conflict as a card that shows your version and
theirs side by side (and the common ancestor on request). See [Resolve a merge conflict](../merge-conflicts/).

### Staging
Choosing which changes go into the next commit. The *staged* list is what will be committed;
*unstaged* changes wait. You can stage a whole file, a *hunk* or single lines. See [Stage and commit exactly what you mean](../changes-and-commits/).

### Hunk
One block of changes within a file's diff, with a few lines of context around it. See [Stage and commit exactly what you mean](../changes-and-commits/).

### Upstream
The branch on the remote that your local branch follows. **Ahead** and **behind** count the commits
you have that it doesn't, and the other way around.

### Stash
A shelf for unfinished work. Stashing puts your uncommitted changes aside so you can switch branches
with a clean state, and you take them back later. See [Branches, stashes and syncing](../branches-and-sync/).

## Words you may not have met

### Amend
Replace the last commit with a new one that has more changes or a better message. Don't do it after
you have shared it.

### Fast-forward
A merge that needs no merge commit, because one branch is simply a few commits ahead of the other.
Git just moves the label forward.

### Merge base
The last commit two branches have in common. See [Compare](../compare/).

### Rebase
Rewriting commits so they start from a different place, or in a different shape. See
[Interactive rebase](../interactive-rebase/).

### Squash
Combine several commits into one.

### Cherry-pick
Copy a single commit from one branch onto another, without merging the rest of that branch. See
[Act on a commit](../history-actions/).

### Revert
Undo a commit by adding a **new** commit that does the opposite. History stays intact, so this is
safe on shared branches. See [Act on a commit](../history-actions/).

### Reset
Move the current branch to another commit. **Soft** keeps your changes staged, **mixed** keeps
them unstaged, and **hard** discards them. The app explains what you would lose before you confirm.
See [Act on a commit](../history-actions/).

### Detached HEAD
Normally `HEAD` (where you are now) points at a branch. When you check out a commit directly it
points at the commit itself, so new commits belong to no branch and are easy to lose. See
[Lost & found](../lost-and-found/).

### Reflog
Git's private diary of where `HEAD` and your branches have pointed, including moves you can't see
in the history. It makes mistakes recoverable. See [Lost & found](../lost-and-found/).

### Blame
A view that shows, per line, the commit that last changed it. Not about fault. See
[Blame and line history](../blame-and-line-history/).

### Bisect
A search for the commit that introduced a problem, by halving the range of suspects with each
answer. See [Bisect](../bisect/).

## Bigger structures

### Worktree
A second working folder for the same repository, on its own branch. You can have several branches
checked out at once. Claude Code agents each get one, so they don't step on each other. See
[the agent cockpit](../agent-cockpit/).

### Submodule
A repository inside a repository, pinned to a specific commit. See [Submodules and large files](../submodules-and-lfs/).

### LFS (Large File Storage)
A way to keep big files outside the repository proper. In the repository there is only a small
pointer, and the app shows the real file and its size instead. See [Submodules and large files](../submodules-and-lfs/).

### Remote
Another copy of the repository, usually on a server such as Codeberg, GitHub or GitLab. `origin` is
the usual name of the one you cloned from.

## About the agents

### Agent
A Claude Code session that works in its own worktree and branch, so several agents can work
at once without stepping on each other. See [the agent cockpit](../agent-cockpit/).

### Pull request (merge request)
A request on a forge such as GitHub, GitLab or Codeberg to bring one branch into another, where others
can read the changes and comment before it is merged. GitLab calls it a merge request. The app can make
one for an agent's branch. See [Review on the forge](../agent-cockpit/#review-on-the-forge-instead-of-merging-here).

### Forge
The website that hosts your remote and adds review and checks to it: GitHub, GitLab, Azure DevOps,
Bitbucket, Forgejo, Gitea (Codeberg). See [Logins and privacy](../logins-and-privacy/#ci-status-in-the-history).

### Merge queue
A local check that test-merges an agent's branch, runs your tests on the result and flags
suspicious changes before it lands. See [the merge queue](../merge-queue/).

### MCP
Model Context Protocol, a standard way for Claude Code to ask other programs for information. The
app offers an MCP endpoint so Claude Code can read the repository you have open. Anything that
changes something is off by default and asks you first.
 See [Let Claude Code read your repository](../mcp/).

### Dossier
One page for one decision, with the order to go through it, the material, the evidence and the buttons: a review, a
question, a conflict, your own work, or getting something back. See [Dossiers](../dossiers/).

### Merge dossier
The dialog that tells the whole story of an agent's branch before you merge it: what was asked, what was done, the tests, and the tools to review it.
See [Review an agent's work](../review-agent-work/).

### Mutation test
A way to check whether tests notice anything: break the code on purpose, in a small way, and see if a test fails. A change that no test notices
*survived*. See [Check the tests](../review-agent-work/#check-the-tests).

### Patch id
A fingerprint of what a commit changes, not of the commit itself. Two commits with the same patch id make the same change, even when a rebase or
cherry-pick gave them different hashes. The app uses it to say a branch is already in another one. See
[Clean up old branches](../branches-and-sync/#clean-up-old-branches).

### Hotspot
A file that changes often, by many people, or in many fixes: a place to look twice. See [Get to know a repository](../repository-insights/#where-to-look-twice-hotspots).

### Backport
Copying a fix to an older release branch, so that version gets it too. See [Backport: take a fix to a release branch](../history-actions/#backport-take-a-fix-to-a-release-branch).