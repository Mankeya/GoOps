# Token economy tactics

## Reading
- `grep -rn "symbol" path/` (or `rg`) before opening files; read the matching range only.
- Prefer contracts: `api/openapi.yaml` for endpoints, `db/migrations/` for schema, tokens file for design.
- Ask the language tooling: `go doc pkg.Symbol`, `go list ./...`, `dart analyze` output, instead of reading sources.
- Never read: `node_modules`, `vendor`, `build/`, `.dart_tool/`, generated clients, lockfiles (unless asked).

## Writing
- Prefer targeted edits over rewriting whole files.
- Do not echo large files back; reference `path:line`.
- Do not generate boilerplate the template or generator already provides.

## Running
- `make check` quiet on success; on failure it prints only failing package/test and the first error.
- Run the narrowest test first (`go test ./internal/devices -run TestCreate`), the full suite last.
- Truncate long logs (`| tail -n 40`) when you only need the failure.

## Context hygiene
- One task per session where possible; finish or hand off, do not drift.
- Persist state in files: profile (facts), ADRs (decisions), `docs/handoff.md` (in-flight work).
- Do not paste skills into the prompt; the routing table points to them.

## Anti-patterns
- "Let me read the whole repo first."
- Re-reading a file you just edited to "confirm".
- Loading every skill for a one-line fix.
- Copying long error output into notes.
