# Go Engineering Rules

## Style and clarity
- Follow Go Code Review Comments and Effective Go. Run `gofmt` (and `goimports`) on all Go code; CI/commits must not contain unformatted code.
- Use `MixedCaps`/`mixedCaps`; keep initialisms consistent (`ID`, `URL`, `HTTP`, `JSON`). Package names are short, lower-case, no underscores/plurals/util/common/helpers.
- Prefer small, focused functions and explicit control flow. Keep the happy path unindented; handle errors first.
- Name by role, not type noise. Keep local names short when scope is small (`ctx`, `id`, `err`).
- Separate logical blocks inside functions with a blank line when it improves scanning (setup/guards, main action, result assembly, return/cleanup). Do not add a blank line between every statement.
- Do not put a blank line immediately after { or immediately before }; the first statement/comment in a block starts on the next line.
- Put a blank line before a comment that introduces a new logical block. Do not add a blank line before a comment when it is the first line inside a block. Comments that clarify the immediately next line may stay attached.
- Keep error checks close to the call they guard, but separate the guarded-call/error-check block from the next independent block with a blank line when it helps scanning.

## Errors and context
- Return errors; do not `panic` for normal failures. Do not discard errors (`_`).
- Wrap errors with context using `%w` when callers may need to inspect (`fmt.Errorf("load scenario %s: %w", id, err)`). Keep error strings lowercase/no trailing punctuation.
- Accept `context.Context` as the first parameter for request/IO-bound work; never store Context in structs. Propagate cancellation/deadlines to DB/Redis/Docker/HTTP calls.
- Use `errors.Is`/`errors.As` for checks; define sentinel/typed errors only when callers need to branch.

## API/domain boundaries
- Keep transport concerns (HTTP JSON, status codes) at the edge; domain/use-case logic must not depend on HTTP framework types.
- Prefer concrete types at constructors; define small interfaces at the consumer side when needed for testing/seams.
- Do not over-abstract: no interface before a real second implementation or test seam is needed.

## Concurrency and lifecycle
- Every goroutine must have a clear exit condition (context cancel, done channel, or bounded work). Avoid leaks.
- Use `errgroup`/owned goroutines for request-scoped concurrent work; propagate first error and cancel siblings where appropriate.
- Protect shared state with mutexes or ownership; prefer message passing/ownership over shared mutable state. Run `go test -race` for concurrency-sensitive packages.

## Logging and config
- Use structured logging (`log/slog` or project standard) with stable field names; never log secrets/tokens/cookies/raw sensitive payloads.
- Configuration is explicit and validated at startup; no hidden globals. Defaults must match specs/env docs.
