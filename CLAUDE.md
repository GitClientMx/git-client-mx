## Rules from rejected agent work

- Fix the underlying cause of a lint, type or compiler warning instead of suppressing it with ignore, disable or nolint directives.
- Never skip, disable or comment out a failing or slow test; make it pass by fixing the code or the test, and tell the developer if that is not possible.
- Never put real or realistic-looking secrets (tokens, API keys, passwords, private keys) in source, tests or fixtures; read them from the environment or a secret store, and use clearly fake placeholder values in tests.
- Run the test suite inside WSL rather than from the Windows side, because tests run far slower outside WSL.
- Test with `bash scripts/agent-test.sh` (the tests your change can affect, on the home server with a local fallback), never with a bare `go test ./internal/...`, `ng test` or `task test`, so several agents do not overload the laptop; run `bash scripts/agent-test.sh --all` (everything the merge queue runs, including lint) before you report done. A new worktree does not need `npm ci` for this.

## Events

- Name an event from Go to the frontend `domain:happening`, in lower case with a hyphen between words and the domain in the singular, such as `merge-queue:changed`; the happening says what happened (`changed`, `exited`), what comes along (`progress`, `output`) or what the frontend must do (`request`, `show`).
- Derive the Go names from the event name: the constant in `internal/events/events.go` is `Name` plus its words (`NameMergeQueueChanged`) and the definition in `internal/events/definitions.go` is its words plus `Event` (`MergeQueueChangedEvent`); Wails makes `BackendEvent.MergeQueueChanged` for the frontend.
- A new event needs the constant, a definition (`events.Define[T]`) and a direct `application.RegisterEvent[T]` line in `internal/events/wails/register.go`; then regenerate the bindings. Send it only through its definition (`events.XEvent.Emit(notifier, data)`), and listen in Angular only with `backend.on(BackendEvent.X, …)`.
- Give every event a sender and a listener; an event the frontend deliberately ignores goes into `withoutListener` in `internal/events/wails/table_test.go` with the reason.
- Subscribe to a `listeners[F]` list of another service only through a method of its owner (`onLanded`, `observe`), and let only the owner call the listeners.
- Add an MCP notification for an event as a line in `eventResources` in `internal/mcp/endpoint.go`, not in `main.go`.
- Never edit the tables between the markers in `docs/events.md` by hand; run `wails3 task docs:events` after you add, rename or remove an event, a sender or a listener.
