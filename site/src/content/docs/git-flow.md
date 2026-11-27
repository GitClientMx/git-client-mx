---
title: Git flow
description: Start a feature, release or hotfix and finish it with the right merges and tag, from the branch menu or the palette. The app does the work itself from the gitflow.* settings; it does not run git flow.
---

## The problem

Your team works with git flow: features start from `develop`, a release or hotfix is merged into `main`, gets a tag, and is
merged back into `develop`. Done by hand that is a dozen commands in the right order, and one slip (a missing tag, a merge
that never went back into `develop`) shows up weeks later.

## The idea

The app reads the `gitflow.*` settings of the repository (the same keys `git flow init` writes) and does the steps itself,
with the same actions as everywhere else: create a branch, switch, merge with a merge commit, tag. It **does not run
`git flow`**, so it works without that program. Every action asks first and says which branches and which tag it touches,
and every step has its snapshot and its line in **Undo**.

The settings it reads:

| Key | Meaning |
| --- | --- |
| `gitflow.branch.master` | the production branch (`main` or `master`) |
| `gitflow.branch.develop` | the development branch |
| `gitflow.prefix.feature`, `bugfix`, `release`, `hotfix`, `support` | the prefix of such a branch, such as `feature/` |
| `gitflow.prefix.versiontag` | what comes before the tag of a release or hotfix, such as `v`; may be empty |

These are data, not programs. The app still checks every value as a branch name or prefix: no leading `-`, no `..`, and
only letters, digits and `. _ - /`. A value that does not pass is reported, and nothing is done.

## Set it up

A repository without the settings shows **Set up git flow…** in the **⋯** menu of a branch on **Branches**, and in the palette
(`Ctrl+K`) as **Git flow: set up…**. The dialog shows:

- **How work moves**, in one line with your own names: a feature goes into `develop`, a release into `main` with a tag, and a
  hotfix from `main` back into `develop`.
- **Branches**: the production branch (`main` or `master`, whichever exists) and the development branch (`develop`). Next to each
  it says whether it exists; when `develop` does not, it says that it will be created from the production branch.
- **Prefixes**: feature, bugfix, release, hotfix and support, and the version tag, with an example (*Release 1.2 is tagged
  v1.2*). **Reset to the usual** puts back `feature/`, `bugfix/` and so on, without a version tag.

All of them can be changed before anything is written. A branch name git does not accept, or a prefix without `/` at the end,
is pointed out at its field, and **Set up git flow** waits. **Show the 8 config keys** shows exactly what goes into the config of
the repository. The line at the bottom says whether a branch is created.

![The dialog Set up git flow: how work moves, the two branches, the prefixes and the version tag](../../assets/screenshots/gitflow-init.png)

Nothing is written before you press **Set up git flow**.

## Start a feature, release or hotfix

1. Open the **⋯** menu of any branch on **Branches** (or right-click it), or use the palette.
2. Choose **Start feature…**, **Start release…** or **Start hotfix…** and type the name, such as `login` or `1.2.0`.
3. The confirmation says what happens, for example *Creates release/1.2.0 from develop and switches to it.* A feature and a
   release start from `develop`, a hotfix from the production branch.

## Finish

On a git flow branch the menu has **Finish feature login…**, **Finish release 1.2.0…** or **Finish hotfix …**; the palette has
**Git flow: finish …** while you are on such a branch.

![The menu of release/1.2.0 with Start feature, Start release, Start hotfix and Finish release 1.2.0](../../assets/screenshots/gitflow-menu.png)

The confirmation lists the steps:

- **Feature or bugfix:** merges the branch into `develop` with a merge commit.
- **Release or hotfix:** merges the branch into the production branch with a merge commit, makes an annotated tag there (the
  version prefix plus the name, with the message *Release 1.2.0* or *Hotfix 1.2.0*, without opening an editor), and merges
  that tag back into `develop`.

You end on `develop`. The box **Delete … afterwards** is ticked by default; untick it to keep the branch.

![The confirmation Finish release 1.2.0 with the three steps, the note about conflicts and the box Delete release/1.2.0 afterwards](../../assets/screenshots/gitflow-finish.png)

Before it does anything, the app checks that the working folder has no changes, that no merge or rebase is running, that the
production and development branches exist, and that the tag name is free. If one of those is not true, it says so and changes
nothing.

## When a merge conflicts

Finish stops at the conflict, tells you what is already done and what is still to do, and takes you to **Changes**: the normal
conflict handling takes over (see [Merge conflicts](../merge-conflicts/)). Nothing is cleaned up halfway: no tag is made, and the
branch is not deleted.

When you have resolved the conflicts and finished the merge, run **Finish** again on the same branch. Steps that are already
done are skipped, so it carries on with the tag and the merge back into `develop`.

## Undo

Each step is an ordinary action: the merges, the switches and the deletion each have a line in **Undo** and a snapshot. A tag
you want to remove again, you delete on **Branches → Tags**.

## What it does not do

- It does not run the `git flow` program, and it does not read `.git/config` for anything but these `gitflow.*` values.
- It does not push. Push the branches and the tag yourself when you are ready.
- **Support** branches are read from the settings but have no menu item.
- It does not merge a release into more than the production and development branches.

## Related

- [Branches and sync](../branches-and-sync/)
- [Merge conflicts](../merge-conflicts/)
- [Lost and found](../lost-and-found/)
