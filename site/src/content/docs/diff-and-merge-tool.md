---
title: Use your own diff and merge tool
description: Open a file from a diff in Beyond Compare, KDiff3, Meld, WinMerge or VS Code, and resolve a conflict there, with a copy and your confirmation before anything changes.
---

## The problem

You know a diff or merge tool by heart: Beyond Compare, KDiff3, Meld, WinMerge or VS Code. The built-in
diff and merge editor are fine, but your hands want the tool you are used to.

## The idea

You choose the tool once under **Settings**. The app then hands it the files, and keeps control of the
repository: the tool only ever sees temporary copies, and a conflict file changes only after you say so.

## Choose the tool

Under **Settings → Editor and tools → Diff and merge tool**, pick one of:

- **Beyond Compare**, **KDiff3**, **Meld**, **WinMerge** or **VS Code** (started with `code --wait --diff` and
  `code --wait --merge`). The program has to be on the `PATH`.
- **Other program…**: your own commands, one for a diff and one for a merge, with these placeholders:
  - `{local}`: the old side (in a merge: ours),
  - `{remote}`: the new side (in a merge: theirs),
  - `{base}`: the common ancestor (merge only),
  - `{merged}`: the file where the tool writes the result (merge only).

  For example `meld {local} {base} {remote} --output {merged}`. A program path with spaces goes in double
  quotes: `"C:\Program Files\Tool\tool.exe" {local} {remote}`.

The tool comes from here and nowhere else. The app **never** reads `diff.tool`, `merge.tool` or
`mergetool.*.cmd` from a repository's `.git/config`: someone else's repository could otherwise make the app
start a program of its choice. The program starts with separate arguments, without a shell, so a file name
with a space or an `&` stays one argument.

## Open a file in the diff tool

In **Changes**, **History** or **Compare**, right-click the diff (or press **⋯**) and choose **Open in diff
tool**. Both sides are saved as read-only copies in a temporary folder and the tool opens them. A change
you make in those copies goes nowhere. A new or deleted file has an empty file on the missing side.

## Resolve a conflict in the merge tool

1. Under **Changes**, pick a file under **Conflicts** and press **Open in merge tool**. The button is there for
   text conflicts; for other conflicts you choose a whole side.
2. The app first takes a [snapshot](../lost-and-found/) of your work, then writes base, ours and theirs to
   temporary files, together with a file for the result that holds what git made of it.
3. The app waits until you close the tool.
4. If you changed the result, the app asks **Use the result?** Only when you press **Use the result** the file
   is replaced (what was in the working tree goes to the trash first) and staged. **Cancel** leaves the
   conflict as it was. If the result still has conflict markers, the question says so.
5. If you changed nothing, the app says so and nothing happens.

If the tool ends with an error (a non-zero exit code), the app reports it and nothing is changed. Some tools
need an option to tell the app they are done: VS Code needs `--wait`, and for Beyond Compare the program
`bcomp` has to be the one that waits (`BComp.com` on Windows).
