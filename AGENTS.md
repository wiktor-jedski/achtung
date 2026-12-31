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
- Phase plan: [Phase plan](docs/plan.md)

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
