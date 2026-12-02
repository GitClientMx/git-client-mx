---
title: Test the next branch ahead (the merge train)
description: Let the merge queue test the second branch on top of the first while the first one still tests, so it is ready the moment the first one lands.
---

## The problem

The [merge queue](../merge-queue/) tests one branch at a time, on top of your branch. When you merge the
first, your branch moves, and the second has to be tested on that new state. With a test command of five
minutes and a few agents that are done at about the same time, you mostly wait.

## The idea

Guess that the first branch will pass, and do not wait for it. The queue tests the second branch **on top of
the trial merge of the first**: your branch plus the first branch plus the second. Both rounds run side by
side.

- If the first one passes and you merge it, your branch is exactly what the second was tested on. The second
  is **ready at once**, without another round.
- If the first one fails, or changes, the guess was wrong. The second is **tested again** on your branch
  alone.

What lands is still exactly what was tested, and always in the order of the queue. This is often called a
*merge train*.

It pays off when your branches usually pass and your machine can run two test rounds at once. If branches
often fail, the extra rounds are thrown away.

## Before you switch it on

Two test rounds run **at the same time**. Check two things:

- **The test command can run twice side by side.** Each round has its own temporary checkout, so files in
  the checkout are safe. Anything outside it is shared: a fixed port, a database, a container with a fixed
  name, a lock file in your home folder. A command that uses one of those can fail for no reason, or break
  the other round.
- **There is room for it.** Two rounds need about twice the processors and memory. A test suite that already
  fills your computer gets slower, or runs out of memory, which shows up as a failing test. If a round fails
  only when two run together, look at memory first.

## How to use it

1. In the **Worktrees** view, open **Checks** and choose **Test ahead**.
2. Read the question and press **Test ahead**. The menu now says **2 at a time**, and the heading of the
   queue says *testing 2 branches at a time*.
3. Add branches to the queue as usual.

The second round starts as soon as the trial merge of the first one exists, so you may see it wait for a
moment. A third branch waits until there is room.

To switch it off, choose **Test ahead** again. The choice is per repository, stored in the app, and off by
default. It exists in the desktop app only. Rounds that are already running are left alone.

## Reading the cards

| On the card of the second branch | What it means |
|---|---|
| **Testing…** | It tests on top of the branch before it |
| **Ready after agent/…** | It passed on top of that branch. **Merge into main** stays off until that branch has landed |
| **Ready to merge** | The branch before it has landed. Nothing was tested again, because this is what was tested |
| **Tests failed**, with *Tested on top of agent/…* in the sentence | The failure may belong to the branch before it. There is nothing to send to the agent about the tests until that branch has landed |
| **Conflicts on top of agent/…** | The trial merge on top of that branch conflicts. There is nothing to send to the agent until that branch has landed |

A failure on top of another branch is **provisional**. If the first branch lands, the failure turns out to
be the second one's own: it becomes final, and [Auto-send](../merge-queue/#sending-automatically) sends it if
you have that on. If the first branch fails, the second starts over on your branch, and the old failure is
gone.

## What makes the second branch start over

It is tested again, from scratch, when the branch it was built on:

- fails or gets a conflict,
- gets a new commit,
- is retried, removed from the queue or rejected.

This also applies when the second one was already ready. It then shows a higher round number on its card.
Moving your own branch in another way (a commit, a pull) starts the queue over as it always does.

## Under the hood

The trial merge of the second branch has the trial merge of the first as its parent. Merging the first
fast-forwards your branch to its tested commit, and from then on the second one's tested commit is a plain
fast-forward too. The app refuses to merge a branch while one before it has not landed, so nothing gets into
your branch out of order. Each round has its own temporary checkout, also with **Run in WSL**.

If your test command sends the tests to another machine, that script has to be ready for two runs as well,
and stopping a round has to stop what runs over there. The app can only stop what it started on your computer.

## When it goes wrong

- **The second branch stays on Waiting.** Check that **Checks** says **2 at a time**. It also waits while the
  first branch has no trial merge yet, and it does not build on a branch that failed or has a conflict.
- **A round fails only when two run together.** The two rounds share something, or there is not enough
  memory. Fix the command, or switch **Test ahead** off.
- **A card says it conflicts on top of another branch.** A branch that is tested on top of another can
  conflict with **that** branch, so merging main into it does not help. Land the first one and the conflict
  becomes final; remove it and the second is checked again. In version 0.43.0 this card still names main.
- **Merge into main is grey.** Merge the branch the card names first.

## Related

[The merge queue](../merge-queue/) explains the cards and the checks. [Run your tests in WSL](../tests-in-wsl/)
speeds up each round on Windows.
