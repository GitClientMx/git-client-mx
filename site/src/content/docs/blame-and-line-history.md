---
title: Who changed this line, and why? (blame and line history)
description: Blame shows which commit last changed each line of a file. Line history shows every commit that ever changed a few lines you select.
---

## The problem

You read a line of code and can't tell why it's written that way. Is it a mistake, or a fix for a
problem you don't know about? The answer is almost always in the commit that wrote it.

## Blame: the last change to each line

Open it with the **Blame** button above a file's diff, or right-click a file. Every line gets a
label: the commit that last changed it, the author and the date. Click a label to read that commit in full, including its message,
which is often where the *why* is.

![The blame view of a file: next to each line the commit, the author and the date of its last change](../../assets/screenshots/blame.png)

The name is unfortunate: it isn't about blaming anyone. It answers *"where did this line come
from?"*.

Blame is often misled by changes that aren't real changes. The app has three answers:

- **Ignored revisions.** If your repository has a `.git-blame-ignore-revs` file, commits listed in
  it (a mass reformat, say) are skipped, so lines point to the commit that made them, not the one
  that reindented them.
- **Moved lines.** Turn on **Moved lines** and a line you cut from one place and pasted in another
  still points to its original author.
- **Blame before this change.** On a line blamed to a commit, choose this and the file is shown as
  it was *before* that commit. Keep going backwards to follow a line through its history.

## Line history: every change to these lines

Blame shows only the latest change. To see how a piece of code evolved, select some lines and choose
**History of these lines**. You get every commit that touched exactly those lines, newest first,
each with its diff. It follows the lines when they move, so it keeps working after a refactor.

This is the best way to answer "has this function always been like this?".

Following lines through a long history can take a while. The panel shows how long it has been going and has a
**Cancel** button. Git can't say how far along it is, so there is no progress bar and the app doesn't invent one.

![Lines 38 to 40 selected in the blame view, with their history in a panel on the right: the commit that changed the line and the one that first wrote it](../../assets/screenshots/line-history.png)

## Why this commit

When a Claude Code agent records the question it was working on while it commits, History and Blame
show it as **Why this commit**. For code written by an agent that is often more useful than the
commit message.

## Under the hood

Blame is `git blame` with `--ignore-revs-file` and `-M`/`-C` for moved lines. **History of these
lines** is `git log -L <start>,<end>:<file>`.

## When it goes wrong

- **Every line points to one big commit.** Probably a reformat or an initial import. Add it to
  `.git-blame-ignore-revs`, or turn on **Moved lines**.
- **A line has no commit yet.** It is a change you haven't committed, so there is nothing to blame.

## Related

[Bisect](../bisect/) finds the commit that introduced a *behaviour*, when you can't point to a line.
