---
title: Run your tests in WSL (and install Go there)
description: Why the merge queue can run your tests in WSL on Windows, how to install Go in a WSL distribution, and how to switch it on in the app.
---

## The problem

On Windows, the merge queue runs your test command in `cmd.exe`. That works, but it can be slow in one
particular way: tests that start many processes. A Go project that tests git behaviour starts thousands of
`git` processes, and on Windows every process costs tens of milliseconds to start. This app's own Go tests
took fourteen minutes on Windows and about a minute on Linux, with the same code.

The queue tests every trial merge, one after another. If one run takes minutes, you wait minutes before
**Ready to merge** appears, and an agent that you send back waits as long.

## The idea

**WSL** (the Windows Subsystem for Linux) is a real Linux that runs inside Windows. The app can start your
test command there instead of in `cmd.exe`. The test command still runs on the same temporary checkout of the
trial merge, so nothing about the merge changes, only where the tests run.

The catch is that WSL is a separate computer as far as your tools are concerned. **Whatever your tests need,
Go, Node, PHP or anything else, has to be installed inside the Linux distribution too.** The Go you installed on
Windows is not visible there. This page walks through that for Go, which is the most common case, and then
through the switch in the app.

Everything on this page is optional. If your tests are fast in `cmd.exe`, leave it as it is.

## Install WSL

If you have never used WSL, open a terminal on Windows and run:

```
wsl --install -d Ubuntu-24.04
```

Restart if Windows asks for it, then start **Ubuntu 24.04** from the Start menu once. It asks you to choose a
user name and a password for the Linux side. Afterwards `wsl -l -v` lists it:

```
  NAME            STATE           VERSION
* Ubuntu-24.04    Running         2
```

Any distribution works, but the commands below are for Ubuntu and Debian.

## Install Go in WSL

Do this inside the distribution: open **Ubuntu 24.04** from the Start menu, or run `wsl -d Ubuntu-24.04` in a
Windows terminal.

1. **Check which Go version your project wants.** It is the `go` line in `go.mod`. Do not use `sudo apt install
   golang-go` unless that is enough: Ubuntu ships an old Go, and a project that needs a newer one cannot build
   with it.

2. **Download Go from go.dev.** Take the current Linux archive from <https://go.dev/dl/>; use `amd64` on a normal
   PC and `arm64` on a Windows-on-Arm PC. Replace the version in the file name with the one you chose:

   ```sh
   sudo apt update && sudo apt install -y curl ca-certificates git
   curl -LO https://go.dev/dl/go1.26.0.linux-amd64.tar.gz
   sudo rm -rf /usr/local/go
   sudo tar -C /usr/local -xzf go1.26.0.linux-amd64.tar.gz
   ```

3. **Put Go on the `PATH`, in `~/.profile`.** This is the step that is easy to get wrong:

   ```sh
   echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.profile
   ```

   The app runs your command in a *login shell* (`sh -l`), which reads `~/.profile` and **not** `~/.bashrc`.
   Go that is on the `PATH` only through `~/.bashrc` works when you type `go version` yourself and still
   gives `go: command not found` in the queue.

4. **Check it the way the app runs it**, from the Windows side:

   ```
   wsl -d Ubuntu-24.04 --exec sh -lc "go version"
   ```

   It should print something like `go version go1.26.0 linux/amd64`. If it does, the queue will find it too.

Tools that need more than Go go the same way. A project with cgo needs a compiler (`sudo apt install -y
build-essential`), a Node project needs Node, and so on. Install them in the distribution, and make sure the
login shell finds them with the same `wsl ... sh -lc` check.

#### What about git and the module cache?

Ubuntu comes with `git`. Go keeps its downloaded modules and its build cache in your Linux home folder, so the
first run of a new project downloads its modules and every later run starts from the cache. That is another
reason a run in WSL gets faster after the first one.

## Set it up in the app

The choice is per repository and is stored in the app, not in the repository.

1. Open the **Worktrees** view and press **Checks** in its toolbar.

   ![The Checks menu in the Worktrees view, with Tests, Auto-send to the agent, Build together and Boundaries](../../assets/screenshots/wsl-checks-menu.png)

2. Choose **Tests**. A dialog asks for the command.
3. Type the command **as you would on Linux**: `go test ./...`, not a Windows path or a `.bat` file.
4. Tick **Run in WSL**. The **WSL distribution** list becomes available. Keep **Default distribution**, or
   choose the one where you installed Go, such as **Ubuntu-24.04**.

   ![The test command dialog with the command go test ./..., Run in WSL ticked and the distribution Ubuntu-24.04 chosen](../../assets/screenshots/wsl-test-dialog.png)

