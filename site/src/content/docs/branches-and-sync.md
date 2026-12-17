---
title: Branches, stashes and syncing
description: Switch and merge branches, set unfinished work aside in a stash, and fetch, pull and push with a remote.
---

## The problem

Real work is rarely in a straight line. You start a feature on its own branch, get pulled away to fix
something else, and a colleague pushes to the same branch in the meantime. You need to move between lines of
work without losing anything, and to stay in step with the remote.

## The idea

Three things work together here:

- **Branches** are separate lines of work. Switch between them, merge them back together.
- **Stashes** are a shelf. You put your uncommitted changes on it, do something else, and take them back later.
- **Syncing** (fetch, pull, push) exchanges commits with the [remote](../glossary/#remote).

## Branches

### Where to find them

The **Branch** button in the top bar shows the branch you are on. Click it, or press `Ctrl+B`, to switch quickly:

- At the top, the branch you are on, with how it stands against its [upstream](../glossary/#upstream) (*2 commits
  not on origin/main yet*). Pushing and pulling is done with the buttons next to it in the top bar.
- Below that, one row per branch, wherever it lives, with small labels: **here**, the remotes it is on, and
  **Agent**. **In progress** comes first; the branches that are **merged** into yours are folded into one line, with
  **Show**. Each row says how many commits it has of its own, its last commit and how long ago. On the right is what
  `Enter` does: **Switch**, **Check out** (it is only on a remote) or **Open worktree** (an agent works on it).
- Type to narrow the list; `origin/` finds the branches on that remote. A name that does not exist yet becomes
  **New branch …** at the bottom, also with `Ctrl+Enter`.
- The line at the bottom says what happens to your changes when you switch to the chosen branch: they come along,
  or that branch also changes one of your changed files and git would stop. Then **Stash and switch** stashes your
  changes, switches and puts them back.

The button is disabled during a merge or rebase, and in a repository without commits.

For the full picture open **Branches** from the **Look up** menu or with `Ctrl+3`. A branch is one row,
wherever it lives: `feature/login` on your computer and `origin/feature/login` are the same line of work, so they
share a row. The sentence under the title sums it up, for example *2 branches with work not in main · 5 merged into
main and can go · origin is 3 commits behind main*.

The rows come in three groups:

- **Current**: the branch you are on.
- **In progress**: branches with work that is not in your current branch yet. On the right: how many commits ahead.
- **Merged into main** (with your current branch's name): everything in them is already in your branch, so they
  can go.

Each row shows where the branch lives, as small labels: **● here** for the branch you are on, **here** for a local
branch, and the remotes it is on. On the current branch a remote says how much it still misses, as
`origin · 3 to push`. When the branch on the remote was deleted, the row says that the upstream **is gone**. Then
comes the last commit and how long ago it was. A branch an agent works on carries an **Agent** label.

**Filter branches** narrows the rows. The switch next to the title, **Branches** | **Tags**, shows the tags instead:
newest first, the commit each one points at, and **latest** on the newest. A signed tag has a shield next to its
name; see [Sign your commits and tags](../signed-commits/). Above the tags a band names the latest release and how
many commits your branch has since then.

![The Branches view: the groups Current, In progress and Merged, and the dossier of the chosen branch](../../assets/screenshots/branches.png)

### The chosen branch

Click a row and its dossier opens on the right: the name, a line such as *Checked out · 2 commits not on
origin/main yet*, and what you can do with it now. That first button depends on the group:

- the **current** branch: **Push 2 to origin** and **Review before pushing**, or **Publish** when it has no
  upstream yet;
- a branch **in progress**: **Merge into main…**, **Compare with main**, and **Check out** when it only exists on a
  remote;
- a **merged** branch: **Delete here and on origin…** (the button names the places), and **Compare with main**.
  Everything in it is in your branch, so no work is lost; others who use the remote no longer see it there.

Below that:

- **Where it lives**: one line for this computer and one per remote, each with its state (*checked out*, *not here*,
  *3 commits behind*, *the same commit*) and, where it helps, a quick action: **Switch**, **Check out**, **Push** or
  **Push here too**.
- **Not in main yet** (or **In main**, or **Checked out**): how it relates to your current branch.
- **Its last commits**.

The **⋯** button holds the full menu for the branch; a right-click on a row opens the same menu. For a tag the
dossier says whether it is annotated and when it was made, and offers **Details…** (its message, who made it and,
for a signed tag, the signature), **Browse files** and **Compare with main**. Below: how many commits your branch
has **Since this tag**, and the commits **Up to this tag**.

### Create, switch, rename, delete

- **New branch…**, at the top of Branches, creates a branch from where you are now. **New branch from here…** in a
  row's menu starts from that branch or tag. Give it a name; the checkbox **Switch to the new branch** is on
  by default.
- **New tag…**, at the top of Tags, creates a tag on the commit you are on; **Create tag here…** in a local
  branch's menu tags the tip of that branch. Both open the same dialog as in History: name, an optional
  message and, with a signing key, a tick to sign it.
- A tag's menu has **Push to** and **Delete on** for each remote, and **Delete here…**. A push never replaces a
  different tag with the same name. **Delete on** first asks the remote where the tag is, warns when that differs
  from yours, and only deletes if it is still there. **Delete here…** keeps the copies on the remotes, so the next
  fetch can bring the tag back: delete it on the remote first. **Undo** restores a tag deleted here, not one
  deleted on a remote.
- **Switch** in a local branch's menu, or a click in the top bar list, moves you to it. On a remote branch,
  **Check out** creates a local branch that tracks it and switches to it.
- **Rename…** renames a local branch.
- **Delete…** removes a local branch (not the one you are on). The dialog says what happens to the remote
  branch: it stays. If the branch has commits that are neither in your current branch nor on its upstream, a
  second dialog warns that they can only be recovered through the reflog, and offers **Delete anyway**. See
  [Lost & found](../lost-and-found/).

### Clean up old branches

After a few months a repository has fifty local branches, most of them finished. Press **Clean up…** at the top of
Branches. The dialog lists the local branches that can go, the oldest first:

- **merged**: every commit of the branch is already in your current branch;
- **already in main (same change)**: the commits of the branch are not in your current branch by hash, but each one has an equal
  twin there. This is what a rebase, a cherry-pick or a rebase-merge on the forge leaves behind: same changes, new hashes. Git
  compares the content of the changes (`git cherry`, the *patch id*). The line says the name of your current branch instead
  of `main`. A branch with a merge commit in it is never marked this way, because that comparison skips merges;
- **its remote branch is gone**: you fetched with pruning, and the branch on the server was deleted, often after a
  pull request.

Each line shows the last commit. What is safe to delete is ticked: nothing is lost when the branch goes. A branch
whose remote is gone but that has commits **only on this branch** is not ticked, and says how many commits those are.
You can still tick it. The commits then stay in the reflog, and **Undo** brings the branch back.

A branch that was **squash-merged** on the forge is not recognised as the same change: a squash combines the commits into
one, so no commit matches. When a branch has no exact match but the files it changed were also changed in your current branch, the line says
*No exact match; same files changed in main. A squash-merge looks like this: check the pull request.* That is a hint only. The branch
is not ticked, and the pull request is the source of truth. The same-change label only appears in this dialog; the branch list
groups a branch by its commits alone.

Every deleted branch gets its own entry in Undo. The branch you are on is never offered, and neither is a branch that
is checked out in a worktree (git cannot delete those): the dialog says how many it left out. Only local branches are
deleted; nothing happens to the remote.

### Merge

Choose **Merge into main…** (with your current branch's name) in the dossier of a branch in progress, or in a
branch's or tag's menu. The dialog says
that the commits of the other branch are added to yours, and that a conflict stops the merge so you can
resolve it in Changes (see [Merge conflicts](../merge-conflicts/)).

Before you press **Merge**, the dialog tells you what will happen, so you do not find out halfway:

- **This merges cleanly**: both sides changed things, but not the same lines.
- **This merge will conflict in 3 files**, with the list of files.
- **Nothing to merge**: your branch already contains everything from the other one.
- **Behind**: your branch can simply move forward.

The prediction is made with `git merge-tree`, which does not touch your working tree or any branch. It only
writes the result as a loose object that git cleans up later. If the prediction fails, the dialog still works,
just without the line.

**Squash into one commit (--squash)** puts everything the other branch changed into one ordinary commit on
yours. The dialog proposes a message (the commit's own message, or a list of the subjects) that you can edit,
and **Squash and commit** does it in one step. It is all or nothing: if it would conflict, if there is nothing
to merge, or if a commit hook refuses, your repository stays as it was. It is not possible while something is
staged, because that would end up in the same commit. Git does not see the other branch as merged afterwards,
so deleting it asks for confirmation. **Undo** takes the commit back.

Without squash there is one more option: **Always create a merge commit (--no-ff)**. Without it, git just moves your branch forward
(a [fast-forward](../glossary/#fast-forward)) when it can, unless `merge.ff` in your git config says
otherwise. With it you always get a merge commit, which keeps a visible trace that a branch existed.

**Where both changed the same lines** normally says *Stop, so I can resolve it*. You can instead keep the lines
of one side: your branch (`-X ours`) or the branch you merge (`-X theirs`). The other lines are dropped without
being shown, so use it only when you know that side is right, for example for a generated file. Changes that do
not touch the same lines are merged from both sides as always. A file that one side deleted or renamed can
still stop the merge.

**Merge into…** and **Rebase … onto this…** are disabled on the branch you are on, in a repository without
commits, and while another operation is running. The rebase dialog warns that your commits get new hashes, and
that if they are already on the remote you will need a [force push](#force-push) afterwards.

### Hand over files or history without a remote

**Export as archive…** on a commit (in History) or on a branch or tag (in Branches) saves the files of that commit as a
`.zip`, `.tar` or `.tar.gz`, depending on the name you give it (`git archive`). There is no history in it, and files
that `.gitattributes` marks `export-ignore` are left out.

**Save as bundle…** on a branch or tag saves its history in one `.bundle` file (`git bundle`). **Save repository as
bundle…** in the command palette takes every local branch and tag. The other person gets it with **Clone**, giving the
path of the file as the address. Uncommitted work, stashes and settings are not in it.

### Start a branch without history

For something that has nothing to do with your code, such as a branch that only holds a website, open the command
palette and choose **New orphan branch…** (`git switch --orphan`). The tracked files leave the folder; they stay on
the branch you came from. Tick **Keep the current files** to start the new history with them, staged
(`git checkout --orphan`). The branch appears in the lists after its first commit, and until then you can simply
switch back.

### Release a version

When you are on a branch and want to ship a version, switch to **Tags** at the top of **Branches** and press
**Release…**, next to **New tag…** or in the band with the latest release. The
dialog shows:

- the **next version**: patch, minor or major, counted from the highest version tag (`v1.2.3` or `1.2.3`) that
  is in your branch. The minor version is suggested, and you can type any tag name instead,
- the **release notes**: what changed since the previous version, one line per change, the way the release
  workflow of a project can build them,
- **warnings**: CI failed or is still running on this commit (when the forge is one the app knows), the commit
  is not on the remote yet, nothing changed since the last version, or you have uncommitted changes that are
  not part of the release,
- a tick to **sign** the tag, when you have a signing key.

**Create tag and push** makes an annotated (or signed) tag on the commit you are on and pushes it. A push is
never forced: if the remote already has that tag, you get *push rejected* and no tag is left behind. A pushed
tag cannot be undone from the app.

What a tag does next is up to the repository, for example a workflow that builds the release. The app
watches the CI status of that commit for up to half an hour, in a bar at the top of Branches, and tells you
when it passed or failed. It does not wait for a forge it cannot ask.

If some commits in the release carry a **Why this commit** note from an agent (see [History](../history/)), the
dialog offers **Add the questions agents worked on to the release notes**. It is off by default, because a question can be
sensitive. Switch it on and the preview shows each item with its question underneath (`Why: …`, the request only, not the
agent's approach, at most three per item and 200 characters each). Creating the tag then first pushes the notes
(`refs/notes/agents`) to the remote, without forcing; the release workflow fetches them and puts the same lines in the
release notes on the forge. The choice is remembered for this repository, and the dialog says so again next time. If the
remote already has notes this repository lacks, the release still goes ahead, without the notes, and the bar tells you.
To keep the questions out later, untick it: the notes already pushed stay on the remote, and the workflow keeps using them
until you delete `refs/notes/agents` there.

The bar also follows the **release page** on the forge: once the workflow has created the release for your tag, the bar
says so, with the number of files attached, and **Open release page** opens it in your browser. The app asks again
until the number of files stops changing (the workflow uploads them one by one) and then stops asking. The app never
creates a release on the forge itself; for a repository without such a workflow there is simply nothing to find, and
the app asks less often after CI has finished.

## Syncing

The top bar has three buttons. They work on all remotes (fetch) or on your branch's upstream (pull, push).

- **Fetch** downloads new commits from every remote and removes remote branches that were deleted there
  (`--prune`). It changes none of your own branches or files.
- **Pull** brings your branch up to date with its upstream. The number next to it is how many commits are
  waiting. It is disabled when you are on a detached HEAD, when there are no commits yet, or when the branch
  has no upstream.
- **Push** sends your commits to the upstream. When there is something to push, the button has a second part
  with the number of commits; see [What goes out](#what-goes-out).

Shortcuts: `Ctrl+Shift+F` fetch, `Ctrl+Shift+L` pull, `Ctrl+Shift+P` push. While one runs, the box to the right of
the buttons says what git does and how far it is ("Writing objects · step 3 of 4 · 62 %"), with four short bars
below: one per step of git (counting, compressing, sending or receiving, resolving), and **×** to cancel.
Afterwards it says for a few seconds what came of it and how long it took, such as "Pushed 4 commits to
origin/main · 3 s", "Up to date", "Updated" or "Merged". When it fails it says "Push failed"; the reason is in the
bar below.

After a push, the same box follows the CI of your commit on the forge, with one bar per workflow; see
[Runs, issues and pull requests](../repository-tab/#following-a-push).

### What goes out

Before a push you want to know what you are about to send. Click the number on **Push** and a panel opens: *3
commits go to origin/main*, the files and lines, the commits themselves, and the checks below as small labels.
**Push 3 commits** pushes them all; **Review before pushing…** opens the **Outgoing** page.

The Outgoing page has three parts:

- **Where it lands**: the folders that change, the most changed first, each with a bar of added and removed lines.
  Click a folder for its files; click a file to see its changes in [Compare](../compare/). **Open in Compare** at
  the top shows every changed file side by side.
- The commits that go out, per day, with **In short** above them: **Tell me what's in it** lets Claude sum them up
  in a few sentences that point to their commits. You see exactly what is sent before it goes. Double-click a commit
  to show it in History. At the bottom, the upstream: *already there*.
- **Before you push**: whether it is a fast-forward or the remote has commits you don't have, possible secrets,
  binary files, hotspots you touch, work of others or agents that goes along, and whether the commits are signed.
  A secret that one commit adds and a later one removes is reported too, with that commit: it is still pushed with
  the history. Only the newest 200 commits are checked one by one; with more, the check says so.

**Push part of it** sends the older commits now and keeps the rest here. Pick where to stop, in the list or by
clicking a commit; the card shows the `git push` it will run. Pushing is disabled while the remote has commits you
don't have: pull first.

### Publishing a new branch

A branch with no upstream shows **Publish** instead of **Push**. It pushes the branch to `origin`, or to the
only remote if you have just one, and sets that as the branch's upstream. With several remotes and none called
`origin`, the app can't choose and tells you there is no remote to use.

### Force push

After a rebase or an amend of commits that were already pushed, a normal push is rejected: the remote still has
the old commits. **Force push…** replaces them. You find it on the **Outgoing** page when the upstream has commits
you don't have, in the error bar after a rejected push, and in the command palette.

The app first fetches the remote and shows every commit that would disappear from the upstream. **Rewritten in your
branch** means your branch has a commit with the same change. **Not in your branch** means that work would be gone:
a colleague's commit, or one you changed while resolving a conflict. In that case, and for the default branch of
the remote, you have to tick a box before the button works.

The push only happens if the remote branch is still on the commit the dialog showed. If somebody pushed in the
meantime, or your own branch moved, nothing is pushed and you look again.

There is no force push when a normal push of the branch would go somewhere else than its upstream, for example
with a separate `pushRemote`, or when the upstream has another name than your branch.

### When pull needs a decision

If you have commits the remote doesn't have, and the remote has commits you don't have, the branches have
*diverged*. Git must combine them, and there are two ways. If your git config has no `pull.rebase` of your own,
the app asks: **Your branch and the remote have diverged**.

- **Merge**: a merge commit combines both; your own commits stay as they are.
- **Rebase**: your own commits go on top of the remote's; a straight history, but with new hashes.

**Remember my choice for this repository (pull.rebase)** saves the choice in this repository's config, so the
app does not ask again. **Cancel** changes nothing. When you are only behind, with nothing of your own, there
is no question: the branch is moved forward.

### Fetch automatically

The app fetches in the background so that the count on **Pull** stays right without you pressing **Fetch**. In
**Settings**, **Sync and snapshots**, under **Sync**, **Fetch automatically** is set to **Every 10 minutes** by default. The choices
are **Off**, or every 5, 10, 15 or 30 minutes. The first fetch comes about 15 seconds after you open a
repository. Your branches and files do not change. The choice is stored per machine, not per repository.

A background fetch never asks for anything. If the remote wants a password, the fetch fails and the status bar
says **Automatic fetch failed**; a manual **Fetch** does ask. The status bar also shows when it last
succeeded, as "Fetched at 14:05". It skips a round when something else is running in the repository.

Each remote is fetched on its own. When the server of one remote does not answer, because it is switched off
or the network is down, that is not a failure: the other remotes are still fetched, and the status bar says
so calmly, as "Fetched at 21:30 · origin offline". The next round tries again, and the note goes away once
the server answers. A manual **Fetch** while a server is off says which host did not answer.

## Stashes

A stash is a shelf for uncommitted work. Say you are halfway through a change and need to look at another
branch. You don't want to commit half a thought, and you don't want to lose it either.

Open **Parked work** (the app's name for the stash list) from the **Look up** menu or with `Ctrl+4`.

![The Parked work view with a list of stashes and the files and diff of the selected one](../../assets/screenshots/stashes.png)

1. Click **Stash changes** (enabled when you have changes). Give it a message; the default is "Work on" and
   your branch name. **Include untracked files** is on when you have new files git doesn't know yet. Click
   **Stash**. Your working tree is clean again.
2. The stash appears in the list with its branch and time, "with untracked files" if it holds them. Select it
   to see its files and diffs.
3. When you are ready: **Pop** puts the changes back and removes the stash. **Apply** puts them back and keeps
   the stash. **Drop** removes it after a confirmation.

Apply and pop try to restore what you had staged too. If that is not possible, the changes come back unstaged.
If the changes conflict with what is in your working tree now, the app takes you to Changes to resolve them,
and the stash is kept until you drop it.

**Drop** says it can't be undone, but `Ctrl+Shift+Z` does bring a dropped stash back.

### Turn a stash into a branch

If a stash no longer applies because the branch moved on, right-click it and choose **Create branch…**. The app makes
a branch on the commit the stash was made on, puts the changes there and removes the stash (`git stash branch`). This
needs a working tree without changes in tracked files.

### Stash only some files

You don't have to park everything. In Changes, right-click a file and choose **Stash file…**, or a folder in
the tree view and **Stash folder…**. For any other set, stage those files first, then right-click in **In the
commit** and choose **Stash these files…**.

A chosen file goes into the stash as a whole: its staged and unstaged changes, and the file itself when git
did not know it yet. All other changes stay where they are. Popping the stash brings the files back as they
were, staged parts included. Stashing is not possible while there are unresolved conflicts, and not for a
submodule.

### Stash only some lines

To park one part of a file, use **Stash hunk…** on that block in the diff, or click line numbers and choose
**Stash…**. Only those changes leave the file; your staged changes and everything else stay. This works for
unstaged changes in a file git already tracks, not for a new file. If the lines build on changes you already
staged, the app says so and stashes nothing.

Git will only put such a stash back when the file has no other uncommitted changes. So commit what is left first.

### Stash and retry

Git refuses to switch branches, merge, rebase, pull, cherry-pick or revert when it would overwrite changes you
have not committed. The app recognises that case, and next to the error message it offers **Stash and retry**.

It does three things in a row:

1. Stashes all your local changes, including untracked files, under the message "Stashed before" followed by
   what you tried, for instance "Stashed before switching to feature".
2. Tries the action again.
3. Pops the stash, so your changes are back on the new branch.

If the second step stops on conflicts, your changes stay in the stash. A message at the bottom right reminds you,
with a **Pop** button (disabled while the merge or rebase is still going) and **Leave it**, which keeps the
stash in the list. If the action fails anyway, your changes are put back straight away and the original error
stays.

## Under the hood

- Switch: `git switch --no-guess <branch>`. Check out a remote branch: `git switch --create <name> --track
  <remote branch>`. New branch: `git branch <name>`, or `git switch --create <name> --no-track` when you
  switch to it. Rename: `git branch --move`. Delete: checked by the app first, then `git branch --delete
  --force`.
- Tags: `git push` of `refs/tags/<name>`; delete on a remote with `git ls-remote` and then `git push
  --force-with-lease=refs/tags/<name>:<what it found> <remote> :refs/tags/<name>`; delete here: `git tag --delete`.
- Merge: `git merge --no-edit`, with `--no-ff` if ticked and `-X ours` or `-X theirs` if chosen. Squash: `git merge --squash --ff`, then `git commit`;
  `git reset --merge HEAD` if that fails.
- Fetch: `git fetch --all --prune`. Pull fetches the upstream's remote, then does `git merge --ff-only`, or
  merge, or rebase, depending on the situation. Push: `git push --porcelain`; a new branch gets
  `--set-upstream`. Force push: `git push --porcelain --force-with-lease=<remote ref>:<the commit you saw>
  <remote> <your commit>:<remote ref>`.
- Stash: `git stash push` (with `--include-untracked` and `--message`), `git stash apply --index` or `pop
  --index`, and `git stash drop`.

## When it goes wrong

- **Push rejected.** Someone pushed to the branch first. Pull, resolve anything that comes up, and push again. If
  you rewrote pushed commits yourself, use [force push](#force-push).
- **A pull ends in conflicts.** The app takes you to Changes. See [Merge conflicts](../merge-conflicts/). `Ctrl+Shift+Z`
  undoes the pull as long as you haven't gone further.
- **Asked for a password, or "authentication failed".** See [Logins and privacy](../logins-and-privacy/).
- **Switching fails and there is no Stash and retry button.** Then something else is wrong. The message from
  git is under **Show the details** in the error at the bottom right.
- **Stash and retry only helps for git's English messages.** The app recognises the refusal by its text, so a
  git that speaks another language gives a plain error instead.

## Related

- [Git flow](../git-flow/)
- [Read your history](../history/)
- [Merge conflicts](../merge-conflicts/)
- [Lost & found](../lost-and-found/)
- [Logins and privacy](../logins-and-privacy/)
- [Compare](../compare/)
