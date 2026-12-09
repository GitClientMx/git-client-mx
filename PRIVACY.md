# Privacy statement

Git Client MX is a git client for Windows. It sees your code, your commit history and your logins, so you should know what it does with them. This statement says it plainly, and every line of it can be checked in the source code.

Last updated: 9 December 2026, for version 0.55.0.

## In short

- **No telemetry.** The app sends no usage statistics, no crash reports and no analytics. There is no account, no user ID and no advertising. The code contains no tracking of any kind.
- **No server of our own.** The project runs no server that receives anything from the app. We do not collect, store or sell personal data, because we never get any.
- **The internet only for what you use.** Every request the app makes belongs to a feature, and goes to the server that belongs to that feature: your forge, Codeberg for updates, Anthropic if you use Claude. Only two run by themselves: the update check (which you can switch off) and the CI status of the commits on screen. The rest waits until you use the feature. The full list is below.
- **Your code goes where you send it.** Your code and history leave your computer when you push, and when you ask Claude for something; then the text that is sent is shown or available to you first.
- **Your passwords stay with git.** The app never stores git passwords or SSH passphrases. The few secrets it does keep are encrypted for your Windows account.

## What leaves your computer, and when

Git's own traffic (clone, fetch, pull, push, Git LFS) is not on this list: that is git talking to your remote, exactly as it does in a terminal.

| What | When | Where to | What is sent |
| --- | --- | --- | --- |
| **Looking for a new version** | 30 seconds after the start and then daily. On by default; switch it off under **Settings → General → Updates**. Builds you make yourself never look | Codeberg (`codeberg.org`) | A request for the latest release, without a login. The installer is downloaded only when you choose **Update**, and is checked against a signed checksum before it runs |
| **CI status, pull requests, issues and releases** | When an open repository has a remote on a forge (GitHub, GitLab, Forgejo, Gitea, Bitbucket, Azure DevOps). The CI lookup for commits on screen is automatic and cannot be switched off | Only the host in your remote URL | The repository's name on the forge and commit hashes, with your token if you have one. Never your code or commit messages. For a server the app does not know yet, three short requests without a login find out which forge it is |
| **Writing to a forge**: creating, merging, approving or commenting on a pull request, an issue, publishing a repository, adding a signing key | Only after you confirm a dialog that says what happens and on which repository | The forge of that repository | What the dialog showed you: a title, a description, a comment, a verdict, a key |
| **Claude** | Only when you use it, and only with your own Anthropic API key. Without a key nothing is sent | `api.anthropic.com` | What the function needs, such as the diff for a commit message. Text that looks like a password or token is removed first. **Show what is sent** displays the exact text before it goes, and can be made mandatory per repository |
| **A local model**, instead of Claude for small tasks | Only if you set it up | The address you choose (by default `127.0.0.1:11434`, on your own computer). The app warns when the address is not on your computer | The same text as it would send to Claude |
| **Jira or Linear** | Only if you set up a connection | Your Jira site, or `api.linear.app` | Read-only requests for an issue, with your key. A private or local address only if you allowed it for that tracker. A redirect to another host is never followed |
| **Dictation** | Your voice never leaves the computer: speech is turned into text locally. Only the one-time **Install** downloads something | `github.com` (the whisper.cpp program) and `huggingface.co` (the speech model) | A download. Both files are checked against a fixed SHA-256 before they are used |
| **Checking new dependencies** in the merge queue | Only on request. You first see which package name would go to which registry, and nothing is sent before you agree | The public registry of that package: npm, PyPI, crates.io, the Go module proxy, Packagist or NuGet | Package names only. If your project or user configuration points to a registry of your own, names of that ecosystem are not sent; neither are packages from git, a local path or the workspace |
| **The vulnerability database** | Only when you download it | `osv-vulnerabilities.storage.googleapis.com` | A download of the whole public OSV export of one ecosystem. The check against your dependencies runs on your computer, so no package name leaves it |
| **The agents' questions** in release notes | Only if you tick this in **Release…** | Your remote, together with the tag | The questions agents worked on (git notes) |

The requests carry no ID of you or your computer, only the login or key you gave for that service. They name the app at most in their User-Agent: `git-client-mx/<version>` for forges, trackers and the update check, `package-lookup/1` for the registries and the vulnerability database. The servers above do see your IP address, as with any visit to a website; their own privacy policies apply to that.

### Programs the app starts

The app runs programs that are already on your computer: `git`, the Git Credential Manager, `ssh`, and Claude Code in a terminal when you start an agent. They do their own networking, under their own rules. For example, what Claude Code sends to Anthropic is governed by Claude Code and your agreement with Anthropic, not by this app.

## What stays on your computer

- **Settings**: `settings.json` in `%APPDATA%\git-client-mx`, such as your recent repositories. No secrets.
- **Secrets**, all optional: your Anthropic API key, the token of the MCP endpoint, forge tokens and tracker keys. They are encrypted with Windows DPAPI, locked to your Windows account, next to `settings.json`. The app never writes a secret to disk in plain text; without DPAPI it refuses to store one. A token you saved is never shown again.
- **Logins for your remotes** stay with git's credential helper (on Windows: Windows Credential Manager). The app can list them and remove one, but never reads the password.
- **The command log** lives in memory only and is gone when you close the app. Passwords and tokens in it are replaced by `<redacted>`.
- **Snapshots of uncommitted work** are kept for 7 days by default (1 to 90, under **Settings**).
- **Copy diagnostics** puts a report on your clipboard, without paths, repository names or tokens (a branch name in a failed command can be in it, so read it before you share it). The app sends nothing by itself.

## What the app never does

- It never reports usage, statistics or crashes, and never phones home.
- It never sends your code or commit history to anyone, apart from a push you start yourself and the text you choose to send to Claude or confirm in a forge dialog.
- It never stores your git passwords or SSH passphrases, and never overwrites an SSH key.
- It never accepts connections from other computers. The login helper for git, the MCP endpoint (off by default) and the connection on which Claude Code agents report their progress listen on `127.0.0.1` only.
- It never loads scripts, fonts or images from the internet into its window. Its Content Security Policy allows those only from the app itself.
- It never sends a token to a host other than the one it belongs to, and only over HTTPS.

## Check it yourself

Git Client MX is open source under the [MIT license](LICENSE), so all of the above can be verified in the code:

| What | Where in the source |
| --- | --- |
| Update check | `internal/update` |
| Forges, Jira and Linear | `internal/forge` |
| Claude and local models | `internal/assistant` |
| Dictation | `internal/voice` |
| Package registries and vulnerability database | `internal/registry`, `internal/osv` |
| Encrypted secrets | `internal/settings` (`vault.go`, `secrets_windows.go`) |
| What listens on `127.0.0.1` | `internal/askpass`, `internal/mcp`, `internal/services/agent_hooks.go` |
| The window's Content Security Policy | `frontend/src/index.html` |

The user guide has the details, per feature: [Logins, keys and privacy](https://martijnschimmel.codeberg.page/git-client-mx/logins-and-privacy/) and [See what is sent to Claude](https://martijnschimmel.codeberg.page/git-client-mx/what-claude-sees/).

## Changes and questions

When the app starts sending something new, this statement changes in the same release. Its history is the git history of this file.

Questions or doubts: open an issue on [Codeberg](https://codeberg.org/MartijnSchimmel/git-client-mx/issues).
