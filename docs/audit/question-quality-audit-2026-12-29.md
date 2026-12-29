# Question quality audit, 2026-12-29

Command:

```bash
go run ./cmd/audit-questions -out reports/question-audit.json
```

The full machine-readable report is `reports/question-audit.json`. It records per-domain totals and defect codes in `by_domain`.

## Totals

- Generated at: `2026-12-29T12:56:20.365392412Z`
- Policy version: `2026-12-24.1`
- Inspected: `12571`
- Pass: `12571`
- Warning: `0`
- Reject, needs review and critical failures: `0`
- Quarantined concepts: `0`
- High-risk concepts: `0`
- Exact duplicate groups: `73`
- Near-duplicate groups: `804`

## Defects by domain

Every domain records zero quarantine, wrong-answer and grading defects.

| Domain | Inspected | Pass | Warning | Reject | Needs review | Critical | Defects |
|---|---:|---:|---:|---:|---:|---:|---|
| `abstract_algebra` | 384 | 384 | 0 | 0 | 0 | 0 | none |
| `actuarial_math` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `algebra` | 515 | 515 | 0 | 0 | 0 | 0 | none |
| `algebraic_geometry` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `arithmetic` | 368 | 368 | 0 | 0 | 0 | 0 | none |
| `calc1` | 381 | 381 | 0 | 0 | 0 | 0 | none |
| `calc2` | 379 | 379 | 0 | 0 | 0 | 0 | none |
| `calc3` | 368 | 368 | 0 | 0 | 0 | 0 | none |
| `category_theory` | 159 | 159 | 0 | 0 | 0 | 0 | none |
| `classical_mechanics` | 159 | 159 | 0 | 0 | 0 | 0 | none |
| `complex_numbers` | 371 | 371 | 0 | 0 | 0 | 0 | none |
| `continuum_fluid_mechanics` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `data_structures_algorithms` | 389 | 389 | 0 | 0 | 0 | 0 | none |
| `differential_equations` | 368 | 368 | 0 | 0 | 0 | 0 | none |
| `differential_geometry` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `discrete_math` | 399 | 399 | 0 | 0 | 0 | 0 | none |
| `electromagnetism` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `financial_math` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `fractions` | 368 | 368 | 0 | 0 | 0 | 0 | none |
| `functional_analysis` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `game_theory` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `geometry` | 368 | 368 | 0 | 0 | 0 | 0 | none |
| `graph_theory` | 368 | 368 | 0 | 0 | 0 | 0 | none |
| `information_theory` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `linear_algebra` | 382 | 382 | 0 | 0 | 0 | 0 | none |
| `logic` | 159 | 159 | 0 | 0 | 0 | 0 | none |
| `machine_learning` | 368 | 368 | 0 | 0 | 0 | 0 | none |
| `math_biology` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `mathematical_physics` | 159 | 159 | 0 | 0 | 0 | 0 | none |
| `number_theory` | 366 | 366 | 0 | 0 | 0 | 0 | none |
| `numerical_analysis` | 368 | 368 | 0 | 0 | 0 | 0 | none |
| `operations_research` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `optimization` | 608 | 608 | 0 | 0 | 0 | 0 | none |
| `prealgebra` | 368 | 368 | 0 | 0 | 0 | 0 | none |
| `precalculus` | 368 | 368 | 0 | 0 | 0 | 0 | none |
| `probability_theory` | 378 | 378 | 0 | 0 | 0 | 0 | none |
| `quantum_mechanics` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `real_analysis` | 381 | 381 | 0 | 0 | 0 | 0 | none |
| `signal_control` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `statistics` | 368 | 368 | 0 | 0 | 0 | 0 | none |
| `thermodynamics_statmech` | 158 | 158 | 0 | 0 | 0 | 0 | none |
| `topology` | 374 | 374 | 0 | 0 | 0 | 0 | none |
| `trigonometry` | 368 | 368 | 0 | 0 | 0 | 0 | none |

## Limits

The deterministic audit checks structural and formal properties. It does not detect a well-formed problem whose prose or generator template is unrelated to its concept label. The companion audit `scripts/audit_content_authenticity.py` scans all 18 newer domains for template lessons, template KP files and generic generator pools; it currently reports `0` issues across 900 concepts. No human peer review has been recorded; automated passes are not a substitute for the Rubric A/B/C review in `docs/mathua-domains.md`.
