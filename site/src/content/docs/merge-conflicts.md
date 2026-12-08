---
title: Resolve a merge conflict
description: When git can't combine two changes to the same lines, the merge editor shows each conflict as a card in the result, with both sides in colour and the choices above them.
---

## The problem

You merge a branch and git stops: *both of you changed the same lines*. Git can't know whose version
is right, so it writes both into the file between `<<<<<<<` and `>>>>>>>` markers and waits for you.
Reading those markers in a text editor is error-prone, and it is easy to commit one by accident.

## The idea

A conflict is easier to judge when you see both sides next to each other, in the place where they land:

- **Current**: the version on the branch you are on (git calls it *ours*), in blue.
- **Incoming**: the version from the branch you are merging in (*theirs*), in green.
- **Base**: how the lines looked *before either of you changed them*, when git recorded it.

The merge editor shows the **result** as one editable file. Each conflict sits in it as a card with both sides, and
lines that only one side has stand out. Git's markers stay in the text underneath, but you don't have to read them. Every
label carries the real branch name, so you don't have to remember which side is which.

## How to use it

1. When a merge stops, a bar appears at the top: *Merging origin/agent/api-docs into main*, with how
   many files still have a conflict. Open **Changes**: the files are listed under **Conflicts**.
2. Pick a file. At the top you see its path, one sentence about what happened, and how many conflicts are left. Below that,
   once, which branch is *current* and which is *incoming*, with the commit or request that brought each side (see below).
3. Work through the cards. Each one says *Conflict 1 of 2 · line 9* and offers:
   - **Use main** or **Use** the other branch (*current* or *incoming* when the name is long): take one side.
   - **Both ▾**: keep both, one below the other, in either order; or **Base** to go back to the original.
   - **Edit by hand**: the card makes way for the lines with git's markers, so you can type the result yourself. Remove the
     markers when you are done; **Show as card** brings the card back while they are still there.

   The list on the left shows the conflicts in this file; click one to jump to it, or use `Alt+↓` and `Alt+↑`. Under it,
   *N resolved* counts what you already chose. The rest of the result is a real code editor with undo (`Ctrl+Z`) and search
   (`Ctrl+F`), and right-clicking a conflict offers the same choices.

   ![The merge editor: the file list with two conflicts, and for README.md a card with the version from main and the version from the agent branch inside the editable result](../../assets/screenshots/merge-editor.png)

4. When no conflicts are left, the counter says **All resolved** and **Mark resolved** turns blue. Press it: the app
   stages the file. Pressing it earlier asks first, because the markers would end up in the file.
5. When every file is resolved, the bar changes to *No conflicts left*. Press **Complete merge** to
   commit, or **Abort** to forget the whole merge and go back to how things were.

Everything about the whole file is in the **⋯** menu next to **Mark resolved**: **Keep the version from main** or from the other
side, **Delete the file** when one side deleted it, **Open in merge tool…**, **I resolved it myself** (for a file you fixed in
another editor), **Start over** (the conflict markers come back) and **Remember my resolutions** (see below).

A file without lines to merge (one side deleted it, it is binary, or too large to edit here) shows a card per choice instead,
such as **Keep the version from main** and **Delete the file**.

### See what each side wanted

A conflict shows two pieces of text, but not **why** they differ. If you have to guess what both sides were trying to do, you
resolve it wrong. So under the names of the two branches the panel shows the **intent** of each side, when the app knows it. For each side it uses the first source that
has something, and it never makes anything up:

