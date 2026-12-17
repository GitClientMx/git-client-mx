---
title: Fix Windows problems (Repository health)
description: Repository health finds the things in a repository that break on Windows or macOS, explains each in plain words, and fixes the ones it safely can.
---

## The problem

A repository that works on your machine can fail on a colleague's. The usual causes are not bugs in
your code but in what the files are called and how they are stored:

- a file path so long that Windows cannot create it,
- two files whose names differ only in capital letters, which Windows and macOS treat as one,
- two names that look identical but differ in how an accent is stored (`é` as one character or as `e` plus a loose accent), which macOS treats as one,
- a file called `aux.txt`, which Windows reserves for an old device,
- text files with different line endings from commit to commit, so that every line shows as changed,
- a huge file that every clone has to download for ever.

Git itself says little about these. **Repository health** looks for them in one go.

## The idea

The check reads the list of files git tracks (the index) and judges the names and sizes. It does not
need Windows: on Linux or macOS it warns you about what *will* break for your Windows colleagues.
Only the path-length check depends on where the folder is. On other systems it measures as if the
repository sat directly under `C:\`.

It reports seven checks, each with a badge: **OK**, **Note** (good to know) or **Fix** (worth
acting on). Nothing is changed until you press a button.

The check also runs by itself, once per repository per session, a few seconds after you open it. It
runs in the background, stops if you switch or close the repository, and skips repositories with more
than 50,000 files. It only speaks up when something needs a fix: a warning at the bottom right says which
checks found something, with **Review…** (opens this dialog); its cross dismisses it. If everything is fine,
or the check fails, it stays silent.

## How to use it

1. Open the command palette (`Ctrl+K`) and choose **Repository health…**. (The command
   palette has it too.) You need an open repository.
2. Wait for "Checking the repository…". The header then gives the answer in one sentence, such as
   "git-client-mx checks out well on Windows, macOS and Linux", or how many things stop it, with the
   number of files it checked.
3. The checks are on the left. When all pass, they are one quiet list with a tick and the setting
   behind them (the length limit, where `core.autocrlf` is set, the Git LFS version). When something
   needs a fix, it comes first under **To fix**, open, with the paths (up to 200 per check, with "And
   N more." for the rest) and the button that fixes it; the checks that pass shrink to green chips.
4. Use a fix button where there is one, or fix it yourself and press **Check again** in the header.

**Speed and upkeep** is on the right; see below.

![The Repository health dialog with findings: a long path, names that differ in case, a reserved name and a missing line-ending rule](../../assets/screenshots/health.png)

### The checks, in the app's words

**Long paths.** Windows allows 259 characters for the full path of a file, and 247 for a folder. The
app measures from the repository folder (on Windows) and lists what is too long, with the length.
It warns that git cannot check such paths out, change or delete them. On Windows, where it is a
**Fix**, a button **Turn on long paths** appears. It sets `core.longpaths=true` in the config of
this repository only, not in your global config, and it does not ask first: it is one click, and
the dialog confirms with "Turned on core.longpaths for this repository." That helps git; Explorer
and some other programs may still fail on those paths. With it on, the check becomes a note (an "i" instead of a tick).
On Linux and macOS there is no button, only the advice that Windows colleagues need `core.longpaths`,
or shorter names.

**Names that differ only in case.** For example `README.md` and `readme.md`. Git sees two files;
Windows and macOS see one, so on checkout one overwrites the other and the file keeps showing as
changed. Folders end up merged. The app lists each group together. There is no button: rename or
remove all but one, because only you know which name is right.

**Names that differ only in Unicode form.** A letter like `é` can be one character (NFC) or an `e`
with a loose accent (NFD). They look the same, but git sees two names. macOS treats them as one, so
one file overwrites the other or keeps showing as changed. Each group is listed with its paths and
how each is written. The app knows the characters used in Latin, Greek, Cyrillic and Korean names; it
has no button, because only you know which name is right.

**Names Windows does not allow.** Device names (`con`, `prn`, `aux`, `nul`, `com1` to `com9`,
`lpt1` to `lpt9`, also with an extension such as `aux.txt`), names that end in a dot or a space,
and the characters `< > : " \ | ? *`. Each is listed as **device name**, **ends in a dot or space**
or **character not allowed**. Git for Windows refuses to check these out ("invalid path"). Rename
them; a folder counts for everything in it. No button.

