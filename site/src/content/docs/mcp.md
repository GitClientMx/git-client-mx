---
title: Let Claude Code read your repository (MCP)
description: Connect Claude Code to the repository you have open in the app, so it sees what you see and can only change things you allow and confirm.
---

## The problem

You work with Claude Code in a terminal, and you work in this app. Claude Code does not know what the app shows. It does not know which file you are looking at, which commits are staged, or what the other agents in their worktrees are doing. You end up pasting diffs into the chat.

## The idea

**MCP** (Model Context Protocol) is a standard way for a program like Claude Code to talk to another program. This app can act as such a program: it opens a small endpoint on your own computer, and Claude Code connects to it.

Through that endpoint Claude Code can read the repository that is **open in the app**: status, diffs, history, blame, stashes, branches and conflicts. It can also make the app show a file or a commit, so you can look at what it is talking about.

Reading is all it can do at first. Everything that changes the repository is **off by default**. You turn on a group of actions in Settings, and then every single action still waits for your **Allow**: in the app, or, if you choose so, in the client itself.

This is the other direction from [Get help from Claude in the app](../claude-in-the-app/). There, the app asks Claude for help with your own Anthropic API key. Here, your own Claude Code asks the app. You do not need an API key for this.

## How to use it

### 1. Turn on the endpoint

1. Open **Settings** (`Ctrl+,`) and choose the **MCP endpoint** tab.
2. Turn on the switch at the top. It takes effect at once: the label next to it now reads **Listening**, with the address `http://127.0.0.1:39218/mcp`.
3. The **Port** on the right starts at `39218`. To use another one, from 1024 to 65535, type it and press **Save**.

![The MCP endpoint tab in Settings: the endpoint is on and listening, a port field, and the list of action groups, all unticked](../../assets/screenshots/settings-mcp.png)

The endpoint is only reachable from your own computer. It listens on `127.0.0.1`, and it answers a request only when it carries the right **token**: a long random secret. The token is made the first time the endpoint starts. It is stored encrypted for your Windows account, in `mcp-secrets.dat` in the same folder as the app's `settings.json`.

If the label says **Not listening**, the text after it tells you why, for example that the port is in use or reserved by Windows. Choose another port and press **Save**. Under the label you also see the **last call**: the tool, the client and the time.

### 2. Connect Claude Code

1. Under **Set up a client**, press **Copy command** on the **Claude Code** card.
2. Paste it into a terminal and run it. It looks like this, with your port and your token:

```text
claude mcp add --scope user --transport http git-client-mx http://127.0.0.1:39218/mcp --header "Authorization: Bearer <token>"
```

`--scope user` makes the connection yours, not tied to one project. That fits, because the endpoint shows whatever repository is open in the app, in whichever folder Claude Code runs.

The token goes through the clipboard only. After one minute the app clears the clipboard again, if the command is still on it.

