---
title: Keyboard shortcuts and the command palette
description: Every shortcut in the app, what the command palette can do, and what the buttons in the top bar and the status bar are for.
---

## The idea

Almost everything in the app is one keystroke away. Press `Ctrl+K` and a search box opens at the top of the window. Type a few letters of what you want ("push", "new branch", "dark"), press `Enter`, and it happens. You never have to remember where a button lives.

On a Mac, `Cmd` works wherever this page says `Ctrl`.

## The command palette

![The command palette with a search box and a list of commands, each with its group and shortcut](../../assets/screenshots/command-palette.png)

Open it with `Ctrl+K`, or with the **Commands** button in the top bar. `Ctrl+K` works everywhere, even while you are typing in a text field. Type to narrow the list, use `Up` and `Down` to move (the list wraps around), press `Enter` to run the highlighted command, `Tab` to show only one kind (**Commands**, **Branches** or **Repositories**, then **All** again), and press `Escape` or click outside to close it.

Before you type, the palette shows three groups:

- **Now**: what asks for you right now. **Push 2 commits** when your branch is ahead of its upstream, **Pull 3 commits** when it is behind, and the first items of *Your turn* on the [**Dossiers**](../dossiers/) tab, such as an agent that asks a question or is ready for review.
- **Go to**: the views, each with what it shows and its shortcut.
- **Recent**: the last five commands you chose from the palette.

Every line has a coloured tile for its kind, the name, and one sentence under it that says what it does or how things stand (*Sends 2 commits from main to origin/main*). The bar at the bottom repeats that for the highlighted line.

The palette holds three kinds of things:

- **Commands**, such as **Fetch**, **Stage all**, **Stash changes…** or **Repository health…**, with their shortcut if they have one.
- **Branches.** Every local branch you are not on has a command **Switch to *name***, with its last commit under it.
- **Recent repositories.** Each repository you opened before has a command **Open *name***. Repositories whose folder no longer exists are left out, and so is the one that is open now.

### How it searches

Type one or more words. A command matches when **every** word appears somewhere in its name or its group, in any order and in any case. So `sync push` finds **Push**, and `switch fix` finds **Switch to fix-tide-rounding**. The matches are grouped as **Commands**, **Branches** and **Repositories**, with the letters you typed highlighted; within a group, commands whose name starts with what you typed come first.

A command that cannot run right now says why under its name (*Nothing to stage: every change is staged*), and `Enter` on it does nothing. The tables below say when that is.

When nothing matches, the palette says so and offers a way out: commands whose name is close to what you typed (a typo such as `fecth` still finds **Fetch**), **Search the files for "…"** and **Search History for "…"**.

### What the palette offers depends on what is open

With no repository open, the palette only offers **Open repository…**, **Clone repository…**, **New repository…**, your recent repositories, **Go to Settings**, **Set name and email address**, **Manage logins and SSH keys**, **Change keyboard shortcuts**, **Switch theme** and the whitespace toggle for the diff. Everything else appears once a repository is open.

## All shortcuts

