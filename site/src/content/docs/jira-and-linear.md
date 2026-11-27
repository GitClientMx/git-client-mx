---
title: Jira and Linear issues
description: Let the app read the title and status of PROJ-45 from Jira Cloud, Jira Data Center or Linear, in the tooltip and in New agent from issue, with a key that stays on your computer.
---

## The problem

A key like `PROJ-45` in a commit message is only a link until the app can read the issue behind it. With a connection to your tracker, pointing at the key shows its title and status, and **New agent from issue…** can start an agent on it, the same way it does for `#123` on the forge.

The connection is optional and read-only. Without it, nothing changes: the key stays a link.

## Set up a connection

1. Open the command palette (`Ctrl+K`) and run **Issue trackers…**.
2. Add a tracker: the prefix (`PROJ`) and the address of an issue, with `{id}` where the key goes, like `https://acme.atlassian.net/browse/{id}`.
3. Under **Connection**, choose what the tracker is:
   - **Jira Cloud**: the address of your site (`https://acme.atlassian.net`), the e-mail address of your account, and an API token. Make the token in your Atlassian account settings.
   - **Jira Data Center**: the address of your server and a personal access token from your Jira profile.
   - **Linear**: an API key from your Linear account settings. No address is needed.
4. Choose **Save**.

The key you type goes to the encrypted vault of the app, under the host of the tracker (for Linear, `api.linear.app`). It never comes back into the dialog: afterwards the field says **Saved: type to replace**. Leave it empty to keep the key you have. The key goes only to that tracker, is never written to a log, and is also listed (as a host, never the key itself) under Forge tokens in Settings, where you can remove it.

There is one key per server. Two trackers that use the same server, such as two prefixes on one Jira site, share its key: type it once, and the app refuses to save two different keys for the same server instead of letting one replace the other.

The app asks for `https` addresses only.

## What you get

- **The tooltip.** Point at `PROJ-45` and the tooltip shows its title and status, like `PROJ-45 Fix the login (In Progress)`. The app asks the tracker once per key.
- **New agent from issue.** Run **New agent from issue…** and type `PROJ-45` (or paste the address of the issue). The New agent dialog opens with the issue as a card at the top, the name `issue-proj-45`, and the title and link as the task. Jira Data Center and Linear also give the description; Jira Cloud gives only the title and status, because its description is not plain text. You read and change the task before the agent starts.
- **Secrets stay out.** The text of the issue is cleaned of anything that looks like a password or token before it becomes a task for an agent. It comes from other people, so read it before you start.

If the tracker refuses the key, or the issue does not exist, the tooltip stays the plain link and New agent from issue says it could not read the issue. Check the key under **Issue trackers…**.

## A server on your own network

A company Jira often sits at an internal address. The app does not ask a private or local address by default, so a hostile address cannot make it probe your network. For your own server:

1. Tick **This server is on my own network** on that tracker's row.
2. Choose **Save**. The app asks you to confirm, and says which address it will send requests to and that your key goes with them.
3. Choose **Allow** only if you run that server yourself.

Without this, saving such an address is refused. Linear is always the public service, so it has no such option. The app also never follows a redirect to another host, so a key does not leave for a different server.

## What the app cannot do

- It only reads. It never changes an issue.
- It reads one issue at a time, by key. It does not list or search a tracker, and does not support Trello or other trackers.
- It does not count or charge anything: it is your own account on your own tracker.
