## Rules from rejected agent work

- Fix the underlying cause of a lint, type or compiler warning instead of suppressing it with ignore, disable or nolint directives.
- Never skip, disable or comment out a failing or slow test; make it pass by fixing the code or the test, and tell the developer if that is not possible.
- Never put real or realistic-looking secrets (tokens, API keys, passwords, private keys) in source, tests or fixtures; read them from the environment or a secret store, and use clearly fake placeholder values in tests.
- Run the test suite inside WSL rather than from the Windows side, because tests run far slower outside WSL.
- Test with `bash scripts/agent-test.sh` (the tests your change can affect, on the home server with a local fallback), never with a bare `go test ./internal/...`, `ng test` or `task test`, so several agents do not overload the laptop; run `bash scripts/agent-test.sh --all` (everything the merge queue runs, including lint) before you report done. A new worktree does not need `npm ci` for this.
