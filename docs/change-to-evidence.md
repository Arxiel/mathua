# Change-to-evidence matrix

This document maps a change to the checks that prove it works. It is an
engineering aid, not a replacement for the existing gates in `Makefile` and
`.github/workflows/ci.yml`.

## Fast local checks

| Change area | Minimum evidence before commit |
| --- | --- |
| Go package behavior | `go test ./internal/<package> -count=1` for the touched package and its importers |
| SQLite and Postgres storage | `go test ./internal/storage -count=1`; with `TEST_POSTGRES_DSN` set, run the Postgres parity tests too |
| Durable turns, jobs or workers | `go test ./internal/turns ./internal/jobs ./internal/storage ./internal/server -count=1` plus duplicate submission, cancel and lease-loss cases |
| AI tools, mount policy or capabilities | `go test ./internal/ai/... ./internal/agent ./internal/server -run 'TestMCP\|TestAgent\|TestAITurns' -count=1` |
| Course Mapper previews and imports | `go test ./internal/imports ./internal/storage ./internal/server -run 'TestImport\|TestCourse' -count=1`; include OCR enabled, disabled and needs_ocr cases |
| Playbooks, memory, pages or exports | `go test ./internal/playbooks ./internal/memory ./internal/pages ./internal/exports ./internal/storage ./internal/server -count=1`; include owner isolation, sandbox or CSP checks and account cascade |
| Lesson or knowledge-point content | `python3 scripts/audit_lessons.py`, `python3 scripts/lint_math_layout.py` and the relevant generator tests |
| Documentation or prose | `python3 scripts/check_docs.py`, `python3 scripts/check_oxford_comma.py` and `git diff --check` |
| Frontend TypeScript | `cd web/next-app && npx tsc --noEmit` and targeted `npx vitest run <file>` |
| API contract or JSON tag | `python3 scripts/check_api_contracts.py` after regenerating with `--write` when intended |
| Package boundary | `python3 scripts/check_architecture.py`; the baseline only shrinks without a reviewed change |

## Full gates

Run `make prepush` before a push that touches backend, storage, content and
frontend code. CI additionally runs the Playwright shards, the Postgres storage
and parity jobs, the advisory documentation job and the security scan.

## Evidence rules

- A green unit test is not evidence for a browser flow. Use a Vitest test for a
  component contract and Playwright for a route interaction.
- A SQLite test is not evidence for Postgres row locking. Postgres behavior must
  run against the real database with transaction-scoped locks compatible with
  PgBouncer.
- A snapshot of a generated file is not evidence that regeneration works. Run
  the generator and its `--check` mode.
- A sandbox or security test must attempt the forbidden action, not only assert
  that a flag is present.
- Logs, progress percentages and cached responses are observations, not proof of
  durable publication.
