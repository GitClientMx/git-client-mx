---
title: Learn from what agents get wrong
description: Turn what agents got wrong into rules for CLAUDE.md, let a routine propose a fix in the background, and hand a stuck agent's work to a new one.
---

## The problem

You correct the same mistake in every agent branch: tests that are skipped instead of fixed, a lockfile that changes for no
reason, a file nobody asked it to touch. You know it, but nowhere does it say so, so the next agent makes the same
mistake. And when an agent gets stuck, starting a new one means explaining everything again.

## The idea

The app is the one place that sees the whole loop: the task you gave, what the agent did, what the tests said and
what you thought of it. It keeps a small record of that on your computer and **offers** it back:
as rules you can add to `CLAUDE.md` and as a note for the next agent. It never changes
anything by itself. Rules come as a diff you apply yourself; a routine only proposes a branch; a handover is a text you edit.

All of this lives on the **Worktrees** view (`Ctrl+5`), on the board next to the list, and is kept in the app's settings on
your computer, per repository. None of it is stored in the repository or pushed.

## Reject, and write down why

On a card in the [merge queue](../merge-queue/) there are two buttons next to **Send to agent**:

- **Note…** is for a repair round. It writes down what the agent did wrong this time. It shows when the card has
  feedback to send, or when the branch failed or conflicts.
- **Reject…** takes the branch out of the queue and notes why (the reason may be empty). The branch and its worktree
  stay, so nothing is lost; the agent is simply not going to land.

