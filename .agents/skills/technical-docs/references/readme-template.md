# README template

```markdown
# Project name
One sentence: what it does and for whom.

![screenshot](docs/assets/overview.png)

## Features
| Feature | Status |
|---|---|
| Feature A | Done (vX.Y) |
| Feature B | Planned (vX.Z) |

## Architecture
(Mermaid container diagram) + 3-5 lines on how parts interact. Links: docs/architecture, docs/decisions.

## Quickstart
```bash
git clone ...
cp .env.example .env
make up
# open http://localhost:PORT  (dev credentials: ...)
```

## Tech stack and why
Short table: technology - role - link to ADR.

## Design decisions and trade-offs
3-5 bullets with links to ADRs.

## Limitations
Honest list of what does not work yet or is out of scope.

## Development
`make check`, how to run tests, how to add a module/screen, link to CONTRIBUTING.

## Roadmap
Version table with status.

## License
```
Rules: no feature listed as done unless it works on a clean clone; badges only for real CI; keep under ~200 lines, move depth to docs/.
