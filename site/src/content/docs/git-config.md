---
title: See where a setting comes from (Git config)
description: Git config with origin… lists every setting git reads for the repository, with its scope and file, and hides passwords and tokens.
---

## The problem

Git reads settings from up to five places: the system, your user account, the repository, the worktree and the command line.
When `user.email` is wrong in one repository, or a commit is signed when you did not ask for it, the question is always the
same: *which file says so?*

## What it shows

Open the command palette (`Ctrl+K`) and choose **Git config with origin…**. The dialog lists every setting git reads for the
open repository, in the order git reads it, so a later line beats an earlier one with the same key. Each line has:

- the **key**, such as `user.email`,
- the **value**,
- the **scope**: `system`, `global`, `local`, `worktree` or `command`,
- the **file** it came from.

A line carries a label when it needs one:

- **overridden**: a later line with the same key wins, so this value does not apply. A key that may have several values
  (`remote.origin.fetch`, `credential.helper`) is never called overridden.
- **starts a program**: the setting can make git run a program (`core.editor`, `core.sshCommand`, `credential.helper`, a
  `textconv`, or an `alias`). Look twice at these when a repository comes from someone else.

Type in the filter to keep the lines whose key, value or file contain the text, and use the scope list to see one place only.

## Passwords and tokens

A setting can hold a secret: a password in a remote URL (`https://jan:secret@…`), a `http.extraHeader`, a token. The app takes
these out before the list reaches the window. A URL keeps its user name and shows `<redacted>` for the password; a key that
sounds like a secret (`password`, `token`, `extraheader`, …) shows `<redacted>` as its value. A screenshot of this dialog is
safe to share.

## What it does not do

It is read-only. To change a setting, use `git config` in the terminal or edit the file named on the line. Editing from the app
may come later, for a short list of harmless keys; settings that start a program will never be editable here.

## Under the hood

The app runs `git config --list --show-origin --show-scope -z` in the repository and splits the NUL-separated output.
