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

The header says in one line what is there, for example *642 commands in this repository since 21:40 · 2 failed · 1 call
to Claude*.

### Moments

The commands are grouped in **moments**: what runs within a second of each other belongs to one press of a button. A
moment has the time it started and a name for what it changed, such as **Commit**, **Stage**, **Fetch** or **Ask Claude**.
A moment of only reads, such as the app refreshing a list, is called **Refresh**.

Inside a moment, every command that changed something, failed or went to a model has a line of its own: a mark, the
command (the `git` in front is grey) and how long it took. A command that failed is marked with a red **✕** and its line
is red, so you can find it at a glance. The reads that succeeded are folded into one line, such as *14 reads · log,
diff-tree, show*: click it to see them. Hover over a line for **Copy command**, which puts the command on the clipboard
so you can run it in a terminal.

The fixed options the app adds to every call (such as `-c core.quotepath=false`) are left out, so
the command reads like one you would type yourself.

### The chosen command

Click a line and the right side shows that command:

- **Command**, with **Copy**, the folder it **Ran in**, the moment it is **Part of**, and what **Kind** of call it was.
- When it failed, **What git said**: the first lines of the error output, in red, with **Copy**.
- For a request to Claude or a local model, **Sent to Anthropic** (or **Sent to the local model**): exactly the text
  that was sent, after secrets were removed.
- **In the same moment**: what else ran with it.

## Finding a line

- **Everything**, **Changes** and **Failed** choose what is listed. **Changes** leaves out the commands that only read,
  like `status` and `log`, which are most of the lines. **Failed** shows how many failed (*Failed · 2*).
- The name of the repository and **All repositories** choose between the commands of the active tab and all of them.
- **Filter commands and output** searches the command and the error output.
- The counter next to it says how many commands fit. When nothing fits, the page says so and offers to search all
  repositories or show everything.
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
