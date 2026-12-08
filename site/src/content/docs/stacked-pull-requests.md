---
title: Stacked pull requests
description: Open one pull or merge request per branch of a chain of agents, each on top of the one below, on GitHub, GitLab, Azure DevOps, Bitbucket, Forgejo, Gitea or Codeberg, and move the next one to main when its parent lands.
---

## The problem

Agent B builds on agent A (see [Build on another agent](../agent-cockpit/#build-on-another-agent)). A reviewer on the forge
should be able to read A's change and B's change separately. If you open B's pull request against `main`, it shows A's commits
as well, and the reviewer reads the same code twice. Without the app you create A's request, then B's with A's branch as its
base, then C's, you paste a list of the others into every description, and when A lands you change the base of B by hand.

## The idea

**Open stacked pull requests…** does this for the chain the cockpit knows. The lowest branch gets a request against your main
branch, and every branch above it a request whose **base is the branch below**. The forge then shows only the commits of that
one branch. Every request the app creates gets a description that lists the whole stack with links and marks the current one.

When the request below has landed, open the dialog again: the app sees it and offers to change the base of the next request to
main.

## How to use it

1. Select the **top** agent of the chain (the one that builds on the others) in the cockpit. The command appears when the
   agent has a parent, the forge is one the app can open requests on, and the app has a token for it (see
   **Settings → Credentials → Forge tokens**).
2. Press **⋯** (More actions) and choose **Open stacked pull requests…** (**merge requests** on GitLab). The same entry is in the
   right-click menu of the list.
3. Read the confirmation. It names the forge and the repository, and lists the branches from the bottom up with what happens to each:
   - **Push agent/a and create a pull request into main**
   - **Push agent/b and create a pull request into agent/a**
   - **Change the base of #42 from agent/a to main: its parent has landed**
   - requests that already exist with the right base stay as they are, and are listed.

   ![The confirmation Open stacked pull requests on codeberg.org/sam/tidewatch: agent/rate-limit into main, agent/api-docs into agent/rate-limit, and the rule that the app stops at the first failure and removes nothing](../../assets/screenshots/stack-confirm.png)

4. Press the button (**Create 2 pull requests**). The dialog stays open and says that it works from the bottom up, because each
   branch is pushed first. Then it shows what happened.

   ![The result: the stack is open on codeberg.org/sam/tidewatch, with the two requests created](../../assets/screenshots/stack-done.png)

## When the parent has landed

Merge the lowest request on the forge. Then open **Open stacked pull requests…** again for the top agent. The lowest branch is
listed as *already merged*, and the request above it as **Change the base of #42 from agent/rate-limit to main**. Nothing changes
on the forge until you press the button.

![The confirmation after the lowest request was merged: it is already merged, and the base of the next request is changed to main](../../assets/screenshots/stack-landed.png)

If the parent landed as a squash or rebase merge, the commits of the parent are still in the branch above it. Use
**Rebase onto main…** in the cockpit (see [Build on another agent](../agent-cockpit/#when-a-landed-as-a-squash-or-rebase-merge)) and
push, so the request shows only its own commits. The app does not do that for you.

## When something goes wrong

The app creates the stack **from the bottom up** and stops at the first step that fails. What is already on the forge stays, the
rest is not started, and **the app removes nothing**: no request is closed, no branch is deleted. The result names what is left,
with the numbers, and gives the reason of the forge.

![The result after a failure: agent/rate-limit is open as #41, agent/api-docs failed because the base branch does not exist, and nothing is removed](../../assets/screenshots/stack-failed.png)

Typical reasons, as the forge words them: the base branch does not exist on the forge, the token may not create requests, or the
branch has no commits of its own. Fix the cause and open the stack again: requests that exist are recognized and left alone,
so it continues where it stopped. Requests made in the earlier run keep the description they were made with, which does not link the
ones that came later.

- **No token.** The dialog says so and the button stays off. The message names the host.
- **The dialog is out of date.** If the stack changed on the forge between the confirmation and the button, the app refuses and
  asks you to open the dialog again, instead of doing something you did not read.
- **A description could not be updated.** The requests are there, but one of them does not list the whole stack. The dialog
  says which.

## What the app chose, and why

- **Ordinary pull requests on every forge.** GitHub has a feature of its own for stacked pull requests, but there is no API for it
  that this app can call and verify, and no other forge has it. So GitHub, GitLab, Azure DevOps, Bitbucket, Forgejo, Gitea and Codeberg all get ordinary
  requests with the parent branch as base. The dialog says so.
- **No external service.** No Graphite and no other service is involved, and nothing costs anything.
- **Descriptions of existing requests stay as they are.** The app writes the stack list only in the requests it creates itself,
  so it never overwrites what someone wrote. They are linked from the new ones.
- **A forge that cannot change the base from the app** says so in the step (*change it to main on the forge*) instead of failing.
  GitHub, GitLab, Azure DevOps and Forgejo can.

## What it does not do

- A chain of your own branches (not agents) is not covered yet.
- It does not merge anything. Merging the requests, from the bottom up, is yours.
- It does not remove the branches or requests of a stack, also not after a failure.

## Related

- [The agent cockpit](../agent-cockpit/)
- [Branches and sync](../branches-and-sync/)
- [Logins and privacy](../logins-and-privacy/)
