---
title: Start a new project
description: The New project wizard asks what you want to make, picks a stack with you, runs the official generator, adds README, CI, AGENTS.md and more, checks that it builds and makes the first commit.
---

## The problem

Starting a project takes an afternoon of small choices. Which generator, which flags, which test framework, which
`.gitignore`, a CI file for your forge, a README that says how to build, a licence, a first commit. Each ecosystem does
it its own way, and the result differs per project, even in the same team.

## The idea

**New project** asks four questions: what you want to make, with which stack, under which conditions and where. It
then shows every command it will run, before anything happens. Only when you press **Create** does it run the official
generator of that ecosystem (`dotnet new`, `ng new`, `npm create vite`, `uv init`, `gradle init`, …) and lays the files of
the app over the result. It builds and tests the new project once, and makes the first commit.

The app does not keep templates of its own for the code. A generator that improves upstream gives you the better
project the next day.

## How to use it

Open the wizard with **New project** on the start screen, **Project** in the repository menu, or **New project…** in the
command palette (`Ctrl+K`).

1. **Goal**: a desktop app, a web app, an API or service, a command-line tool or a library. Not sure? Describe it in a
   sentence ("a REST API in Python with tests") and press **Suggest a stack**. The suggestion is made on your computer
   from the words you typed; nothing is sent to an AI provider.
2. **Stack**: the recipes that fit the goal, with their language, test framework and linter. Below the list the app
   checks which tools are on this computer (for example `dotnet`, `uv` or `node`). A missing tool shows the command that
   installs it, and **Create** stays off until it is there. **Check again** asks again after you installed it.
3. **Conditions**: the variant (React or Vue, Java 21 or 17, a program or a library), the extra files, the forge the CI
   file is for and a licence.
4. **Location**: the folder the project goes in, its name and the first branch. Tick **Publish to a forge when done** to open
   [Publish to…](../publish-to-a-forge/) right after.
5. **Review**: every command in order, and the tree of files on the right.
6. **Create**: each step with its output as it runs. **Cancel creating** stops the generator.

## The stacks

| Goal | Recipes |
| --- | --- |
| Desktop app | Wails (Go with React, Vue, Svelte or plain TypeScript), WPF (.NET) |
| Web app | Angular, Vite (React, Vue, Svelte), Laravel, Django |
| API or service | ASP.NET Core Web API, Spring Boot, NestJS, FastAPI, Laravel, Go (HTTP service), Node.js with TypeScript |
| Command-line tool | Go, .NET console, Python with uv or with venv and pip, Node.js with TypeScript, Gradle application |
| Library | Go, .NET class library, Python with uv or with venv and pip, Gradle library, Node.js with TypeScript |

For Python you choose between [uv](https://docs.astral.sh/uv/) and a plain `venv` with `pip`, which needs nothing but
Python. Java uses Gradle with the Kotlin DSL, or the Maven wrapper for Spring Boot. Every recipe says which test framework
and linter it comes with, or which to add. The name of a Python or npm project must be in lower case;
the wizard says so while you type.

## The extra files

| Extra | What you get |
| --- | --- |
| README | How to build, test and run this project, with the commands of its stack |
| .editorconfig | Indentation and line endings that fit the language |
| CI pipeline | A file for the forge you choose: Forgejo, GitHub, Gitea, GitLab, Bitbucket or Azure DevOps. It builds and tests in the official image of the stack |
| AGENTS.md | What an AI agent needs to know: how to build, test and lint. `CLAUDE.md` points to it |
| Dockerfile | A multi-stage build, for the stacks that run as a service |
| Dev container | `.devcontainer/devcontainer.json` with the tools of the stack |

A **.gitignore** for the language and the **licence** are the same as in **New repository**. A file the generator made
already, such as its own README, is left alone; the last step says which ones it kept.

## From a template repository

Your team may have a template of its own. Choose **From a template repository** under **Stack** and fill in its
address: `https://…`, `ssh://…` or `git@host:path`. The app clones it with `--depth 1`, removes its history and makes a
first commit of its own, so the new project does not carry the commits of the template. The addresses you used are
offered again the next time.

A template brings its own CI, Dockerfile and build, so the wizard only offers a README, `.editorconfig` and AGENTS.md
there, and it does not run a smoke test: it cannot know how the template builds.

## When something goes wrong

- **The generator stops with an error.** The last step shows its output. The app removes the folder it made, so you can
  go **Back to review**, change the name or variant and try again.
- **The smoke test fails.** The project is kept and committed; the warning shows the end of the output. Often a
  dependency could not be downloaded; build it yourself once you are online.
- **No first commit.** Git needs a name and email address. Set them under **Settings** and commit what is there yourself.
- **The folder is in use.** The wizard only creates a project in a folder that does not exist yet or is empty. Wails
  makes the folder itself, so for Wails it must not exist at all.
