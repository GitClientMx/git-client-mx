---
title: Across repositories
description: One page for a group of repositories, or for your open tabs - CI of the main branch, pull requests that wait for your review or are yours, issues assigned to you, and where each repository stands locally.
---

## The problem

You have a handful of repositories. To know what waits for you, you open each forge in the browser: is `main` red, did someone ask for
your review, which issues are yours. That is a round every morning, and you miss things.

## The idea

**Across repositories** shows, for every repository of a [group](../repository-groups/) or of your open tabs:

- **CI of the main branch**: the newest run on `main` (or whatever `origin/HEAD` points to), with a mark and a word, so you see red without colour.
- **Waiting for your review**: open pull or merge requests where you are asked to review.
- **Your pull requests**: open pull or merge requests you opened.
- **Assigned to you**: open issues assigned to you.
- **The local state**: the current branch, how many files have changes, and how far the branch is ahead or behind its upstream.

Who *you* are differs per forge: you may be `sam` on one host and `sam-v` on another. The app asks each host who the token of that host
belongs to, so every repository is filtered for the right person. It works the same on GitHub, GitLab, Azure DevOps, Bitbucket (which has no issues), Forgejo, Gitea and Codeberg, and it does
not use the search API of any of them.

## How to use it

1. Open the page with **Across repositories** next to a group on the page **Repository groups**, or press `Ctrl+K` and choose
   **Across repositories…**.
2. Pick what to show with the switch at the top: **Open tabs**, or a group.
3. The four boxes at the top count over all repositories: what waits for your review, your own pull requests, the issues
   assigned to you, and the repositories with commits to push.
4. Below them is one line per repository, in columns: **Here** (the local state), **CI on main**, **Review**, **Yours** and
   **Assigned**. A dash means none, a question mark that the forge could not say. A line with something for you has a light
   background and is open, with the pull requests and issues themselves; the arrow on the right closes it.
5. Click what you want to act on:
   - a pull request, an issue or the CI line opens that repository in the tab **Repository**, on the right list, with that item selected;
   - the local state opens **Changes** of that repository;
   - the name of the repository opens it on its usual first view.
6. Switch to **Remotes** at the top for every remote of these repositories in one table: repository, remote, address and
   protocol. Filter on a host, tick the rows you want, and:
   - **Fetch** fetches them, without asking for a password: a remote that needs a login you have not stored says so on its line;
   - **Move to another host…** moves them, for example from GitHub to Codeberg: it creates each repository there, pushes every
     branch and tag, and switches the address only when that worked (see [Remotes](../repository-tab/#remotes));
   - **Switch to SSH…** writes the SSH form of each address;
   - **Make default** makes the ticked remote the default of its repository (one per repository).

   Move and Switch to SSH show every new address first, and say per remote what happened or why it stayed. Click a repository's
   name to open it on **Remotes**.

![Across repositories for the group Harbour: the CI of main, the pull requests that wait for review, your own, and the issues assigned to you, per repository](../../assets/screenshots/across.png)

## When it asks the forges

The forges have rate limits, so the page is careful:

- It asks **only when you open the page or press Refresh**. Nothing polls in the background.
- It asks three repositories at a time, and uses the cache of the app: a second visit within a minute (15 seconds while a run is going) shows the same answer without
  new requests. **Refresh** skips the cache.
- Per list it reads the 15 most recently updated items, like the tab Repository.

## When there is no forge part

A repository always shows its local state. Under its name, the page says in one short line why the forge part is missing:

- **No forge behind the remote**: the remote is not on a forge the app knows, or there is no remote.
- **No token for this host**: without a token the app does not know who you are there. Add one under
  **Settings → Credentials → Forge tokens**.
- **The host did not accept the token**: the token is wrong or expired.
- **Rate limited**: the host asked the app to slow down. The lists that did arrive stay, and the page says that they may be out of date.
  The app leaves that host alone until the time the host gave, so pressing Refresh again does not make it worse.
- **The host did not answer in time**: try again with Refresh.

A folder that no longer exists, or that is no longer a repository, gets one clear line instead of an error. It stays in the group
until you remove it on the page **Repository groups**.

## What it does not do

- It does not show the whole of GitKraken's Launchpad: no pull requests of other people that do not involve you, and no issues you are only mentioned in.
- The lists hold the 15 most recently updated items, so an old issue assigned to you in a busy repository may not show; the tab
  **Repository** of that repository has the same limit.
- A group does not have its own window yet.