5. Press **Save**.

The list shows the distributions that are installed. The ones from Docker Desktop are left out, since nobody
runs tests in them. A distribution you chose that has since been removed stays in the list as **(not
installed)**, so the choice does not change behind your back; the queue then says it is missing.

The checkbox only exists on Windows. If you do not see **Run in WSL** in the dialog, you are on Linux or macOS,
where the command already runs in `sh`. If the dialog says *WSL is not available now* in the text under the
command, the app could not start WSL: install it as described above.

### Try it

Add a branch to the [merge queue](../merge-queue/) as usual. The card now shows **WSL (Ubuntu-24.04)** next to
the command (or just **WSL** for the default distribution), and **Show output** has what the tests printed. If
the tests fail, the agent that gets the failure is told they ran on Linux, so it does not look for a Windows
problem.

## What is different in WSL

- **It runs in a copy on the Linux file system.** The trial merge is checked out on Windows as always, then
  copied to `~/.cache/git-client-mx/trials/` inside the distribution, and the command runs there. Linux reaches
  the files on `C:` through a network protocol (`/mnt/c`), so every file a test opens, or `npm ci` writes, is a
  round trip to Windows. In the copy it is not: with this app's own tests, `npm ci` took 106 seconds on `/mnt/c`
  and 10 in the copy. Paths in the output point into the copy, which is removed when the tests end. If the copy
  cannot be made, for example because the disk is full, the output says so and the tests run on `/mnt/c`:
  slower, but the same tests.
- **It is a login shell.** The command runs in `sh -l` of the distribution, with what `~/.profile` adds to the
  `PATH`.
- **Line endings are LF.** The trial merge is checked out as git does on Linux, whatever `core.autocrlf` says on
  Windows.
- **No git config, no credential helper.** Your global and system git config are switched off, so a credential
  helper from WSL or Windows never takes part. Git commands inside the checkout do not work: it belongs to the
  repository on Windows, and Linux git cannot follow its Windows paths. Tests that make their own repositories
  in a temp folder work fine.
- **Stopping is clean.** **Remove**, **Retry** and a new commit stop the tests, and also what they started in
  WSL.
- **No silent fallback.** If WSL or the distribution is missing, the card says so and nothing goes to the agent.
  The app never falls back to `cmd.exe` by itself, because tests that pass on Windows prove something else.
- **Bisect uses it too.** [Bisect](../bisect/) runs the same test command with the same choice, but without the
  copy: it can test in your own working folder, and what the tests write there stays there.

## Make it faster

- **Give WSL more processors.** WSL 2 gets the number of processors and the memory that `%UserProfile%\.wslconfig`
  allows, under `[wsl2]` as `processors=` and `memory=`. Test runners such as `go test` and Vitest use every core
  they get, so a limit of 4 on a 16-core laptop makes the tests wait for the processor. Run `wsl --shutdown`
  after changing the file.

## When it goes wrong

- **`go: command not found`.** Go is not installed in that distribution, or `/usr/local/go/bin` is on the
  `PATH` only in `~/.bashrc`. Do step 3 above and check with `wsl -d <name> --exec sh -lc "go version"`.
- **`go.mod requires go >= 1.xx`.** The Go in WSL is older than the project wants. Install a newer archive
  (repeat step 2, which removes the old one first). Recent Go versions can also fetch the toolchain a project
  names, but that needs network access from WSL.
- **WSL is not installed, or the distribution is gone.** Run `wsl --install -d <name>`, choose another
  distribution in the dialog, or untick **Run in WSL**. Then press **Retry** on the card.
- **The distribution is not in the list.** The list comes from `wsl -l`. A distribution that does not show up
  there is not installed for your Windows user.
- **It passes in `cmd.exe` and fails in WSL, or the other way round.** That is the point of the checkbox:
  Linux and Windows differ in case-sensitive file names, path separators and line endings. If your project
  ships to Linux, the Linux result is the one that counts.
- **The first run is slow.** The module download and the first build fill the caches in your Linux home
  folder. The runs after that are much faster.

## Related

[The merge queue](../merge-queue/) explains the checks around the tests, and [Find the commit that broke
something](../bisect/) uses the same test command.