1. **Request** and the short hash of a commit: the question and approach that an agent recorded for the commits of that side that touched
   the file (see [Why this commit](../history/#why-this-commit));
2. otherwise **Agent task**: the task that a best-of-N group gave the agent of that branch, or else the task the [prompt library](../learn-from-agents/) stored for that branch (an agent you started on its own with New agent or the task queue);
3. otherwise the short hash and the subject line of the commit;
4. otherwise nothing.

The first one is shown, and *+N more* says how many there are besides; hover for all of them (at most three per side). Two limits to know: a task only comes from
a branch the app knows: a branch you made yourself has no stored task; and the intent shows what a side *asked for*, not which lines of the file it touched, so read it as context, not as proof. In a rebase the notes belong to the original commits. For *ours* the app looks up the original of every commit the rebase has already replayed, and shows its note.

### Let Claude suggest a resolution

With an Anthropic API key in **Settings**, the top of the panel has **Suggest with Claude**. Claude proposes a
result for every conflict and explains each choice. It gets the intent of both sides too (after secrets are removed),
and is told to flag it when the two intents exclude each other.

The suggestion appears inside each card, in purple, with **Why:** and Claude's reason under it. Nothing changes in the result
until you press **Accept** on a card, or **Accept all** at the top; you can still pick **Use main** or the other side instead.
When Claude says the intents exclude each other, the card warns that they *cannot both hold* and that Claude kept one side: the
choice is yours. The app only accepts that flag when both sides had an intent and you did not strike it out of what is sent.
`Ctrl+Z` undoes an accepted suggestion, and you save the file yourself. The file is sent to Anthropic for this, so
leave it out for files you can't share.

### Hand the conflict back to the agent

When the conflict stopped in the worktree of an agent (you opened that worktree in a tab), the conflict
page under **Dossiers** has **Hand back to <agent>** next to **Abort**. It sends the agent a task: which
operation stopped, in which files, and to resolve them, run the tests, finish the operation and report done. If Claude Code runs in a terminal of the app,
the task is typed in there; otherwise it is copied and you paste it into its session. Nothing is resolved or aborted in the app, so you
can still resolve it yourself if the agent gets stuck. It is the same mechanism as **Send back** in the [merge queue](../merge-queue/).

### Remember how you resolved a conflict

In a long rebase, or in a merge you have to repeat, the same conflict can come back several times. Git can remember how you
resolved it and apply that resolution the next time. This feature is called **rerere** ("reuse recorded resolution").

In the **⋯** menu of the panel, **Remember my resolutions** switches this on. It sets `rerere.enabled`
in the configuration of this repository. It is off by default, and it only affects conflicts that come after you turn it on.

When a conflict returns that you resolved before, one line above the file says **Resolved before**: git put your earlier resolution in
the file. The editor still shows the conflict itself, so you decide what happens:

- **Use it** takes the text that git put in the file as the result and marks the file as resolved.
- **Forget it** makes git forget that resolution. The file gets its conflict markers back, and the file as it was goes to
  the trash first.

The memory is kept in `.git/rr-cache`, which all worktrees of the repository share. If rerere is off, or the conflict is new,
the panel looks as it always did. The merge queue is not affected: it builds its trial merge without touching your working tree.

## The same bar, other operations

A cherry-pick, a revert and a rebase that stop on a conflict use the same bar and the same editor. The
bar then says *Cherry-picking onto main*, or *Interactive rebase of main*, and the button says
**Continue** instead of **Complete merge**.

## Under the hood

The editor reads the three versions from the index, where git keeps them during a conflict (stages 1,
2 and 3: `git ls-files --unmerged`). **Mark resolved** puts the result in the index, which is what
`git add` does. **Complete merge** finishes the merge with a commit, and **Abort** runs `git merge
--abort` (or `--abort` of the cherry-pick, revert or rebase in those cases).

## When it goes wrong

- **You edited and now it's a mess.** Press **Start over** to get the conflict back, or **Abort** to
  cancel the merge entirely. Nothing of the merge is final until you complete it.
- **Complete merge is grayed out.** At least one file still has a conflict. The bar says how many.
- **You aborted, and want to try again with a different approach.** Aborting is safe: your branch
  is exactly where it was before the merge.

## Related

[Commit actions](../history-actions/) such as cherry-pick and revert can also end in a conflict, and
[interactive rebase](../interactive-rebase/) can stop on one.
