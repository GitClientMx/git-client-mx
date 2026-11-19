---
title: Submodules and large files (LFS)
description: How the app shows a repository inside a repository, and files that live in Git LFS, and what to do when something is missing.
---

## The problem

Two things in git look strange the first time you meet them.

- A folder in your project that is empty after you clone it, or that shows up as changed when you
  touched nothing in it.
- A file whose diff is three lines of text instead of the file you know, or a message that Git LFS
  is not installed.

Both are ways to keep something outside the normal history of a repository. The app shows them in
plain words instead of raw git output.

## Submodules

A [submodule](../glossary/#submodule) is a repository inside a repository. Your project records
which **one commit** of the other repository it wants, and nothing else about it. It is like a
bookmark with a page number: "use library X, at exactly this commit."

That explains the two strange things:

- After a plain clone the submodule folder is empty. Git has the bookmark, but has not fetched the
  library yet.
- A submodule shows as changed when its checked-out commit is not the one your project records. The
  project did not change; the folder inside it moved.

### Where you see them

When a repository has submodules, **Changes** gets an extra group called **Submodules**, with the
number of submodules next to it. The group only appears when there are any. Each row shows:

- the folder path and a state: **Not initialized**, **Up to date**, **Different commit**,
  **Modified**, **Conflict** or **Not in the index**,
- a line of detail, for example "At 3f9a1c2, but this repository records 8b2e4d7",
- the buttons that fit that state.

A file in the changed-files list that is a submodule carries a small **submodule** tag. Select it
and the diff pane shows a summary instead of a diff. For a changed submodule it shows the commit
before and after, with the old one in red and the new one in green (`3f9a1c2 → 8b2e4d7`). It also
says so when the submodule has changes of its own: "Open it as a tab to see and commit them."

### The actions

- **Initialize** (state **Not initialized**): clones the submodule from the address in
  `.gitmodules` and checks out the commit your project records.
- **Update** (state **Different commit**): checks out the recorded commit in the submodule. Commits
  on its branches stay where they are; only what is checked out moves.
- **Open**: opens the submodule as a repository in its own tab, so you can commit inside it. It is
  available as soon as the submodule is checked out. Right-click a row for the same actions, plus
  **Copy path** and **Copy address**; there **Open** is called **Open as tab**.
- **Update all**, on the group header, does Initialize and Update for every submodule in one go. It
  is greyed out when nothing needs it, or while another sync is running.

The other states have no button: **Up to date** and **Modified** (right commit, but changed or new
files inside) need nothing from this list; **Conflict** is resolved in the changes list like any
other conflict ([Merge conflicts](../merge-conflicts/)); **Not in the index** means `.gitmodules`
lists it but your repository never added it.

A submodule that has submodules of its own shows the note "Has submodules of its own; open it as a
tab to see them." Update does not go into those; open the submodule and update there.

### Cloning with submodules

The **Clone** dialog has a checkbox **Include submodules**, on by default. With it, git fetches
the submodules and theirs while it clones. Without it their folders stay empty until you press
**Initialize**.

### The check on submodule addresses

The address of a submodule comes from `.gitmodules`, a file written by whoever made the repository.
So the app does not trust it blindly. Before it fetches anything it refuses an address that could
make git do something other than fetch a repository:

- a **transport helper** such as `ext::`, which makes git run any command;
- a **protocol it does not know** (git would then go looking for a program named after it);
- an address or host that **starts with `-`**, which ssh would read as an option;
- an empty address, or one with control characters.

Accepted are `https`, `http`, `ssh`, `git`, `git+ssh`, `ssh+git` and `file` addresses, the short
form `git@host:path`, and plain or relative paths.

A refused submodule shows the red note "Not fetched: …" with the reason, and its **Initialize** or
**Update** button is disabled, as is **Update all** while any submodule has such an address. If you
trust the address, fetch it yourself in a terminal. Passwords inside an address are not shown in
the list.

## Large files (Git LFS)

[Git LFS](../glossary/#lfs-large-file-storage) keeps big files, such as images, binaries and
datasets, outside the repository. Inside the repository sits only a small text file, a pointer, with
the file's fingerprint and size. The real file is downloaded when you check out.

### How a file looks in the app

You do not see the pointer text. Select an LFS file in **Changes** and the diff pane shows an
**LFS object** summary: "A new file stored in Git LFS", "A file stored in Git LFS changed" or "A
file stored in Git LFS was removed", with a **Before** and an **After** line. Each has the size of
that version and the first characters of its fingerprint. Want the raw text anyway? **Show pointer
text** switches to a normal diff of the pointer.

### When git-lfs is not installed

The app finds out that a repository uses LFS from a `.gitattributes` rule with `filter=lfs`. If
the `git-lfs` program is missing, a warning bar appears at the top of Changes: **Git LFS is not
installed**. It explains what goes wrong: those files are small pointer files in your working tree
instead of their content, and a file you change or add goes into git itself instead of into LFS.

To fix it, install Git LFS (it comes with Git for Windows; on Linux and macOS use your package
manager), then run `git lfs install` and `git lfs pull` in a terminal. Press **Check again** in the
bar and it goes away. [Repository health](../repository-health/) reports the same thing.

## Under the hood

- The list: `.gitmodules` is read with `git config --file .gitmodules`, the recorded commits with
  `git ls-files --stage`, and the state with `git status --porcelain=v2 --ignore-submodules=none`.
- **Initialize**, **Update** and **Update all**: `git -c protocol.ext.allow=never submodule update
  --init --progress -- <paths>`. Not recursive.
- Clone with submodules: `git -c protocol.ext.allow=never clone --progress --recurse-submodules`.
- LFS detection: `git lfs version`, and a look at `.gitattributes`.

## When it goes wrong

- **Update leaves a submodule alone.** It has changes of its own that are in the way; git does not
  overwrite them. **Open** the submodule, commit or stash there, then update again.
- **The buttons are greyed out.** A sync is running, or the address is refused (see above).
- **I changed a file in the submodule and the parent shows it as changed.** That is how it works:
  commit inside the submodule first, then commit the new commit in the parent to record it.

## Related

- [Changes and commits](../changes-and-commits/)
- [Repository health](../repository-health/)
- [Merge conflicts](../merge-conflicts/)
- [Glossary](../glossary/)
