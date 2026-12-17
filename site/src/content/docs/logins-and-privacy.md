---
title: Logins, keys and privacy
description: How the app signs in to your remotes without storing passwords, which few secrets it does keep, and exactly what it sends over the internet.
---

## The problem

A git client sees your passwords, your SSH keys and your code. Before you trust one, you want to know three things: where do my logins live, what does the app keep, and what leaves my computer?

This page answers all three from what the app actually does.

## Logins for HTTPS remotes

**The app stores no passwords.** When you fetch, pull or push over HTTPS, git itself asks a *credential helper* for the login. On Windows that is normally the Git Credential Manager that comes with Git for Windows. It keeps your logins in Windows Credential Manager, under your Windows account.

The app has one job here: it is the *askpass helper*. When git (or SSH) needs a username, password or key passphrase and has no way to ask, the app shows a dialog titled **Git needs input**, with git's own question. A password is typed hidden. What you type goes straight back to git, and the app does not save it. The dialog says so: *The app does not save your answer. If it works, git's credential manager may remember a password; you can remove it under Settings.*

Two details worth knowing:

- The dialog waits five minutes. After that the question counts as cancelled and git stops.
- The connection between git and the app runs on your own machine only (`127.0.0.1`) and needs a random token that only git processes started by the app can see.

### Signing in with a token or in the browser

Open **Settings**, tab **Credentials**, section **HTTPS logins**, and press **Add login…**. You fill in the address (for example `https://github.com`), a username, and optionally a password or token.

- With a password or token, press **Save**. The app hands it to git's credential helper and keeps nothing itself. With two-factor authentication, use a personal access token, not your password.
- Without one, press **Sign in**. With the Git Credential Manager this opens its own window, which for most hosts signs you in through your browser.

### When a login is refused

If the remote does not accept your login (a changed password, an expired token, the wrong account), an error appears at the bottom right with a message such as *github.com did not accept your login. Sign in again, perhaps with another account or a new token.*

For an HTTPS remote the bar has a **Sign in again** button. It asks for confirmation, then makes git forget the saved login for that host, and repeats the fetch, pull or push. This time git has nothing saved and asks you to sign in, so you can use another account or a new token. The login at the host itself is not touched, only the copy on your computer.

For an SSH remote the bar has an **SSH keys** button that takes you to the keys in Settings instead. If git did not name the remote, the button is **Credentials**.

## See and remove stored logins

The **Credentials** tab uses the whole width of the window. At the top, four tiles say how things stand: how many HTTPS logins and SSH keys you have, how many forges have a token, and whether commits are signed. Click a tile to jump to that part. Below them, **HTTPS logins** is on the left and **SSH keys** and **Commit signing** are on the right; **Forge tokens** runs across the full width underneath. In a narrow window everything is in one column.

In **Settings**, **Credentials**, **HTTPS logins**, the app lists the logins that git's credential helper keeps, as a table: the address, the user, and the date saved. Press the **×** at the end of a row (*Remove login for …*) and confirm. Git asks you again the next time it needs that login.

This list works **only on Windows, with Git Credential Manager or `git-credential-wincred`**, because it reads Windows Credential Manager. It reads the address, the user name and the date, never the password itself. On another setup the page tells you why it cannot show the list:

- *Git has no credential helper*: git then asks every time and remembers nothing. It suggests `git config --global credential.helper manager`.
- *Your credential helper keeps logins somewhere other than Windows Credential Manager*: the list stays empty, but **Add login…** still works.

If your git is too old to be safe, a warning appears there as well. It names two known vulnerabilities (CVE-2024-52006 and CVE-2025-48386), where a crafted address could make the credential helper hand a password to another server, and tells you to update git.

## SSH keys

SSH remotes (such as `git@github.com:team/repo.git`) do not use these logins. They use keys in your `.ssh` folder. Under **Credentials**, **SSH keys**, the app lists them, lets you copy a public key, make a **New key…** (the button at the top, with or without a passphrase) and remove one with the bin icon. A key's passphrase is asked through the same **Git needs input** dialog and is not saved by the app. The app never overwrites an existing key.

## Forge tokens: for SSH remotes and your own server

The app talks to a forge's web API for CI status, pull requests, releases and your list of repositories. For an
HTTPS remote it uses the login git already has, except on Bitbucket and Azure DevOps, where it only uses a token of its own. An SSH remote has none: git signs in with a key, and a key does
not work on the API. There the app needs a **token** of its own. It has no "sign in with your forge" screen, so
you make the token on the forge and paste it once per host.

1. Open **Settings**, tab **Credentials**, section **Forge tokens**. A host appears once you have opened a
   repository with a remote on it (it says *this repository*). Another host: type its name under **Add a host**. Each host is one row: the host, the forge, and the token field with **Save token**.
