# Achtung, der Klon

## Language

Use ASD-STE100 style.
Do not use first person pronouns.
Limit each Markdown paragraph and line to 80 characters. Cut words, not lines.

## Commits

Commit and push each change.
Keep messages short.
State blockers.

### Linters

`.md` - `npx markdownlint-cli2@0.24.2 "**/*.md"`

### Formatters

## Planning sources

- Domain terms: [Glossary](CONTEXT.md)
- Design rules: [Requirements](docs/requirements.md)
- Architecture: [Architecture](docs/architecture.md)
- Phase plan: [Phase plan](docs/implementation/phase-plan.md)
- Task list: [Task list](docs/implementation/task-list.md)
- Open items: [Open items](docs/implementation/open-items.md)

- Use `docs/implementation/tasks/{ID}.md` for each task's details.
- Create the task directory when needed. Use integer IDs in ascending order.
- List only IDs, architecture references, status and dependencies.
- Use `OPEN`, `PREPARED` or `PASSED`. Leave empty dependencies blank.
- Plan one named phase at a time. Never assign owner-only actions to agents.
- Run independent tasks in parallel. Give each write area one owner.

## Implementation

Follow the separation of responsibilities.
Prefer single source of truth for configuration.

## Testing

You can use unit tests during development, but they should not be committed.
Use E2E and integration tests for durable verification.
Use `tdd` skill to understand how to write tests.
Tautological tests are forbidden.
Tests should be able to be natively run in parallel.

## Comments

Keep comments brief and to the point.
Chronicling comments are forbidden.
