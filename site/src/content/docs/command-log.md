---
title: See what the app ran (Command log)
description: The Command log lists every git command the app ran, with its folder, duration, exit code and error output.
---

## The problem

The app is a friendly shell around `git`. When something fails you want to know which command
failed. When you want to learn git, you want to know which command belongs to a button.

## What it shows

Open **Command log** with `Ctrl+J`, or from the command palette (`Ctrl+K`). Every time the app asks
git to do something, a line appears, newest on top. This includes background work such as fetching,
snapshots and the merge queue.

Each line has the full command, the time, how long it took and the exit code. Click a line to see the
folder it ran in and, when it failed, the first lines of what git said. **Copy command** puts the
command on the clipboard, so you can run it in a terminal.

The fixed options the app adds to every call (such as `-c core.quotepath=false`) are left out, so
the command reads like one you would type yourself.

## Finding a line

- **Filter** searches the command and the error output.
- **Errors only** hides everything that succeeded.
- **Hide reads** hides commands that only read, like `status` and `log`. They are the most lines.
- **This repository** shows only commands that ran in the active tab.

## What it does not keep

- The log lives in memory only. It holds the last 1000 commands and is gone when you close the app.
- Passwords and tokens in URLs or headers are replaced by `<redacted>`.
- Output of commands that succeeded is not kept.