2. Make a token on the forge (below) and paste it in the field. Press **Save token**. The line then says *token stored*.
3. If the app does not recognise the server (your own `git.company.org`), pick **GitHub**, **GitLab** or
   **Forgejo or Gitea** in the list next to it. github.com, gitlab.com, dev.azure.com, bitbucket.org and codeberg.org need no choice.

The token is stored encrypted for your Windows account (`forge-tokens.dat`, Windows DPAPI), is never shown again,
and goes before whatever git has for the same host. The bin icon next to **Save token** (**Remove token**) deletes it. Without Windows there is no safe
place for it, so tokens work only there.

**Making a token, per forge.** Give it only what you use. The names change now and then; if the forge says
*forbidden* afterwards, look at this list first.

| Forge | Where | Rights |
| --- | --- | --- |
| Codeberg, Forgejo, Gitea | **Settings → Applications → Generate New Token** | `repository`: read to see CI and releases, **read and write** to create pull requests and reviewers, and for **Merge…**, **Approve…**, **Request changes…** and comments on a line. `issue`: read and write for **labels**, **New issue…**, **Close issue…** and **Comment…** and **Reply…** under a request. `user`: read for **Load my repositories** and to assign a new issue to you, write for **Add <key> to <host>** (the signing key) |
| GitHub | **Settings → Developer settings → Personal access tokens** | Fine-grained: *Pull requests* read and write (also for **Merge…**, reviews and comments), *Contents* read and write to remove a branch after a merge, *Issues* read and write for **New issue…** and **Close issue…**, *Checks*, *Commit statuses* and *Contents* read. Classic: `repo`. For the signing key `write:ssh_signing_key` |
| GitLab | **Preferences → Access tokens** | `read_api` for CI and the list of repositories, `api` to create, merge, approve and comment on merge requests, to create and close issues, and to add a signing key. Merging also needs the Developer role in the project |
| Azure DevOps | **User settings → Personal access tokens**, for one organisation | *Code*: read, and write to create, merge, approve and comment; *manage* to create a repository. *Build*: read. *Work Items*: read and write for issues. *Project and Team*: read for reviewers and **Publish to…**. Store it under `dev.azure.com`, or under `dev.azure.com/your-organisation` to also list and create repositories |
| Bitbucket Cloud | Your Atlassian account, **Security → API tokens → Create API token with scopes**, app **Bitbucket** | All end in `:bitbucket`. `read:repository` for CI, `read:pullrequest` to see pull requests, `write:pullrequest` to create, merge, approve and comment, `write:repository` to remove a branch after a merge, `read:pipeline` for the runs, `read:user` and `read:workspace` for **Load my repositories** and **Publish to…**, `admin:repository` to create a repository. Paste the token as it is; if Bitbucket refuses it, paste `your-email:token` instead |

What fails without the right: a missing token stops **Create pull request…** before it pushes anything. A token
without write rights makes the forge refuse the request (*The forge refused the login or does not allow this*), and
then nothing but the push has happened. A token that may create requests but not labels still creates the request;
the dialog then lists the labels or reviewers the forge refused.

## The secrets the app does store

Two, and both are optional:

| Secret | Where | How |
| --- | --- | --- |
| Your Anthropic API key, if you connect Claude | `assistant-secrets.dat` | Encrypted with Windows DPAPI |
| The token of the MCP endpoint, if you turn that on | `mcp-secrets.dat` | Encrypted with Windows DPAPI |
| Forge tokens you add under **Forge tokens**, one per host | `forge-tokens.dat` | Encrypted with Windows DPAPI |

These files sit next to the app's `settings.json`, in the `git-client-mx` folder inside your Windows user configuration folder (`%APPDATA%`).

DPAPI is the encryption Windows gives to every program. The data is locked to your Windows user account: another account on the same PC, or the file copied to another computer, cannot read it. The app also mixes in a value of its own, so a different program running as you cannot decrypt the file just by finding it. Nothing is ever written to disk in plain text: on a system without DPAPI the app refuses to store a secret at all.

If a file cannot be decrypted (another profile, or damage), the app does not overwrite it, so nothing is lost by accident.

Remove your API key any time under **Settings**, **Claude**, **Delete key**. See [Claude in the app](../claude-in-the-app/) and [The MCP endpoint](../mcp/).

Everything else the app remembers, such as the recent repositories, is in `settings.json` and contains no secrets. Your theme choice lives in the app's own web storage on this computer.

## What leaves your computer, and when

The app makes only these kinds of requests. Git's own traffic (fetch, pull, push, clone) is not on the list: that is git talking to your remote, as it does in a terminal.

### Claude, only when you use it

Requests to `api.anthropic.com` happen only when you ask Claude something: a conversation in the panel, a suggested commit message, a review of staged changes, or help with a merge conflict. They carry your API key and what Claude needs to see, such as the diff. Without a key, nothing is sent. Details, including what Claude may read, are on [Claude in the app](../claude-in-the-app/).

