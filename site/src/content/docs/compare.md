---
title: Compare two branches, tags or commits
description: See what one branch has that another doesn't, and which files differ, the way a pull request shows it.
---

## The problem

Before you merge, you want to know what you're about to get. Which commits are new? Which files
change? Is the other branch ahead of mine, behind, or both?

## What you see

Pick two refs, which can be branches, tags or commits. Compare shows:

- **Commits only one side has.** Two lists: what is in A but not in B, and what is in B but not in
  A. If one list is empty, one side simply contains the other.
- **Files that changed**, with their diffs. By default this is measured from the **merge base**
  (see below), like the *Files changed* tab of a pull request, so you see only what the branch
  itself did. You can also compare the two ends directly.

### The merge base

Two branches that split from each other have a last commit in common: their **merge base**. Changes
made on main after the split are not part of what your branch did, so a good comparison starts at
the merge base and leaves them out. Comparing the two tips directly would show main's later changes
as if you had undone them.

## How to use it

- In **History**, Ctrl+click two commits.
- Or right-click a branch or tag and choose **Compare with…**, then pick the other side.

## Under the hood

The two commit lists are `git log A..B` and `git log B..A`. The pull-request style file list is
`git diff A...B` (three dots: from the merge base), and the direct comparison is `git diff A B`.

## Related

[The agent cockpit](/agent-cockpit/) uses the same idea to warn you which files two agents would
both change, before either has merged.