**Line endings.** Windows writes a line break as two characters (CRLF), Linux and macOS as one (LF).
Without a rule in `.gitattributes`, what lands in the repository depends on the setting
`core.autocrlf` of whoever commits. The check counts text files without a rule and lists files stored
with CRLF (**CRLF** or **mixed CRLF and LF**). It also shows where `core.autocrlf` is set.

If rules are missing and `.gitattributes` is a normal file (or absent), **Review .gitattributes…**
shows a proposal: `* text=auto` at the top, plus `*.sh text eol=lf` and `*.bat`/`*.cmd text
eol=crlf` for those extensions if the repository has them. Your existing rules stay at the end,
where they win. **Write .gitattributes** saves it in the repository folder. The app does not commit
it; do that in Changes. Files already stored with CRLF stay that way until you renormalize them and commit, which touches
every line of them, so do it in a commit of its own.

When every text file has a rule and files with CRLF remain in the index, **Renormalize files…**
appears. It first explains what it does and asks for confirmation. It runs `git add --renormalize .`:
every tracked file goes through the rules in `.gitattributes` again, and the result is staged in the
index. Nothing is committed: review it in Changes. Untracked files are not added, but changes you made
to tracked files in your working folder are staged too. It refuses while there are conflicts.

**Large files.** Files over 10 MB, largest first, with size and "binary" or "text". Every version
of a large file stays in history, and every clone downloads them all. The advice is to use Git LFS
([Submodules and large files](../submodules-and-lfs/)): `git lfs track '*.ext'` for new versions,
and `git lfs migrate import` for files already committed, which rewrites history. Files already in
LFS are not counted.

**Git LFS.** **OK** if the repository does not use it or git-lfs is installed. **Fix** if it uses LFS
and git-lfs is missing.

## When it is safe to ignore a finding

- **Long paths** when nobody on your team uses Windows. Mind that a colleague may start tomorrow.
- **A reserved name or case collision in a repository that only you use, on Linux.** It still breaks
  every Windows clone, so ignore it only if that is truly never going to happen.
- **Large files** that are small enough for your host and rarely change.
- **Line endings: CRLF files in an all-Windows team** that agree on `core.autocrlf`.

A **Note** is by definition fine to leave. The app never changes anything on its own.

## Speed and upkeep

On the right, **Speed and upkeep** is for big repositories. Nothing here is a problem to fix; they are
choices. The three settings are switches; each one explains itself in one line.

- **Objects** shows what `git count-objects -vH` says as one bar: packed objects in blue, loose objects in
  amber, with their numbers and how much disk they take. Many loose objects slow git down. **Optimise** sits
  on this card; while it runs, the bar shows that it is busy and the button becomes **Stop**.
- **File system monitor** (`core.fsmonitor`) lets git watch your working folder, so `git status` does not walk
  every folder. Git only has its own monitor on Windows and macOS. The app itself always runs git with the
  monitor off, for safety (a setting like this can be a program that a repository tells git to run), so your
  terminal and other tools benefit, the app does not. If the setting is already a program of your own, the app
  leaves it alone.
- **Untracked cache** (`core.untrackedCache`) lets git remember which untracked files each folder had.
- **Maintenance in the background** (`git maintenance start` and `stop`) lets git do upkeep every hour, day
  and week. To do that, git sets up a schedule for **every** repository that has maintenance: on Windows a
  **scheduled task** in Task Scheduler that keeps running when the app is closed, on macOS launchd agents, on
  Linux a systemd timer or a crontab entry. Turning the switch on asks first; Cancel leaves it off. Turning it
  off takes only this repository out; the scheduled task goes away when no other repository is left.