The Claude buttons in the commit panel say this in their tooltip: *The diff is sent to Anthropic for this.*

Three things give you more control. **Show what is sent** displays the exact text before it goes, and a setting makes that mandatory per repository: a function that runs in the background, or that reads on its own like the conversation with Claude, then waits for your answer in the same dialog, per round. A
commit message, a branch title or a task label can be written by a **local model** instead, per function, at an address you choose; the app then sends the text there and not to Anthropic, and warns
when that address is not on your computer. And a box above the commit panel warns when a staged line looks like a password or token. All of this is described on
[See what is sent to Claude, and keep secrets out](../what-claude-sees/). The text that was sent is also in the [command log](../command-log/).

### Looking for a new version

The app asks the release server (Codeberg, for the official builds) for the latest release. See the section below.

### The questions agents worked on, only if you choose

The agents' questions are git notes (`refs/notes/agents`) that stay on your computer. Only when you tick **Add the questions agents
worked on to the release notes** in **Release…** does the app push them, together with the tag. They then sit on the remote for
everyone who can read the repository, and appear on the release page. The app never pushes them otherwise.

### Your repositories, in the Clone dialog

**Pick from a forge…** in the Clone dialog asks the forge for the repositories you can reach (your own, those you collaborate on and those of your
organisations or groups), at most 300, with their name, description, whether they are private, a fork or archived, and the clone addresses. It
runs only when you press **Load my repositories**, needs a token (from **Forge tokens**, or the login git already has for an HTTPS host), and
the list is not stored.

### CI status in the history

In **History**, a commit can show whether its checks on the remote passed, failed or are running. To find out, the app asks the forge's API. It does this for the commits that are on screen, only for commits that exist on a remote, and only when git reports a remote for the repository.

Which requests, to which host:

| Forge | Host the app asks | What it asks |
| --- | --- | --- |
| GitHub | `api.github.com` (for GitHub Enterprise Server: `https://your-host/api/v3`) | The check runs and the combined status of a commit |
| GitLab | `https://your-host/api/v4` | The pipelines of a commit |
| Forgejo and Gitea (Codeberg) | `https://your-host/api/v1` | The combined status of a commit |
| Bitbucket Cloud | `api.bitbucket.org` | The statuses of a commit |
| Azure DevOps | `dev.azure.com` (or `your-organisation.visualstudio.com`) | The repository, its newest builds and the statuses of a commit |

For Azure DevOps the app only uses a token that you store in the app, not the login git has. A token under `dev.azure.com/your-organisation` goes before one under `dev.azure.com`, and is
needed to list or create repositories in that organisation. For now the app reads CI (including the log of a failed task) pull requests and the work items of
the project there, and creates, comments on, reviews or merges a pull request when you ask it to.

The host is always the one in your repository's remote URL. For a host the app does not already know (anything other than github.com, gitlab.com, dev.azure.com, visualstudio.com, bitbucket.org and codeberg.org), it first asks that server three short questions to find out which forge it is: `/api/v1/version`, `/api/v4/version` and `/api/v3/meta`. These carry no login. The answer is remembered per host. If the server does not answer, the app tries again after ten minutes.

**Is a token involved?** Yes, if you have one. For Bitbucket and Azure DevOps it is only the token you added under **Forge tokens**; the app never asks git for that login. An Azure DevOps token is sent as `Basic`. A token of the form `email:token` is sent as `Basic`. For an HTTPS remote of another forge the app asks git's credential helper for the login it already has for that remote, without prompting you, and sends that password or token as a `Bearer` token to the forge's API, over HTTPS only. It is the same login git uses for fetch and push. The app never asks for a new login for this, and never tells the helper that a login was wrong. If the forge rejects the token, the app tries once more without it, so a public repository still works. For an SSH remote git has no token, so only public information is available, unless you add a token for that host under **Settings → Credentials → Forge tokens**. A token you add there goes before the login git has, is sent only over HTTPS and only to that host's forge, and is stored encrypted for your Windows account. The same section lets you tell the app which forge a self-hosted server is (GitHub, GitLab, or Forgejo/Gitea) if it does not recognise it, or set it back to automatic.

Some practical points:

- Results are remembered for a while (ten minutes for a finished result, fifteen seconds for a running one), and the app asks again every twenty seconds while a visible commit has a running check.
- If a forge says "too many requests" or refuses access, the app leaves it alone for a while and shows no status. It never shows an error for this.
- Nothing about your code or commit messages is sent: only the repository's name on the forge and the commit's hash.
- There is no setting to turn the CI lookup off. If you do not want it, use a remote the app does not look up, or none.

Every request carries a User-Agent that says `git-client-mx/` and the app version.

