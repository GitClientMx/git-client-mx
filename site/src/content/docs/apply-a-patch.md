---
title: Apply a patch
description: Apply patch… takes a patch file or pasted text, shows what it would change, and applies it with a snapshot first and an entry in Undo.
---

## The problem

Someone sends you a change as a file (`fix.patch`) or as text in a chat or an email. Without the app you would open a terminal,
run `git apply --check` to see whether it fits, and hope you can undo it when it does not.

## The idea

**Apply patch…** is the other half of **Copy as patch** and **Save as patch**. It first asks git whether the patch fits
(`git apply --check`) and shows you the files it would touch, with the lines added and removed. Nothing changes until you
press **Apply**. Before it applies, the app takes a snapshot of your uncommitted work, and an entry appears in **Undo**.

## How to use it

1. Open the command palette (`Ctrl+K`) and choose **Apply patch…**, or open the menu of the **Staged** group in Changes and
   choose **Apply patch…**. You need an open repository.
2. Press **Choose file…** to pick a `.patch`, `.diff` or `.mbox` file, or paste the patch in the text box. The app checks it at
   once; **Check** does it again.
3. Read the list of files. A green line says how many files change. A red line says *This patch does not apply* and shows
   what git said.
4. Press **Apply**.

### When the patch does not fit

If the files changed since the patch was made, git refuses. When a three-way merge would work, a checkbox appears:
**Try a three-way merge**. Git then compares the patch, the files as the patch expected them and your files. What still clashes
is left as a conflict in the file; the app says which files, and you resolve them in Changes. Because Undo cannot restore a
half-merged file, a patch with conflicts has no entry in Undo; the snapshot is still there.

### A patch with an author and a message

A patch made by `git format-patch` (or **Save as patch** on a commit) starts with a mail header. For those the dialog shows
**Apply as a commit by …**. Check it and git makes a commit with the author and message of the patch (`git am`), without running
the hooks of the repository. **Undo** moves the branch back. Without the check, only the changes land in your files.

## What is safe

- **Paths.** Git refuses a patch that writes outside the repository, or inside `.git` (where a hook could start a program).
  The app shows git's message and changes nothing.
- **Size.** A patch larger than 32 MB is refused.
- **Undo.** The files the patch touches are saved first. Undo puts them back, unless you changed them since.

## Under the hood

| What you do | What the app runs |
|---|---|
| Check | `git apply --numstat -z` and `git apply --check`, with the patch on standard input |
| Apply | `git apply` (with `--3way` when you chose it, followed by `git reset -q` of those files so nothing is staged) |
| Apply as a commit | `git am --no-verify` (with `--3way` when chosen); if it fails, `git am --abort` |
