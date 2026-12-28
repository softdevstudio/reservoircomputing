# Instructions for coding agents (OpenAI Codex, ChatGPT and others)

Read CLAUDE.md first, all of it. It is the single source of truth for the
plan, the specs, the state and the to-do list.

Claude does the work on this repo and on the site repo. If you are picking it
up instead, start from "In progress" in CLAUDE.md.

The rules that matter most:

- `git pull` before you start. Work on main. No side branches, no pull
  requests to yourself.
- Before writing code, push an "In progress" section to CLAUDE.md: what and
  why, design choices, steps done and remaining, where to resume. Update it
  after each finished step. CLAUDE.md-only commits carry `[skip ci]`.
- Go standard library only. The demos use no JavaScript libraries.
- One engine: demos run the Go code as WebAssembly, never a JavaScript copy
  of the math.
- Run `gofmt -l .`, `go vet ./...` and `go test -race ./...` before pushing.
- Never type a result by hand. Numbers come from test/results, written by
  scripts/record-results.sh.
- Never create or move release tags by hand.
- Read the real failing output before any fix or rerun. At most two fix
  rounds or 15 minutes on one failure, then write the blocker and the
  options into CLAUDE.md and stop.
- If a target in the plan can't be met, don't loosen the test. Write what
  you measured into CLAUDE.md and stop.