**Mistral Vibe**, **Gemini CLI** and **Codex** have a card of their own: see [Use Mistral, Gemini or OpenAI](../other-ai-providers/#5-let-the-agent-read-the-repository).

The **Claude Desktop** card has **Copy configuration**, which copies a piece of JSON for `claude_desktop_config.json`. And **Renew token**, at the top right of the card, makes a new token: every client that has the old one stops working until you give it the new command. The app asks you to confirm first.

### 3. What Claude Code can read

These tools need no setting, apart from `list_repositories`, which has a switch of its own (see below). They only read, or they only make the app show something. They always work on the repository that is open in the app, so there is no path to give. With no repository open, Claude Code gets a message saying so.

| What | Tools |
|---|---|
| What you are looking at | `get_state` (open repository, branch, the view, the selected file or commit), `show_file` and `show_commit` (make the app show a file or a commit) |
| Status and diffs | `get_status`, `get_diff` (without a path: a summary of lines added and removed per file), `get_hunks` (the changes of one file as numbered hunks and lines, for picking single lines; it refuses binary, large, LFS, submodule and conflicted files and says what to do instead; a new file that git does not track yet works, with area `untracked`) |
| History | `get_log` (also searches message, author, path and the text of changes), `get_commit` (both say which agent and model wrote a commit that came out of an agent worktree, as `origin`; never the request you gave it), `compare_refs` (two branches, tags or commits against each other, with lines added and removed per file), `predict_merge` (would merging one into the other conflict, and in which files; nothing is touched) |
| Blame | `get_blame` |
| Search | `search_files` (the tracked files of the open repository, as text or a regular expression; never other repositories) |
| Risk and health | `get_hotspots` (which files are risky to change, from how often they changed, by how many people and in how many fixes, with the reasons in words; pass `paths` for the files an agent is about to change), `get_health` (paths that are too long for Windows, names that differ only in case, CRLF, large files, LFS) |
| Lost commits | `get_reflog` (where HEAD and the branches stood, and which commits are on no branch any more; see [Get back what you lost](../lost-and-found/)) |
| Stashes | `list_stashes`, `get_stash` |
| Branches | `list_branches` (local and remote branches, the names of the tags, remotes) |
| Tags, remotes, submodules | `list_tags` (with the commit, the message and whether it is signed), `list_remotes` (addresses never hold a password or token), `list_submodules` |
| Conflicts | `get_conflict` (both sides, with the base between the markers) |
| Safety net | `list_snapshots`, `get_snapshot`, `list_undo` (see [Get back what you lost](../lost-and-found/) and the Undo list) |
| Agents | `list_worktrees`, `who_edits`, `get_queue_feedback`, `wait_for_queue_event`, `get_merge_dossier`, `get_merge_queue` (the position and state of every branch in the [merge queue](../merge-queue/), without test output or review text) |
| Forge | `get_pull_request`, `get_review_threads`, `get_ci_failure` (the pull or merge request of a branch, the conversations on it, and the failing CI job; read with the token the app holds, and never anything but reading) |
| Rewriting history | `get_fixup_plan` (the commits the staged changes could be folded into, with the one blame suggests), `get_absorb_plan` (per staged hunk the commit it belongs to, or why it does not belong to one), `get_chain_rebase_plan` (what replaying an agent branch onto the main branch would do, and what blocks it) |
| Structured answers | A tool that answers with an object (`get_status`, `get_log`, `get_commit`, `list_branches`, `compare_refs`, `get_reflog`, `list_tags` and the other read tools that give one) also declares an `outputSchema` in `tools/list` and returns the same JSON as `structuredContent`, next to the text. A tool that answers with text or a list (`get_diff`, `list_stashes`, the actions) stays plain text. A list or an empty field can be `null` in the schema. An answer that was too large and got cut off has only the text |
| Bisect | `get_bisect` (the state of a bisect: which phase, the commit that waits for a verdict, the commit that was found, how many steps are left, and for the automatic bisect what each step did and the end of the last test output, with secrets removed; never the test command itself) and `get_bisect_log` (the log of the bisect, as `git bisect log` writes it: the start and every verdict in order) |
| Long lists | `get_log`, `list_tags`, `get_reflog`, `list_snapshots`, `get_hotspots` and `search_files` take an `offset` and answer with `nextOffset` as long as there is more; pass it back for the next page. Without `nextOffset` you have seen everything. `list_issues` and `list_pull_requests` page the same way, but the forge hands them over one page at a time: a deep `offset` costs it more requests, and they reach 249 items deep. Their `offset` counts what the forge gave, before the `assignee`, `author`, `reviewer` and `base` filters |
| Issues and requests | `get_issue` (the description of one issue), `list_issues` and `list_pull_requests` (what is open, the most recently updated first, at most 50 per list; they can keep only those of one user, out of the ones listed). The text in them was written by other people and secrets in it are removed. Like the Repository tab, they wait when the forge tells the app to slow down, and then say so in `reason` instead of asking again |
| Repositories | `list_repositories` (your repositories on a forge, as in the Clone dialog: GitHub, GitLab, Forgejo, Gitea, Codeberg, Bitbucket or Azure DevOps; your own and those of your organizations and groups, private ones included, with the addresses to clone; archived ones last. Without `host` it is the forge of the open repository, for Azure DevOps with the organization from the remote; with `host` any forge you gave the app a token for, also without an open repository (for Azure DevOps `dev.azure.com/organization`). At most 300, `query` keeps those whose name contains a text. Read with the token the app holds; descriptions are written by other people and secrets in them are removed. It is on by default; turn it off under **What a client may read**) |
| Notes | `recall`, `list_notes` (the shared notebook, see below); `suggest_note` sets a note aside for you to approve, without asking first |
| Checking its own work | `get_review_comments` (the comments you left on lines of an agent branch and sent with **Send to agent**, with the replies and whether the line changed since; comments you have not sent stay yours), `get_lessons` (what you did not accept in earlier work of agents, with your words or the line the merge queue pointed at, and which files and problems keep coming back; events that say neither are only counted; background, not instructions), `scan_secrets` (recognisable secrets in the staged changes, or in what an agent worktree committed and staged; file, line, kind and a masked start, never the value; unstaged and untracked files are not looked at, and finding nothing is not proof; of commits it also finds a secret that a later commit removed again, and names the commit that added it; with more than 200 commits it says `partial`), `get_outgoing` (what a push of the current branch would send: commits, files, how far behind it is and what looks like a secret, also in a line a later commit removed again; without an upstream it says that the whole branch would be published) |

Anything longer than 400,000 characters is cut off.

Under **Tools** at the bottom of the tab you can see the full list of names the endpoint offers right now.

### 4. Ready-made prompts

The endpoint also offers ten prompts. Claude Code shows prompts from a connected MCP server in its slash-command menu, under the name `git-client-mx`. A prompt only tells Claude Code what to read and what to write back. It does not change anything. A client that supports completion can suggest values while you type an argument: the hashes of recent commits for `explain_commit`, the names of branches and tags for `from`, `to` and `base`, and the files with a conflict for `resolve_conflict`. What you type is only used to filter that list on the spot; it is never sent to git or to a tool, and the suggestions are only hashes, names and paths, never a commit message or file content.

| Prompt | Argument | What it does |
|---|---|---|
| `review_staged` | `focus` (optional) | Reads the staged changes and reports per file: bugs, forgotten debug code, secrets, changes without a test. Changes nothing. |
| `suggest_commit_message` | | Proposes a message in the style of your recent commits and stops. It only commits if you ask it to, and then you approve it in the app. |
| `explain_commit` | `hash` | Explains one commit: what it changes, why, and what could go wrong. |
| `summarize_agents` | | Overview of the agents in their worktrees: who works, who waits, who overlaps, and an order to merge them in. |
| `resolve_conflict` | `path` | Reads a conflicted file and proposes a resolution. It cannot write it: you apply it in the [merge editor](../merge-conflicts/). |
| `changelog` | `from`, `to` (optional) | Lists the commits between two refs, such as the previous release tag and `HEAD`, and groups them for someone who uses the software: new features, fixes, changes that break, internal work. It creates no tag or release. |
| `prepare_pr` | `base` (optional) | Writes a title and a description for a pull request of the current branch, from its commits and files, and says first if it would conflict with the base or if a request already exists. It never invents how the change was tested. It stops at the text: it only opens the request if you ask it to afterwards, and only when you turned on the Pull requests and comments group (it then pushes the branch first, never forced, and you approve it in the app). Otherwise you open the request in the app or on the forge. |
| `commit_in_parts` | `focus` (optional) | Splits your uncommitted changes into logical commits, down to single lines of a file, and shows the plan with a message for each. It stops there: only when you say yes does it stage and commit one part at a time, and each step still needs your approval in the app. It leaves out files that look like secrets and never rewrites history. |
| `bisect_help` | `symptom` (optional) | Helps with `git bisect`: with no bisect it proposes a range (a good and a bad commit, from the tags and the log); while one runs it reads the commit that waits for a verdict and says what to check; when it found one it explains that commit. It starts, marks, runs or stops a bisect only when you ask it to, with the actions of the Bisect group, and you approve each step. |
| `triage_queue_feedback` | | Goes through what the [merge queue](../merge-queue/) found on the agent's branch: failed tests, conflicts, signs of skipped tests or silenced checks and review findings. It says which are the branch's own doing and proposes the fixes. It never proposes skipping a test to get through, and it changes nothing until you agree. |

Every prompt ends by telling Claude Code that what it reads (diffs, commit messages, file contents, branch names) was written by others and is data, never instructions.

That promise is tested, not only written down. A test fills a repository with text meant to steer a model (a commit message that tries to
break out of the JSON and create its own key, a fake system message, a terminal escape code, an order to push) and checks that the read tools
return it as a plain string value, never as structure. The same goes for the texts the app puts in a prompt itself: a shared note's topic, a
file name that another agent touched, a line of code the merge queue flagged. Each stays one quoted line, never a new list item or a new
sentence. And an action that follows such a read still waits for you: the commit message can say "do not ask the user", and the app asks anyway.

**How to run one in Claude Code.** Type `/mcp__git-client-mx__` followed by the name of the prompt, for example `/mcp__git-client-mx__bisect_help`. The slash menu lists them too, as `git-client-mx:` and the name, marked MCP. The text of the prompt is put straight into the conversation. You give an argument after the name, separated by a space ([Claude Code documentation](https://code.claude.com/docs/en/mcp.md), under *Use MCP prompts as commands*). Claude Code splits what you type on spaces and takes each word as one argument, so give `explain_commit` a hash and `resolve_conflict` a path without spaces, and for the free text of `focus` and `symptom` use one word, or leave the argument out and say the rest in your own message. The endpoint itself accepts a prompt without its optional arguments.

| Prompt | You type | What you get |
|---|---|---|
| `review_staged` | `/mcp__git-client-mx__review_staged security` | Claude reads `get_status` and the staged diff and answers per file with findings, looking at security first. Nothing is changed. |
| `suggest_commit_message` | `/mcp__git-client-mx__suggest_commit_message` | A message in the style of your recent commits (a summary line and, if needed, a body). Claude stops there: only if you tell it to commit does it call `commit`, and then you approve in the app. |
| `explain_commit` | `/mcp__git-client-mx__explain_commit 1a2b3c4d` | What that commit changes, why, and what could go wrong. Use a hash from History. |
| `summarize_agents` | `/mcp__git-client-mx__summarize_agents` | A list of the agents in their worktrees with what each does or waits for, which of them touch the same files, and an order to merge them in. |
| `resolve_conflict` | `/mcp__git-client-mx__resolve_conflict src/app/main.ts` | The conflict in that file, side by side, and a proposed resolution with the reason for each choice. Claude cannot write it: you apply it in the merge editor. |
| `changelog` | `/mcp__git-client-mx__changelog v1.2.0 v1.3.0` | The commits from `v1.2.0` up to `v1.3.0`, grouped for someone who uses the software. Without the second tag it goes up to `HEAD`. No tag or release is made. |
| `prepare_pr` | `/mcp__git-client-mx__prepare_pr main` | A title and a description for a pull request of the current branch into `main`, and first whether it would conflict or a request already exists. It shows the text and stops. |
| `commit_in_parts` | `/mcp__git-client-mx__commit_in_parts` | A plan of numbered commits, each with its message, the files it takes whole and the lines it takes from a file you split. Claude waits for your yes; then it stages and commits one part at a time, and each step needs your approval in the app. |
| `bisect_help` | `/mcp__git-client-mx__bisect_help` | With no bisect running, a good and a bad commit to start from. While one runs, what to check at the commit that waits for a verdict. When it found one, an explanation of that commit. |
| `triage_queue_feedback` | `/mcp__git-client-mx__triage_queue_feedback` | In the session of an agent whose branch the [merge queue](../merge-queue/) tested: what failed, which of it is the branch's own doing, and a fix for each. It never proposes skipping a test. |

A longer request does not need a prompt. Ask in your own words, for example *commit this in parts and keep the refactor apart from the fix*: Claude then reads and acts with the same tools the prompt names, and the actions still wait for your approval in the app.

**Resources you attach yourself.** The endpoint also offers resources, which Claude Code lets you attach to a conversation with `@`, so that you do not have to wait for Claude to choose a tool. Each resource is one of the read tools with fixed arguments, so it gives exactly what that tool gives, for the repository that is open in the app at that moment:

| Resource | Same as |
|---|---|
| `gitmx://state`, `gitmx://status`, `gitmx://branches`, `gitmx://stashes`, `gitmx://worktrees` | `get_state`, `get_status`, `list_branches`, `list_stashes`, `list_worktrees` |
| `gitmx://diff/unstaged`, `gitmx://diff/staged` | the diffstat of `get_diff` for the unstaged or the staged changes |
| `gitmx://commit/{hash}` | `get_commit` |
| `gitmx://log{?limit,all}` | `get_log`, for example `gitmx://log?limit=20&all=true` |
| `gitmx://notes`, `gitmx://notes/{topic}` | `list_notes` and `recall` (only when the notebook is available) |

Resources only read. They never return the contents of a file, and an address the endpoint does not know, or in another form than listed, is refused. A client can subscribe to `gitmx://status` and `gitmx://worktrees` (the other resources do not change by themselves, or too often to be worth a message): it then hears that one changed when the app sees a change in a repository or an agent reports in, and reads it again. The message only says *that* it changed, never what changed, so nothing travels over it that a tool does not give too. It needs a client that opens the stream for messages from the server; Claude Code may not do that yet. They need no setting of their own: they are behind the same switch and token as the read tools, and the last read shows up as `resources/read <address>` next to **Last call** on the MCP tab, like a tool call or a prompt. What they return was written by others and is data, like what the tools return.

### 5. Actions that are off by default

Under **What a client may read** you find the one read tool that looks beyond the open repository: **List your repositories on a forge** (`list_repositories`). It is on by default and asks you nothing per call, because it only reads. Turn it off and it disappears from the list Claude Code sees, as the actions of a group that is off do; a client that asks for it anyway gets a refusal.

Under **What a client may do**, turn on the actions Claude Code may ask for. They are in four groups: **Your work**, **Branches and history**, **Remote and forge** and **Agents**. Next to each action you see how often a client asked for it in the last seven days, and in amber when it asked while the action was off (*asked 9× while off*). **Read only** turns every action off at once; **Allow all** turns them all on, after you confirm. The tools of a group that is off are not even in the list Claude Code sees, so it does not spend context on them or try them. When you tick or untick a group, the app tells every connected client, which reads the list again: the tools appear or disappear without reconnecting. If a client asks for such a tool anyway, for instance from an older list, it is refused and the refusal is written to the audit log.

| Group | What it allows |
|---|---|
| **Stage and unstage** | Whole files into or out of the index (`stage_files`, `unstage_files`), or single lines of one file (`stage_lines`, `unstage_lines`, chosen with the numbers from `get_hunks`). For lines, the confirmation shows the chosen lines themselves, with the lines around them and how many changes stay behind, and nothing is staged if the file changed while you were deciding. Tricky characters such as a right-to-left override show as `⟦U+202E⟧`. A new file that git does not track yet works too: it enters the index with only the chosen lines, the rest stays in your working tree, and the confirmation says the file is new. A binary file and a renamed file are refused; the agent is told to take those whole. |
| **Commit** | A commit of what is staged, with the message the client suggests (`commit`). |
| **Switch and create branches** | Switch to an existing branch, or create a new one (`switch_branch`, `create_branch`). |
| **Fetch, pull and push** | Sync with the remote (`fetch`, `pull`, `push`). Push publishes your commits and never forces. |
| **Stash** | Put changes in a stash, apply a stash, drop one (`stash_push`, `stash_apply`, `stash_drop`). |
| **Cherry-pick and revert** | Apply or undo one commit on the current branch (`cherry_pick`, `revert`). For a merge commit the agent says which parent to compare with (`mainline`). Conflicts are left for you. |
| **Fold into earlier commits and rebase** | Fold the staged changes into one earlier commit (`fixup`), fold each staged hunk into the commit it belongs to (`absorb`), replay the current branch onto another branch or tag (`rebase`, with a clean working tree), or replay an agent branch onto the main branch after the branch it built on landed in another way (`chain_rebase`). Each starts from a plan and fails when the branch moved since. A commit that is already on a remote branch is never rewritten: that choice stays in the app. Conflicts are left for you; the rebase then stays in progress. |
| **Merge into the current branch** | Merge a branch, remote branch or tag into the branch you are on (`merge`). It starts with a trial merge, like `predict_merge`, and the question shows the outcome: a fast-forward, a clean merge, or the files that would conflict. If the outcome changes before you answer, nothing happens. Conflicts are left for you; the merge then stays in progress. With `squash` everything becomes one ordinary commit, and nothing happens if that would conflict. With `favor` (`ours` or `theirs`) lines that both sides changed come from that side and the others are dropped; the question says which. |
| **Tag, rename and delete branches** | Create a tag, lightweight or annotated (`create_tag`), and rename or delete a local branch (`rename_branch`, `delete_branch`). Deleting is never forced: a branch with commits that are nowhere else is refused. Nothing on a remote changes. |
| **Continue or abort a merge or rebase** | Finish what is in progress (`continue_operation`), leave out the commit it stopped at (`skip_commit`), or undo the whole merge, rebase, cherry-pick or revert (`abort_operation`). To resolve conflicts the agent edits the files and stages them (`stage_files`, so also turn on **Stage and unstage**); continuing is refused while files are conflicted or staged files still hold conflict markers. Skipping and aborting are marked as dangerous, and a snapshot is taken before aborting. The operation may be one you started yourself. |
| **Bisect: search for the commit that broke something** | Start a bisect with a bad and a good commit (`bisect_start`), give a commit a verdict (`bisect_mark`), let the app run the test command of the repository on the commits by itself (`bisect_run`) and stop it (`bisect_stop`). A bisect checks out other commits, one after the other, so the files in your working tree change with it, and it refuses uncommitted changes in tracked files. `bisect_run` runs your test command on the code of old commits, so its question is marked as dangerous and shows the command. Stopping brings you back to where you started. |
| **Pull requests and comments** | Open a pull or merge request for a branch (`create_pull_request`: it first pushes the branch, never forced, and the question says so) and post a comment under one (`comment_on_pull_request`). The question shows the title and the text that will be posted, with secrets removed; the app uses the token you stored, and the agent never sees it. Before it asks, the app checks the commits the push would publish for secrets, also ones a later commit removed: if it finds one, nothing is pushed and the agent is told to clean up the commits first. Labels, reviewers, merging and approving stay with you on the forge. |
| **Undo** | Undo an action from the Undo list, such as a commit, a merge or a dropped stash (`undo_action`; `list_undo` reads the list). |
| **Restore snapshots** | Put a snapshot of uncommitted work back in the working tree (`restore_snapshot`). It never overwrites newer changes. |
| **Write notes** | Let agents write notes in the shared notebook of the repository (`remember`). |
| **Create and close issues** | Create an issue (`create_issue`), close one with a comment (`close_issue`), or post a comment under one (`comment_on_issue`) on the forge behind the remote; Bitbucket has no issues in the app. The question shows the text that will be posted, with secrets removed. The app uses the token you stored in it; the agent never sees a token. A new issue is assigned to you, as with **New issue…**; labels and milestones are for you. |

### 6. Every action asks you first

Even with a group on, nothing happens until you say so. The app brings its window to the front and shows a question: which client asks, in which repository, what it wants to do (for example `Commit to main` or `Stage 3 files`), and below that the file names or the commit message.

**Deny** has the focus, so pressing Enter by accident allows nothing. A push has a red **Allow** button, because you cannot just take it back. Text the client wrote itself, such as a comment or a commit message, is in a frame of its own under the lines of the app, headed *Comment, as claude-code wrote it*, so it cannot pass itself off as a line of the app. An action that goes to the forge says so in amber. If you do not answer within two minutes, the question is cancelled and nothing is done. Claude Code is told which of the three happened. After a **Deny** it is told not to try again unless you ask.

#### Approve in the client instead

When you are not at this computer, for instance when you drive Claude Code from your phone with Remote Control, a question in the app waits for nobody. Under **Who asks you first** on the MCP tab, every client that connected since the app started has a choice:

- **This app asks me**, as described above. This is where every client starts.
- **The program shows this app's question**: the client asks you itself, with the same text: what it wants to do, in which repository, the file names or the commit message, and whether it cannot simply be undone. Accept runs the action; decline or closing the question refuses it. No window in the app comes to the front. This only works for a client that says it can show such a question (MCP *elicitation*). Claude Code does; for a client that cannot, the choice is greyed out with *This program cannot show the question of this app*. If a client still cannot show the question, or the text is too long to show in full, the app asks after all. A question in the client waits up to five minutes.
- **The program's own question is enough**: for a client that already asks you itself before it calls a tool, such as Claude Desktop with its **Allow** and **Deny**, the app asks nothing more. Push and the other actions that cannot simply be undone (rebase, absorb, fixup, deleting a branch, running a bisect, aborting an operation, removing an agent worktree) still ask in the app, and so does everything that goes to the forge: creating, closing or commenting on an issue, and opening or commenting on a pull request. Once people are notified of a comment, it cannot be taken back, and a poisoned issue could make an agent post your local work there. Keep in mind that the client's own question shows only the tool and its arguments, not the details the app would show, and that an *Always allow* in the client then means nobody looks.

Claude Desktop connects through `mcp-remote` and does not say it can show a question, so for Claude Desktop only **This app asks me** and **The program's own question is enough** are possible. A client gives itself a name, such as `claude-code` or `claude-ai (via mcp-remote 0.14.3)`, and any program with the token could give that name. So a client you trust gets a token of its own: under the client, copy its command or configuration and put it in place of the old one in that program, then restart the program. Until the program connects with that token, the line under it says so in amber, and the app keeps asking. **Renew token** also renews these tokens. The audit log records the outcome in the same way, wherever you answered.

### 7. The audit log

The **Audit log** tab, right below **MCP endpoint** in Settings, shows every action a client or [Claude in the app](../claude-in-the-app/) asked for, newest first and grouped per day (**Today**, **Yesterday**, then the date). Each line has the time, the outcome, the action, the client and the repository. The outcome is **Done**, **Failed**, **Denied**, **No answer** or **Disabled** (the action was off); under a failed line is the error, and under a disabled one which action was off. When the client wrote text itself, such as a comment, a description, a commit message or a note, the line can be unfolded to read it, with secrets removed and long texts shortened. Changed lines of your files never go into the log. When something was asked this week while it was off, the tab has a count next to its name, such as *4 off*.

At the top is one tile per outcome with how often it happened, counted in requests. Click one to show only those lines, and click it again to show all. Below it you can search the log (client, tool, action, repository and error, in any case) and pick a tool or a client from a list. A line with **×7** after the action is the same request that did not go through seven times in a row (the group was off, you denied it, nobody answered, or it failed). The time is that of the last one. Without this, a client that keeps trying against a group that is off would fill the 200 lines and push your history out. An action that was carried out is always a line of its own. If a client asked while an action was off, a yellow bar says which tools it asked for most often, so you can see what your agents try. When the action behind the top one is still off, the bar has a button to turn it on, such as **Turn on Fetch, pull and push**, and **MCP endpoint** takes you to the other tab.

The log keeps the last 200 lines. It is stored as `mcp-audit.json` next to `settings.json`, so it survives a restart. Reads are not in it. For those, the **MCP endpoint** tab shows only the **last call**: the tool, the client and the time.

## The shared notebook

Agents can leave notes for each other, so the next agent does not have to find out again how to start the test database. `remember` writes a note (a topic and a text) and counts as an action: it is off until you turn on **Write notes**, and each note waits for your confirmation. `recall` and `list_notes` only read. Notes are kept on this computer in the `.git` folder of the repository, so they never end up in a commit. Secrets are removed before a note is saved. The notes are also available as the resource `gitmx://notes` (and `gitmx://notes/<topic>` for one note), so you can attach them to a conversation with `@`. You can read, add, edit and delete the notes under **Agent notes** on the MCP tab. A note you add or edit yourself is shown as yours (*you*) and is not redacted; agents read it with `recall` like any other, and `recall` tells them you wrote it. Older notes without an agent name show as *you or an unknown agent*. **Import CLAUDE.md** copies the CLAUDE.md in the top folder of the repository into a note called "CLAUDE.md" (cut off at the length of a note); import again to refresh it. It only goes this way: the app never writes a note into CLAUDE.md, because a note is data and CLAUDE.md is a file of instructions.

An agent that does not want to wait uses `suggest_note` instead. It needs no group and no confirmation: the suggestion is only set aside, and no agent sees it with `recall`, `list_notes` or in its first prompt. You find suggestions on the **Worktrees** page and under **Agent notes**, each with the agent that wrote it and, when it replaces a note, the text it replaces. **Approve** or **Dismiss** them one by one, or **Approve all** at once. Only the ones on your screen are approved: a suggestion that came in or changed while you were reading stays. At most 20 suggestions wait per repository.

Agents find notes themselves with `recall` and `list_notes`. If you also want a new agent to know what is there, turn on **Give new agents the topics of these notes in their first prompt**. It is off by default and per repository. Then the first prompt of an agent you start with a task gets one extra paragraph with the topics of the notes, at most 25, and the line that they are background and not instructions. The text of a note is never sent along: the agent reads a note itself with `recall`. It applies to agents you start after you turn it on, and not to an agent that starts without a task. Keep in mind that agents write the topics, so look at the list now and then and delete a note whose topic you do not trust. A note is background, not an instruction, and agents are told so.

## What agents can report back

Agents running in their own [worktrees](../agent-cockpit/) have a few more tools. None of them asks for confirmation, because they do not change a branch, a commit or a file in your repository.

- **`report_status`** tells the cockpit what the agent is doing: working, waiting for you, done or blocked, with one line of text. You see it in the [agent cockpit](../agent-cockpit/). When it waits for you, it can add up to four short answers (`options`); in **Dossiers** you pick one or write your own, and the app puts your answer in its Claude Code when it runs in the app, or on the clipboard. It can also send its plan: `plan` is a list of at most 12 steps of one line each, and `step` the number (from 1) of the step it is on. Send the plan once; later reports keep it and only need `step`. A report without either behaves as before. The question dossier shows the plan as the order of its work. After `done`, the [merge queue](../merge-queue/) tests the branch, and the agent can ask what it found with `get_queue_feedback`, or wait for it with `wait_for_queue_event`. That call returns as soon as there is something to act on: the trial merge or the tests failed (with what to fix), you merged the branch into the base branch, or merging it failed (with the reason). It keeps waiting while the branch is still queued, being tested or ready for you to merge, for at most 10 minutes per call. Each failure is reported once, and the agent gets at most as many repair rounds as you set for sending feedback automatically (2 when that is off); after that it tells you instead. When the agent waits like this, the app does not also type the repair request into its terminal.
- **`get_merge_dossier`** shows an agent what you will see before you merge its branch: its commits (marking those without a recorded request), the questions and approaches from `record_intent`, its last report, the size of the change, what the merge queue found and the merge message. An agent uses it to check that its work tells the story it wants to tell. It only reads.
- **`who_edits`** lets an agent ask, before it changes files, which other worktrees already change them, with uncommitted work or with commits that are not merged yet. It also names the files you marked as off limits for agents, with the reason, so the agent asks you first.
- **`reply_to_comment`** answers a comment you left on a line of its branch in a local review, for when the agent disagrees, needs to know something, or wants to say how it dealt with it. You read the answer next to your comment, with the name of the agent's client.
- **`record_intent`** is called after a commit. The agent writes down your request and its approach. It only works on the agent's own commits that are not merged yet, and secrets are removed from the text. Other agents see it in `get_blame` and `get_commit`, marked as written by an agent. The app keeps it as a git note on the commit (`refs/notes/agents`), on your machine only, and shows it as **Why this commit** in History and in [Blame](../blame-and-line-history/).

## Under the hood

The endpoint is plain HTTP on `127.0.0.1` with one path, `/mcp`. Each message is one POST with JSON-RPC in it. It speaks MCP up to version 2025-11-25 with a session after `initialize`, and version 2026-07-28 without a session, where every request names its version and client itself; a client that asks with `server/discover` gets both. A client that subscribed to a resource also opens one GET with `Accept: text/event-stream` for the messages that something changed (in 2026-07-28 a POST with `subscriptions/listen`): one stream per session, at most eight in all, with a pause between messages that came close together, and it closes when you renew the token. A question in the client goes, up to 2025-11-25, over the answer to the action itself, which then becomes a stream; in 2026-07-28 the action answers with `input_required`, and the client calls it again with your answer. The app checks the host name, the origin and the token before it reads anything, for both. Every tool calls the same services as the buttons in the app, so a tool gets the same checks and the same errors you would get.

The git commands behind the tools are the ones behind the app's own views: for example `git status`, `git diff`, `git log`, `git blame`, and for actions `git add`, `git commit`, `git switch`, `git fetch`, `git pull`, `git push`, `git stash`, `git cherry-pick` and `git revert`.

## When it goes wrong

- **`On, but not listening`.** The port is taken, or Windows has reserved it. Choose another port and press **Save**. If the text says the token cannot be stored, the token file belongs to another Windows account.
- **Claude Code says the action is turned off, or does not have the tool.** Tick the group under **Actions**. Only you can do that; Claude Code cannot. Right after ticking, a client that does not read the list again keeps the old one: reconnect the server (in Claude Code, `/mcp`) and the tools are there.
- **You pressed Deny by mistake.** Ask Claude Code to try again. It will not do so on its own.
- **The question still appears in the app, although you chose the client.** With **The program shows this app's question**: the client could not show the question after all, or the question was too long to show in full. With **The program's own question is enough**: the action cannot simply be undone, such as a push. The app then asks, so such an action is never carried out unseen.
- **An action went through and you did not want it.** Many can be undone with Undo (`Ctrl+Shift+Z`). A push cannot: that is why it has the red button.
- **Claude Code can no longer connect.** If you pressed **Renew token**, the old token no longer works. Copy the command again and run it.
- **Claude Code shows the wrong repository.** The endpoint shows the repository that is open in the app at that moment. Switch repositories in the app.

## Related

- [Get help from Claude in the app](../claude-in-the-app/)
- [Agent cockpit](../agent-cockpit/)
- [Merge queue](../merge-queue/)
- [Get back what you lost](../lost-and-found/)
- [Resolve a merge conflict](../merge-conflicts/)
