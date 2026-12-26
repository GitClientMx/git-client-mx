# git-client-rules

## Code quality
- Fix the underlying cause of a lint, type or compiler warning. Do not suppress it with ignore, disable or nolint directives.
- Never skip, disable or comment out a failing or slow test. Make it pass by fixing the code or the test. If that is not possible, tell the developer.
- Never put real or realistic-looking secrets (tokens, API keys, passwords, private keys) in source, tests or fixtures. Read them from the environment or a secret store. Use clearly fake placeholder values in tests.

## Testing
- Run the test suite inside WSL, not from the Windows side. Tests run far slower outside WSL.
- Test with `bash scripts/agent-test.sh`. It runs the tests your change can affect on the home server and falls back to a local run.
- Never use a bare `go test ./internal/...`, `ng test` or `task test`. This keeps several agents from overloading the laptop.
- `bash scripts/agent-test.sh` is enough before you report done.
- `bash scripts/agent-test.sh --all` runs everything, including lint. The merge queue runs it, so leave it to the queue.
  - Only run it yourself for a pressing reason, such as a change to shared test setup or build configuration that the affected tests do not cover.
  - Say so when you do.
- A new worktree does not need `npm ci` for this.

## Backend events (Go → frontend)
- Name an event `domain:happening`: lower case, hyphens between words, domain in the singular. Example: `merge-queue:changed`.
- The happening says one of three things:
  - what happened (`changed`, `exited`)
  - what comes along (`progress`, `output`)
  - what the frontend must do (`request`, `show`)
- Derive the Go names from the event name:
  - The constant in `internal/events/events.go` is `Name` plus its words, such as `NameMergeQueueChanged`.
  - The definition in `internal/events/definitions.go` is its words plus `Event`, such as `MergeQueueChangedEvent`.
  - Wails generates `BackendEvent.MergeQueueChanged` for the frontend.
- A new event needs three things, after which you regenerate the bindings:
  - the constant
  - a definition (`events.Define[T]`)
  - a direct `application.RegisterEvent[T]` line in `internal/events/wails/register.go`
- Send an event only through its definition: `events.XEvent.Emit(notifier, data)`.
- Listen in Angular only with `backend.on(BackendEvent.X, …)`.
- Give every event a sender and a listener. If the frontend deliberately ignores an event, add it to `withoutListener` in `internal/events/wails/table_test.go` with the reason.
- Subscribe to another service's `listeners[F]` list only through a method of its owner (`onLanded`, `observe`). Only the owner calls the listeners.
- Add an MCP notification for an event as a line in `eventResources` in `internal/mcp/endpoint.go`, not in `main.go`.
- Never edit the tables between the markers in `docs/events.md` by hand. Run `wails3 task docs:events` after you add, rename or remove an event, a sender or a listener.