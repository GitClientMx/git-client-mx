---
title: Get to know a repository, and who wrote what
description: See which commits and folders an agent wrote, find the files that deserve a second look, let Claude tell the story of a file, and get a map of a repository you have just opened.
---

## The problem

Two kinds of questions come up once agents write part of your code. The first is about **trust**: how much of this
folder did an agent write, and how much of that is still standing? The second is about **orientation**, for you or for a new
colleague: which files are risky, how did this file become what it is, and where do I even start in an unknown repository?

Git can answer all of this, but not without reading hundreds of commits. These tools do the counting and leave
the judging to you. Everything here is read-only.

## Who wrote it: the origin of a commit

A commit made in an agent worktree gets a small **sparkles** icon in [History](../history/). Hover over it: *Written by Claude Code*, with the
model when it is known. The **Details** tab of the commit has an **Origin** block that says the commit was made in an agent worktree, and when.

The origin is a **git note** on your computer (in its own reference, `refs/notes/agents-origin`, separate from the
[questions agents recorded](../history/#why-this-commit)). It does not change the commit or its hash and is never pushed. The app adds it when it lists the
worktrees, so open the **Worktrees** view for it to catch up. That includes commits that Claude Code made by itself.

[Blame](../blame-and-line-history/) shows the origin per block of lines, so you can see which agent wrote what.

### How much of a folder is by agents

**Explore → Who wrote what** in the bar of History (or **Who wrote what** in the **⋯** menu of Browse files) opens **Agent share**: a table of the folders in your repository, with:

- **Agent share**: the part of the lines in that folder today that blame attributes to an agent;
- **Written by agents**: the number of lines agents ever added there;
- **Still standing**: how many of those lines still stand, and the percentage. The rest was rewritten by you or by a later commit.

Click a folder to go one level deeper, **Up** to come back. The line above the table gives the total, and says when only part
of the repository was counted.

Below the table is a tick box, **Also keep the request to the agent in the origin of new commits**. It is off: a request can be sensitive.
When it is on, the request goes through the secret filter first, and shows in the origin block. It is never pushed.

What it does not know: a commit that you made by hand in an agent worktree counts as the agent's; agents other than Claude Code
are not recognised; and commits that were merged before the cockpit saw them have no origin. The share is per folder, not per line
in [Blame](../blame-and-line-history/).

## Where to look twice: hotspots

A file that changes often, by many different people, and in many fixes, is where bugs tend to be. In History, the tab **Hotspots**
(next to **Commits**) lists those files, in the same look as the file list of **Browse files**. The list is made from the commits of the last 3, 6, 12 (default), 24 or 60 months, chosen under **Period**.
Its columns are:

| Column | Meaning |
|---|---|
| **Name** | The file name with its folder after it in grey (hover for the whole path), as it is now. Files that no longer exist are not listed |
| **Risk hint** | Low, medium or high, from fixed rules about the other columns. Hover to see which rules gave points |
| **Commits** | How many commits changed it |
| **Authors** | How many different authors (by e-mail address) |
| **Fixes**, **Reverts** | Commits with *fix* or *revert* in the title |
| **Size** | The size now |
| **Last change** | The date of the latest commit |

Click a column to sort. Click a row to select it; double-click it, or press Enter, to open the history of that file. Every number is also a button that opens that history. **Refresh** counts again and **Cancel** stops a count.

The **risk hint** is a hint, not a prediction. It says where to look twice, never what will go wrong, and it is made of fixed rules, so
you can always see where the number came from.

- Merge commits do not count, and neither does a commit that changed 300 files or more (an import, a reformatting); the bar says how many it ignored.
- At most the 5000 newest commits in the period are counted. The bar says when there were more.
- Renames are not followed unless you tick **Follow renames**: then the history of a renamed file counts under its new name, and the old name is not listed.
- Only the commits of the current branch count unless you tick **All branches**: then the commits of all local branches count, for the files that exist now.
- Under **Thresholds** you set the numbers where a file becomes medium or high: commits, authors, fixes and reverts, and the size that makes a file large. A field you leave empty keeps the default (commits 8 and 20, authors 3 and 5, fixes and reverts 2 and 5, large from 100 kB). A medium number above the high one is lowered to it. **Use defaults** clears them. Changing a threshold does not count the history again, only the hint is worked out anew. Your choices are kept for next time.

In [Changes](../changes-and-commits/), the header of the diff shows **Hotspot: high** (or *medium*) for the selected file, and **N hotspots in this change** for
the whole change. If the count fails or there are no hotspots, nothing is shown. The merge dossier of an agent branch does not show it yet.

## The story of a file

Reading a hundred commits to find out how a file got here is slow. In **Browse files**, select a file and choose **Story** in the **⋯** menu on the right. Claude reads the commits of
that file (the 60 newest, following renames) with their messages and changed lines, and writes a short story: the first form, the turning points, and now.

- **Every sentence has its sources.** A sentence ends with the short hashes of the commits it rests on; click one to open it. A sentence
  without a valid source is left out, so nothing in the story is unchecked invention. It can still be a wrong reading, so follow the hashes
  when it matters.
- **You see what is sent.** Press **Show what is sent** to read the text first, and strike a commit. If the repository asks for confirmation (see
  [What is sent to Claude](../what-claude-sees/#show-what-is-sent)), the preview comes first anyway. The text goes to Anthropic, without recognised secrets.
- **Tell the story** starts it; **Tell it again** asks once more; **Copy** puts the story on the clipboard, for example for a pull request description.

The story ends at the commit you are browsing, so open the file at an older commit to hear the story up to that point. It is not yet available for a branch, only for a file, and Claude needs an API key.

## A map of the repository: the tour

You open a repository you do not know. **Explore → Tour of the repository** in the bar of History, **Tour of the repository** in Browse files, or the command **Repository tour…** in the command palette
opens **Repository tour**. It reads the history and starts with one sentence: how many commits there were in the window, by whom if it was one person, which folders had most of the work, and whether those usually change together. Choose the window at the top right: **3 m**, **6 m**, **12 m**, **2 y** or **5 y**.

On the left, **Where the work was** shows every folder as a bar, as long as its share of the commits, with the number on the bar and how long ago it last changed on the right. Under a folder:

- who wrote it, when more than one person did: the number of **authors**, who has the **most commits**, and who changed it **last**,
- its **hotspots** as small file labels (the files with a medium or high risk hint, at most three), with a red dot for high and an orange one for medium. Press **+** on a label to see the files that often change in the same commits as that file.

Click the arrow to look one level deeper. A folder name shows its commits in History (**(root files)** shows the commits that changed files directly in the root), a number opens the newest commit that changed the folder, and a file label shows the history of that file.

On the right are three cards:

- **In short**: **Summarize** asks Claude for a short orientation: a paragraph and a sentence per folder. It goes through **Show what is sent**, like Story: you see the counts, folder names and hotspot file names that go to Anthropic (no author names, no messages, no code), and can strike folders. Claude needs an API key. A folder that is not on the map is dropped from the answer.
- **Changes together**: pairs of folders that were changed in the same commit at least three times, with a bar for how often. The top five show; **N more pairs** shows the rest. Click a pair to open the newest commit that changed both.
- **ARCHITECTURE.md**: whether it has a map, and whether that map is **up to date** or **behind** (50 or more commits, or older than 30 days). **Propose a map** (or **Propose an update**) shows a diff that adds the map to `ARCHITECTURE.md`, between two markers (`map-from-history:start` and `:end`). The app never writes the file: read the diff and apply it yourself, or press **Copy diff**. The next proposal replaces only what is between the markers, so your own text stays.

At the bottom it says when the map was made and on which commit (click it to open that commit). **Copy as Markdown** takes the whole map as text, for example for a README or an onboarding document, and **Refresh** counts again.

It is a **map from history**: it shows where changes happened, not how the code is really built, and it says so. Counting the map sends nothing anywhere.

## When it goes wrong

- **Agent share is empty.** No commit has an origin yet. Open the **Worktrees** view so the app can look at your agent worktrees.
- **Hotspots is empty.** No file changed in the chosen period, or the count was cancelled.
- **A renamed file shows little history.** Hotspots and the tour do not follow renames.
- **Story is not there.** Select a file in Browse files first: Story is in the **⋯** menu on the right. Claude needs an Anthropic API key under **Settings**.

## Related

[Read your history](../history/) is the view all of this hangs on. [Blame and line history](../blame-and-line-history/) goes down to the line.
[See what is sent to Claude](../what-claude-sees/) explains the preview that **Story** uses.
