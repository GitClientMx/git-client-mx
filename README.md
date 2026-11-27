<h1 align="center">
  <img src="build/appicon.png" alt="" width="96"><br>
  Git Client MX
</h1>

<p align="center">
  <strong>A fast desktop git client that is built for working with Claude Code.</strong><br>
  See what your AI agents are doing, review their work and merge it, without leaving one window.
</p>

![Git Client MX showing the Changes view: staged and unstaged files on the left, a word-level diff on the right](docs/screenshots/changes.png)

Git Client MX is a native desktop app for everyday git: stage, commit, branch, merge, and read
history. It drives the `git` you already have installed, so your config, hooks, credentials and
SSH keys behave exactly as they do in the terminal. On top of that it adds what most git clients
lack: a cockpit for **parallel Claude Code agents** with a **local merge queue** that tests their
work before it lands, an **MCP server** that lets Claude Code work with the repository you have
open, and an optional **Claude assistant** that gets you out of a bad merge.

## Why choose Git Client MX

- **Built for the agent era.** Run several Claude Code agents in their own worktrees and see
  all of them side by side: who is working, who is waiting for you, and which agents are about to
  conflict, before you merge.
- **Agent work you can trust.** A local merge queue test-merges every agent branch, runs your
  tests on it and flags skipped tests, silenced linters and loosened config. What lands is exactly
  the commit that was tested.
- **Review agent work like a pull request, locally.** Comment on single lines and send them to
  the agent, see what changed since the last round, spot files outside the request, and let a
  second agent or a small mutation check try to prove the tests mean something.
- **You see what Claude sees.** Look at the exact text before it is sent, strike a file, let a
  model on your own computer write commit messages, and get a warning before a secret is
  committed.
- **Claude Code and the app see the same repository.** The built-in MCP endpoint gives Claude
  Code read access to the repository that is open in the app. Anything that changes something
  is off by default, needs your confirmation in the app and ends up in an audit log.
- **A safety net under everything.** Every destructive action can be undone: `Ctrl+Shift+Z`
  brings back a commit, a merge or a dropped stash. Discarded files go to the recycle bin first,
  uncommitted work is snapshotted before risky actions, and **Lost & found** brings back commits
  that are on no branch anymore.
- **Precise commits.** Stage whole files, hunks or single lines, with a diff that highlights
  changes within a line and can ignore whitespace.
- **It is just git.** No private repository format and no re-implementation of git. The app calls
  your `git` (2.40 or newer), so what you see is what the command line would do.
- **Light.** A Go backend in a native webview, not a bundled browser.
- **Your keys stay yours.** The app stores no passwords. Logins live in the Git Credential
  Manager, and the Claude and MCP secrets are encrypted per user with Windows DPAPI.

## What it does

### Stage and commit exactly what you mean

Changes are shown as a list or a folder tree, split into staged and unstaged. Click a line number
to stage or discard a single line, shift-click for a range, or stage a whole hunk. Diffs can be
unified or side by side, and show image changes too. Right-click a file for history, blame and
more. Amend the last commit, or let Claude propose a commit message in the style of the
repository.

Submodules get their own group, with **Initialize**, **Update** and **Open**, and a changed
submodule shows the commit before and after. A file stored in Git LFS shows up as an LFS object
with its size before and after, not as a pointer, and an image in LFS is shown as an image.
**Pull LFS files** fetches the real content, and you can see, take and release LFS locks on
lockable files. To sign your commits, pick an SSH key from `~/.ssh` in **Settings**, for one
repository or for all of them.

### History you can read

A commit graph with branches, tags and remote branches, and the full diff of every commit. Search
by message, author or path, or use **Search changes** to find the commits that added or removed a
piece of text or a regular expression (`git log -S`/`-G`). Next to each commit you see its CI
status from GitHub, GitLab or Forgejo/Gitea (such as Codeberg), recognised from the remote, and a
shield when it is signed. Right-click a commit to branch or tag from it, cherry-pick, revert,
check it out or reset (soft, mixed or hard, with an explanation of what you lose). Open a tag
for its details, create one with **Create tag…**, and sign an existing tag afterwards.

Every file has its own history and a blame view. Blame can skip the commits listed in
`.git-blame-ignore-revs`, follow **Moved lines**, and **Blame before this change** shows the
file as it was before a commit touched a line. Select some lines and choose **History of these
lines** to see every commit that changed just those lines (`git log -L`).

A **Hotspots** tab lists the files that change often, by many people or in many fixes, and the
diff in Changes says when you touch one. **Tour** gives a map of the folders from what the
history says, **Story** lets Claude tell how a file became what it is (every sentence points at
its commits), and the origin icon and **Agents** show which commits and how much of each folder
an agent wrote. With **Agent lanes** the branches of your agents have their own colour and
label in the graph. **Backport to…** copies a fix, or a range of commits, to a release branch on a new branch, without
touching your working folder, and a conflict is resolved in a tab of its own. A commit that already exists elsewhere under another hash is
recognised, also when you clean up branches. The diff can show files and blocks that only moved,
with the **Structure** switch.

