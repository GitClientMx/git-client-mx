---
title: Learn from what agents get wrong
description: Turn rejected work into rules for CLAUDE.md, keep a library of the tasks you gave agents and how they ended, let a routine propose a fix in the background, and hand a stuck agent's work to a new one.
---

## The problem

You correct the same mistake in every agent branch: tests that are skipped instead of fixed, a lockfile that changes for no
reason, a file nobody asked it to touch. You know it, but nowhere does it say so, so the next agent makes the same
mistake. Likewise you do not know which kind of task tends to go well and which keeps ending in repair rounds, and
when an agent gets stuck, starting a new one means explaining everything again.

## The idea

The app is the one place that sees the whole loop: the task you gave, what the agent did, what the tests said and
what you thought of it. It keeps a small record of that on your computer and **offers** it back:
as rules you can add to `CLAUDE.md`, as a library of tasks, and as a note for the next agent. It never changes
anything by itself. Rules come as a diff you apply yourself; a routine only proposes a branch; a handover is a text you edit.

All of this lives on the **Worktrees** view (`Ctrl+5`), on the board next to the list, and is kept in the app's settings on
your computer, per repository. None of it is stored in the repository or pushed.

## Reject, and write down why

On a card in the [merge queue](../merge-queue/) there are two buttons next to **Send to agent**:

- **Note…** is for a repair round. It writes down what the agent did wrong this time. It shows when the card has
  feedback to send, or when the branch failed or conflicts.
- **Reject…** takes the branch out of the queue and notes why (the reason may be empty). The branch and its worktree
  stay, so nothing is lost; the agent is simply not going to land.

