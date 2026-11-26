---
title: Find text in your files, in every repository (Search)
description: Search in files runs git grep in one repository or in all open and recent ones, shows each match with its repository, file and line, and opens it on that spot.
---

## The problem

*In which of my projects was that function?* Your editor searches one folder. The history search looks in commits, not in the
files as they are today. And you cannot remember which of your twelve repositories it was.

## What it does

Open **Search in files…** from the command palette (`Ctrl+K`), or the Search view. Type what you look for; it searches as you type. The app runs
`git grep` in the working tree, so it looks in the files git tracks, as they are now, and skips binary files and files git ignores.

- **Aa** (Match case) makes the search case-sensitive, **ab|** (Whole words) matches whole words only, and **.\*** (Regular expression) reads the text as a regular expression
  (extended syntax, such as `foo(bar|baz)`).
- **In** limits where to look: folders and patterns from the root, separated by commas (`src/, *.ts`). A `!` leaves them out
  (`!*.spec.ts`).
- **Where to search** has two choices: **This repository**, or **All repositories** (the ones that are open and the ones you opened
  recently).

## Across all repositories

With **All repositories** the same search runs in each repository in turn. Every match shows the repository, the file and the
line, and results are grouped by repository, so you see at a glance which project has it. Click a match to open that repository
on that file and line.

It is safe to leave running:

- **Read-only.** It only reads; nothing is changed.
- **Cancel** stops it, also in the middle of a repository.
- **Limits.** One repository gives at most 1,000 matches, one file at most 100, and the whole search stops at 2,000. When a limit
  cut the list short, a note says so, with the number of files that matched anyway. A repository that takes longer than 30 seconds
  is skipped, and the note says which.

A repository that cannot be searched (a moved or deleted folder) is named in a note under the bar (*Could not search …*) instead of failing the search.

## Under the hood

`git grep -I --line-number -e <query>`, once per repository (plus a `--count` run for the totals per file). The query comes after
`-e`, so a query that starts with a dash is never read as an option.
