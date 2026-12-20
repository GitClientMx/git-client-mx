---
title: Read your history
description: The History view shows every commit as a graph, lets you filter and search it, and shows who changed what and why.
---

## The problem

You want to know what happened in a project: who changed this file, when did that setting appear, did the
build pass on this commit? `git log` answers some of that, but it scrolls past in one long text column and
shows you nothing about how branches relate.

## The idea

Open **History** with `Ctrl+2`. The top half is the list of commits, newest first. The bottom half shows the
commit you picked: its message, the files it changed, and the diff of the selected file.

![The History view with the commit graph on top and the details and diff of the selected commit below](../../assets/screenshots/history.png)

### The graph

Each row is one commit: a dot on a line. The lines are the **lanes**. A lane is one line of history that is
running at that moment. When a branch splits off, a new lane appears; when branches come together in a merge,
two lanes join. Lanes are reused once they end, so the graph is only as wide as the number of branches that
run at the same time. Each lane has its own colour.

- A filled dot is a normal commit.
- An open dot is a merge commit (a commit with more than one parent).

Next to the message you see labels for the branches, tags and `HEAD` that point at that commit:

- A branch in the accent colour is a local branch. The one you are on is filled in.
- A branch with a remote in its name, like `origin/main`, is a remote branch. Hover a label to see what kind it is.
- A label with a `◆` is a tag.
- `HEAD` on its own means a [detached HEAD](../glossary/#detached-head).

A row can also carry a small CI mark, a shield, a bisect mark, or a small sparkles icon for a commit that was written in an agent
worktree. They are explained below.

To keep the list fast, the app loads commits in pages and fetches more as you scroll to the end.

One bar above the list holds everything, from left to right: what you look at, what you search for, and what you ask.

- **Commits** and **Hotspots** switch between the list and a table of the files that changed most often, by most
  people, or in most fixes.
- With **Commits**, your branch name and **All branches** choose which commits are listed (see below).
- The search field with **Filters** in it, and the number of commits on the right.
- **Ask Claude** and **Explore**, a menu with **Who wrote what** and **Tour of the repository**.

The Hotspots table, the Explore menu and the sparkles icon are explained in
[Get to know a repository, and who wrote what](../repository-insights/).

### Agent lanes in the graph

When you have [agent worktrees](../agent-cockpit/), the graph can show which branch is whose. The switches **Agent lanes** (on by
default, and remembered) and **Only agents** appear in the **Filters** panel, under **Agents**, when there is at least one agent worktree.

- With **Agent lanes** on, the tip of each agent branch gets a label with the name of the agent and its state (*Working*, *Waiting*,
  *In the queue* or *Landed*, and *on* the parent when it is a chain). The line of that branch has a colour of its own, from the tip down to where
  the branch split off. Click the label to open the [dossier](../review-agent-work/) of that branch, to read only.
- **Only agents** shows only the commits on agent branches, and hides the graph itself.

The colouring follows the first parents over as many commits as the branch is ahead of its base. A branch that merged other branches in may
be coloured a little too far. You cannot yet filter on a single chain of agents, and there is no line between a parent and a child branch.

### Hide branches, show one, or pin one to the left

With many branches (agents make a lot of them) the graph gets crowded. Right-click the label of a branch in the list. The menu has three choices:

- **Hide** leaves the branch out of the graph. A commit that is also on a branch you still see stays: hiding only means the branch is no longer a place where the list starts. A local branch is hidden together with the remote branch it follows, otherwise its commits and label would stay in view. The branch you are on can't be hidden.
- **Show only this** hides every other branch, except the one you are on (and the remote branch it follows). Tags stay.
- **Pin to the left** keeps the lane of this branch at the left edge of the graph, with the other lanes to its right. Right-click the label again and choose **Unpin from the left**. A pinned branch that is not at a branch tip, because it has been merged into another lane, goes where git puts it.

![The menu of a branch label, with Hide, Show only this and Pin to the left](../../assets/screenshots/history-branch-menu.png)

Above the list a chip says how many branches are hidden (*1 branch hidden*), with **Show all**. The chip is there while **All branches** is on; **Show all** makes every branch visible again and leaves the pins as they are.

![The history after hiding feature/station-search: a chip says 1 branch hidden, with Show all, and the commits of that branch are gone](../../assets/screenshots/history-hidden-branch.png)

The choice is remembered per repository, in the settings of the app, not in the repository itself. Nothing is changed in git: no branch is deleted or moved.

### Drag a branch or a commit onto a branch

You can do the common things by dragging, as in other Git clients. Drag the label of a branch, or a commit (grab it anywhere in its row except on a label), and drop it on the label of a **local branch**. The branch you can drop on gets an outline while the mouse is over it.

![Dragging the label of feature/station-search over the label of main: the label follows the mouse and main is outlined](../../assets/screenshots/history-drag.png)

Letting go does nothing by itself. A small menu opens at the mouse with what is possible:

- **Merge A into B** for a branch dropped on a branch.
- **Rebase A onto B** for a branch dropped on a branch. The rebase happens on A, so the app checks out A first. Remote branches can't be rebased, and are greyed out.
- **Cherry-pick abc1234 onto B** for a commit dropped on a branch. A merge commit can't be dragged; use its menu.

![The menu after dropping feature/station-search on main: Merge feature/station-search into main, or Rebase feature/station-search onto main](../../assets/screenshots/history-drag-menu.png)

Every choice is the same action as in the Branches view and the menu of a commit: the same confirmation (for a merge, whether it will conflict and whether to always create a merge commit), the same snapshot, and **Undo** in the same place. If the branch the action works on is not checked out, the menu says so (*The app switches to B first*). After your choice the app asks to switch, switches, and only then starts the action with its own confirmation. If the switch fails, for instance because of local changes, nothing else happens and the error is shown above the list. If you cancel the confirmation of the action itself after the switch, the branch stays checked out.

To change your mind, press **Escape**, release the mouse anywhere other than on a branch label, or click outside the menu: nothing happens. A small wobble of the mouse (less than 6 pixels) is a click, not a drag. Dragging only adds a way to start these actions: all of them stay in the right-click menus and can be reached with the keyboard.

### The details of a commit

Pick a commit and the bottom half fills in. On the left are two tabs, in a bar that lines up with the bar above the diff:

- **Files** (open by default, with the number of files): the list of files, each with a letter for what happened to
  it. For a merge, the list is "compared to the first parent".
- **Details**: the subject and the rest of the message, **Author**, **Date**, the full **Commit** hash, and its **Parent** or
  **Parents** (click a parent to jump to it). The **Committer** is only shown when it differs from the author. When an
  agent recorded why it made the commit, when the commit is signed, and when it was written in an agent worktree, that is here too.
  The tab you choose stays when you pick another commit.

  If the same change exists in another commit, **Same change in another commit** lists it, with the branches it is on (or *on no branch*).
  This is what you see after a rebase, a cherry-pick or a backport: the content is the same, the hash is not. Git compares the
  changes (the *patch id*), and the app only looks at commits with the same author and author date. A commit that was rewritten with another
  author date is not found.

Next to the details is the diff of the file you select. The buttons **History** and **Blame** above the diff show all commits that
  touched this file, and who last changed each line (see [Blame and line history](../blame-and-line-history/)).

**Actions**, at the right of the tabs, opens the same menu as a right-click on a commit; **Copy hash** is in it.

### Filters and search

The bar above the list narrows the commits. The filters combine: a commit has to match all of them.

- **Your branch name** or **All branches**: with your branch you only see the commits that lead to where you are now;
  with **All branches** you see every branch, remote branch and tag.
- **Search commit messages**: commits whose message contains the text.
- **Filters**, inside the search field, opens the panel **Find commits** under it, in groups:
  - *Who and where*: **Author** matches the author's name or email address; **Folder or file** shows only commits that
    touched this file or folder, such as `src/app`.
  - *In the changes*: **Added or removed** searches the changes themselves (see below).
  - *Agents*, with agent worktrees: the switches **Only commits of agents** and **Color the branches of agents**, and
    **Only one chain**.

  A field that is set gets a dot before its label and a ✕ to clear just that field. The heading and the button count what
  is on (*2 active*, *Filters · 2*). **Clear all** at the bottom removes every filter at once; the message search in the bar
  stays, and so does **Color the branches of agents**, which is a view setting and not a filter. **Done**, the ✕ at the
  top, a click outside the panel or `Escape` closes it.

The text fields are plain text, not case-sensitive. The app waits a moment after you stop typing before it searches.

Every active filter is shown as a chip under the bar, with a cross to remove it, and **Clear all** removes them all. So you
always see why the list is shorter, also with the panel closed. While a filter is active, the count on the right says
*no graph while filtered* and **the graph is hidden**: a filtered list has gaps, so lines between the commits would be
misleading.

#### Search changes

The message, author and folder filters look at the commit's label. **Added or removed**, in the Filters panel, looks
*inside* the changes: it finds commits where a piece of code was added or removed. That is the way to answer
"when did `retryLimit` appear, and when did it go?"

Next to the field is a switch with two modes:

- **Text** finds commits where the number of times your text occurs changes: it was added or removed. A commit
  that only moves the text around does not count. This is `git log -S`.
- **Regex** takes a regular expression (POSIX extended) and finds every commit that added or removed a *line*
  matching it. This is `git log -G`.

Both ignore upper and lower case. If git can't read your regular expression, the app shows git's explanation.

Searching inside changes has to read the diff of many commits, so it can take a while on a big repository.
While it runs the bar says "Searching changes…", with a running clock, how many commits have been checked (for example
"1,500 of 20,000 commits checked"), and **Stop**. If you stop, the commits found so far stay in the list.
When you scroll down for more results, the search carries on where it stopped instead of starting over. Searching
the history of a single file (**Folder or file** that is a file) is the exception: git can't count there, so you only see the clock. Files that match show a **match** label in the file list of the commit.

#### The history of one file

Right-click a file in the details and choose **History**, or use the **History** button above its diff. The app
opens this view with that path as the **Folder or file** filter and clears the other text filters. When the file exists
at `HEAD`, the list follows it across renames (`git log --follow`).

### CI status next to commits

If your remote lives on a forge, commits can show a small mark: a check (passed), a cross (failed) or a pulsing
dot (running). Hover it to read "CI passed", "CI failed" or "CI running". Click it to open that commit's CI page
on the forge in your browser: the checks on GitHub, the pipelines on GitLab, the commit on Forgejo, Gitea, Azure DevOps or Bitbucket. A
commit without a mark has no CI result, or the app could not find out.

The app asks the forge's API. It supports GitHub (including GitHub Enterprise Server), GitLab, Azure DevOps,
Bitbucket Cloud, and Forgejo or Gitea, such as Codeberg. It works out which one you use from the remote URL:

- `github.com`, `gitlab.com`, `dev.azure.com` (and `visualstudio.com`), `bitbucket.org` and `codeberg.org` are
  recognised by name.
- For any other host, the app asks the server once which API it speaks (GitLab, Forgejo/Gitea or GitHub
  Enterprise) and remembers the answer.
- For Azure DevOps the app needs a personal access token that you store for `dev.azure.com` in the app; it does
  not use the login git has.

Which remote counts: the remote of your branch's upstream, or `origin`, or the only remote there is. If a
repository has several remotes and none of those apply, there is no CI mark.

Some things to know:

- Commits that are not on the remote yet get no mark.
- For an `https` remote the app uses the token git already has for that address. It never asks you for one for
  this. Bitbucket is the exception: there it only uses a token you add under **Settings → Credentials → Forge tokens**. If the forge needs a login you don't have, you see no marks and no error.
- Results are cached: a final result for ten minutes, a running one for fifteen seconds. A failure to reach the
  forge never shows up as an error.

### Signed commits

A small shield means the commit is signed. It is green when git could verify the signature, grey when it is
signed but git can't verify it, and red when the signature is bad or the key is revoked. The details of a
commit explain which one it is, and why. See [Signed commits](../signed-commits/).

### Why this commit

When a commit was written by an AI agent that reported its intent, the details show a **Why this commit**
block: the question the agent was asked to solve and how it went about it. It is recorded by the agent through
the app's [MCP server](../mcp/) (the `record_intent` tool) and stored as a git note on your machine. Notes are
not pushed unless you choose to: **Release…** can push them and put the questions in the
[release notes](../branches-and-sync/#release-a-version), and only then. Commits made by hand have no such block.

### Compare two commits

`Ctrl+click` a second commit to select two, then right-click and choose **Compare** (it names both hashes). With
one commit selected, **Compare with** and your branch name in the same menu compares it with your current branch. See
[Compare](../compare/).

### Ask about this repository

**Ask Claude** in the bar opens a box where you can ask when or why something changed, for example *When did the retry
logic change, and why?* Claude looks through the history with read-only git commands (`log -S`, `blame`, `show`, `notes`) and
answers with the commits it used. Click a commit under **Based on** to see it in History. **Cancel** stops a question that is
still running.

- **It only looks.** Every command goes through the same check as the panel AI assistance, and anything that would change the
  repository is refused.
- **No source, no answer.** The app checks every commit the AI names against the repository and takes the subject, author
  and date from git itself. If no real commit is left, you get no answer, only the message that the AI found nothing to base
  one on. If the history does not say why, the answer should say so.
- **What leaves your computer.** The commit messages, notes and changes Claude reads are sent to Anthropic, after the app
  removed passwords and tokens. You need an API key under Settings, as for the other Claude functions.

This is one question and one answer, not a conversation.

### Links to issues

A reference like `#123` in the subject or the description of a commit is a link to that issue on the forge of the
repository (GitHub, GitLab, Forgejo or Gitea, Codeberg). Click it and the issue opens in your browser. Keys of another
tracker, like `PROJ-45` for Jira or Linear, need a one-time setting: run **Issue trackers…** from the command palette
(`Ctrl+K`) and add the prefix and the address of an issue, with `{id}` where the key goes, for example
`https://jira.example.com/browse/{id}`. The setting is per repository and stays in the app.

Hover a `#123` link and the tooltip shows the title and whether the issue is open or closed. The app asks the forge once
per issue; a private repository needs a login for it, like the other forge features. A `PROJ-45` key has a title too once
you connect the tracker with an API key: see [Jira and Linear issues](../jira-and-linear/).

To start an agent on an issue, run **New agent from issue…** from the command palette (`Ctrl+K`). Type the number (`12`,
`#12`) or paste the address of the issue. The New agent dialog opens with the issue as a card at the top (its state,
number and title, and **Open issue ↗**), the name `issue-12`, and the title, description and address of the issue as
the task. Read it before you start: the text comes from the issue, so anyone who can edit the
issue can influence what the agent is asked to do.

You can also start from the list: pick an issue in the [Repository tab](../repository-tab/#an-issue)
to read it, then **New agent on #12…**.

### Browse the files of a commit

**Browse files**, in the **Look up** menu, shows the folders and files as they are in the latest commit of your branch,
without checking anything out. To see them as they were in an older commit, right-click that commit in History (or a file
in its details) and choose **Browse files**.

- **The header** says which commit you look at: *As they are in the latest commit on main · "Fix the low tide detection" ·
  12 min ago*. The commit is a button with a menu: the latest commit, **Pick a commit in History…** and **Copy commit hash**.
  An older commit colours the header amber and says how far behind it is (*31 commits behind main*), with **Back to the
  latest**. **Tour of the repository** is on the right.
- **The bar** has **Back**, **Forward** and **Up** (`Alt+Left`, `Alt+Right` and `Backspace`), the path, where every part is
  a button, and **Filter this folder** (or **Find in this file** when a file is open, which marks the lines that match).
- **On the left** the tree **Files**: the folders of the commit and then its files, both by name. Open a folder with its
  arrow, click it to go there; click a file to open it in the middle, so you go from file to file with one click. The open
  file is marked and its folders are open, also when you got there from a link. With the keyboard: the up and down arrows
  walk the lines, `Right` opens a folder, `Left` closes it or goes to the folder above, and `Enter` opens. A folder with
  more than 500 entries shows the first 500 and a line **and N more: open the folder**. Drag the line next to the tree to
  make it wider or narrower.
- **In the middle** the folder, with **Name** and **Size** (click a header to sort, click again to reverse; folders stay
  on top; folders are yellow, as in Explorer) and a **Warm** or **Hot** chip for a [hotspot](../repository-insights/). Click a line to select it, double-click
  it (or press `Enter`) to open it. The arrow keys, `Home` and `End` move the selection.
- **On the right** what you selected, or the folder itself: its buttons, **Since this commit** (when it changed after this
  commit), **Last changed**, a card when it is a hotspot (or the hottest files of a folder), and the facts.

The buttons on the right are **Open**, **Open in editor**, **Blame** (as of this commit) and **History**. When the file or
folder changed after this commit, the first button is **Changes since then**, which opens Compare. The **⋯** menu has
**Restore this version…**, **Save a copy…**, **Story**, **Who wrote what**, **Copy path**, **Copy contents** and **Copy
link to this version**.

**Right-click** a line, in the list or in the tree, for what you can do with it on disk:

- **Open terminal here** opens a shell in that folder (for a file: the folder it is in), in the terminal panel of the app.
  **Open terminal window here** does the same in a real terminal window.
- **Show in Explorer** opens the folder in Explorer, or opens the folder of a file with the file selected.
- **Delete…** asks first, then moves the file or folder to the trash. Git sees it as a deleted file, so it shows up under
  **Changes**, where you stage and commit the deletion or undo it with **Discard**. Delete only works in the latest commit, because
  only that one is on disk; in an older commit the item is greyed out. The list itself still shows the file: it shows the commit,
  not your working folder.

Open a file to read it with line numbers, in the code view that editors such as VS Code use. The colours follow the file extension (Go, TypeScript and JavaScript, Python, Rust, Java, C and C++, C#, CSS and
SCSS, HTML, XML, JSON, Markdown, shell, PowerShell, YAML, SQL, PHP, Ruby and more); an unknown extension stays plain text.
The colours switch with the theme of the app. Long lines are not wrapped; scroll sideways.

- **Fold** a block with the arrow that shows next to the line numbers when you point at them.
- **Find in this file**, in the bar, marks the lines that match and scrolls to the first one.
- **Copy** with `Ctrl+C`, or right-click for **Copy** and **Select all**.

### Look at an image

A PNG, JPEG, GIF, WebP, AVIF, BMP, ICO or SVG file shows as the image itself, on a checkered background so you see
which parts are transparent. It is made to fit and never shown larger than it is. Below it are its width and height and
the size of the file; the dimensions are also under **Facts** on the right.

- **Actual size** shows it 1:1, with scroll bars when it does not fit; **Fit** goes back.
- **An SVG is text too**, so above it is a switch **Image | Source**. **Source** is the same view as any other text file,
  so on the latest commit you can edit it there. Scripts in an SVG do not run.
- On the latest commit you see the image as it is in your working tree, and it reloads when something else changes it.
- An image over 8 MB is not shown. An image in Git LFS that has not been downloaded says so: use **Pull LFS files** in
  Changes to get it.

### Read a Markdown file

A Markdown file (`.md`, `.markdown`), such as a README, shows rendered: headings, lists with tasks, tables, quotes,
links, images and code blocks in colour. Above it is a switch **Preview | Source**; **Source** is the same view as any
other text file, so on the latest commit you edit it there, and **Preview** shows what you typed.

- **A link** to a file or folder in the repository opens it here, in the same commit. A link to a heading (`#usage`)
  scrolls to it. A web address opens in your browser. Anything else, or a file that is not in this commit, says so.
- **Images** from the repository show, from your working tree on the latest commit. Images from the web, such as badges,
  are not loaded; you see their text instead, so a README cannot tell anyone that you read it.
- **HTML** in the file never runs: a block of HTML shows as its source, and of tags within a line only `<br>` counts.
- **Find in this file** is in **Source**.

### Edit a file

On the latest commit, a file opens as it is in your working tree, so with the changes you have not committed yet, and
you can type in it right away. There is no Save button: what you type is saved when you pause, when you leave the file
and when you switch to another window (`Ctrl+S` saves at once). The change shows in Changes like any other, and
**Undo** takes back the whole run of saves.

- A change made elsewhere, in another editor, a terminal or by an agent, shows in the open file right away.
- When the file changed on disk while you had text that was not saved yet, the app does not save over it. It says
  **Not saved** above the file and offers **Reload file**; copy your text first if you want to keep it.
- Only files that git tracks, as UTF-8 text up to 2 MB, can be edited. Older commits are read-only.
- In a file you can edit, **Tab** types a tab (`Ctrl+M` switches it to moving the focus), and `Alt+Left` and `Alt+Right`
  still take you back and forward.
- In a read-only file, **Tab** moves the focus out of the file, **Shift+Tab** back into it. The arrow keys move through
  the text; `Backspace`, `Alt+Left`, `Alt+Right` and `Alt+Up` still take you up, back and forward.

A binary file that is not an [image](#look-at-an-image), or a text file over 2 MB, is not shown; the page says so.

**Open in editor** saves the file as it was in that commit to a temporary folder, read-only, and opens it in your editor.
A change you make there goes nowhere. Choose the editor under **Settings → Editor and tools → Editor**: a command such as `code`
or `"C:\Program Files\Notepad++\notepad++.exe"`, to which the app adds the file. Leave it empty to use the program
Windows knows for that file type. There is no shell, so a `&` in the command is just text.

**Search in files** (`Ctrl+Shift+S`) looks through the files of the current working folder, or of all open and recent
repositories, as you type. The buttons in the field match case (**Aa**), whole words (**ab|**) or a regular expression
(**.\***); **In** narrows it to folders and patterns such as `src/, *.ts`, and a `!` leaves something out (`!*.spec.ts`).
The chips under the field keep one folder or one file type. Pick a match to see the lines around it and who last changed
that line; **Enter** opens it in Blame on that line, **Ctrl+Enter** opens the file itself in your editor, and the arrow keys
step through the matches.

![Search in files for station: on the left the matches per file with their counts and chips per folder and file type, on the right a match in src/tides.ts with the lines around it, who last changed it, and the buttons Open in Blame, Show in Browse files, History of this file and Open in editor](../../assets/screenshots/search.png)

### What else you can do with a commit

Right-click a commit for branch, tag, cherry-pick, **Backport to…**, revert, reset, interactive rebase and bisect actions. **Backport to…** can send the commits to several target branches at once (**Also backport to**), shows which other branches already have the same change under another hash, and can run the repository's tests on each result. See
[Actions on a commit](../history-actions/).

### Cherry-pick or revert a merge commit

A merge commit has more than one side, so git needs to know which one to compare with. Choose **Cherry-pick
merge onto …** or **Revert merge…** and pick a parent. **Parent 1** is the branch that was merged into, which
is what you want nearly always: it stands for everything the merged branch brought.

After reverting a merge, git still counts the merged commits as merged. Merging that branch again does not
bring them back; revert the revert for that.

### Ask, Story and the tour

Besides **Ask Claude**, Claude can tell the **Story** of a file from Browse files, and **Tour of the repository** gives a map of the
folders without Claude. See
[Get to know a repository](../repository-insights/).

## Under the hood

The list is `git log --date-order --decorate=full`, with `--branches --remotes --tags` when **All branches**
is on (and `--exclude=<branch>` in front of them for each hidden branch). The filters are `--grep`, `--author` and `-- <path>`, all with `--fixed-strings` and
`--regexp-ignore-case`. **Search changes** adds `-S<text>` or `-G<regex>`. The details are `git show
--no-patch`. CI status is read from the forge's HTTP API, not from git.

## When it goes wrong

- **No commits found, but you know it exists.** Check that **All branches** is on, and clear the filters one
  by one. A path filter also hides everything outside that path.
- **Search changes is slow.** Narrow it with a **Path** or **Author** first, or press **Cancel**.
- **The regex gives an error.** Git uses POSIX extended expressions. Escape characters such as `(` or `.` with a
  backslash if you mean them literally, or switch to **Text**.
- **No CI marks.** The commit may not be pushed, the remote may not be a supported forge, or the forge may
  need a login that git does not have yet. See [Logins and privacy](../logins-and-privacy/).

## Related

- [Actions on a commit](../history-actions/)
- [Compare](../compare/)
- [Blame and line history](../blame-and-line-history/)
- [Signed commits](../signed-commits/)
- [Branches, stashes and syncing](../branches-and-sync/)