Both open a free text box. Each note also remembers which files the branch changed and which
[smells](../merge-queue/#agent-smells) the queue found, such as skipped tests. You can keep at most 300 notes per repository.

Three other things become a note by themselves:

- comments on lines that you send to the agent with **Send to agent** (see [Review an agent's work](../review-agent-work/)),
  as **Comment**, with your text and the files they are on;
- files you note in the merge dossier with **Note N outside files as a rejection**, as **Outside the request**;
- a branch that lands while the queue saw smells you did not click away, as **Merged with signs**. That note has no text of
  yours, only the files and smells of the branch.

## From notes to rules

Open **Lessons** on the Worktrees page. At the top it says in one sentence how often you turned work back and how many
patterns are ready for a rule, with the three steps of how it works under it.

On the left, **What keeps coming back** lists the patterns: notes that share a kind of smell, or the same file.

- **Habits the queue caught** names a smell as what the agent did, such as *Skips tests to get a branch through* (with
  *sign: skipped test* under it).
- **Files that keep needing a correction** lists the files; after the first five, *N more files* shows the rest. A file
  only counts from a note in which you said something: one with your text, or one from **Outside the request**. That a
  branch changed a file says nothing by itself, so a file that is simply changed a lot does not fill this list through
  notes without words, such as *Merged with signs* or a **Reject…** without a reason.

A pattern appears from two notes; it shows dots and *one more* until it has three, and then **ready for a rule**. Click a
pattern to see only its notes on the right, and the ✕ on the filter to see all of them again.

On the right, each note is a card: what happened (**Rejected**, **Correction**, **Comment**, **Merged with signs** or
**Outside the request**), the branch, the date, your text, and the files and smells of that branch. **Forget** removes a note
that is not worth keeping.

Press **Suggest rules from N patterns…** to have Claude write rules for `CLAUDE.md`. Only patterns with at least three notes are used, and
the notes go to Anthropic without secrets (and you can read them first, see [Show what is sent](../what-claude-sees/#show-what-is-sent)). Claude
also sees your current `CLAUDE.md`, so it does not repeat what is there. What you get takes the place of the notes on the right:

- the **suggested rules**, each with *from N notes* behind it. A rule with fewer than three notes behind it is dropped;
- a **diff** against `CLAUDE.md`, made by the app, not by Claude.

Nothing changes until you choose what to do with it:

- **Add and commit** puts the rules at the end of `CLAUDE.md`, under *Rules from rejected agent work*, and commits only that
  file on the branch you are on, as *Add rules from rejected agent work to CLAUDE.md*. A question says this first. If other
  files are already staged, they would go into the same commit, so the app then only adds the rules and you commit in
  [Changes](../changes-and-commits/) yourself.
- **Add to CLAUDE.md** only adds the rules; read them in Changes and commit when you are happy.
- **Copy the diff** puts the diff on the clipboard, to apply it somewhere else.

Adding works like applying a patch: the app makes a restore point first, and **Undo** takes it back (and the commit too). If
`CLAUDE.md` changed since Claude made the proposal, the diff no longer fits and nothing is written; ask again. When Claude
finds nothing new, it says *Claude found no new rule*: what came back may already be in `CLAUDE.md` (Claude does not repeat
what is there), or the notes behind it have no words to learn from.

What it does not do: take a smell that you simply clicked away as a note, write to the `.claude/` folder, or suggest rules by
itself after a merge. You ask for them.

## Did the rule work?

When you add rules from a suggestion (**Add to CLAUDE.md** or **Add and commit**), the app writes down which rules they were,
when you added them, and which patterns the notes behind each rule had in common. Under the two columns, **Rules you added**
then shows for each rule how many notes with that pattern came in **before** you added it, and how many **since**:

- **Too early to say**: the rule has been in `CLAUDE.md` for less than 7 days. A quiet pattern may only mean that no agent got
  to it yet.
- **Has not come back**: no note with that pattern since the rule was added. A good sign, not a proof.
- **Came back**: notes with that pattern still arrived after the rule. The rule may be too vague, or agents are not reading it:
  reword it, or make it more concrete.
- **Not measurable**: the notes behind the rule had nothing in common, so there is nothing to count.

The same rules as for patterns apply: a file only counts from a note in which you said something. Only rules that came from a
suggestion are measured. A rule you wrote by hand, or added before this existed, does not show up: the app does not guess a
pattern from the text. The counts are kept on your computer with the rest of the notes, and **Forget** on a note changes them.

## Repeat finished tasks: the golden set

A rule in `CLAUDE.md`, a new model or a changed MCP tool can make agents better or worse, and you only find out by running into
it. The **Golden set** board (also on the Worktrees view) lets you check on purpose: it takes tasks that went well, lets agents do
them again, and gives you a score.

**What can go in.** A task from the [prompt library](#a-library-of-the-tasks-you-gave) that landed through the merge queue without
repair rounds, on a branch this app started, so the app knows which commit it began from. Press **Add to the set**. At that moment
the app freezes what landed (the files and the diff), so the branch can go later. The set holds at most 10 tasks.

**Run it.** After you changed `CLAUDE.md`, the model or the tools, press **Run the set…** and, if you like, write what changed. The
app asks first: it starts one Claude Code agent per task, all at once, in the terminal panel. Each works on a throw-away branch from
the commit its task started from, with the instructions and tools you have now. Nothing is merged.
The agents work side by side, but their tests do not: the app runs the tests of one repeat at a time, and not while the
[merge queue](../merge-queue/) is testing, so work you want to merge always goes first. A repeat that is done and waits for its turn
says *waiting for tests*.

**How a task is judged.** When an agent says it is done (or you press **Judge what is there now** for one that is stuck), the app
checks:

- the repository tests pass on what the agent made, run like the merge queue runs them;
- the merge queue would flag no shortcut, such as skipped tests or silenced warnings;
- the agent changed at least 50% of the files the original change touched;
- and when all of that holds, Claude lays the repeat next to the original diff and says whether it is the same change, part of it or
  something else. Only *something else* fails the task. When Claude cannot be asked (no API key, or the repository is set to always
  show what is sent), that is shown as *unknown* and the other checks decide. If anything above fails, Claude is not asked at all.

Every failed task says why. When all tasks are judged, the app removes the branches and keeps the score: how many passed, the
percentage against your **bar** (80% unless you change it), what you wrote about the change, and whether it went up or down against
the run before. That is the number to look at before and after you change an instruction.

Two things to know. The repeat is the same task, not the same answer: another way to the same result counts as *the same*, which is
why Claude gets the last word on tasks that otherwise pass. And a run is as heavy as the agents you start: it only starts when you press the button.

## A library of the tasks you gave

Some tasks work every time ("add a test that fails first, then the fix"), others end in repair rounds. Once you start agents
with **New agent…** or from the [task queue](../agent-cockpit/#queue-tasks-for-later), the app keeps the task, at most 2000 characters and
with secrets removed. The **Prompt library** on the Worktrees page shows them. At the top it says in one sentence how many
tasks there are, how they ended and whether a kind of task has enough to compare, with the three steps of how it works under
it: every task is kept, give it a kind, see what works and reuse what did.

Each task is a card with the task in two lines and a label for how it ended:

- **Landed clean**: merged from the merge queue without a repair round;
- **After N rounds**: merged after repair rounds;
- **Merged outside the queue**: merged, but not through the queue, so the rounds are not known;
- **Rejected**;
- **Open**: not finished yet.

The filters **All**, **Landed clean**, **After rounds**, **Outside the queue**, **Rejected** and **Open** show their numbers;
one with nothing in it is faded. A card also shows the branch, the date, the model the agent used (only when Claude Code reported
it) and the kind of task. **Forget**, under **⋯**, removes a task.

**Use as template** opens **New agent…** with that task filled in. Words in curly braces, such as `{place}`, are
marked in the list, and the dialog says *Fill in before you create the agent* and names them. Replace them before you start.

The library keeps 200 tasks per repository. It shows numbers and makes no claim: below five finished tasks of a kind
it says *too early*, and it never tells you which task is "best". It cannot yet rewrite a task for you.

### Kind of task: which work goes well, and with which model

Not every task is equally easy for an agent: a small refactor may land cleanly while a database migration keeps needing a
repair round. To see that in your own numbers, give a task a label. In **New agent…** **Kind of task** (optional) offers chips:
the labels you used before, then `refactor`, `test`, `ui`, `migration`, `bugfix` and `docs`, one at a time. **+ your own** opens a small
field for a label of your own, up to 30 characters, and the app keeps it in lower case. You can change the label later on each task in the library: click the purple label, or the dashed **+ kind** when it has none. The app never guesses a label for you.

On the right, **What it tells you so far** has a card **By kind of task**. Once a label has five finished tasks, it shows a green
bar and how many of them landed **without a repair round**, for example *5 of 8 finished landed clean · 11 tasks*, with the same per
model under it. Below five it shows dots up to five and *too early*, for example *2 of 5 finished · too early*, instead of a
percentage. At the bottom of that card you can change the number in **Compare from … finished tasks of a kind** (empty goes back
to five), and it says how many tasks have no kind yet.

Work you did without an agent can count too: under **A branch you made yourself**, **+ Add a branch…** asks for a local branch
and a kind, and the commit messages of that branch become the task.

When you choose a label in **New agent…** and there is enough data, a line below the chips says something like *For migration, opus landed
without a repair round in 4 of 5.* It is always shown with its numbers, it is only a hint and never an instruction, and without enough data
(or without a model that did better than the others) there is no line at all. It cannot yet propose a label itself.

## Routines: an agent that only proposes

A **routine** is a ready-made task for a background agent that only **proposes** (with one exception, [publishing](#publish-to-github-and-codeberg)). The list **Routines** is above the worktrees. It
starts with four routines, **Fix newly failing tests**, **Prepare a release**, **Publish to GitHub and Codeberg** and **Prune old releases** (a dry run of `build/release/prune.sh` on the Forgejo-compatible remotes: it reports which releases would go and the command to run, and never deletes anything itself), and a line such as *0 of 3 open routine branches; nothing is merged without you*.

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

- **There are no Lessons or Prompt library.** The prompt library only appears once the app has recorded a task; Lessons need notes, from **Note…**, **Reject…** or one of the other sources above.
- **Suggest rules is grey.** No pattern has three notes yet; the sentence at the top says so too.
- **Claude found no new rule, every time.** The patterns that are ready are probably in `CLAUDE.md` already, or most notes behind them have no text. Write why when you press **Reject…** or **Note…**: your words are what Claude learns from.
- **The model says unknown.** Claude Code did not report its model to the app. Only agents started with **Start in app** do.
- **A routine says "Cannot run now".** It has an open branch, a limit was reached, or it is paused; the line gives the reason.
- **Hand over has an empty note.** The app has nothing recorded for the agent yet: no task, commits, changes or prompts.
- **Summarize with Claude says there is nothing to summarize.** The note is empty, or Claude gave no usable answer. Try again, or keep the note as it is.

## Related

[Review an agent's work](../review-agent-work/) is the review before you reject. [The cockpit](../agent-cockpit/) starts the agents.
