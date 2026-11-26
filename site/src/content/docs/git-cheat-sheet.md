---
title: Git cheat sheet
description: The git commands you need most, grouped by what you want to do, with the page of this guide that shows the same thing in the app.
---

## The idea

The app runs git for you, but git is still underneath, and sooner or later you meet it: in the **Command log**, in a terminal, in a tutorial or in what an agent tells you. This page is the short list of commands that come up most, grouped by what you want to do. Each table says what a command does in plain words and where the same thing lives in the app.

Every command the app runs shows up in the [Command log](../command-log/), so you can always see which of these it used.

## The four places your work can be

| Place | What it is |
| --- | --- |
| **Working tree** | The files on your disk, as you see them now. |
| **Staging area** (the index) | The changes you picked for the next commit. |
| **Local repository** | Your commits and branches, on this computer. |
| **Remote** | The copy on a server (`origin` is the usual name). |

Most commands move changes from one place to the next: `add` from the working tree to the staging area, `commit` to the repository, `push` to the remote. `fetch`, `pull` and `checkout` go the other way.

## Start

| Command | What it does | In the app |
| --- | --- | --- |
| `git init` | Make the current folder a repository | **New repository…**, see [Getting started](../getting-started/) |
| `git clone <url>` | Copy a repository from a server | **Clone repository…** |
| `git config user.name "Ada"` | Set the name on your commits | **Set name and email address**, see [Git config](../git-config/) |
| `git config user.email "ada@example.com"` | Set the email address on your commits | The same dialog |

## Look around

| Command | What it does | In the app |
| --- | --- | --- |
| `git status` | Show what changed, and what is staged | The **Changes** view |
| `git diff` | Show unstaged changes line by line | Click a file in **Changes** |
| `git diff --staged` | Show what the next commit will contain | The **Staged** list in **Changes** |
| `git log --oneline --graph --all` | Show the history as a graph | The **History** view, see [History](../history/) |
| `git show <commit>` | Show one commit and what it changed | Click a commit in **History** |
| `git blame <file>` | Show who last changed each line | See [Blame and line history](../blame-and-line-history/) |
| `git diff <a>..<b>` | Compare two branches, tags or commits | **Compare branches, tags or commits…**, see [Compare](../compare/) |
| `git grep "text"` | Search the tracked files | `Ctrl+Shift+S`, see [Search in files](../search-in-files/) |

## Save your work

| Command | What it does | In the app |
| --- | --- | --- |
| `git add <file>` | Stage a file | **+** on the file's row, see [Changes and commits](../changes-and-commits/) |
| `git add -p` | Stage only some lines or hunks of a file | **Stage hunk**, or select lines and **Stage** |
| `git add -A` | Stage everything | **Stage all** |
| `git restore --staged <file>` | Unstage a file, keep the changes | **−** on the file's row |
| `git restore <file>` | Throw away the changes in a file | **↺** (**Discard changes**), and it asks first |
| `git commit -m "message"` | Record the staged changes | The commit box, `Ctrl+Enter` |
| `git commit --amend` | Change the last commit (message or content) | Tick **Amend last commit** in the commit panel |
| `git stash` | Put the changes aside | **Stash changes…**, they appear in **Parked work** |
| `git stash pop` | Bring the stashed changes back | **Parked work** |

## Branches

| Command | What it does | In the app |
| --- | --- | --- |
| `git branch` | List local branches | The **Branches** view, see [Branches and sync](../branches-and-sync/) |
| `git switch <branch>` | Move to another branch | The branch menu, `Ctrl+B` |
| `git switch -c <name>` | Create a branch and move to it | **New branch…** |
| `git branch -d <branch>` | Delete a branch that is merged | The branch menu in **Branches** |
| `git merge <branch>` | Bring another branch into the current one | See [Branches and sync](../branches-and-sync/) |
| `git rebase <branch>` | Replay your commits on top of another branch | See [Interactive rebase](../interactive-rebase/) |
| `git rebase -i HEAD~3` | Rework the last three commits (squash, reorder, reword) | See [Interactive rebase](../interactive-rebase/) |
| `git cherry-pick <commit>` | Copy one commit to the current branch | Right-click a commit, **Cherry-pick onto main**, see [Act on a commit](../history-actions/) |
| `git worktree add <path> <branch>` | Check out a second branch in its own folder | **New agent worktree…** and the **Worktrees** view |

