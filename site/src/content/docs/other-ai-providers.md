---
title: Use Mistral, Gemini or OpenAI
description: Let another AI provider write commit messages, do the heavy work of the panel AI assistance, or work as an agent in a worktree, when you have no Claude.
---

## The problem

The app was built around Claude: the panel, the review, the commit message and the agents in the cockpit. If you or your team use Mistral, Google Gemini or OpenAI instead, and have no Anthropic account, most of that stayed out of reach.

## The idea

Each part that uses a model can go to another provider, on its own:

- **Small things**: the commit message, the title of a branch and the label of a task. Per function you choose Claude, a model on your own computer, Mistral, Gemini or OpenAI.
- **Heavy work**: the conversations in the panel, **Check** before a commit, the review in the merge queue, the merge editor, the story of a file, questions about the history and the other bigger jobs. All of it goes to one provider, with one model you choose.
- **Agents**: in a new worktree, Mistral Vibe, Gemini CLI or Codex can do the work instead of Claude Code.
- **MCP**: Mistral Vibe, Gemini CLI and Codex can read the open repository through the [MCP endpoint](../mcp/), just like Claude Code.

You pay each provider on your own account. Nothing ever falls back to Claude: if the provider you chose does not answer, you get an error, and nothing is sent anywhere else.

Claude does this work best. Other models often make worse plans and use the tools of the app less reliably, so read their plans before you approve them.

## How to use it

### 1. Save a key

1. Open **Settings** (`Ctrl+,`), the **AI assistance** tab. The card **Providers** lists Claude, Google Gemini, Mistral, OpenAI and **Model on this computer** side by side, by name. Each row says whether it is connected and what it is used for.
2. Press **Connect** next to the provider.
3. Paste your key and press **Save**. **Get a key** opens the provider's page for that: console.mistral.ai, aistudio.google.com or platform.openai.com.

If a row says **Not connected, but chosen for …**, that task has no working provider until you connect it.

The app checks the key with the provider before it saves it. The key is stored encrypted for your Windows account, and it is sent only to that provider's address. No key is ever sent to another provider.

A valid key is not always enough. The account also needs an active API plan or budget. Without one, every answer is refused, and the app says so.

### 2. Choose who writes the small things

On the card **Who does what**, next to **Commit message**, **Branch title** and **Task label**, choose a provider; the choice applies at once. A provider that is not connected is in the list but cannot be chosen. With a provider in the cloud, choose its model in the next field. The list comes from the provider itself, so it holds the models your key can use. One model per provider does all three small things; Claude uses Claude Haiku 5.5 for them.

The line **Text goes to** at the bottom of the card names every address that text goes to. Each suggestion also says which model wrote it.

### 3. Choose who does the heavy work

In the row **Heavy work**, choose **Claude** or one of the providers, then choose its model next to it. Heavy work reads diffs, runs git commands and plans steps, so choose the strongest model the provider has. Until you choose a model, heavy work stays where it was.

From then on, the panel, **Check**, the review in the merge queue, the suggestions in the merge editor, **Story**, **Why are these here?** and the other bigger jobs go to that provider. The buttons then name that provider, such as **Suggest with Mistral** and **Let Mistral fix this**, and the [command log](../command-log/) shows where each call really went, for example `mistral mistral-large-latest @ api.mistral.ai: …`.

With heavy work on another provider, the panel works without an Anthropic key.

### 4. Start an agent with another program

The row **Agents in worktrees** on the card **Who does what** chooses the agent and its model. **New agent…** has the same choice in its row **Agent**, under **Start in**. Choose **Claude Code**, **Mistral Vibe**, **Gemini CLI** or **Codex**. **Model** then lists the models of that agent; **Default** leaves the choice to the agent itself. The same choice is in the box **Start an agent** on [Dossiers](../dossiers/#start-an-agent) and when you start from an issue.

The app remembers the agent, and per agent the model you chose last. The worktree keeps them: **Start**, **Start in app** and **Continue in …** in the cockpit start the same agent with the same model, and **Hand over…** passes them on to the new agent.

Install the program and sign in to it once in a terminal, as its own instructions say:

| Agent | Program | Install |
|---|---|---|
| Mistral Vibe | `vibe` | see the instructions of Mistral |
| Gemini CLI | `gemini` | `npm install -g @google/gemini-cli` |
| Codex | `codex` | `npm install -g @openai/codex` |

The app does not handle their login or their key. An agent whose program is not on the `PATH` shows **(not installed)** in the list. You can still create it, but it does not start until the program is there.

### 5. Let the agent read the repository

Open **Settings**, the **MCP endpoint** tab, and under **Set up a client** press the button of your program:

- **Mistral Vibe**, **Copy command**: a line `vibe mcp add git-client-mx …` for your terminal.
- **Gemini CLI**, **Copy command**: a line `gemini mcp add -s user …`. The `-s user` makes it work in every repository, not only in the folder you run it in.
- **Codex**, **Copy configuration**: a block `[mcp_servers.git-client-mx]` to paste into `~/.codex/config.toml`.

Each carries the token of the endpoint, so it goes only through the clipboard. After a minute the app removes it from there again. A program you trust gets a token of its own, as described in [Let Claude Code read your repository](../mcp/#6-every-action-asks-you-first).

## What works differently from Claude Code

- **Knowing when the agent needs you.** Claude Code tells the app when it waits for you and when it is done. The other agents do not, so the app [watches the screen of the terminal](../agent-cockpit/#knowing-when-claude-code-needs-you) instead. This works, but it is less exact.
- **Instructions in the repository.** Claude Code reads `CLAUDE.md`, where [rules from rejected work](../learn-from-agents/) end up. Codex reads `AGENTS.md`, and Gemini CLI reads `GEMINI.md`, or `AGENTS.md` if you set `context.fileName` in its settings. Copy the rules there if you want them to follow these too.
- **Agents the app starts itself.** The task queue, routines, the second agent that looks for a failing test, and an agent the panel starts for you, still start Claude Code.

## When it goes wrong

- **"Mistral accepted the key, but the account has no API plan or budget."** Activate a plan or a budget in the console of the provider. Nothing was sent to Claude instead.
- **"Mistral did not accept the key (anymore)."** Save a new key under **Providers**.
- **"Mistral Vibe (vibe) was not found. Install it and make sure it is on the PATH."** Install the program, or open a new terminal so the `PATH` is up to date, and restart the app.
- **The plan or the answer is weak.** Choose a stronger model in the row **Heavy work**, or move the heavy work back to Claude.

## Related

- [Get help from AI in the app](../claude-in-the-app/)
- [See what is sent to Claude, and keep secrets out](../what-claude-sees/)
- [The agent cockpit](../agent-cockpit/)
- [Let Claude Code read your repository](../mcp/)