### Creating a pull request or merge request

This is the only place where the app **writes** to a forge, and only when you press **Push and create** in
the dialog of [the cockpit](../agent-cockpit/#review-on-the-forge-instead-of-merging-here). Two things happen:

1. Git pushes the branch to your remote, the same way as a push from **Branches**. It is never forced.
2. The app asks the forge's API (the same hosts as in the table above) to create the request. This sends
   the **title**, the **description** and the names of the two branches, which you saw and could change in
   the dialog. It sends the token in the same way as the CI lookup. Your commits themselves travel only
   through the push.

Without a token (git's login for an HTTPS remote, or one under [Forge tokens](#forge-tokens-for-ssh-remotes-and-your-own-server)), nothing happens at all: not even the push. Afterwards the app opens the new page in
your browser.

### Merging, commenting and reviewing a request

These are the other places where the app **writes** to a forge, and each one only after you confirm a dialog that says what happens
and on which repository. The app sends what you see in that dialog: the merge method you picked and the tip of the branch you
looked at (so the forge refuses if it moved), the text of a comment or reply, the verdict of an approval or a request for changes,
or the file, line and text of a comment on a line. Removing the branch after a merge sends the branch name. The token is sent in
the same way as above, only to the forge of the repository. When the forge refuses, the app shows the reason the forge gave. When the
token lacks a right, the message names the right (for example `write:repository` on Forgejo, or *Pull requests: Read and write* on
GitHub).

## The automatic update

Official builds for Windows check for a new version. A build you made yourself does not: under **Settings**, **General**, **Updates** it says *This build does not check for updates.*

When it checks: if **Check automatically, at startup and then every day** is ticked (it is on by default), the app looks 30 seconds after it starts, and then every 24 hours. **Check now** looks right away. An automatic check that fails, for example when you are offline, says nothing; a check with **Check now** shows the error.

What it asks: one request to the release server (`/api/v1/repos/<owner>/<repo>/releases/latest` on Codeberg) for the latest release that is not a draft or pre-release. No login is sent. It compares the version number with its own.

If a newer version exists, the status bar says **Version *x.y.z* is available**. Nothing is downloaded yet. Click it to read the release notes. **Later** hides that version in the status bar, **View release** opens the release page, and **Update** does the following:

1. Downloads the checksum list `SHA256SUMS`, its signature `SHA256SUMS.sig` and the installer of your architecture, from the same server as the check. Any file from another server is refused.
2. Verifies the signature (ed25519) with the public key that is built into the app, and checks that the version named in the signed list is the one offered and is newer than yours. Without a valid signature nothing is installed.
3. Computes the SHA-256 of the installer and compares it with the list. On a mismatch, the installer is deleted and the update stops with an error. The app then closes, runs the installer, and the installer starts the app again at the end.

Be clear about what this check proves: that the installer is the one listed by whoever holds the project's signing key. Someone who can only replace the files of a release cannot make the app install their installer. It does not protect against a stolen signing key. It is also separate from the Windows code signature that the installer has carried since version 0.55.0 (see [Get started](../getting-started/)): Windows looks at that one when you start the installer yourself, the update looks at the signed list.

To switch it off, untick **Check automatically, at startup and then every day** in **Settings**, **General**, **Updates**. You can still use **Check now**.

## What the app never does

- It never stores your git passwords or SSH passphrases itself. The only tokens it keeps are the forge tokens you add yourself under **Forge tokens**, encrypted, and never shown again.
- It never sends anything to Anthropic unless you use Claude, and never without your API key.
- It never reports usage, statistics or crashes. There is no telemetry in the code: the only internet requests are the ones above.
- It never sends your code or commit history to a forge or to the update server, apart from a push you start yourself (also when you create a pull request) and the title and description you confirm in that dialog.
- It never accepts connections from other computers: the askpass connection and the MCP endpoint listen on `127.0.0.1` only.
- It never overwrites an SSH key, and a key you remove goes to the recycle bin.

## When it goes wrong

- **Git keeps asking for a password.** Git has no credential helper. Run `git config --global credential.helper manager` once, and add the login again.
- **You are signed in with the wrong account.** Use **Sign in again** in the error at the bottom right, or **Remove** the login under **Settings**, **Credentials**.
- **The Credentials list is empty or says it cannot show logins.** See the reasons above. **Add login…** still works.
- **The update says the checksum does not match.** The installer is deleted. Try again later, or download it from the release page.
- **You moved to another Windows account and the Claude key or MCP token is gone.** The encrypted files belong to the old account and are left alone. Enter the key again, or generate a new MCP token.

## Related

- [Claude in the app](../claude-in-the-app/)
- [The MCP endpoint](../mcp/)
- [Branches and sync](../branches-and-sync/)
- [Keyboard shortcuts and the command palette](../shortcuts/)