- **Optimise** (on the Objects card) runs that upkeep once, now: it writes the commit graph (faster log and graph), puts loose
  objects together in a pack file, and merges small pack files into bigger ones. Nothing is deleted and
  nothing goes over the network. On a big repository it can take minutes; you can stop it.
- **Sparse checkout** opens a tree of the repository's folders with a checkbox each. A checked folder is
  checked out with everything inside it; the files in the root are always there. Folders you leave unchecked
  stay in the repository but not on your disk. Git refuses if you changed files in a folder you are removing.
  **Turn off sparse checkout** brings every file back.

### Partial clones

In a partial clone (see [Getting started](../getting-started/)) git fetches missing file contents from the
remote when it needs them: when you choose new folders for a sparse checkout, and for a blame or a diff. That
is waiting, not failing. After a moment the app says so ("This repository is a partial clone: git is fetching
the files it is missing…"), and for a sparse checkout you can press **Stop**.

## Check the integrity of the repository

After a crash, a full disk or a failing drive, choose **Check repository integrity…** in the command palette. The app runs
`git fsck --full` and shows whether every object is there and intact, with what git reported. It changes nothing and
can take minutes in a large repository; **Cancel** stops it. A missing object can often be brought back with a fetch,
or with a fresh clone. Commits that are merely on no branch are not an error; see [Lost & found](../lost-and-found/).

## Undoing a fix

**Turn on long paths** and **Write .gitattributes** appear in the Undo list, like other actions in the app.
Undoing the first puts `core.longpaths` back to what it was (or removes it if it wasn't set); undoing the
second puts the old `.gitattributes` back, or deletes the file if there was none. If the setting or the
file has been changed again since, Undo refuses and leaves your newer choice alone. **Renormalize files**
is not in the list: it only changes the staging area, so unstage the files if you want them back.

The settings under **Speed and upkeep** are in the list too: the file system monitor and the untracked
cache go back to what they were, **Choose folders** and **Turn off sparse checkout** go back to the
folders you had (or to off), and turning maintenance on and off undo each other. **Optimise** is not
in the list: it deletes nothing, so there is nothing to put back.

## Under the hood

- The file list: `git ls-files --stage --eol -z`, and one `git cat-file --batch-check` for all
  sizes. Never a process per file.
- **Turn on long paths**: `git config --local --replace-all -- core.longpaths true`.
- **Objects**: `git count-objects -v`. **File system monitor** and **Untracked cache**: `git config --local
  core.fsmonitor` and `core.untrackedCache`. **Start** and **Stop maintenance**: `git maintenance start`,
  and `git maintenance unregister` followed by `git maintenance stop` when no repository is left.
  **Optimise**: `git maintenance run --task=commit-graph --task=loose-objects`, then
  `--task=incremental-repack` if there is a pack file. **Sparse checkout**: `git sparse-checkout set --cone`
  and `disable`; the folders come from `git ls-tree -d -r HEAD`.
- **Renormalize files**: `git add --renormalize .` with `GIT_LITERAL_PATHSPECS=0`, because the app
  normally treats every path as literal and `.` would otherwise be a file called `.`.
- **Write .gitattributes**: writes the file directly. If `.gitattributes` changed since the check,
  it refuses with a message and re-runs the check, so you never overwrite newer edits.

## When it goes wrong

- **".gitattributes changed in the meantime."** Someone (you, an editor) edited it after the check.
  The check ran again; review the new proposal.
- **There is no Review button.** `.gitattributes` is not a normal file (a link or a folder), or all
  text files already have a rule.
- **Still failing on Windows with long paths on.** Explorer and some programs ignore
  `core.longpaths`. Shorten the names or move the repository to a shorter folder.

## Related

- [Submodules and large files](../submodules-and-lfs/)
- [Changes and commits](../changes-and-commits/)
- [Getting started](../getting-started/)
