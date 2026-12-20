---
title: Who changed this line, and why? (blame and line history)
description: Blame shows which commit last changed each line of a file. Line history shows every commit that ever changed a few lines you select.
---

## The problem

You read a line of code and can't tell why it's written that way. Is it a mistake, or a fix for a
problem you don't know about? The answer is almost always in the commit that wrote it.

## Blame: the last change to each line

Open it with the **Blame** button above a file's diff, by right-clicking a file, or from Browse files and Search. The
lines are grouped in blocks: lines next to each other that the same commit last changed. The first line of a block shows
the short hash and the subject of that commit (often the *why*), the second who made it and how long ago. A coloured edge
along the block shows its age, so you see at a glance which parts are new.

![The blame view of a file: per block of lines the commit, the author and how long ago, with a coloured edge and the code in colour](../../assets/screenshots/blame.png)

The name is unfortunate: it isn't about blaming anyone. It answers *"where did this line come
from?"*.

**The header** says in one line what you look at, for example *As of 8009ac2 on main · 17 lines from 3 commits by 1
author · last changed 4 days ago*. Next to it:

- **Color the lines by Age, Commit or Author.** *Age* makes newer lines darker and older ones lighter, with a legend
  *Older → Newer* in the bar; *Commit* and *Author* give each commit or each author its own colour.
- **Options**, which also says what it changed (*moved lines followed*): how to treat moved lines, and whether to skip
  listed commits (see below). **Color the code** here colours comments, strings, numbers and keywords in the lines; it is
  the same switch as **Colors** above the diff, and it is on by default.
- **Browse files** opens the files of this commit with this file open, and **File history** shows every commit of the file.

**The bar** has **Back**, the path (every folder in it opens Browse files), and **Find, or :42 for a line**: type text to
mark the lines that contain it (`Enter` goes to the next one), or a colon and a number to jump to that line.

**On the right**, with nothing selected, is **Who wrote this file**: the commits in it with how many lines each still has,
the authors as a bar, what came from an agent, the age of the lines, and lines that are not committed yet. Click a block or a
line number and the right side shows that commit instead, under the tab **Commit**: **Show commit** (in History), why the agent
made it if an agent did, where its lines are in this file, its message, and **Before this change** with **Blame it there**.
The other lines of the same commit are highlighted on the left. Shift-click a second line number to select a range.

**Which agent wrote a block.** A block whose commit was made in an agent worktree has a small sparkles icon next to the
hash; hover over it for *Written by Claude Code* and the model when it is known. With nothing selected, **Who wrote this
file** adds a line such as *Claude Code wrote 12 lines of the 40; the rest was written or changed later by a person*. With a
commit selected, an **Origin** block says the same. A line that a person rewrote later belongs to their commit, which has no
origin, so it has no icon: that is how you see what of an agent's work is still standing. Where the origin comes from is
explained in [Who wrote it: the origin of a commit](../repository-insights/#who-wrote-it-the-origin-of-a-commit).

Right-click a line for **Show commit**, **Copy hash**, **Blame before this change**, **History of these lines**, **History
of this function** and **File history**.

Blame is often misled by changes that aren't real changes. The app has three answers:

- **Ignored revisions.** If your repository has a `.git-blame-ignore-revs` file, **Options → Ignore listed commits** skips the
  commits listed in it (a mass reformat, say), so lines point to the commit that made them, not the one that reindented them.
- **Moved lines.** Under **Options**, **Within this file** or **From other files too** makes a line you cut from one place and
  pasted in another still point to its original author. **Don't follow** gives it to the commit that moved it.
- **Blame before this change.** On a line blamed to a commit, choose this and the file is shown as
  it was *before* that commit. Keep going backwards to follow a line through its history.

## Line history: every change to these lines

Blame shows only the latest change. To see how a piece of code evolved, select some lines and choose
**History of these lines** (or the tab **Line history** on the right). You get every commit that touched exactly those
lines, newest first, each with its diff. It follows the lines when they move, so it keeps working after a refactor.

This is the best way to answer "has this function always been like this?".

Following lines through a long history can take a while. The panel shows how long it has been going and how many
commits Git has found so far, and has a **Cancel** button. Git can't say how many there will be in total, so there is no
progress bar and the app doesn't invent one.

![Lines 38 to 40 selected in the blame view, with their history in a panel on the right: the commit that changed the line and the one that first wrote it](../../assets/screenshots/line-history.png)

## Why this commit

When a Claude Code agent records the question it was working on while it commits, History and Blame
show it as **Why this commit**. For code written by an agent that is often more useful than the
commit message.

## The conversation behind a commit

If Claude Code made a commit, the app can keep the part of the conversation that led to it, and show it in the Blame side panel and in the **Details** tab of a commit in History as **Conversation in which this was committed**. This is off by default. Turn it on in **Settings**, the **AI assistance** tab, **Keep the conversation that led to a commit**.

While it is on, the app reads the transcripts that Claude Code keeps for the open repository and its worktrees (`~/.claude/projects`, or under `CLAUDE_CONFIG_DIR`), every few minutes and when you look at a commit. Claude Code removes old transcripts itself, so the app copies the part it needs: your requests, what Claude wrote, and one line per tool it used. Tool output, file contents and Claude's thinking are not copied. Passwords and tokens that the app recognises are replaced by `<redacted>`; a secret written in an ordinary sentence is not.

The copies are in the `transcripts` folder next to the app's `settings.json`, never in the repository or in a git note, so nothing can push them. The app keeps at most 500 and 10 MB. **Delete this copy** removes one, **Delete all** in Settings removes all; deleted copies are not made again.

A commit is only linked when git printed its hash in the transcript at about the time the commit was made. A commit you later amend or rebase gets a new hash and has no conversation, unless Claude Code made that new commit too.

## Under the hood

Blame is `git blame` with `--ignore-revs-file` and `-M`/`-C` for moved lines. **History of these
lines** is `git log -L <start>,<end>:<file>`.

## When it goes wrong

- **Every line points to one big commit.** Probably a reformat or an initial import. Add it to
  `.git-blame-ignore-revs` and turn on **Options → Ignore listed commits**, or follow moved lines under **Options**.
- **A line has no commit yet.** It is a change you haven't committed, so there is nothing to blame.

## Related

[Bisect](../bisect/) finds the commit that introduced a *behaviour*, when you can't point to a line.
