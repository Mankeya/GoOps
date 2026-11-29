# Screen spec template (`docs/design/screens/<name>.md`)

```markdown
# <Screen name>
Route: /path          Roles: who can open it
Question it answers: (one sentence)
Primary action: (one)        Secondary actions: (list)
Entry points: where users come from        Exits: where they go

## Content (in priority order)
1. Block - data shown - source (endpoint/event) - sort/filter defaults
2. ...

## States
Loading: ...  Empty: (copy + action)  Error: (copy + retry)  Stale/offline: ...  Partial: ...  Populated: ...

## Real-time behavior
Which events update what; batching; pause behavior.

## Responsive
Compact: ...  Medium: ...  Expanded: ...

## Interaction and a11y
Keyboard: tab order, shortcuts. Screen reader labels for non-text elements. Focus after actions/dialogs.

## Copy
Title, button labels, empty/error messages (final text).

## Acceptance criteria
- Given/When/Then lines the implementation can be tested against.
```
Keep each spec under ~80 lines. Link, do not repeat, the glossary and tokens.
