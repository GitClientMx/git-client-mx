---
title: Publish a local repository to a forge
description: Publish to… creates the repository on GitHub, GitLab, Azure DevOps, Bitbucket, Forgejo, Gitea or Codeberg, sets origin and pushes your branch, after a confirmation that says where and whether it is public.
---

## The problem

You made a repository on your own computer with `git init`, and now it should live on a forge. Without the app you
open the website, create an empty repository, copy its address, run `git remote add origin …` and
`git push -u origin main`, and you hope you did not make it public by accident.

## The idea

**Publish to…** does these steps for a repository **without a remote**. You choose the host, the owner, a name and
whether it is private. Nothing goes to the forge until you have read the confirmation, which says what will be created, where,
and whether everyone can read it.

## How to use it

1. Open a repository that has a branch with at least one commit and no remote. You need a forge token for the host under
   **Settings → Credentials → Forge tokens**: the app only offers hosts it has a token for.
2. Open the command palette (`Ctrl+K`) and choose **Publish to…**. You find it also on **Repository → Remotes**, which shows a
   **Publish to…** button as long as the repository has no remotes. The command is hidden when there is a remote.
3. Fill in the form:
   - **Host**: a host with a token. A host whose forge the app does not know is listed as *not supported*, with the reason.
   - **Owner**: yourself, or an organization (GitHub, Forgejo, Gitea, Codeberg) a group (GitLab) or a workspace (Bitbucket) you may create repositories in. Bitbucket writes the name in the address in lower case. On Azure DevOps the owner is a project: the host is `dev.azure.com/your-organisation` (add a token under that name first), and a repository is always as private as its project, without a description.
   - **Name**: letters, digits, dots, dashes and underscores. The name of the folder is suggested.
   - **Description**: optional, at most 350 characters.
   - **Private repository**: on by default.
   - **Add a README.md** and **.gitignore** (both off by default): the app writes them in your folder, commits only those files and pushes that commit with the rest. A file that exists already is never overwritten; the dialog tells you which ones it left alone.

   ![The Publish to dialog with the host codeberg.org, the owner sam, the name tidewatch, a description and Private repository ticked](../../assets/screenshots/publish-form.png)

4. Press **Publish…**. A confirmation says what happens and where. When you untick **Private repository**, it says in
   capitals that the repository is **public** and the button is red.

   ![The confirmation Publish publicly: This creates sam/tidewatch on codeberg.org as a PUBLIC repository, everyone on the internet can read it](../../assets/screenshots/publish-confirm.png)

5. Press **Create and push** (or **Create public repository**). The app then does three things, always in this order:
   1. creates the empty repository on the forge;
   2. sets `origin` to its https address;
   3. pushes the current branch with `--set-upstream`.

## The repository already exists on the forge

You (or someone else) may have created the repository on the forge already, outside the app. The dialog then has a second
choice at the top: **Existing repository**.

1. Choose **Existing repository**, pick the host, and pick the repository from the list. The repository with the name of your folder is
   selected for you. The list shows the repositories your token can see, the last used first, at most 300.
2. Press **Link…**. The app sets `origin` to the https address the forge gives for that repository and fetches its branches.

Nothing is created on the forge. If the repository on the forge is still empty, the dialog says so and offers **Push <branch>**:
that pushes your current branch with upstream, so the forge shows your files. Nothing is pushed until you press it. If the
repository already has branches, you push yourself afterwards. Linking only works while the repository has
no remote. If the fetch fails (often a missing login), `origin` stays set and the dialog says so.

## When something goes wrong

- **The forge refuses.** The name already exists under that owner, the name is not valid, or you may not create repositories in
  that organization or group. The dialog shows the reason of the forge, and your input stays so you can change the name. Nothing was
  created and `origin` is not set.
- **The token lacks a right.** The message names the right that is missing:
  - GitHub: a classic token needs the `repo` scope; a fine-grained token needs *Administration: read and write* for the
    account, and under an organization the right to create repositories there.
  - GitLab: the token needs the `api` scope, and your role in the group must allow creating projects.
  - Forgejo, Gitea and Codeberg: the token needs `write:repository`, and `write:organization` to create under an organization.
  - Bitbucket: the token needs `admin:repository:bitbucket`, and your role in the workspace must allow creating repositories.
- **The push fails.** The repository was created, so the dialog says that it is there, and that it is empty. `origin` is set, so
  you can fix the cause (often a login) and press **Push <branch>** in the dialog, or **Publish** in the toolbar; both push the branch to `origin`. The app **never deletes** the empty repository
  for you: if you do not want it, remove it on the forge.

  ![The dialog after a failed push: the repository was created but main was not pushed, the empty repository stays on the forge](../../assets/screenshots/publish-push-failed.png)

## What it does not do

- It does not create a README, a license or a `.gitignore` on the forge: the repository is created empty, so your first push has
  no history in common to clash with. Add those files locally first (see **New repository** on the start screen).
- It pushes over https with the login git has for the host, not with the forge token: the token is only used for the request
  that creates the repository. With a missing login git asks for it as it does for any push.
- GitLab has *internal* repositories next to private and public. The app offers private and public only.

## Related

- [Branches and sync](../branches-and-sync/)
- [Logins and privacy](../logins-and-privacy/)
- [Getting started](../getting-started/)