Both open a free text box, with **Make a rule from this** under it. Tick it and the app opens the rule window right after.
Each note also remembers which files the branch changed and which [smells](../merge-queue/#agent-smells) the queue found.
You can keep at most 300 notes per repository.

Other things become a note by themselves:

- comments on lines that you send to the agent with **Send to agent** (see [Review an agent's work](../review-agent-work/)),
  as **Comment**, with your text and the files they are on;
- files you note in the merge dossier with **Note N outside files as a rejection**, as **Outside the request**;
- a branch whose tests fail for the second time in the merge queue, as **Tests failed twice**, with the end of the test
  output. A round in which no tests ran (exit code 75, for example a test server that is off) does not count.

## The Rules board

Open **Rules** on the Worktrees page. On the left, **In CLAUDE.md** lists the rules under *Rules from rejected agent work*,
with the date for those you added through the app. On the right, **Notes without a rule** shows each note with what happened,
the branch, the date and the text. A note disappears from the board once you made a rule from it. **Forget** removes a note
that is not worth keeping. A branch that merged with smells and no words from you is not listed here: there is nothing to
learn a rule from, though agents still hear about it.

## Make a rule

To write a rule of your own, press **Add a rule…** at the top of the board. You do not need a note for that.

A rule from a note works the same way. One note is enough. Press **Make a rule…** on a note, on a card in the merge queue whose tests failed twice (under ⋯), or
tick the box when you reject or correct. The window shows the note and one field for the rule.

- Write the rule yourself: one sentence, as agents will read it, at most 300 characters.
- Or press **Phrase with Claude**. Claude gets the note (or what you typed), your `CLAUDE.md` and `.claude/rules`, without
  secrets (you can read them first, see [Show what is sent](../what-claude-sees/#show-what-is-sent)). It answers with one rule,
  or says there is no general rule in it. It needs an API key in Settings; writing the rule yourself does not.

Then choose:

- **Add and commit** puts the rule in `CLAUDE.md`, under *Rules from rejected agent work*, and commits only that file on the
  branch you are on. If other files are already staged, they would go into the same commit, so the app then only adds the rule
  and you commit in [Changes](../changes-and-commits/) yourself.
- **Add to CLAUDE.md** only adds it; read it in Changes and commit when you are happy.

Adding works like applying a patch: the app makes a restore point first, and **Undo** takes it back. The app never writes
to `CLAUDE.md` by itself, and never to the `.claude/` folder. To change or remove a rule, edit `CLAUDE.md`.

## Routines: an agent that only proposes

A **routine** is a ready-made task for a background agent that only **proposes** (with one exception, [publishing](#publish-to-github-and-codeberg)). The list **Routines** is above the worktrees. It
starts with five routines, **Fix newly failing tests**, **Prepare a release**, **Publish to GitHub and Codeberg**, **Prune old releases** (a dry run of `build/release/prune.sh` on the Forgejo-compatible remotes: it reports which releases would go and the command to run, and never deletes anything itself) and **Check and optimise the repository** (it reads the object counts, `git fsck` and the checks of Repository health, runs the same safe maintenance as **Optimise**, and proposes a fix such as missing `.gitattributes` lines as a commit; it is the only one that starts with a rhythm, every day at 10:00), and a line such as *0 of 3 open routine branches; nothing is merged without you*.

- **Run now** makes a worktree `routine-<id>-<time>`, starts Claude Code in it with the task, and tells it to stay within the
  [boundaries](../agent-cockpit/#boundaries-places-agents-should-not-touch-alone) and only propose. When the agent reports done, its branch
  appears in the merge queue like any other. Nothing lands without you.
  The publish routine is told what it may push instead.
- Each routine is a card with its schedule as a label (*every day at 07:00*, *after every merge*, *only when you run it*), the time of its
  last run (*today 18:58*, *22 Nov*) and where it stands, with a dot: *Idle*, *Running*, *Proposal waiting* with its branch (the
  first button then reads **Review in the queue** instead of **Run now**) or *Paused* with the reason.
- On the right, the switch **Active** says whether the routine may start on its schedule: switch it off to pause it, on to
  resume it. Next to it, **Run now**, **Edit** (the pencil: the title and the task) and the bin form one group.
- **The bin** removes a routine, after a question; it turns red when you point at it. That works for the built-in routines too: *You can add it back later*, with
  **Add it back** at the bottom of the list. The bin is off while the routine's branch is still open: merge or reject the branch first.
- **A newer standard text.** The task of a built-in routine is saved with your repository, so a newer version of the app does not
  replace it by itself. When the app's standard text has changed since, the card says *The app has a newer standard text for this
  routine*. **Review the new text** opens it in the routine dialog, where you can add your own lines before you save it; **Keep mine**
  leaves your task as it is. Either way the card stops asking until the app's text changes again.
- **Open branches at most** (with **−** and **+**) limits how many unfinished routine branches there can be (3 by default). A routine that still has an open
  branch does not start: the list says *Cannot run now* and why. A branch is open until it is merged or rejected.
- **Three rejections in a row pause the routine**, with the reason and a notification, until you resume it. Resuming starts with a clean slate.

**A routine that finds nothing does not keep its slot.** When the agent reports that it is done and has made no commits (for example
because no test was failing), the run counts as *nothing found*: the list says *last run: nothing found*, the routine can start
again, and the empty branch and worktree are cleaned up so they do not pile up. The app only does this after checking that there are
no commits, no uncommitted changes and no ignored files in the worktree. If there is anything, nothing is removed and the run stays as it was.

**+ Add routine** makes your own, with a schedule: only when you press **Run now**, every day, or after every merge. A schedule only works while the app is open.

### Publish to GitHub and Codeberg

This built-in routine is the only one that pushes. It sends your local branch `main` (no other, so not `master`) and the missing tags to the remotes on
github.com and codeberg.org, with `scripts/sync-remotes.sh` when the repository has it. It never forces, pushes no other branch
and deletes nothing on a remote. Those limits are instructions to Claude Code; what it may run is still decided by its own
permission settings.

It runs only when you press **Run now**, until you give it a schedule. Choosing a schedule under **Edit** asks you to confirm
with **Publish on a schedule**; from then on it publishes whatever is on your main branch at that moment, without asking you again. When a push fails, the agent reports that it is blocked and its worktree stays,
so you can read why; remove that worktree before the next run.

Your own routines cannot push.

## Hand over to a new agent

An agent is stuck, or its context is full, and you want a new one to carry on. In the details of the agent, press **Hand over…**.
The dialog **Hand over <name>** puts a **Handover note** together from what the app has recorded. Nothing is guessed, and what is
missing is left out:

- the task (the questions the agent recorded, otherwise its first prompt),
- the commits since the base,
- the files that are not committed yet,
- the last thing the agent reported,
- the last failure from the merge queue (conflict, tests, smell or review),
- and its last five prompts.

Secrets are removed, and the note is kept within the limit of a task; if it is too long, the least important parts go first. Edit
the text as you like, then **Copy** it, or start a **new agent**: in a new worktree on the branch of the old one, or in the same worktree
when no agent is running in it. Press **Start new agent**.

**Summarize with Claude** adds a short summary at the top of the note: what is done, what still fails, and what was already tried, so the new agent does not walk the same road. Claude only reads what the app recorded (not your edits), and says only what the note shows. You see exactly what is sent first, in the window **Show what is sent**, and you can strike out parts such as the prompts; when the repository is set to ask before sending, this window always appears. The summary starts with the line "Summary by Claude (check it against the code)". Press the button again and the new summary replaces the old one. It needs an Anthropic key in Settings.

When you press **Start new agent**, the app first saves a [snapshot](../lost-and-found/) of the work that is not committed yet ("Before a handover to another agent"), so you can go back if the new agent does something you did not want. Copying the note does not make a snapshot: nothing changes then. If there is no uncommitted work, or it is the same as the last snapshot, no new snapshot is made.

## When it goes wrong

- **The Rules board is empty.** Press **Add a rule…**, or let it fill from **Note…**, **Reject…** and the other sources above. It also shows the rules already in `CLAUDE.md`.
- **Phrase with Claude finds no rule.** The note holds nothing general, such as *just merge* or a flaky test, or `CLAUDE.md` says it already. Say what the agent should do instead.
- **A routine says "Cannot run now".** It has an open branch, a limit was reached, or it is paused; the line gives the reason.
- **Hand over has an empty note.** The app has nothing recorded for the agent yet: no task, commits, changes or prompts.
- **Summarize with Claude says there is nothing to summarize.** The note is empty, or Claude gave no usable answer. Try again, or keep the note as it is.

## Related

[Review an agent's work](../review-agent-work/) is the review before you reject. [The cockpit](../agent-cockpit/) starts the agents.