The tables show the shortcuts the app comes with. You can change every one of them, see [Set your own shortcuts](#set-your-own-shortcuts) below.

Shortcuts that need a repository to be open do nothing without one.

Apart from `Ctrl+K`, the shortcuts are ignored while the cursor is in a text field (a commit message, a search box, the editor). The reason is that in a text box the same keys can mean something else. Click outside the field first, then use the shortcut.

### Move around

| Shortcut | What it does | Needs a repository |
| --- | --- | --- |
| `Ctrl+K` | Open the command palette | No |
| `Ctrl+1` | Go to **Changes** | Yes |
| `Ctrl+2` | Go to **History** | Yes |
| `Ctrl+3` | Go to **Branches** | Yes |
| `Ctrl+4` | Go to **Parked work** (stashes) | Yes |
| `Ctrl+5` | Go to **Worktrees** | Yes |
| `Ctrl+6` | Go to **Lost & found** | Yes |
| `Ctrl+,` | Go to **Settings** | No |
| `Ctrl+J` | Show the **Command log** | No |
| `Ctrl+Shift+S` | **Search in files** | Yes |
| `Ctrl+B` | Open the **Branch** menu: switch, check out or create a branch | Yes, with commits |
| `Ctrl+O` | Open the **Repository** menu: recent repositories, open, clone or new | No |
| `Ctrl+PageDown` | Next repository tab | Yes, and at least two repositories open |
| `Ctrl+PageUp` | Previous repository tab | Yes, and at least two repositories open |
| `F8` | Move the focus to the notifications at the bottom right; `Escape` closes the one with focus | No |

The repository tabs shortcuts are greyed out while a fetch, pull or push is running.

### Sync with the remote

| Shortcut | What it does | Needs |
| --- | --- | --- |
| `Ctrl+Shift+F` | **Fetch** | A repository; not while another sync is running |
| `Ctrl+Shift+L` | **Pull** | A repository, a branch checked out (not a detached `HEAD`), an upstream set for it, and no sync running |
| `Ctrl+Shift+P` | **Push** (or **Publish** if the branch has no upstream yet) | A repository, a branch checked out, and no sync running |

If **Pull** needs a decision, such as how to combine diverged branches, its dialog appears first. The details are on [Branches and sync](../branches-and-sync/).

### Commit

| Shortcut | What it does | Needs |
| --- | --- | --- |
| `Ctrl+Enter` | Commit | The cursor in the commit message boxes of the Changes view, and the commit button enabled (its tooltip says `Ctrl+Enter`). This one works inside the text field. |

Staging has no shortcut, but **Stage all** is in the palette. See [Changes and commits](../changes-and-commits/).

### Undo

| Shortcut | What it does | Needs |
| --- | --- | --- |
| `Ctrl+Shift+Z` | Undo the most recent undoable action | A repository, and a most recent action that can still be undone |

This is the same as the first item in the **Undo** menu in the top bar. If that item is greyed out in the menu, the shortcut does nothing either. The palette shows it as **Undo: *name of the action***.

### Claude

| Shortcut | What it does | Needs |
| --- | --- | --- |
| `Ctrl+Shift+A` | Open or close AI assistance | A repository |

See [AI in the app](../claude-in-the-app/).

### Inside specific screens

| Where | Shortcut | What it does |
| --- | --- | --- |
| History | `Ctrl`+click a commit | Choose a second commit, so you can compare the two |
| New agent worktree dialog, task box | `Ctrl+Enter` | Confirm (a plain `Enter` adds a new line) |
| Merge editor, result pane | `Ctrl+Z`, `Ctrl+F` | Undo an edit in the editor, search the editor |
| Merge editor, result pane | `Alt+↓`, `Alt+↑` | Jump to the next or previous conflict |
| Terminal panel | `Ctrl+C` | Copy, if text is selected; otherwise it goes to the program in the terminal |
| Terminal panel | `Ctrl+V` | Paste |

### Commands without a shortcut

These are only in the palette (or in a menu): **Compare branches, tags or commits…**, **Stage all**, **Stash changes…**, **New branch…**, **New agent worktree…**, **Repository health…**, **Close repository**, **Open repository…**, **Clone repository…**, **New repository…**, **Set name and email address**, **Manage logins and SSH keys**, **Change keyboard shortcuts**, **Switch theme**, and **Ignore whitespace in the diff** (which turns into **Show whitespace in the diff** once it is on).

## Set your own shortcuts

![The Keyboard shortcuts list in Settings, with a warning that Ctrl+1 already runs Go to Changes](../../assets/screenshots/shortcut-settings.png)

Open **Settings**, **Keyboard shortcuts**. The commands stand in two columns, under a heading per group, one line each with the keys it has now as key caps (or a dash), whether or not a repository is open. Commands that the palette only shows with a repository open appear in the list at all times. A small blue dot marks a shortcut you changed.

At the top, the field **Search commands or keys** narrows the list: type part of a command's name, or a key such as `ctrl shift f` or `Ctrl+1`. Next to it, **All**, **With keys** and **Changed** choose which commands you see. **Reset all to defaults** undoes every change at once.

- **Click a line** (or press Enter on it), then press the keys you want. A shortcut always uses `Ctrl` (`Cmd` on a Mac), with `Shift` if you like. `Alt` is not supported. `Ctrl+C`, `Ctrl+V`, `Ctrl+X`, `Ctrl+A`, `Ctrl+Z` and `Ctrl+Y` are taken by the system and by text fields, so pick another key or add `Shift`. Press `Escape` to cancel. A key the app cannot use says why under the line.
- **✕**, shown when you point at a line with keys: the command has no shortcut any more. It stays in the palette.
- **↺**, shown when you point at a line you changed: puts the shortcut the app came with back.

If the keys you press already belong to another command, a line underneath says which one. Nothing changes until you click **Use it here**; the other command then has no shortcut. **Try other keys** starts again.

Your choices are kept on this computer, not in a repository. The command palette shows your shortcut next to the command, and the rules in [All shortcuts](#all-shortcuts) still hold: apart from the one for the palette, they do nothing while you type in a text field.

## The top bar

From left to right:

1. **Book icon** (title *User guide: what every feature does*): opens this guide in your browser.
2. The repository menu (`Ctrl+O`): the open repository with a button to close it, the recent ones, and **Open folder**, **Clone** and **New**; with more than one tab, **Close all N tabs**. Paste an address in its field to clone it. Once a repository is open, the branch menu (`Ctrl+B`, see [Branches and sync](../branches-and-sync/#where-to-find-them)) and the sync buttons.
3. **Commands** (`Ctrl+K`): opens the command palette.
4. **Undo**, with a repository open: a menu of the last actions you can take back, newest first, up to twelve. An action that can no longer be undone is greyed out with the reason. See [Lost & found](../lost-and-found/) for the other safety nets.
5. **Open on the forge** (arrow-out-of-a-box icon), with a repository whose remote is on a forge: opens the page of the project in your browser, on GitHub, GitLab, Codeberg, Forgejo or wherever the remote lives. Its tooltip names the project and the forge, such as *Open team/repo on Codeberg in the browser*. It uses the upstream of the current branch, otherwise origin: the same address as in the status bar. Without a remote, or with a folder as remote, the button is not there.
6. **AI assistance** (*AI assistance: help when you get stuck*): opens or closes the panel AI assistance. It is highlighted while the panel is open.
7. **Theme**: each click switches to the next theme.
8. **Settings**: opens the Settings page.
9. **New agent** (hat and glasses icon), with a repository open: goes to the Worktrees view and opens the **New agent** dialog, the same as the **New agent…** button there. See [The agent cockpit](../agent-cockpit/).

## Light, dark or system

The theme button cycles through three choices, in this order: **System** (follows Windows), **Light**, **Dark**. Its tooltip names the current one: *Theme: System. Click to switch.* The same switch is in the palette as **Switch theme**. The choice is remembered on this computer.

## The status bar

The thin bar at the bottom of the window shows, from left to right:

- The git version the app found (`git` followed by the version number), or **git not found** in red.
- With a repository open: its folder, and the URL of its remote.
- With a repository open: the result of the last fetch. It says **Fetched at 14:32** after a fetch or pull, by hand or automatic, and **Automatic fetch failed** if the background fetch could not finish. A remote whose server did not answer is added as "origin offline"; that is not a failure. Hover over it for the reason. How often the app fetches by itself is set under **Settings**, **Sync and snapshots**, **Sync**.
- **Version *x.y.z* is available**, when the app found a newer release. Click it to read the release notes and update. See [Logins, keys and privacy](../logins-and-privacy/) for what this check does.

## Notifications

Every message of the app appears at the bottom right, just above the status bar: what you just did (*Copied the
commit hash.*, *Undone: Commit "Fix login".*), and also a problem that stays, such as a git error, a list that does not
load or Git LFS that is missing. Each is a card with a colour for its kind: red for an error, orange for a warning, blue
for a note and green for something that worked. Small above the title it says where it came from (*History*, *Sync*,
*Stash*). The cross is at the top right, and the buttons that belong to it (**Stash and retry**, **Let Claude fix
this**, **Pop**) at the bottom right. What git or the forge said is folded away: **Show the details** opens it, with
**Copy**.

- An error or warning stays until you close it, with its cross or with `Escape`. A note disappears by itself after
  eight seconds and a confirmation after five.
- After an action that can be undone, such as a commit or deleting a branch, a blue note says what happened, with an
  **Undo** button. It stays for thirty seconds; the cross closes it at once. After that, the action is still in the
  **Undo** menu in the top bar.
- While the mouse is on a notification, or the window is in the background, the clock stops, so you do not miss it.
- At most four messages about what you did are shown at a time; the oldest goes first. The same message twice is shown once.
- `F8` moves the focus to the notifications, for the keyboard and for screen readers.

A problem that stays a problem goes away by itself once it is solved (the retry worked, the list loads). Closing it
does not make it go away: a red count appears in the status bar, such as **! 1**. Click it to show a message again, or
choose **Dismiss all** to forget them, as **Close** used to do.

## When it goes wrong

- **A shortcut does nothing.** Check that no text field has the cursor, that a repository is open, and that no fetch, pull or push is still running. For **Pull** and **Push**, check that you are on a branch and not on a detached `HEAD`.
- **`Ctrl+Shift+Z` does nothing.** The newest action in the **Undo** menu is greyed out, or the menu is empty.
- **A command is missing from the palette.** It is hidden when it makes no sense: for example **Next repository** needs two open repositories, and **Switch to *name*** is not shown for the branch you are on.

## Related

- [Getting started](../getting-started/)
- [Branches and sync](../branches-and-sync/)
- [Changes and commits](../changes-and-commits/)
- [AI in the app](../claude-in-the-app/)
- [Logins, keys and privacy](../logins-and-privacy/)