**Compare** puts two branches, tags or commits side by side: the commits that only one of them
has, and the files changed since the merge base, like a pull request, or directly. Ctrl+click two
commits in History, or choose **Compare with…** on a branch or tag. The files can be shown as a
tree of folders, and the view refreshes itself when a branch or tag moves.

![The History view with a commit graph, branch and tag labels and the diff of the selected commit](docs/screenshots/history.png)

### Powerful git, made safe

**Interactive rebase** without editing a todo file: choose **Interactive rebase from here…** on a
commit, then reorder, reword, squash or drop the commits after it. Hunting for the commit that
broke something? Mark a good and a bad commit to start **bisect**, answer *good* or *bad* at each
step, or let the app **Run test command** on every step until it finds the culprit. No test command, only a symptom? Paste a small script and
**Find first bad commit with a script** runs the search in a throwaway worktree.

### Safety nets

**Lost & found** (`Ctrl+6`) shows the reflog of the last 30 days and marks the commits that are
on no branch anymore; **Restore as branch…** brings one back. Before a hard reset, a discard, a
branch switch, an interactive rebase or removing a worktree, and every ten minutes while a
repository is open, the app snapshots your uncommitted work. Snapshots are kept for seven days,
under **Snapshots** in Lost & found; the interval and retention are configurable, and the
worktrees of your other open repositories are covered too.

**Repository health…** looks for what trips git up on Windows: paths that are too long, names
that differ only in case, reserved names such as `aux`, line endings and large files. It explains
each finding in plain words and offers a fix where there is one, such as turning on long paths
for this repository only or renormalising line endings. It also runs by itself when you open a
repository, and it checks Unicode file names.

### Merge conflicts without the dread

When a merge stops, the app shows the conflicting files and opens a three-way merge editor: your
version, the base and theirs above an editable result. Take one side, both, or edit freely; the
editor is a real code editor with undo and search. When agents wrote the sides, each side shows
what it was asked to do. Not sure? Ask Claude for a suggestion per
conflict, with an explanation, and review it before you save.

![The merge editor showing our version, the base and their version above an editable result](docs/screenshots/merge-editor.png)

### Branches, stashes and sync

Clone a repository, with its submodules, or start a new one from the start screen. Switch,
create, merge and delete branches, see how far each is ahead of or behind its upstream,
and fetch, pull and push from the top bar. Fetching happens automatically in the background.
Stash changes with one click, and when git refuses to switch branches because your local changes
are in the way, the app offers **Stash and retry**: it stashes, retries and restores your work.

![The Branches view with local and remote branches, tags and upstream status](docs/screenshots/branches.png)

### The agent cockpit

Let Claude Code work in parallel in its own worktrees, and follow every agent in one overview:

- **What it is doing**: running, idle, or what the agent reports itself (*Working*, *Waiting for
  you*, *Done*, *Blocked*).
- **How far it is**: commits ahead and behind, and files not committed yet.
- **Where it will clash**: which files would conflict when you merge it, and which other agent
  changed the same files. It is calculated with `git merge-tree`, without touching a working
  directory. Two agents editing the same file right now show up before either of them commits.

From there you open an agent as a tab, start Claude Code in its worktree, merge it into your branch
with a merge commit, or remove it. **New agent…** creates a worktree and branch and starts Claude
Code in one step, optionally with a task. **Pull request** (or **Merge request** on GitLab)
pushes an agent branch and opens the request on your forge, and **Release…** in Branches picks
the next version and shows the release notes up front. Give the same task to up to three agents, compare their
attempts side by side and keep the best with **Pick this one**.

Set **Boundaries** for paths that agents should not touch without your OK, such as migrations or
CI config, each with a reason. Agents hear about a boundary before they edit, the cockpit marks a
worktree that crosses one, and merging it asks you to look first.

![The Worktrees view: two agents, one running, with the files and the diff it changed since it branched off main](docs/screenshots/worktrees.png)

### A merge queue for your agents

When an agent reports that it is done, the app test-merges its branch on the side, without
touching any working directory, and runs your test command on that merge. Claude can review it
at the same time. When a check fails, the queue hands the error to the agent by itself, a
limited number of times. Each card shows the tests, the review and *agent smells*: skipped or deleted
tests, silenced linters and type checkers, loosened config and emptied `catch` blocks. **Send to
agent** hands a failure back to the agent, in its terminal in the app or on the clipboard.

Before you merge, the merge dossier tells the whole story of the branch: what the agent was asked,
what it reported, the tests, the review and the smells, with a merge commit message that says
why. Release notes are made per merge, with the reason from that message. Merging fast-forwards to exactly the commit that was tested, and can be undone.

The dossier is also where you read the work. Files outside what was asked are labelled, and
Claude can compare the request with the diff. A fixed reading order with a read mark per file
and a one-sentence reason per file make a big diff readable. Select lines in Compare to comment,
and **Send to agent** hands the open comments back (each comment says whether it is addressed); **Compare with previous round** shows what the
agent changed since. **Run these** runs the tests that touch the diff first, **Check the tests**
flips comparisons on the changed lines to see whether any test notices (Go only), and **Try to
break it** starts a second agent that looks for a failing test. A build check warns when two
agent branches merge cleanly but do not build together.