## Sync with the remote

| Command | What it does | In the app |
| --- | --- | --- |
| `git fetch` | Download new commits, change nothing locally | **Fetch**, `Ctrl+Shift+F` |
| `git pull` | Fetch, then merge or rebase into your branch | **Pull**, `Ctrl+Shift+L` |
| `git push` | Send your commits to the remote | **Push**, `Ctrl+Shift+P` |
| `git push -u origin <branch>` | Push a new branch and remember where it goes | **Publish**, the same button |
| `git push --force-with-lease` | Overwrite the remote branch, but only if nobody else pushed | Not in the app yet, use a terminal. See [Branches and sync](../branches-and-sync/) |
| `git remote -v` | Show the remotes and their URLs | The status bar and **Repository** tab, see [Repository tab](../repository-tab/) |

## Undo and recover

| Command | What it does | In the app |
| --- | --- | --- |
| `git revert <commit>` | Make a new commit that undoes an old one (safe to share) | Right-click a commit, **Revert**, see [Act on a commit](../history-actions/) |
| `git reset --soft HEAD~1` | Undo the last commit, keep the changes staged | Right-click a commit, **Reset main to this commit…**, mode **Soft** |
| `git reset --hard <commit>` | Move the branch and throw away all changes | The same dialog, mode **Hard**. **Undo** (`Ctrl+Shift+Z`) puts the branch back, see [Lost & found](../lost-and-found/) |
| `git reflog` | List where `HEAD` has been, even after a reset | The **Lost & found** view |
| `git checkout <commit> -- <file>` | Get one file back as it was in a commit | Use **Browse files** on a commit or tag, see [History](../history/) |
| `git clean -fd` | Delete untracked files and folders | **Discard changes** on a new file deletes it |
| `git merge --abort` | Give up a merge that went wrong | **Abort** in the conflict view, see [Merge conflicts](../merge-conflicts/) |
| `git bisect start` | Find the commit that broke something | See [Bisect](../bisect/) |

:::caution
`reset --hard`, `clean -fd`, `restore <file>` and `push --force` can destroy work that has no other copy. In a terminal they do not ask. In the app the first three do, and most of them can be undone with **Undo** or from [Lost & found](../lost-and-found/).
:::

## Tags and submodules

| Command | What it does | In the app |
| --- | --- | --- |
| `git tag v1.0` | Mark a commit with a name | **New tag…** in **Branches**, **Tags** |
| `git push origin v1.0` | Send one tag to the remote | See [Branches and sync](../branches-and-sync/) |
| `git submodule update --init` | Fetch the repositories nested in this one | See [Submodules and LFS](../submodules-and-lfs/) |
| `git lfs pull` | Download the large files that LFS tracks | See [Submodules and LFS](../submodules-and-lfs/) |

## Handy things to know

- **`HEAD`** is the commit you are on now. `HEAD~1` is its parent, `HEAD~3` three commits back.
- **`origin/main`** is your last known copy of `main` on the remote. It only moves when you fetch.
- **Detached `HEAD`** means you checked out a commit instead of a branch. Commits made there belong to no branch; create one with `git switch -c <name>` before you leave.
- **Fast-forward** means a branch can move forward without a merge commit, because nothing diverged.
- **`--` in a command** separates options from file names: `git checkout <commit> -- <file>`.

More words are explained in the [Glossary](../glossary/).

## When it goes wrong

- **"Your branch is behind" and the push is refused.** Someone else pushed first. Fetch, then pull, then push again.
- **"Please commit your changes or stash them before you switch branches".** The switch would overwrite your edits. Commit them, or use **Stash changes…**.
- **I committed to the wrong branch.** Do not panic: the commit is still there. Create a branch where you are (`git switch -c <name>`), then move the old branch back. The [Lost & found](../lost-and-found/) page walks through it.
- **I do not know what a command did.** Open the [Command log](../command-log/): it lists each git command the app ran, with its output.

## Related

- [Keyboard shortcuts and the command palette](../shortcuts/)
- [Changes and commits](../changes-and-commits/)
- [Branches and sync](../branches-and-sync/)
- [Lost & found](../lost-and-found/)
- [Glossary](../glossary/)
