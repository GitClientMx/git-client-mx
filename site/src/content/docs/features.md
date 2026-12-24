---
title: All features
description: Everything Git Client MX supports, and what it does not, in one list you can hold next to another git client.
tableOfContents:
  maxHeadingLevel: 3
---

This page lists what the app can do, so you can compare it with another git client. It is a checklist,
not an explanation: each section links to the pages that explain it. What the app does **not** do is at
[the end](#not-supported).

## At a glance

| | |
| --- | --- |
| Price | Free. No paid tier, trial or account |
| License | Open source, [MIT](https://codeberg.org/MartijnSchimmel/git-client-mx/src/branch/main/LICENSE) |
| Platforms | Windows 10 and 11, x64 and ARM64 |
| Git | Uses your own `git`, 2.40 or newer |
| Forges | GitHub (including Enterprise Server), GitLab (including self-hosted), Azure DevOps, Bitbucket Cloud, Forgejo, Gitea, Codeberg |
| Issue trackers | The forge's own issues; Jira Cloud, Jira Data Center and Linear read-only |
| AI agents | Claude Code |
| Interface | English; light, dark or system theme |
| Telemetry | None |

The AI features are optional. Where a feature needs something extra, the list says so:
**API key** is your own Anthropic API key (billed to you by Anthropic), **Claude Code** means Claude
Code has to be installed, and **MCP** means an MCP client connected to the app. Everything else works
without any AI.

## Changes and commits

Explained in [Stage and commit](../changes-and-commits/).

| Feature | Details |
| --- | --- |
| Staging | Whole files, folders, hunks or single lines |
| Discard | Files, hunks or lines; to the recycle bin, with a snapshot and undo |
| File lists | Flat list or folder tree |
| Diff | Unified or side by side, word-level highlighting, syntax colours, ignore whitespace |
| Moved code | A **Structure** view marks moved files and blocks, and whitespace-only changes |
| Image diff | Before and after side by side, also for LFS images |
| Commit | Summary and description, amend, commit template |
| Trailers | Co-authors, sign-off |
| Rewrite earlier commits | Fixup, and absorb: each staged hunk goes into the commit it belongs to |
| Commit grouping | Suggests how to split your changes over several commits |
| Hooks | Run as usual; a failure shows the output, with an option to skip |
| Ignore | Add to `.gitignore`, stop tracking, ask why a file is ignored |
| Secret warning | A staged line that looks like a key or password holds the commit until you remove it or mark it as not a secret |
| Commit message and review | Written by Claude (**API key**) or, for the message, by a local model |

## History, search and files

Explained in [History](../history/), [Blame and line history](../blame-and-line-history/),
[Compare](../compare/), [Search in files](../search-in-files/) and
[Repository insights](../repository-insights/).

| Feature | Details |
| --- | --- |
| Commit graph | Branches, tags and remote branches; hide, show only or pin a branch |
| Drag and drop | Drag a branch or commit onto a branch to merge, rebase or cherry-pick |
| Filters | Message, author, file or folder |
| Search changes | Commits that added or removed text or a regular expression (`git log -S` and `-G`) |
| Next to each commit | CI status, signature shield, links to issues |
| File history | Follows renames |
| Blame | Colour by age, commit or author; ignore revisions; moved lines; blame before a change |
| Line history | Every commit that touched selected lines or a function |
| Compare | Branches, tags or commits, from the merge base or directly |
| Search in files | `git grep` in one repository or in all open and recent ones |
| Browse files | The tree at any commit, with a code viewer and rendered Markdown; restore, save a copy, copy a permalink |
| Edit files | Small text files, in the app, with autosave and undo |
| Image viewer | Common image formats, including SVG |
| Hotspots | Files that change often, by many people or in many fixes |
| Repository tour | A map of the folders, built from the history |
| Agent origin | Which commits and folders were written by an agent |
| Why this commit | The question an agent was working on, kept as a local git note (**MCP**) |
| Ask and Story | Ask about the history, or have the story of a file told, with commits as sources (**API key**) |

## Branches, stashes, tags and sync

Explained in [Branches, stashes and syncing](../branches-and-sync/), [Get started](../getting-started/)
and the [Repository tab](../repository-tab/).

| Feature | Details |
| --- | --- |
| Clone | With submodules, partial or shallow; deepen a shallow clone later; pick from your forge repositories |
| New repository | First branch, `.gitignore` templates and licenses |
| [New project](../new-project/) | A wizard: goal, stack (Go, .NET, Java, Node.js, Python, PHP or your own template), generator, README, CI per forge, AGENTS.md, smoke test and first commit |
| Branches | Create, switch, rename, delete, orphan branch, quick switcher |
| Clean-up | Delete merged branches and branches whose remote is gone, locally and on the remote |
| Merge | Predicts conflicts first; squash, no fast-forward, prefer one side |
| Stashes | With untracked files; selected files, hunks or lines; apply, pop, drop, branch from a stash |
| Stash and retry | Offered when local changes block an operation |
| Tags | Lightweight, annotated or signed; push and delete, also on the remote |
| Release | Proposes the next version, shows release notes, tags and pushes, follows CI |
| Fetch, pull, push | With progress and cancel; fetch automatically in the background |
| Before you push | Shows what goes out, including possible secrets; push part of the commits |
| Force push | Only with lease, after showing the commits that would be lost |
| Remotes | Add, edit, rename, remove, prune; switch between HTTPS and SSH; move to another host |
| Export | Zip or tar archive, or a git bundle |

## Rewriting, conflicts and recovery

Explained in [Act on a commit](../history-actions/), [Interactive rebase](../interactive-rebase/),
[Bisect](../bisect/), [Merge conflicts](../merge-conflicts/), [Apply a patch](../apply-a-patch/),
[Diff and merge tool](../diff-and-merge-tool/) and [Lost & found](../lost-and-found/).

| Feature | Details |
| --- | --- |
| Interactive rebase | Drag to reorder; reword, squash, fixup, edit, drop; split commits; update stacked branches |
| Rebase | Onto a branch or tag |
| Cherry-pick and revert | Including merge commits, with a choice of parent |
| Backport | One or more commits to one or more branches, without touching your working folder |
| Reset and checkout | Soft, mixed or hard, with an explanation; detached checkout |
| Bisect | By hand, with your test command, or with a script; the script can be written by an agent (**Claude Code**) |
| Merge editor | Each conflict as a card in the editable result, with both sides in colour and the base on request; works for merge, rebase, cherry-pick and revert |
| Remembered resolutions | `rerere` on or off, use or forget a resolution |
| Conflict help | What each side was meant to do; a suggested resolution (**API key**) |
| External tools | Beyond Compare, KDiff3, Meld, WinMerge, VS Code or your own command |
| Patches | Apply from a file or the clipboard with a preview; copy or save a patch |
| Undo | `Ctrl+Shift+Z` for commits, merges, rebases, resets, discards, deleted branches, dropped stashes and more |
| Snapshots | Uncommitted work is saved automatically and before risky actions |
| Lost & found | Commits that are on no branch anymore, restored as a branch |

## Advanced git and repository care

Explained in [Submodules and LFS](../submodules-and-lfs/), [Signed commits](../signed-commits/),
[Git flow](../git-flow/), [Git config](../git-config/),
[Repository health](../repository-health/) and the [Command log](../command-log/).

| Feature | Details |
| --- | --- |
| Worktrees | Overview of all worktrees; new ones are created as agent worktrees; open, remove, prune |
| Submodules | Add, remove, initialize, update, sync, open; nested submodules; check on unsafe addresses |
| Git LFS | Readable diffs, track and untrack, pull, push, locks |
| Signing | SSH, GPG or X.509 for commits and tags, per repository or globally |
| Git flow | Features, releases and hotfixes, without the `git flow` tool |
| Git config | Every setting with the file it comes from (read-only) |
| Repository health | Long paths, case and Unicode collisions, Windows names, line endings, large files |
| Maintenance | Optimise, file system monitor, background maintenance, sparse checkout |
| Trust | Asks before using repository settings that can start programs in the background |
| Command log | Every git command the app ran; copy diagnostics with secrets removed |

## Forges and issue trackers

Explained in the [Repository tab](../repository-tab/), [Publish to a forge](../publish-to-a-forge/),
[Stacked pull requests](../stacked-pull-requests/), [Jira and Linear](../jira-and-linear/) and
[Across repositories](../across-repositories/). The forge is recognised from the remote.
"Forgejo" stands for Forgejo, Gitea and Codeberg.

| Feature | GitHub | GitLab | Azure DevOps | Bitbucket Cloud | Forgejo |
| --- | --- | --- | --- | --- | --- |
| CI status on commits and after a push | Yes | Yes | Yes | Yes | Yes |
| List CI runs, pull or merge requests | Yes | Yes | Yes | Yes | Yes |
| Create a request, with draft and reviewers | Yes | Yes | Yes | Yes | Yes |
| Labels on a new request | Yes | Yes | Yes | No | Yes |
| Merge, comment, reply, approve, comment on a line | Yes | Yes | Yes | Yes | Yes |
| Request changes | Yes | No | Yes | Yes | Yes |
| Read, create and close issues | Yes | Yes | Work items | No | Yes |
| Send the log of a failed CI job to an agent | Yes | Yes | Yes | Yes | Link and description only |
| Stacked requests for a chain of agents | Yes | Yes | Yes | Yes | Yes |
| Follow the release page after tagging | Yes | Yes | No | No | Yes |
| Publish a local repository | Yes | Yes | Private only | Yes | Yes |
| List your repositories when cloning | Yes | Yes | Yes | Yes | Yes |
| Upload an SSH signing key | Yes | Yes | No | No | Yes |
| Links to issues and file permalinks | Yes | Yes | Yes | No | Yes |

Merging and reviewing a request happens in the **Worktrees** view, not in the Repository tab.

## Working with several repositories

Explained in [Repository groups](../repository-groups/), [Across repositories](../across-repositories/)
and [Dossiers](../dossiers/).

| Feature | Details |
| --- | --- |
| Tabs | Several repositories open, restored at the next start |
| Groups | Open a set of repositories together and fetch them all |
| Across repositories | CI of the main branch, review requests, your requests, assigned issues, local state |
| Bulk actions | Fetch, move to another host, switch to SSH, set the default remote |
| Dossiers | One inbox of what is waiting for you, each item with the material and the decision; below it the open issues (start an agent from one) and the open pull requests of the forge |

## Parallel agents

Explained in [The cockpit](../agent-cockpit/) and [Learn from agents](../learn-from-agents/).

| Feature | Details |
| --- | --- |
| Own worktree per agent | With its own `agent/` branch |
| Overview | Who needs you, is ready or is working; ahead, behind and uncommitted files |
| Clash warning | Predicts merge conflicts and shows two agents editing the same file |
| Status and plan | What an agent reports itself, with the step it is on (**MCP**) |
| Terminals | Claude Code in the app, one tab per agent (**Claude Code**) |
| Start from an issue or failed CI run | (**Claude Code**) |
| Task queue | Prepare tasks and start them later |
| Routines | Run by hand, daily or after a merge, and only propose a branch; the built-in publish routine pushes main and tags to GitHub and Codeberg (**Claude Code**) |
| Best of N | Up to three attempts at one task, compared side by side, each with its own agent and model if you like (**Claude Code**, Codex, Mistral Vibe, Gemini CLI) |
| Stacked agents | One agent builds on the branch of another |
| Rewind | Files back to before an earlier prompt (**Claude Code**) |
| Boundaries | Paths agents should not touch without you; a warning, not a lock |
| Notifications | Windows notifications when an agent asks, is done or is blocked; pause them for an hour from the tray menu |
| Lessons | Reasons for rejected work, and suggested rules for `CLAUDE.md` (**API key** for the suggestions) |
| Work out a task | Claude turns rough or dictated text into goal, done when and open questions (**API key**) |
| Ask me questions first | The agent asks and waits before it changes anything |
| Model per agent | Default, Fable, Opus, Sonnet or Haiku when you start an agent; the app remembers your choice |
| Hand over | A note for a new agent when one is stuck |

## Checking agent work before it lands

Explained in [The merge queue](../merge-queue/), [Test ahead](../test-ahead/),
[Tests in WSL](../tests-in-wsl/) and [Review an agent's work](../review-agent-work/).

| Feature | Details |
| --- | --- |
| Local merge queue | Test-merges on the side and runs your tests on the result |
| Merges what was tested | Exactly that commit; tests again if anything moved |
| Test ahead | Tests the next branch on top of the one before it |
| WSL | Run the tests in WSL instead of Windows |
| Build check | Two branches that merge cleanly but do not build together |
| Agent smells | Skipped or deleted tests, silenced linters, loosened config, emptied `catch` blocks, new dependencies, possible secrets |
| Check new packages | On request: does a new package exist, how old is it, is it downloaded, does it run code on install |
| Known vulnerabilities | Added and changed package versions against an OSV database you download; compared on your computer |
| Merge dossier | Request, report, commits, tests, review and smells on one page |
| Scope | Marks files outside what was asked |
| Review comments | Comment on lines, send them to the agent, follow which are still open |
| Rounds | See what changed since the last round |
| Related tests | Runs the tests that touch the diff first (Go, JavaScript, TypeScript, PHP) |
| Mutation check | Changes your code to see whether a test notices (Go) |
| Try to break it | A second agent writes a failing test (**Claude Code**) |
| Try the branch | Set up and run it, with before and after screenshots |
| Review by Claude | Alongside the tests (**API key**) |

## Claude, MCP and dictation

Explained in [AI in the app](../claude-in-the-app/), [MCP](../mcp/),
[What Claude sees](../what-claude-sees/) and [Dictation](../dictate/).

| Feature | Details |
| --- | --- |
| Assistant | Investigates a problem, proposes a plan, runs it after your approval, with a restore point (**API key**) |
| MCP server | Claude Code and other MCP clients read the open repository; local only, with a token |
| MCP actions | Off by default, switched on per group, each call approved in the app or in the client, with an audit log |
| MCP prompts and resources | Ready-made prompts, and repository state as resources |
| Shared notebook | Notes agents leave for each other, per repository |
| Show what is sent | Read the exact text before it goes to Claude, and strike files or lines |
| Redaction | Recognised passwords and tokens are removed; pattern based, so not a guarantee |
| Local models | Ollama, llama.cpp or LM Studio for commit messages, branch names and task titles |
| Dictation | Speech to text on your own computer, in commit messages, the assistant, terminals and new agent tasks (Windows x64) |

## Interface, security and updates

Explained in [Shortcuts](../shortcuts/) and [Logins and privacy](../logins-and-privacy/).

| Feature | Details |
| --- | --- |
| Command palette | Commands, branches and recent repositories |
| Keyboard shortcuts | Changeable |
| Open from a terminal | `gcmx .` |
| Start with Windows | Optional, in the tray |
| Tray (Windows) | Closing the window keeps the app running; **Quit** in the top bar or the tray menu ends it |
| Tray menu | Agents waiting, Fetch now, New terminal, Settings, recent repositories, pause notifications, updates (see [Getting started](../getting-started/#the-tray-menu)) |
| Logins | Through git's credential helper; the app stores no git passwords |
| Stored logins and SSH keys | List, add, create and remove |
| App secrets | API keys and tokens encrypted with Windows DPAPI |
| Updates | Checks for new releases, verifies the signed checksum, installs when you choose; can be switched off |
| Installation | Per user, without administrator rights |

## Not supported

Check these if one of them matters to you.

- **macOS and Linux.**
- **Other languages** than English in the interface.
- **Other AI agents** in the cockpit than Claude Code.
- **Bitbucket Data Center.**
- **A bundled git.** You install git yourself.
- **A general terminal.** The built-in terminal is for agents and for setup and run commands.
- **Editing git config.** The app shows it, but does not change it.
- **Creating releases on a forge.** The app tags and pushes; your CI workflow makes the release.
- **Interactive rebase across merge commits.**
- **Diffs larger than 4 MB.**
- **Git subtree.**
- **An account or cloud sync.**
