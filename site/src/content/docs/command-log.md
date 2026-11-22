---
title: See what the app ran (Command log)
description: The Command log lists every git command the app ran, with its folder, duration, exit code and error output.
---

## The problem

The app is a friendly shell around `git`. When something fails you want to know which command
failed. When you want to learn git, you want to know which command belongs to a button.

## What it shows

Open **Command log** from the **Look up** menu, with `Ctrl+J`, or from the command palette (`Ctrl+K`). It opens as a tab next to your work, so the **Dossiers** tab is always one click back. Every time the app asks
git to do something, a line appears, newest on top. This includes background work such as fetching,
snapshots and the merge queue.

Each line has the full command, the time, how long it took and the exit code. A command that failed is marked with the word **Failed** and a red edge, so you can find it at a glance. Click a line to see
the folder it ran in and, when it failed, the first lines of what git said. **Copy command** puts the
command on the clipboard, so you can run it in a terminal.

The fixed options the app adds to every call (such as `-c core.quotepath=false`) are left out, so
the command reads like one you would type yourself.

## Finding a line

- **Filter** searches the command and the error output.
- **Errors only** hides everything that succeeded.
- **Hide reads** hides commands that only read, like `status` and `log`. They are the most lines.
- **This repository** shows only commands that ran in the active tab.
- The counter next to them says how many lines fit, for example "3 of 120 commands". When nothing fits, the page says so and tells you to loosen a filter.
- **Clear log** empties the list. Nothing is lost that was not already temporary: see below.

## Report a problem: Copy diagnostics

When something goes wrong and you want to tell someone, run **Copy diagnostics…** from the command palette (`Ctrl+K`). The
app collects one text and shows it to you:

- the version of the app, of Go and of git, your operating system and the number of CPUs;
- your settings as switches and counts only (for example "Recent repositories: 4", not which ones);
- the last 15 git commands that failed, with the first lines of what git said, from this Command log;
- if a repository is open: the number of commits, branches, tags, worktrees and tracked files, whether it is a shallow or
  partial clone, and the size of its objects.

It has no paths, no names of repositories or servers and no tokens, but read it before you send it: a branch name in a
failed command is still in there. **Copy** puts it on the clipboard. The app sends nothing by itself.

## What it does not keep

- The log lives in memory only. It holds the last 1000 commands and is gone when you close the app.
- Passwords and tokens in URLs or headers are replaced by `<redacted>`.
- A request to Claude or to a local model also gets a line, with the exact text that was sent (after secrets were removed; see
  [What is sent to Claude](../what-claude-sees/)). That text is cut off in the log after 20,000 bytes, with a note of how much was left out.
  A conversation with the assistant and the questions to the history do not write such a line.
- Output of commands that succeeded is not kept.
