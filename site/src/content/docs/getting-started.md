---
title: Get started
description: What you need to run Git Client MX, how to open, clone or create a repository, and how to make your first commit.
---

## What you need

- **Windows.** Download the latest installer for [x64](https://codeberg.org/MartijnSchimmel/git-client-mx/releases/download/latest/git-client-mx-amd64-installer.exe) or [ARM64](https://codeberg.org/MartijnSchimmel/git-client-mx/releases/download/latest/git-client-mx-arm64-installer.exe). Only these release builds check for updates.
  Since version 0.55.0 the installer and the app are signed with a code-signing certificate from Certum. Windows
  names the publisher *Open Source Developer Martijn Schimmel*; you see it in the **Properties** of the downloaded
  file, on the **Digital Signatures** tab. The certificate is new, so Microsoft Defender SmartScreen can still say
  **Windows protected your PC** for a while: **More info** shows the same publisher, and **Run anyway** starts the
  installer.
- **Git, version 2.40 or newer.** The app runs the `git` it finds on your `PATH`. It does not bundle its own copy.

The start screen has a **Git** line at the bottom, with a green dot. It shows the version and the full path of the
`git` the app found. If git is missing or older than 2.40, a warning at the top says so, and **Open folder**,
**Clone** and **New** stay disabled. Install or update git, then press **Search again**; you don't need to restart
the app.

### Updates

A release build asks Codeberg for the latest release 30 seconds after it starts, and then once a
day. If there is a newer one, the status bar shows **Version x.y.z is available**. Click it to see
what changed, then choose **Update** (or **Later**). The app downloads the installer, checks it
against the SHA-256 listed in the release, runs it and closes so the installer can replace the files.

You can switch the automatic check off, or check by hand with **Check now**, under **Settings**,
**General**, **Updates**. A build you made yourself never looks for updates.

## The start screen

![The start screen with the field, the three ways in, the recent list and the git version](../../assets/screenshots/start-screen.png)

With no repository open you see a field, three ways in and a list.

- **The field** at the top narrows the recent list as you type; `Enter` opens the first match. Paste an address
  (`https://…`, `ssh://…` or `git@host:owner/repo`) and it offers **Clone** with that address filled in.
- **Open folder** opens a folder picker. Pick the folder of a git working tree, or a folder inside one.
- **Clone** copies a repository from a server to your disk.
- **New** starts an empty repository.
- **Recent** lists the repositories you opened before, newest first, up to 12, each with when you opened it
  (*today 20:25*, *yesterday*, *24 Nov*). A worktree (in `.claude\worktrees` or `.task`) stands under its
  repository. Folders that are gone share one line at the bottom, with **Forget them** to clear them all. The **×**
  on an entry (it shows when you point at it), or a right-click and **Remove from list**, takes one off the list.
  A right-click also offers **Open** and **Copy path**. **Repository groups…** is next to the heading.

### Open a folder from the command line

The installer puts `gcmx.cmd` next to the app. In a terminal, `gcmx .` opens the current folder as a tab, and `gcmx C:\code\app`
opens that one. If the app is already running it opens the tab there and brings the window forward; if not, it starts the app
and opens it. Without a path, `gcmx` just starts the app.

The install folder is not on your `PATH`, so to type just `gcmx` add that folder to the `PATH` of your user (Settings, System,
About, Advanced system settings, Environment Variables). Without that, call it with its full path, or call the app itself:
`git-client-mx.exe .` does the same.

The app only reads the folder you type yourself. If the folder is not a git working tree, you get the usual error message and
nothing else happens. Links such as `gcmx://open?repo=…`, which could come from elsewhere, are not supported yet.

### Clone

**Clone** asks for:

- **Address**: an HTTPS address, an `ssh://` address, `git@host:owner/repo.git`, or a local path. Any forge works.
  **Pick from a forge…** lists your repositories on GitHub, GitLab, Azure DevOps (type `dev.azure.com/your-organisation`), Bitbucket, Forgejo or Gitea instead: type the host (it starts with
  one you added a token for under [Forge tokens](../logins-and-privacy/)), press **Load my repositories**, filter the list
  and click one to fill in the address. **SSH** next to a repository uses its SSH address instead of HTTPS.
- **Location**: the folder the repository goes in. **Choose…** opens a folder picker.
- **Folder name**: filled in from the address, the way git does it. You can change it.
- **Include submodules**: also fetch the [submodules](../submodules-and-lfs/).
- **For large repositories**, two choices that make a big clone faster and smaller. Both are off by default, and you can
  combine them:
  - **Download file contents only when needed (partial clone)** runs `git clone --filter=blob:none`. Git gets the whole
    history at once, but the contents of files only when you need them: when you check out a branch, open a diff or run a
    blame. What you give up is that those actions later need a connection to the server, and they can take a moment while git
    fetches. A server that does not support this simply sends everything.
  - **Only the most recent history (shallow clone)** runs `git clone --depth N`, with the number of commits you choose (50 to
    start with, 100 000 at most). Only that many commits of one branch come along. Older History, Blame and comparisons with
    old commits are limited, and you can fetch more history later: **History** then says it is a shallow clone, with **Fetch 500 more** and **Fetch all history** (`git fetch --deepen` or `--unshallow`). A shallow clone follows one branch; deepening does not add the others.

The dialog shows where it will clone to. While it runs, you see git's progress and a **Cancel
clone** button; if you cancel, the app removes what it had cloned so far. If the host asks for a
login, git asks you in the same dialog. If a saved login is wrong, **Sign in again** forgets it and
tries again. More in [Logins and privacy](../logins-and-privacy/).

The app runs `git clone --progress` (with `--recurse-submodules`, `--filter=blob:none` and `--depth` when you choose those). When it is
done, the repository opens on **Changes**.

### New repository

**New** asks for a **Location**, a **Name** (the folder) and a **First branch**. The
first branch starts as the `init.defaultBranch` from your git config, or `main` if you have none.
**Create** runs `git init --initial-branch=<name>` in that folder, and creates the folder if it
doesn't exist. Files already in the folder stay where they are, and nothing is committed. The
repository then opens on **Changes**.

Two lists below it can add a starting point: a **.gitignore** (Go, Node, Python, PHP, .NET, Java or Visual Studio) and a
**License** (MIT, Apache 2.0, GPL 3.0 or MPL 2.0). Both are built into the app, so nothing is downloaded. The files are made
next to `git init` and not committed, and a `.gitignore` or `LICENSE` that is already in the folder is left alone. MIT asks for the
**Copyright holder** (your git name is filled in) and the **Year**; the other three licenses are the official text as published.
The `.gitignore` templates were written for this app and are free to use.

Want more than an empty repository, such as a .NET API, a Python package or a Wails app with a README, CI and tests? Use
[New project](../new-project/) instead.

### Remotes

A remote is a copy of the repository on a server: you fetch from it and push to it. Adding, changing, removing and
moving remotes is done in the [Repository tab](../repository-tab/#remotes), under **Remotes**.

## Several repositories, and getting them back

Every repository you open gets its own tab. Tabs appear above the top bar as soon as two are open.

- Click a tab to switch. The **×**, or a middle click, closes it.
- The **+** at the end opens another repository (the folder picker).
- Right-click a tab for **Close**, **Close other tabs**, **Close all tabs** and **Copy path**. With more than one tab open,
  the repository menu also has **Close all N tabs** at the bottom, and the command palette **Close all repositories**.
- `Ctrl+PageDown` and `Ctrl+PageUp` go to the next and the previous tab.
- You can't switch tabs while a sync, merge or rebase is running; the tab buttons are disabled and
  say "Wait until the sync or operation has finished".

When you start the app again, it opens the same tabs, with the same one active. A repository that
no longer exists is dropped from the set.

The window comes back the way you left it too. If it was maximised, it opens maximised on whatever screen you are on.
Otherwise it gets the size you gave it, made smaller when the screen is too small for it; the larger size is kept for
the next time you are on the larger screen, until you resize the window yourself.

## Closing and quitting

On Windows, closing the window does not quit the app: it hides in the tray, next to the clock. Terminals, agents, the
merge queue and MCP keep running, and notifications still arrive. Click the tray icon, or start the app again, to get
the window back.

To really quit, use **Quit** at the right end of the top bar, which asks first, or right-click the tray icon and choose
**Quit**, which does not ask.

With **Settings > Start when I sign in to Windows, in the tray**, only the tray icon shows after you sign in.

### The tray menu

Right-click the tray icon for more than Open and Quit:

| Item | What it does |
| --- | --- |
| **Open the cockpit** | Opens Worktrees. When agents need you it reads "2 waiting for you" or "1 blocked" instead. |
| **Fetch now**, **New terminal**, **Settings…** | Bring the window forward and do that in the repository you were last in. |
| **Recent repositories** | The last eight repositories; a click opens one as a tab. |
| **Pause notifications for 1 hour** | Silences every agent and queue notification until the hour is over, or until you choose **Resume notifications**. Restarting the app turns them on again. |
| **Start with Windows** | Ticked when the app starts at sign-in; a click switches it. |
| **Check for updates** | Looks for a newer version and shows it. |
| **Open data folder** | Opens the folder with the settings of the app. |

The menu refreshes itself every few seconds, so the agent counts can lag a little.

## Your first commit

1. Open **Changes** (`Ctrl+1`). The files you changed are listed under **Changes**. Click one to see what
   changed on the right.
2. Click the **+** at the end of a file's row to move it to **In the commit**. **Stage all** moves everything.
   The files under **In the commit** are what the commit will contain.
3. Under **Message**, answer *What does this commit do?* in one line. The box below it is for the why,
   if that line does not say it.
4. Press the **Commit to `<branch>`** button, or press `Ctrl+Enter` in one of the two boxes.

**In the commit** is now empty and your commit is on the branch. If you didn't mean it, `Ctrl+Shift+Z`
undoes it. [Stage and commit exactly what you mean](../changes-and-commits/) covers staging single
hunks and lines, discarding, the diff view and amending.

## Where to go next

- [Stage and commit exactly what you mean](../changes-and-commits/): the Changes view in full.
- [Keyboard shortcuts](../shortcuts/): everything you can do without the mouse, and the command palette (`Ctrl+K`).
- [Logins and privacy](../logins-and-privacy/): how the app signs in to remotes, and what leaves your computer.
- [Branches and sync](../branches-and-sync/): switching branches, fetch, pull and push.
