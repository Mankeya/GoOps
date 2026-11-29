# Runbook template

```markdown
# Runbook: <task>
Purpose: ...        Owner: ...        Last verified: YYYY-MM-DD
Prerequisites: access, tools, versions.

## Steps
1. Command (copy-paste ready)  -> expected output
2. ...

## Verify
How to confirm success (command + expected result).

## Rollback
Exact steps to undo.

## Troubleshooting
Symptom -> cause -> fix (3-5 most likely).
```
Mandatory runbooks: deploy/upgrade, database backup and restore (tested), rotating secrets/agent credentials, handling a failed migration.
