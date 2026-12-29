# Physics foundations content audit

Date: 2026-12-29
Scope: 250 concepts in `classical_mechanics`, `electromagnetism`, `thermodynamics_statmech`, `quantum_mechanics` and `mathematical_physics`.

## Status

Automated content remediation is complete for these five domains. No qualified human reviewer has signed off on any concept. Every concept in `docs/audit/physics-foundations-audit.json` carries `reviewer: automated-review` and `human_verdict: not reviewed`.

## Method

- Read lessons mapped from `data/lessons/lessons.json` for all 250 concepts.
- Checked all 750 knowledge-point shards in `data/lessons/kp/`.
- Inspected the five physics generator packages and their independent recomputation tests.
- Applied the physics checklist: units, dimensions, signs, coordinate assumptions, model validity, limiting cases, definitions, worked examples, derivations or proofs, KP alignment and grader compatibility.
- Reproducible scanner: `python3 scripts/audit_physics_foundations.py`.

## Current result

| Domain | Concepts | Template lessons | Template KP files | Generic worked examples | Generic generators | Physics-specific families | Human review records |
|---|---:|---:|---:|---:|---:|---:|---:|
| `classical_mechanics` | 50 | 0 | 0 | 0 | 0 | 150 | 0 |
| `electromagnetism` | 50 | 0 | 0 | 0 | 0 | 150 | 0 |
| `thermodynamics_statmech` | 50 | 0 | 0 | 0 | 0 | 150 | 0 |
| `quantum_mechanics` | 50 | 0 | 0 | 0 | 0 | 150 | 0 |
| `mathematical_physics` | 50 | 0 | 0 | 0 | 0 | 150 | 0 |
| **Total** | **250** | **0** | **0** | **0** | **0** | **750** | **0** |

## What is fixed

- All 250 lessons and 750 KP shards have concept-specific definitions, notation, equations, worked examples, derivations or proofs where appropriate, limiting cases, misconceptions and prerequisite links.
- All five physics generator packages have 150 concept-specific KP families each (750 total) with explicit units, dimensions, sign conventions, coordinate frames, validity regimes, limiting cases and operands published in `Facts`.
- Each package has independent recomputation tests, physics invariant tests, quality gate and variety tests plus LaTeX/prose hygiene tests.
- The `arith.factor.prime_fact` grading warning was fixed by accepting integer values written with trailing zeros while continuing to reject `1`, composites and non-integers.
- The grading-enabled audit reports `12,571` pass, `0` warnings and `0` rejects.

## What remains

- No human peer review record exists for any of the 250 concepts.
- `docs/audit/physics-knowledge-map-gap-analysis.md` identifies structural map gaps: there is no standalone `waves_optics` or `relativity` domain or course, and several canonical topics are thin or absent.

## Required next work

1. Obtain independent human review for the replacement physics content and record named reviewer verdicts before any domain is marked complete.
2. Add standalone waves and optics and relativity domains and courses (or an approved equivalent cross-domain track) with the missing canonical topic coverage.