What you reject teaches the next run: **Reject…** and **Note…** feed a list of lessons, and
**Suggest rules…** proposes lines for `CLAUDE.md` as a diff you apply yourself. A prompt
library keeps the tasks you gave and how they ended, per kind of task and model once there is
enough data, a **routine** such as *Fix newly failing
tests* only proposes a branch for the queue, and **Hand over…** puts a note together for a new
agent when one gets stuck. Agents can leave each other notes in a shared notebook, which you
can read and edit in **Settings**.

### Claude Code, connected

Turn on the MCP endpoint in **Settings** and Claude Code can read the open repository: status,
diffs, history, blame, stashes, branches, conflicts and the worktrees of your agents. Agents can
report their progress to the cockpit (through hooks, Claude Code does this on its own), ask who else is editing a file before they change it, and
read what the merge queue found on their branch. After a commit an agent records the question it
was working on, so History and Blame can show you **Why this commit** was made. If you want
Claude Code to act as well, enable the groups
you trust: stage, commit, switch branches, sync, stash, cherry-pick and revert, undo, or restore snapshots. Each
action asks for confirmation in the app and is written to the audit log. The endpoint only
listens on `127.0.0.1` and requires a token. The app also offers ready-made prompts such as
`review_staged`, `suggest_commit_message` and `resolve_conflict`, and read-only resources such as
`gitmx://status` that you can attach to a conversation.

### Claude in the app

Stuck in a merge that will not go away? Open the Claude panel, or choose **Let Claude fix this**
on an error. Claude investigates with read-only git commands, proposes a plan and only carries it
out after you approve. Right before it does, the app saves a restore point, and **Restore** puts
everything back. Pushing, deleting untracked files and dropping stashes ask once more. You can
also have Claude review your staged changes before you commit. It uses your own Anthropic API
key, and the app shows how many tokens a conversation used. Passwords and tokens in remote URLs are
removed before anything is sent.

**Show what is sent** displays the exact text of a commit-message suggestion, a review, a conflict
proposal, **Suggest rules…** or **Story** first, with what was removed marked. You can make that
mandatory per repository: every other function that sends repository text, such as the
conversation or the review in the merge queue, then refuses instead of sending. Small jobs
such as commit messages can go to a local model (Ollama, llama.cpp, LM Studio) so the diff stays
on your computer, with a clear warning if the address is another machine. And a box above the
commit panel warns when something you staged looks like a key or a password, with a search of
the history for a value that is already committed and a checklist for it. The merge queue flags a
possible secret in an agent branch, and the dossier can scan a whole branch.

### Keyboard first

Press `Ctrl+K` for the command palette: every command, branch and recent repository, one
keystroke away. Switch views with `Ctrl+1` to `Ctrl+6`, fetch, pull and push with
`Ctrl+Shift+F`, `L` and `P`, and commit with `Ctrl+Enter`. Open several repositories in tabs, and
pick up where you left off after a restart. There is a light and a dark theme.

![The command palette listing views, sync actions and branches](docs/screenshots/palette.png)

![The Changes view in the dark theme](docs/screenshots/changes-dark.png)

## Install

Windows 10 and 11 are supported today. Download the installer from the
[releases page](https://codeberg.org/MartijnSchimmel/git-client-mx/releases). It installs per
user, needs no administrator rights and keeps itself up to date: the app checks for a new
release shortly after it starts and then daily, verifies the download against `SHA256SUMS` (signed with the key built into the app)
and only installs when you choose **Update**. You can switch this off in **Settings**.

You need [git](https://git-scm.com/downloads) 2.40 or newer. Git for Windows includes the Git
Credential Manager that the app uses for HTTPS logins.

Linux and macOS are not supported yet: a few features (the recycle bin, the list of stored logins
and the encrypted secrets) are Windows-only for now.

### Build from source

You need Go 1.26, Node.js 24, git, and `wails3` v3.1.0
(`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`).

```bash
git clone https://codeberg.org/MartijnSchimmel/git-client-mx.git
cd git-client-mx
wails3 build        # produces bin/git-client-mx.exe
wails3 dev          # or run it with live reload
```

## Under the hood

An Angular 22 frontend (standalone components, signals, no zone.js) in a Wails v3 window, and a
Go backend that runs `git` with plain arguments, never through a shell. The Go services know
nothing about Wails, so the window and the MCP server use the very same code, and the whole
backend is testable with a plain `go test`. The project has Go tests, Vitest tests and
Playwright end-to-end tests, all running in CI.

## Documentation

- [User guide](https://martijnschimmel.codeberg.page/git-client-mx/): every feature explained
  page by page, with screenshots
- [Development and release guide](docs/ONTWIKKELEN.md): building, tests, CI, releases, credentials,
  MCP setup, the agent cockpit, shortcuts and the code layout (in Dutch)
- [Plan and design decisions](docs/PLAN.md) and [roadmap](docs/ROADMAP.md) (in Dutch)

The screenshots above come from a made-up demo repository and are generated with
`npm run screenshots` in `frontend`.

## License

Git Client MX is released under the [MIT License](LICENSE).
