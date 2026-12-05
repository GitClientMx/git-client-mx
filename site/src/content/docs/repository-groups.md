---
title: Repository groups
description: A group is a name and a list of repositories. Open it as tabs in one go, fetch all of it at once with a summary per repository, and see what is going on across it.
---

## The problem

You work on a handful of repositories that belong together: the app, the API, the docs. Every morning you open each one, press
**Fetch** in each, and look at each to see where you left it. With ten repositories that is ten tabs and ten fetches by hand.

## The idea

A **group** is a name and a list of folders. The app keeps the groups in its settings. A group does three things:

- **Open as tabs** opens every repository of the group, each in its own tab.
- **Fetch all** fetches every remote of every repository in the group, a few at a time, and shows a summary per repository.
- **Across repositories** shows CI, reviews and issues for the whole group on one page. See [Across repositories](../across-repositories/).

A folder in a group is a repository you can still open as an ordinary tab. A group never copies or moves anything.

## How to use it

1. Open **Repository groups…** on the start screen, or press `Ctrl+K` and choose **Repository groups…**.
2. Press **New group** and type a name. Names are not case-sensitive: *Work* and *work* are the same group.
3. The groups are on the left, each with one line on how its repositories stand: *all clean · 1 to push*, *2 with changes*,
   *1 folder is gone*. Click one to see it on the right.
4. The chosen group starts with one sentence (*3 repositories, all clean. favorites has 1 commit to push.*) and the actions
   **Open as tabs**, **Fetch all** and **Across repositories**. **Rename…** and **Delete…** are in the **⋯** menu. Deleting asks
   first, and says that the repositories stay where they are and that open tabs stay open.
5. Each repository shows its state as small labels: the branch, *clean* or how many changes, and *to push*, *to pull* or *in sync*.
   Click a repository to open it as a tab. **Add repository** at the bottom of the list adds a folder; a folder inside a
   repository is added as that repository. The **×** that shows when you point at a repository removes it from the group.

The state comes from git on your computer only; this page asks no forge anything.

![The page Repository groups with the group Harbour, four repositories, and one folder that no longer exists](../../assets/screenshots/groups.png)

## Fetch all

**Fetch all** fetches every remote of every repository in the group, three repositories at a time. The page shows how many are done
while it runs, and a label per repository when it is finished:

- **Fetched**: all remotes answered.
- **Failed**: the whole message of git is under the path. A repository that fails does **not** stop the others.
- **Skipped**: the app did not try, and the reason is under the path: the folder is gone, it is no longer a repository, it has no remotes,
  something else is running in it, or its configuration is not trusted yet (open the repository once to decide).

Like automatic fetching, **Fetch all** never asks for a password: a remote that wants one fails with its reason. **Stop fetching** cancels
what has not started yet.

![After Fetch all: two repositories fetched, one failed because its remote does not exist, and one skipped because the folder is gone](../../assets/screenshots/groups-fetch.png)

## A folder that is gone

When a folder no longer exists, or is no longer a git repository, the page says so under its name. The app **never removes it by itself**:
a drive that is not connected, or a VPN that is down, would otherwise empty your group. **Open as tabs** skips such a folder and
lists it. Press the **×** next to it when you do not want it any more.

## What it does not do

- A group has no window of its own yet; a group opens as tabs in the window you have.
- **Fetch all** only fetches. It does not pull, merge or push anything.
