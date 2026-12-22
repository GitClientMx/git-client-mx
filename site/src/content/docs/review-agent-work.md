---
title: Review an agent's work like a pull request
description: Comment on single lines and send them to the agent, see what changed since the last round, spot work outside the request, and let a second agent and a mutation check try to prove the tests mean something.
---

## The problem

An agent hands you a branch with 40 changed files. Reading them in alphabetical order is not a review. You also
have questions a pull request tool would help with: did it do what I asked, or did it also reformat three files?
What changed since I told it to fix things? Do the tests it wrote check anything? And once you spot two lines you
dislike, you do not want to copy them into a terminal and type an explanation.

The [merge queue](../merge-queue/) already runs your tests and flags suspicious patterns. This page is about the
part that stays with you: **reading the work**. Everything below happens on your computer, on the branch, and
changes nothing on it.

## The idea

All of it sits in the **merge dossier**: the dialog that tells the story of a branch. It opens when you press
**Merge into main…** on an agent in the [cockpit](../agent-cockpit/), or **Merge into main** on a card in the
queue, and read-only when you click the label of an agent branch in the [History graph](../history/#agent-lanes-in-the-graph).
The sections below appear in that dialog, in that order, unless they say otherwise.

Some of the help comes from Claude and some does not. The sections say which. Where Claude is involved, a
sentence is only ever a hint: the diff itself stays the proof.

## When a branch adds nothing

A branch can have commits of its own while every change in them is already in the base, for example because the same work
came in from the remote. Merging it would only add an empty merge commit, so the app does not do that:

- The cockpit shows the worktree as **Already in main: nothing to merge**, and offers **Remove worktree…** instead of
  **Merge into main…**. Removing can take the branch along, and Undo brings it back.
- The merge queue does not accept the branch. A card whose content landed in the meantime fails with the same explanation.
- Merging such a local branch from Branches, History or MCP is refused.

Pull, merging a remote branch or a tag, and git flow work as before: there an empty merge commit can be needed to join two
histories.

## Check what was asked against what was done

### Files outside the request

Under **Request and diff** the dossier compares the request of the agent with the diff. The request is what the
agent wrote down with `record_intent` after its commits (see [the MCP page](../mcp/#what-agents-can-report-back)). If
there is no recorded request, this section does not appear.

Without Claude, the app uses fixed patterns and shows a warning such as *3 files outside the files the request
names*, with a label per file:

- **lockfile**: a lockfile such as `package-lock.json` changed;
- **only reformatted**: only whitespace changed in the file;
- **other folder**: the file lies in another folder than the files and folders the request names.

This is a warning, never a block. A request like "clean up the module" legitimately touches many files, and
the label says *outside the files the request names*, not *wrong*. If the request names no file or folder, there is
no *other folder* label, but lockfiles and reformatting are still flagged.

**Compare with Claude** goes one step further, if you have an [API key](../claude-in-the-app/). It sends the
request and the diff to Anthropic (without secrets, see [What is sent to Claude](../what-claude-sees/)) and
gets two lists back: **Part of the request** and **Not part of the request**, with one sentence per file. Only files
that are really in the diff are shown. The answer is kept on this computer, in the `.git` folder of the repository (so it never
ends up in a commit), and shown again the next time you open the dossier, without asking Claude again. It says when it was made, and
when the branch has moved since then it says that the answer is about an earlier state: press **Compare again**. Only the diff per file goes along,
not a summary of file names.

When files fall outside the request, a button **Note N outside files as a rejection** (the files from the fixed patterns and from
Claude, at most 20) records them on the [Rules board](../learn-from-agents/). There you can make a rule for your CLAUDE.md of it. Nothing is sent anywhere by this. This check has no preview window: if the repository is set to
[always show what is sent](../what-claude-sees/#what-always-show-this-covers), it refuses instead.

### Reading order

Under **Reading order** the files of the branch are sorted in a fixed order, so you meet the core first:

1. **Production code**
2. **Tests**
3. **Lockfiles**
4. **Only reformatted**

Tick the box in front of a file when you have read it. **All read** ticks every file that is still unread; it asks for a second click first, because it also marks the files you did not open. In Compare, a click on a file name shows its diff. **Only unread** hides what you finished, and the line on top
says how many files are left. If a file changes after you ticked it, for example in the next round, it becomes
unread again and says **changed since you read it**. These marks are kept on your computer, per branch, and never
in a commit.

The button **Why are these here?** asks Claude for one sentence per file, based on the commit subjects and a piece of
the diff. It uses the same preview as the commit message: you can look at the exact text first (see [What is sent
to Claude](../what-claude-sees/#show-what-is-sent)). The sentence stands next to the number of changed lines; if
it does not match the diff, believe the diff.

The same list is available in [Compare](../compare/#compare-the-work-of-an-agent): choose **Reading order** above
the files when the right-hand side is a local branch.

## Comment on lines and send them back

Spotted two lines you want changed?

1. Open the review dossier of the agent. **Review** in the [cockpit](../agent-cockpit/), the row *Review …* under
   **Dossiers**, **Review N commits** in the dossier of a question the agent asks you, and **Review …** at the bottom of
   [Compare](../compare/) when the right-hand side is the branch of an agent all open it.
2. Point at a line in the diff and click the **+** that appears next to its number. To comment on several lines,
   select their text first and click the **+** of one of them, or press **C**. Right-clicking and choosing **Comment on
   this line…** (or **Comment on these lines…**) does the same.
3. A box opens under the diff, with the file, the lines and their code. Write your comment and press **Save comment**
   (`Ctrl+Enter`); **Cancel** (`Escape`) drops it. The comment then stands as a row under its line.
4. Press **Send N comments to &lt;agent&gt;** at the bottom. It is there as long as you have open comments the agent has
   not had yet, next to the green **Add to merge queue**. The comments go to the agent as one task (at most 30 at a
   time). If Claude Code runs in a terminal in the app, the task is typed there; otherwise it is copied to the clipboard,
   ready to paste.

**Your comments on this branch** stays under the diff, with every comment as a card: its state, its file and lines,
the text of those lines, what you wrote and the answer of the agent. Open comments come first, with an orange label and
edge; what the agent dealt with comes below under *Addressed*, with a green label. Each card has one button, **Mark
addressed** (or **Reopen**), and a **⋯** menu with **Send only this one to the agent**, **Post to the forge…** and
**Delete comment**. The line at the foot says whether it was sent and what became of it, such as *Sent to the agent 2 h
ago · addressed in ffabcb1 …*, or *Not sent yet*. Click the place of a comment (such as `src/server.ts, line 21`) to open
that file, scroll the diff to the line and show the comment in the box.

You can see where you are at a glance:

- the line above the reading order says how much you read and how many comments are open and not sent, such as
  *1 of 2 read · 2 open comments · 1 not sent*;
- a file with open comments shows their number in the reading order;
- the line at the bottom says *Comments sent at 14:32; waiting for the agent* until the agent commits again, and then
  *2 of 3 comments addressed*.

When the agent comes back with new commits, the row under **Dossiers** says **Review &lt;agent&gt; again** with how many of
your comments were addressed, and the dossier opens with **Changed since last round** already shown. While you wait,
the row says *Comments sent, no new commits yet*.

Click one of your own comment rows in the diff to open it in the same box: the whole text, the replies of the agent and
its state, with **Mark addressed** (or **Reopen**) and **Delete**. A comment cannot be edited; delete it and write a new
one. The rows of the AI review in the merge queue cannot be opened this way.

In Compare, the **+** and the box work too when the right-hand side is a local branch; the list and **Send to agent**
are in the review dossier.

A comment stays on your computer, in the `.git` folder of the repository, until you delete it. A comment that was sent
says *Sent to the agent* and when. At most 30 comments go at once; secrets in your text are removed first. It is the same
mechanism as for [comments from a forge](../agent-cockpit/#the-comments-of-the-reviewers).

### Which comments are still open

After a few rounds you no longer know which of your comments the agent dealt with. The dossier works it out for each comment, and
writes it under the comment:

- **open**: the line is still there as you saw it (*still open*). A block of lines that git sees as moved, within the file or to another file, is not a change: the comment follows it. The same goes for lines that were joined or split differently (the same text apart from spaces and line breaks), as long as it can only be one place and the code is at least 20 characters;
- **addressed**: a later commit on the branch changed or removed that line, shown as *addressed in* the hash and subject of that commit;
- **unknown**, with the reason: the app cannot follow the line, for example because the file is binary, did not exist yet when you
  commented, or the commit is gone after the branch was rewritten. An unknown comment is listed under **Open**, because it needs your attention.

The app follows the line commit by commit, also when lines move or the file is renamed. If the agent rewrote the branch, it compares the whole branch
once instead, and then cannot name a commit. This is a guess from the diff, not a judgement about whether the problem is really solved, so
you can overrule it: **Mark addressed** on an open comment, **Reopen** on an addressed one. A choice of yours is marked *(set by you)* and lapses
when the commits start to agree with it.

The switch **Open · N**, **Addressed · N** and **All · N** above the list filters the comments. Sending only takes the
open comments the agent has not had yet, so it is not asked again about what it already fixed or already got. To send
one comment on its own, use **Send only this one to the agent** in its **⋯** menu.

In the review dossier (**Dossiers** → the agent) the comments also sit in the diff itself: a one-line row under the line they
are about, blue for yours and amber for the findings of Claude’s review in the merge queue, with the state (*open*, *addressed*)
or the severity on the right. Hover over a row to read the whole text. A comment on a range of lines sits under its last line.

The agent can answer a comment. The prompt that **Send to agent** gives lists the id of each comment, and the agent calls the
tool `reply_to_comment` with that id. The reply shows under your comment in the list (*The agent (client name): …*) and as a row in the diff of
the dossier. A reply never closes a comment and never changes its state: the commits decide that, or you. Secrets in a reply are
removed, and a comment holds at most 20 replies. The list reads again when the agent reports its status.

You can write a comment in Compare or in the diff of the review dossier, with the **+**, the key **C** or the context menu. The list reads again at once.

What it does not do: follow a line through code that was rewritten, or moved in pieces smaller than git recognises as a block.

## See what changed since the last round

After you sent the agent back, you do not want to read the whole diff again. In the header of the changes in the review
dossier, press **Changed since last round**; the same comparison is under **Commits** in the merge dossier, as
**Compare with previous round**. It runs `git range-diff` between the branch as it is now and as it was in the
previous round. For each commit you see whether it stayed the same, changed (with what changed inside it), is new or
is gone, in colour.

The previous round is the branch as it was when you last pressed **Send to agent**. If you never did, it is the branch
as it was before it last moved, read from the reflog.

- If the agent squashed or rewrote the commits, no commit of the old round matches one of now. The app says so and
  names the two tips, so you can [compare](../compare/) them yourself.

### Against an earlier round of the merge queue

The merge queue remembers the tip of the branch for each of its test rounds (the last 20, and a retry without a new commit
is not a new round). When it has two or more, the merge dossier gets an **Against** list next to the button: pick
**Merge queue round 2** to see what changed since the queue's second round, instead of since the previous one.

### Two attempts of a best-of-N run

Above the attempts of a task, **Compare … with …** takes two attempts and runs `git range-diff` between them: which
commits they have in common, which differ and what differs inside them. Each attempt is compared from where it split off
from your branch, so attempts that started at different moments still line up. Two attempts rarely share commits, since
each made its own; then the app says nothing matched and you read them side by side in the attempt columns instead.

## Run the tests that matter first

**Tests that touch this diff** lists tests that are likely to be affected by the branch, with the reason for each:

- **changed in this branch**: the test file is itself in the diff;
- **name matches** a changed file, as `parser_test.go` does for `parser.go`;
- **changed with the same lines** of a changed file **in N commits**: in the history the test changed at least twice in commits that
  touched the same lines you changed (`git log -L`), not only the same file. This is the stronger evidence and is listed first.
- **changed with** a changed file **in N commits**: in the history the two changed together at least twice. If you only added lines
  (there are no old lines to follow), or a test is already listed by the lines, this is what you get.

The detection of test files covers Go, JavaScript and TypeScript, PHP, Python, C#, F# and Visual Basic (`CartTests.cs`),
Java, Kotlin, Groovy and Scala (`CartTest.java`, `CartIT.java`) and Rust (`tests/cart.rs`). **Run these** runs `go test` for the
packages of the Go tests in the list, in the agent's worktree. A Go module in a subfolder works too: its tests run with
`go -C <folder> test`, after those of the root module, and the first failing module stops the round.

JavaScript and TypeScript tests run through the `test` script of the `package.json` above them (`npm test`, in that
folder, so a subfolder works too), when that script uses `ng test`, Vitest or Jest; the app adds the file names and, for
a script that watches, the option to run once. PHP tests run with `php vendor/bin/phpunit <file>` when the
`composer.json` in the root of the repository requires `phpunit/phpunit`.

The other languages run with the test command the root of the repository suggests (see
[the merge queue](../merge-queue/#how-to-use-it)), narrowed to the tests in the list:

- **.NET**: `dotnet test --filter "FullyQualifiedName~CartTests."`, when the root has exactly one solution or project.
- **Maven**: `mvn test -Dtest=CartTest` (or `mvnw`), also in a project with modules.
- **Gradle**: the test task of the subproject of each test, such as `gradle :app:test --tests CartTest` (or `gradlew`).
  The app takes the folder above `src/test` as the name of the subproject.
- **Python**: `python -m pytest <files>` (or through uv or Poetry), when the project uses pytest.
- **Rust**: `cargo test --test cart` for the files in `tests/` in the root.

Tests that do not match this are listed but not run, and the heading says how many can be run here. The result says **Quick round passed** or **failed**, with the output.

It is a quick round, not a replacement: a test that is not in the list can still break, and the full test run of
the merge queue stays the last gate. The result is not stored in the queue.

## Make the tests prove themselves

An agent that makes tests green can also write tests that never fail. Two sections help you find out. Both are
buttons: they take time, so they never run on their own.

### Check the tests

This is a small **mutation test**. The idea: if you break the code on purpose and no test notices, the tests do not
really check that line. **Check the tests** (its button is **Run the check**) takes the lines the branch changed, changes one thing at a
time in a temporary copy (a comparison flips: `<` becomes `>=`; `&&` becomes `||`; a number in a comparison moves by one; `true` becomes `false`; in Go a `return` gives the zero value), and runs the tests. A mutation that
the tests catch is fine. One that *survived* is a place to look. The result reads *2 of 5 mutations survived*, with
the file and line of each.

- **Languages.** Go runs the tests of the package. JavaScript, TypeScript, C#, Java, Kotlin, Scala, PHP, Python and Rust run the whole
  test command of the merge queue for every mutation, so they take longer; the first run without a mutation sets the time limit. In those
  languages an operator only counts when it has a space on both sides (`a < b`), and comments and strings are skipped, so generics and arrows
  stay as they are. When there are more places than your limit, the ones most likely to go unnoticed are tried first (boundaries before comparisons).
- **Safety net.** A safety net branch only adds tests, so there are no changed app lines. There the check runs the tests once to get the
  coverage report and mutates the app lines the tests run: a survivor is a line that runs but that no test checks. Without a coverage
  report it picks from all app code.
- **Limits.** At most 10 mutations by default (you can set up to 50), 2 minutes per mutation, 20 minutes in total,
  one run at a time per repository. **Stop** cancels it.
- **A survivor is a hint, not a verdict.** Some changes cannot be told apart by any test, and the line may be dead
  code. Mutations that do not compile, time out, or lie in a package whose tests already fail are listed apart and
  not counted.
- Your working folder and the agent's branch are not touched; everything happens in a temporary worktree.
- **Ask the agent to catch these** sends the agent the surviving mutations, with file, line and what changed, and asks
  it to make the tests fail on each one without changing the code (for a safety net: only tests).

### Try to break it

The agent that wrote the code rarely finds its own mistakes. **Try to break it** (its button is **Start**) starts a **second** Claude Code agent
in a throwaway worktree of the branch, with one job: write a test that fails on this change, or say honestly that it
found nothing. It may only add new test files; nothing on the branch changes. It is only offered for branches that
start with `agent/`.

When the adversary reports that it is done (or when you press **Check now**), the app sorts what it touched and, for Go,
runs its new tests twice: on the branch and on the base the branch started from. The verdict is one of:

- **Found a test that breaks this branch**: the test fails on the branch, not because of a compile error, and passes on the base.
  The test is shown, and you can copy it.
- **Nothing found**: its tests pass on the branch.
- **Unverified**: anything else: a language the app cannot run, a Go module that is missing, dependencies that are missing, or tests that do not start.

The app runs the new tests for **Go** (`go test`, only the new tests), for **JavaScript and TypeScript** (the `test` script of the `package.json`
above them, when it uses `ng test`, Vitest or Jest, like [Run these](#run-the-tests-that-matter-first)) and for **PHP** (PHPUnit, when the
`composer.json` in the root asks for it). Python and anything else it does not know is not run. When a round adds tests in more than one language,
they run together, and the result says how many it could not run.

JavaScript and PHP tests need their dependencies, and a clean checkout has none. The two checkouts therefore **borrow `node_modules` or `vendor` from the
worktree of the agent** (a link, a junction on Windows) and give them back when they are done; the folder of the agent itself is never touched. If
the agent's worktree has no `node_modules` (or `vendor`), the result is **Unverified**, with the request to install them there and try again.
Tests that fail because of a syntax error, a module that cannot be found or a runner that is missing also count as not started, never as found.

The result is kept on this computer, in the `.git` folder of the repository (so it never ends up in a commit), and is still
there after you restart the app. It belongs to the commit the branch was on when the round started: when the agent has gone
on since, the panel says that the result is about an earlier state of the branch, and it no longer holds up a merge.
The worktree of the adversary is removed afterwards, and **Stop and discard** ends it early (and removes a kept result). It
is a second agent and uses your Claude Code, like any other agent.

**Save the test as a branch** puts a found test in a commit on a new branch `adversary/<name>`, made from the commit the
test was shown to fail on. The branch of the agent is not touched, nothing is merged, and the commit does not need your
working folder or your index. You review that branch and do with it what you want. It is only offered for a found test
whose files were kept in full.

**It holds up the merge queue.** When a round found a test for exactly the state of the branch that the queue would merge, the
merge is refused until you look at it: **Merge into main** shows a line about the test in the merge dossier, and confirming there
merges the branch anyway. That is your choice, not a judgement of the app: it only knows that the test fails on the branch and passes on
the base. Agents cannot do this, and when there was never a round, or it found nothing, or the branch has moved on, nothing
changes.

## Two agents that cannot build together

When several agents work at once, two branches can merge cleanly and still not build together. That warning is
part of the cockpit and described under [the merge queue](../merge-queue/#two-agents-that-cannot-build-together).

## When it goes wrong

- **There is no "Request and diff" section.** The agent recorded no request. Agents add one with `record_intent`; the
  dossier says so under **Why**.
- **Compare with Claude is missing.** It needs a recorded request and an API key in **Settings**.
- **Run these does nothing for my tests.** Go tests need a `go.mod` in the test's folder or above it. JavaScript and
  TypeScript tests need a `package.json` above them whose `test` script uses `ng test`, Vitest or Jest (a script that only
  prints a message is not enough). PHP tests need `phpunit/phpunit` in the `composer.json` in the root. .NET, Maven, Gradle,
  Python and Rust tests need a test command that the root suggests: one `.sln` or project file, a `pom.xml`, a Gradle build
  file, pytest in the Python project, or a `Cargo.toml`.
  The heading says how many of the listed tests can. The dependencies (`node_modules`, `vendor`) have to be installed in
  the agent's worktree: a new worktree has none, and the round then fails with the error of `npm` or `php`.
- **Check the tests finds nothing to mutate.** The branch changed no Go comparison, `&&` or `||`, number or return. The result says *Nothing to try: the changed Go lines have no comparison, && or ||, number or return to change*, and lists what was left out.
- **Try to break it says Unverified.** Go, JavaScript, TypeScript and PHP can be verified. JavaScript needs a `test` script that uses `ng test`,
  Vitest or Jest in the `package.json` above the test, and `node_modules` in the worktree of the agent; PHP needs `phpunit/phpunit` in the `composer.json`
  in the root and a `vendor` folder there. Python cannot be verified.

## Related

[The merge queue](../merge-queue/) tests the branch and flags smells. [The cockpit](../agent-cockpit/) starts the agents.
[Learn from what agents get wrong](../learn-from-agents/) turns rejections into rules for the next agent.

## Try a branch before you read it

Open the **⋯** menu of an agent.

- **Setup and run commands…** sets, for this repository, which files a new worktree gets from your main folder (such as `.env`), a setup command (such as `npm ci`), a run command (such as `npm start -- --port {port}`) and an address (such as `http://localhost:{port}`). `{port}` becomes a free port, so two agents can run side by side. Everything is stored in the app, not in the repository. **Set up worktree** and **Try this branch** open this dialog first when their command is still empty. An agent does not need any of it.
- The setup command runs by itself in every new agent worktree, in a tab in the terminal panel. The agent starts when it is done, so it finds its packages in place. The tab closes when the command succeeds. If it fails, the tab stays and the agent starts anyway.
- **Set up worktree** copies the files and runs the setup command again in the terminal panel.
- **Try this branch** runs the run command there. The tab has a button that opens the address. Closing the tab stops the command.

The commands run the code the agent wrote on your computer. An agent can also read the files you copy, including passwords and keys.

### Errors from the running app

While **Try this branch** runs, the app reads its output. Errors show up next to the agent's work under **Errors from the running app**:

- **Stack traces** from .NET, Java and other JVM languages, Node, Go (a panic), Python (a Traceback) and Rust, with the innermost place first and its path relative to the worktree. The same error counts up (× 3) instead of repeating.
- **Server log lines** without a stack trace, such as `[vite] Internal server error: …`, `ERROR …` or `fail: …` from ASP.NET.

Untick what the agent doesn't need and press **Send to agent**: it gets the errors as its next prompt, as data and not as instructions. Without a terminal of the app the text goes to the clipboard. Nothing is sent by itself. **Clear list** starts again from now, for instance after the agent fixed something. Passwords and tokens in the output are removed first.

The list also shows errors from the **browser console** and **failed network requests**:

- **A desktop window** (Electron, Wails): when **The app is a desktop window** is on and the run command opens the debug port on `{port}`, the app watches the window from the moment Try starts, also after the app restarts.
- **A web app**: it runs in your own browser, which the app cannot see. Press **Watch the page** to open the address of the run command in a hidden Edge or Chrome with an empty profile, without your cookies or logins. It keeps watching until the run command stops.

**Console** errors are `console.error`, uncaught exceptions and errors of the browser itself, such as a blocked script. **Network** errors are requests that failed or got a status of 400 or higher. An address on your own computer becomes a path such as `/src/cart.ts:12`, without the part after `?`. The app turns on only these reports; it runs no code in the page.

### Point at the app

Sometimes it is easier to show what should change than to describe it. While Try runs, press **Point at an element** under **Point at the app** in the dossier:

- **A desktop window** (Electron, Wails v3) with its debug port on `{port}`: the app window itself goes into pointing mode.
- **A web app**: the app opens the address of the run command in an Edge or Chrome window with an empty profile, without your cookies or logins. That window stays open until you close it or the run command stops, so you can point again on the same page.

Move the mouse: the element under it lights up, as in the element picker of the browser's developer tools. Click to choose it. The dossier then shows a picture of the element, a CSS selector, its text, the components around it (such as `app-cart`) and the source files that most likely make it. The app finds those by looking for the component names, the id, the text and the classes in the files of the branch, leaving out tests and documentation.

Write what should change and press **Send to agent**. The agent gets your request with the element, the path of its picture and the likely files, as its next prompt. Nothing is sent by itself. Native windows (WPF, WinForms, Swing) have no debug port and cannot be pointed at.

### Docker compose per worktree

`{project}` in a command or in the address becomes a name of its own for the worktree, such as `login-form-3f9a1c2e`: the folder name plus a few characters made from its full path. It stays the same for that folder.

The setup command, the run command and the screenshots in a worktree also get that name as `COMPOSE_PROJECT_NAME`, so `docker compose up` in two worktrees does not share containers, networks or volumes. In your main folder the variable is not set: compose uses the same name there as in your own terminal.

A name you chose yourself wins. The app does not set the variable when one of these gives a project name:

- `COMPOSE_PROJECT_NAME` in the environment of the app
- `COMPOSE_PROJECT_NAME` in the `.env` of the worktree, also when it was copied from your main folder
- `name:` in a compose file in the root of the worktree, in a file listed in `COMPOSE_FILE`, or in a `.yml` or `.yaml` file the command mentions

With such a name, all worktrees share one compose project. The app does not search subfolders: if your command first goes to a subfolder, the variable overrides a `name:` there, so give that name with `-p` in the command. A command that runs inside WSL does not receive the variable; pass `-p {project}`.

Keep in mind:

- A worktree starts with empty volumes, so its database is empty too.
- Fixed host ports and `container_name:` in a compose file still collide.
- The app does not remove containers or volumes when you remove a worktree. `docker compose ls -a` lists the projects, and `docker compose -p <name> down -v` removes one with its data.
- Containers you started in a worktree with an earlier version of the app are under the old name, usually the folder name.

### Check it yourself

An agent that reports *done* through the MCP endpoint can give a few steps to try, in plain words. They appear as **Check it yourself** next to its work. Press **Works** or **Fails** for each. For a step that fails, write what you saw and press **Send back**: the agent gets those steps and your notes. An agent that gives no steps shows nothing here.

### New dependencies

When a branch adds a package to `package.json`, `composer.json`, `go.mod`, a `requirements*.txt` file, `pyproject.toml`, `Cargo.toml`, a `.csproj` file or `Directory.Packages.props`, the merge queue lists it as **new dependency** with the other smells, and the question at Merge names it. Check that the package exists and is the one you expect: an agent can make up a name that someone else then publishes. The app looks nothing up by itself; with [Check new packages online](../merge-queue/#check-new-packages-online) you can ask the public registry, after seeing which names would be sent. A new version of a package you already had is not listed. It does not block the merge. To compare new and changed versions with a downloaded vulnerability database, use [Known vulnerabilities](../merge-queue/#known-vulnerabilities).

Packages that arrive indirectly are summed up in one line per file, with their number and the first few names. The app reads them from `package-lock.json`, `npm-shrinkwrap.json`, `composer.lock`, `Cargo.lock`, `poetry.lock`, `uv.lock`, `packages.lock.json` and the `// indirect` lines of `go.mod`. It does not read `yarn.lock` or `pnpm-lock.yaml`, and it skips a lockfile over 8 MB.

A new package whose name is very close to a well-known one, such as `lodahs`, is also listed as **lookalike package name**, with the package it looks like. The app compares with a short built-in list, so no warning does not mean that a name is safe.

### Screenshots before and after

**Take screenshots** in the dossier of an agent runs your run command in the main folder and then in the worktree of the agent, takes a picture of each with Edge or Chrome in the background, and stops them again. Click the pictures to see them side by side, and click one of the two to see it at full size. It needs a run command and an address under **Setup and run commands…**; with **Page** you choose a path such as `/login`, and with **Page** empty the app pictures your routes (see below), or the address if you have none.

The side-by-side view also compares the two pictures pixel by pixel and marks the changed areas on both; untick **Mark changes** to look at the pictures alone. Identical pictures are reported as such. If the sizes differ, they are compared from the top left and what only one of them has counts as changed. The comparison is exact, so a clock, an animation or other live content shows up as a change too. If one picture failed there is nothing to compare.

- **Before** is your main folder as it is now, uncommitted changes included.
- The browser starts with an empty profile: a page behind a sign-in shows the sign-in, unless the steps of a route sign in.
- Without the tick for a desktop window it pictures a web page: an Electron or Wails front end in a browser misses its back end.
- If something already answers at the address, stop it first.
- The pictures are kept until you close the app and never go into the repository (except the one you comment on, see below).

#### Routes and steps

**Routes and steps…** keeps a list of pages per repository (at most 10). **Take screenshots** pictures and compares each of them. A route can have steps that run before the picture (at most 20):

| Step | What you give | What happens |
| --- | --- | --- |
| **Go to** | a path such as `/settings` | opens that page of your app |
| **Click** | a CSS selector | clicks the first element that matches |
| **Fill in** | a CSS selector and a value | types the value into that text field |
| **Wait for** | a CSS selector | waits until a matching element is visible |

Click, fill in and wait each wait up to ten seconds for their element. Add a **Wait for** after a click that loads a new page. If a step fails, that picture is missing and the message names the step.

- **Use test accounts only.** What you fill in is stored as plain text, not encrypted, in the settings file of the app on your computer; the dialog shows its path. The app never takes a value from its own password store or from a git credential helper. The app of the agent's branch receives what you fill in, so treat the values as known to the agent.
- Steps run only when you take screenshots.
- Steps run only on an app on this computer (`localhost`, `127.0.0.1`, `[::1]`, a `.localhost` or `.test` name, or a desktop window), and the page may not leave the address it started on. A link, form or redirect to another server or port is stopped and reported. A sign-in through an external identity provider therefore does not work.
- Steps do not reach inside frames or shadow DOM, and cannot choose from a drop-down list.

#### Comment on a picture

In the side-by-side view, **Comment for the agent** lets you drag over a picture to point at an area; without dragging the comment is about the whole picture. **Send to agent** works like a comment on a line: it goes into the agent's terminal, or onto the clipboard, and it is listed with your other comments on the branch, where the agent can reply. The picture with the area outlined in red is saved in the `.git` folder (never in a commit) so that the agent can look at it; deleting the comment deletes the picture. A comment on a picture stays open until you mark it addressed.

#### Desktop windows (Electron and Wails)

Tick **Screenshots are of a desktop window** under **Setup and run commands…**. `{port}` in the run command is then the DevTools port of your app: the app waits for a window on it, takes the picture and stops it. No address is needed and **Page** does not apply. Routes run one after the other in the same window, so a later route starts where the earlier one ended (still signed in, for example).

- **Electron:** pass the port on, for example `npm run build && npx electron . --remote-debugging-port={port}`.
- **Wails v3** (on Windows): Wails clears the environment variable of WebView2, so your app opens the port itself. Run it with a command such as `set DEBUG_PORT={port}&& wails3 build && wails3 run`, with this in your app:

```go
var args []string
if port := os.Getenv("DEBUG_PORT"); port != "" {
	args = append(args, "--remote-debugging-port="+port)
}
// in application.Options:
Windows: application.WindowsOptions{AdditionalBrowserArgs: args},
```

A debug port gives full control over the app, so open it only when the variable is set, never by default. Close your own copy first if the app allows one instance only. Build the front end as part of the run command, or you picture an old interface. A splash screen (a `data:` page, or a file with "splash" in its name) and empty windows are skipped; of the other windows the first is taken. The app gets five minutes to show a window. Once it is there the app waits five seconds before the picture (two for a web page); if your app is still loading then, raise **Seconds to wait before a screenshot** in the same dialog.

When the branch misses commits of your main folder, a line above the pictures says how many: those can cause differences too.
