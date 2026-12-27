---
name: check-eslint-git-client
description: |
  Runs ESLint in JavaScript and TypeScript projects, analyzes the lint errors and warnings, and helps resolve them.

  Use when the project has an ESLint configuration (eslint.config.js/.mjs/.ts, .eslintrc* or eslintConfig in package.json) and the user asks to lint, run ESLint or fix lint errors; for error messages with ESLint rule names such as no-unused-vars, @typescript-eslint/no-explicit-any or react-hooks/exhaustive-deps; for a failing lint step in CI; or for a pre-commit check that fails on ESLint. Not for other languages (such as Python or PHP), pure Prettier formatting or a CI failure that does not come from the lint step.
when_to_use: fix eslint
allowed-tools: [Bash, Read, Edit]
effort: high
model: claude-sonnet-5
---

# Check Eslint

This skill safeguards the project's code quality by running ESLint and analyzing the results.

## Workflow

1. **Check the ESLint configuration**
   - Look for `.eslintrc*` or ESLint configuration in `package.json`/`eslint.config.js`.
   - Check whether ESLint is available as a dependency (`node_modules/.bin/eslint`) or through a script (`npm run lint`).

2. **Run ESLint**
   - Preferably use the existing lint script, for example:
```bash
npm run lint
```
   - If there is no script, call ESLint directly:
```bash
npx eslint . --ext .js,.jsx,.ts,.tsx
```
   - Add `--fix` when the user wants automatically fixable problems to be resolved:
```bash
npx eslint . --fix
```

3. **Analyze the output**
   - Read the error messages and warnings carefully.
   - Group problems by file and by type (errors vs. warnings).
   - Prioritize errors over warnings.

4. **Resolve problems**
   - Open the relevant files with Read.
   - Modify the code with Edit to fix the reported problems without breaking functionality.
   - Run ESLint again to verify that the problems have been resolved.

5. **Report**
   - Give a short, clear summary of:
     - how many problems there were (errors/warnings),
     - what was resolved,
     - what, if anything, still requires manual attention (e.g. architectural choices or unclear rules).

## Points of attention

- Do not change any ESLint rules or configuration without the user's explicit permission.
- Do not run `--fix` on files that are not under version control, unless the user asks for it.
- If ESLint is not installed, tell the user and suggest installing it instead of doing so yourself without confirmation.