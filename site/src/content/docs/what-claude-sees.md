---
title: See what is sent to Claude, and keep secrets out
description: Look at the exact text before it goes to Claude, let a model on your own computer write commit messages, get a warning before you commit a secret, and read the notes agents share.
---

## The problem

A tool that sends your diff to an AI service asks for trust. On a work laptop with a client's code you want to
know which text leaves the computer, you want to be able to say no for one file, and you want a warning before a
password ends up in a commit, because a key in a commit is one too many and removing it after a push is painful.

The app already removes passwords and tokens it recognises from what it sends. This page is about the things around
that: **seeing** what is sent, **choosing** where the small jobs go, **catching** secrets before they are in
a commit, and **reading** what agents write down for each other.

## Show what is sent

In the commit panel, next to **Suggest with Claude**, there is a button **Show what is sent**. It builds the same
text that the suggestion would send, and shows it first, in a dialog called **What is sent to Claude**:

- The **instructions** to Claude are in a folded part at the top, with the name of the model.
- Below that the text is split in **parts**, one per file. Passwords and tokens that the app recognised are already
  replaced by `<redacted>`, highlighted, and a part says how many were hidden.
  In the diff of a source file (such as `.go`, `.ts` or `.py`) only text between quotes after a name like `password` or
  `token` is hidden, so that ordinary code about secrets stays readable. A password there without quotes, or one that is
  only passed as an argument, is not recognised unless it looks like a known token. Config files, shell scripts and all
  other files are treated more strictly.
- Untick a file to **strike** it: that part is left out. Under a file, **Strike single lines** opens the lines of that part, each with a tick box;
  untick a line and only that line is left out. A part with every line struck is left out as a whole, and **Send to Claude** stays grey while nothing is
  left to send. **Send to Claude** sends exactly what you see, and nothing else.
  The app builds the text once, shows it, and sends that same text, so there is no second route that could differ.
- **Cancel** sends nothing.

The tick box **Always show this before sending anything to Claude or a local model from this repository** is in that
dialog, and makes it mandatory. This is meant for repositories with sensitive code. The setting is kept on this computer, in the
settings of the app and not in the repository, and it is stored for the exact folder you opened (compared without regard to
capital letters on Windows). The main folder of a repository and an agent worktree that you open as its own tab are different folders,
so each has its own setting: tick it again in the tab of the worktree.

What was really sent is also written to the [command log](../command-log/), as a line that says *Exactly what was sent
to Anthropic, after secrets were removed*. The log is kept in memory only. It holds the last 1000 commands, git commands and Claude
requests together, and the text of one request is cut off after 20,000 bytes, so a very large request is not shown completely there (what was
really sent is not cut). It is gone when you close the app.

### What "always show this" covers

With the box ticked, every function that sends repository text to Claude shows this dialog first, or asks in it while it runs.
Nothing goes around it. What you notice depends on the function.

**These open the dialog first**, with the text split in parts you can strike:

- **Write with Claude**, the commit message;
- **Check** of the staged changes;
- **Suggest with Claude** for a conflict in the [merge editor](../merge-conflicts/). The text of the file now goes through the same
  removal of secrets. If the answer still contains `<redacted>`, the app refuses it: accepting it would write the placeholder
  over the real value, and the secret would be gone from your file;
