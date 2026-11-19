---
title: Find the commit that broke something (bisect)
description: Bisect finds the exact commit that introduced a problem, by asking you a handful of yes/no questions instead of reading hundreds of commits.
---

## The problem

It worked last week. Since then, 400 commits have landed and now something is broken. You could
read them one by one, but that takes an afternoon, and the commit that did it is often not the one
that looks suspicious.

## The idea

**Bisect** is the "guess a number between 1 and 1000" game, played on your history. You tell the
app one commit where the problem is **not** there (*good*) and one where it **is** (*bad*). The app
jumps to the commit in the middle and asks: *does it happen here?*

- If yes, the culprit is in the older half. The newer half drops out.
- If no, the culprit is in the newer half. The older half drops out.

Every answer cuts the remaining commits in half, so you need far fewer steps than you would think:

| Commits between good and bad | Questions you answer |
|---|---|
| 10 | about 4 |
| 100 | about 7 |
| 1,000 | about 10 |
| 1,000,000 | about 20 |

At the end, the app shows **the first bad commit**: the one where it started going wrong.

## How to use it

1. Open **History** (`Ctrl+2`).
2. Right-click a commit where you see the problem and choose **Mark as bad (start bisect)…**
   Or right-click a commit where everything still worked and choose **Mark as good (start
   bisect)…**
3. In the dialog, give the other side as a branch, tag or hash. You can leave it empty and mark the
   other commit in History later.
4. A bar appears at the top. The app has checked out a commit in the middle. Try your problem, then
   press one of:
   - **Good**: the problem is not there in this commit.
   - **Bad**: this commit has the problem.
   - **Skip**: this commit can't be tested, for example because it doesn't build. Bisect picks a
     neighbour instead.
5. Repeat until the bar names the first bad commit, then press **Show commit** to open it in
   History.
6. Press **Stop bisect** when you're done. This takes you back to where you were before.

### Let the app do the testing

If you have a command that fails when the problem is present (a test, a build, a script), press
**Run test command**. The app runs it on every step and answers *good* or *bad* from the result,
until it finds the commit. Each step is listed with its exit code, duration and output, and
**Cancel run** stops it whenever you like.

A test command is the faster route when you have one. If you don't, bisect by hand still works, and
you only have to be able to tell *broken* from *fine* on each step.

## Under the hood

The app runs `git bisect start`, then `git bisect good`, `git bisect bad` and `git bisect skip` for
your answers, and `git bisect run` for **Run test command**. Nothing is stored outside git, so
a bisect you start here shows up in the terminal too, and the other way around.

## When it goes wrong

- **Bisect never ends in a single commit.** If you skipped commits next to the culprit, git can only
  tell you which few are possible. The bar lists them as buttons so you can look at each.
- **You answered wrongly at some step.** Stop the bisect and start again. A single wrong answer
  sends the search the wrong way, and you won't notice until the result looks odd.
- **You have uncommitted changes.** Bisect checks out other commits, so commit or stash first. The
  app takes a [snapshot](../lost-and-found/) of your uncommitted work before risky actions, but it is
  better not to depend on that.

## Related

[Blame](../blame-and-line-history/) tells you who last touched a line. Bisect tells you which change
*introduced a behaviour*, which isn't always a line you can point at.