- **Phrase with Claude** on a rule, see [Learn from what agents get wrong](../learn-from-agents/);
- **Story** (see [Get to know a repository](../repository-insights/#the-story-of-a-file));
- **Work out with Claude** for the [task of an agent](../agent-cockpit/#write-a-better-task): only the text in the task
  field;
- **Why are these here?** in the [reading order of a dossier](../review-agent-work/#reading-order);
- **Suggest with Claude** in [Split into commits](../interactive-rebase/#split-one-big-commit-into-several). The list of
  changed files always goes along; the content per change and the old commit messages can be struck.

**These ask while they run**, in the same dialog, because they run when you are not looking at that screen. The dialog opens on top of whatever you are
doing, and the function waits for your answer. The dialog has no tick box for the setting, only the line *This repository is set to show this first. Nothing is sent
until you choose Send.* If you press **Cancel**, nothing is sent and the function reports that you chose not to send it; if you do not answer, it gives up after 15 minutes.
If the merge queue gives up first (it has its own time limit), the dialog closes by itself.

- the **AI review** of a branch in the [merge queue](../merge-queue/): the queue skips that review when you cancel;
- the suggested **merge message**, for the queue and for **Merge into**: the template is used when you cancel;
- **Compare with Claude** in the dossier, the check of a request against its diff.

**These ask for every round**, because Claude reads the repository itself while it works: the conversation in the panel AI assistance
and the questions to the history (**Ask**). Claude chooses its own git commands, step by step, so the whole text does not exist beforehand. Before each round
the dialog shows what is **new in that round**: first your question (with, in the conversation, what the app knows, which you can strike), and then the output of each
git command Claude asked for, one part per command. A part you strike reaches Claude as *(left out by the user)*, so it knows something is missing and not what. What went before in
the conversation goes along unchanged, as you already saw it. Cancel in a round ends the answer; nothing of that round is sent. Every round has its own line in the command log.

For **Check**, the AI review and **Compare with Claude**, only the diff per file is sent, without the summary of changed files, so a file that you
struck is not mentioned by name either.

Removing recognised secrets is a safety net: a secret that the patterns do not
know goes along. The preview is how you can check that. Without the box, the same functions send their text straight away, as described under
[What is sent to Anthropic](../claude-in-the-app/#what-is-sent-to-anthropic).

## A model on your own computer for the small jobs

Writing a commit message, a branch title or a task label is small work, and for some people the text should not leave the computer for it. Under
**Settings**, **AI assistance**, the card **Who does what** lets you choose who does it: each function has its own line with
**Claude**, **Model on this computer**, **Mistral**, **Google Gemini** or **OpenAI**; see [Use Mistral, Gemini or OpenAI](../other-ai-providers/).

- **Commit message**: the button in the commit panel.
- **Branch title**: in **New branch…**, the button **Suggest a name from my changes** reads what you changed so far (the staged changes, or else every change to
  tracked files) and the subjects of recent commits, and puts a short branch name in the field. You can still edit it.
- **Task label**: in **Queue a task** (Worktrees), the button **Suggest a title from the task** reads the task text and fills **Title**.

All three go through **Show what is sent** like the commit message, with the same strike-through of
files and lines, and with the setting that makes it mandatory.

Set up the local model first: on the card **Providers**, press **Connect** next to **Model on this computer**, and fill in:

- **Endpoint**: the address of a server on your computer, `http://127.0.0.1:11434` by default (the address of Ollama).
- **Model name**: for example `qwen2.5-coder`. It must be filled in before you can save.

The server has to speak the OpenAI format (`POST /v1/chat/completions`), as Ollama, the llama.cpp server and LM Studio do.
Press **Save** to store them; until then the local model cannot be chosen. The app does not follow redirects, does not use a proxy, and never sends the key of another provider to it.
The bottom of the card **Who does what** always says where the text goes: api.anthropic.com, *this computer*, *another machine* or the address of another provider.

Some servers ask for a key. **Key (optional)** takes it, and **Save key** keeps it encrypted for your Windows account, in the same file as your Claude key,
and never in the settings file. Save the endpoint first: the key belongs to the saved address and goes only there, as a bearer token; if you change the address, the key is
removed. **Remove key** deletes it. The command log says that a key was used, never what it was, and an error message from the server has it removed.

A local model streams its answer: while it writes, the commit panel and the task dialog show the text as it comes in. A server that cannot stream gives the answer in one piece.

After that, the button in the commit panel says **Suggest with local model** and a note says which model writes the
messages and that **the quality can be lower than Claude's**. Every suggestion says who wrote it, for example
*Suggested by the local model qwen2.5-coder: check it.* **Show what is sent** works the same way, and says it goes
to the local model.

- **An address that is not on this computer is a warning.** If the endpoint is not `localhost` or a loopback address, the
  settings say that the address **is not on this computer**: the staged diff and the commit subjects would go to
  another machine, and the app cannot tell who runs it. You can only save after ticking **I trust** that address
  **with my code**. The tick belongs to exactly that address; change the address and you have to tick again.
  The preview dialog repeats the warning each time.
- **No fallback.** If the local server is not reachable, times out or answers nonsense, you get an error. The app
  never quietly sends the diff to Claude instead.
- **Only the small things** use the local model: the commit message, the branch title and the task label. The heavy
  work (resolving conflicts, review, questions about the history, the merge message) goes to Claude, or to the provider you chose for heavy work; see [Use Mistral, Gemini or OpenAI](../other-ai-providers/).
- It is not a guarantee of quality. A small model often writes worse messages than Claude does.

## A warning before you commit a secret

When something staged looks like a secret, a box appears above the commit panel: **A possible secret is staged**
(or *N possible secrets are staged*). For each finding it shows the file and line, the kind, and the first characters of
the value. The value itself is not shown in full. **The commit button stays disabled** until you take the finding out of
the commit or mark the line as not a secret. When every finding is **probably an example**, you can still commit.

The scan reads the lines you **added** in the staged diff. It recognises private-key headers; tokens with a known
prefix (GitHub, GitLab, Slack, Anthropic, AWS, Google, Stripe, npm); a password in a URL; `Authorization` headers; configuration
keys that mention a password or token (also after `export`, `set` or `ENV`); an assignment such as `password = "..."` with a value that looks random; and a
whole `.env` file (but not `.env.example`). Obvious example values (`changeme`, `EXAMPLE`) are skipped, and a finding in
documentation, tests or an examples folder is marked **probably an example**.
In a source file the configuration-key rule only looks at text between quotes, so that code such as
`secrets := load()` is not reported.

Per finding you can choose:

| Button | What it does |
|---|---|
| **Unstage file** | Takes the file out of the commit; your changes stay in the working folder |
| **Add to .gitignore** | For a new file: ignores it and takes it out of the commit. Not shown for a file git already tracks |
| **Not a secret** | Turns the warning off for this line, in this repository. **Turn them on again** brings them back |
| **Search history** | Searches all branches, remotes and tags for this value (`git log -S`) |

**Search history** matters when the value was committed before. If it is found, the box lists the commits and says to **treat the value as leaked**.
It then shows a short checklist, in this order:

1. **Rotate it.** Make a new key or token and revoke the old one at the service that issued it. Do this first: a secret that was ever pushed may
   already have been copied, and removing it from the history does not undo that.
2. **Remove it from the history.** This rewrites commits, so every hash after the first change is new. The checklist has a command to copy,
   for example `git filter-repo --invert-paths --path <file>` to drop the whole file from every commit, or `git filter-repo --replace-text replacements.txt`
   to replace only the value. For that one you write the value in `replacements.txt` yourself, outside the repository, so the value never appears in
   the app or in the command. `git filter-repo` is **not installed with git by default**; the checklist tells you how to install it. Run it in a fresh clone.
3. **Warn the others.** Everyone with a clone still has the old history, and after a force push they need a fresh clone.

The command is only text for you to copy. The app runs nothing.

### Possible secrets in a whole branch

Changes only looks at what you staged. For an agent branch you want the same check on everything it added:

- In the [merge queue](../merge-queue/#agent-smells) the trial merge is scanned too. A **possible secret** is shown as a smell on the card and in
  the dossier, with the file, the line, the kind and the first characters, never the whole value. Like the other smells it **blocks nothing**.
  When you send the branch back to the agent with **Send to agent**, the repair request names only the kind and the place, not the value.
  A finding that only looks like an example (documentation, tests) gives no smell.
- In the merge dossier the check **Secrets** has the button **Scan**. It reads the lines the branch added since its
  base, shows the findings masked, and has **Search history** with the same checklist as above. It changes nothing.

What it cannot do:

- There is no wizard that removes the value from the history for you. Rewriting history is a job for a tool such as
  `git filter-repo`, outside the app, and every clone would need to be dealt with.
- **Changes** only reads the staged diff. A secret in a file you have not staged is not scanned there; for a branch use the scan in the dossier.
  The scan is not part of a pre-commit hook either.
- You cannot silence a smell in the queue yet. **Not a secret** exists only in Changes.
- It is a set of patterns. It will miss secrets that look ordinary, and it will sometimes flag a harmless line (use **Not a secret**).
- The value you search for appears as an argument of `git log` in the [command log](../command-log/), in memory on this
  computer only.

## The notes that agents share

Agents can leave notes for each other in a shared notebook, so the next agent does not have to find out how to
start the test database again. The tools are `remember`, `recall` and `list_notes`; the page about [the MCP endpoint](../mcp/#the-shared-notebook)
explains them. Writing is off until you turn on **Write notes**, and every note asks for your confirmation.

You are in control of the notebook under **Settings**, **MCP**, in the section **Agent notes**. You see every note with its topic, text, date
and the name of the client that wrote it, and you can **Edit** or **Delete** it. You can also add one yourself with **Add note**, or copy
`CLAUDE.md` into a note with **Import CLAUDE.md**. Notes are kept in a file inside the shared `.git` folder of the
repository (`git-client-mx/memory/notes.json`). Because that folder is not part of the project files, a note is never
in a commit and never pushed; it stays on this computer. All worktrees of the repository share the same notes. Recognised secrets are removed when an agent writes a note.

- A note is **background**, not an instruction, and agents are told so. Delete what is outdated or wrong: an agent will otherwise believe it.
- There are at most 100 notes; a topic has at most 80 characters and a note at most 4000. A note with the same topic replaces the older one.
- A new agent gets nothing from the notebook unless you turn on **Give new agents the topics of these notes in their first prompt**.
  Even then only the topics go along, never the text; the agent reads a note itself with `recall`. The app never writes a note into `CLAUDE.md`.
- A note that you add yourself is not checked for secrets. See [the shared notebook](../mcp/#the-shared-notebook).

## When it goes wrong

- **Show what is sent is grey.** There is nothing staged, or the suggestion is not possible at the moment. The button follows the Suggest button.
- **"Always show this" is on and Suggest still seems to do nothing.** It opens the dialog; press **Send to Claude** in it.
- **A dialog opens that you did not ask for.** A function that runs in the background (the merge queue, the merge message, a conversation round) is waiting for your answer.
  Press **Send to Claude** or **Cancel**; nothing is sent before.
- **A message says you chose not to send it.** You pressed **Cancel**, or did not answer in time. Nothing was sent.
- **A message says the repository is set to show what is sent first, and there was nobody to show it to.** The dialog could not open. Nothing was sent.
- **The local model gives an error.** Check that the server runs, that the address and the model name are right, and that it speaks the OpenAI format. The app does not switch to Claude by itself.
- **A warning for an example key keeps coming back.** Press **Not a secret**. It is remembered per line and per repository.

## Related

[AI in the app](../claude-in-the-app/) lists everything Claude can do and what each feature sends. [Logins and
privacy](../logins-and-privacy/#what-leaves-your-computer-and-when) lists every request the app makes.
