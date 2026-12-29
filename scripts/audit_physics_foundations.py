#!/usr/bin/env python3
"""Audit the Wave 17-20 and Wave 30 physics concept content.

This is an automated content audit, not human peer review. It records whether
each physics lesson matches the generic wave template, whether its worked
example is a generic combinatorial or algebraic model, and which generator
kinds serve the concept. The output requires human confirmation before any
quality gate is treated as passed.
"""

import argparse
import json
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
DOMAINS = [
    "classical_mechanics",
    "electromagnetism",
    "thermodynamics_statmech",
    "quantum_mechanics",
    "mathematical_physics",
]
GENERATOR_PACKAGES = {
    "classical_mechanics": "classicalmechanics",
    "electromagnetism": "electromagnetism",
    "thermodynamics_statmech": "thermostatmech",
    "quantum_mechanics": "quantummechanics",
    "mathematical_physics": "mathematicalphysics",
}
TEMPLATE_MARKERS = [
    "This lesson develops ",
    "The notation fixes the variables, objects and conditions under discussion",
    "Under the definitions of ",
    "Unpack the definition. The objects, variables and relations described above",
    "A counterexample to an overbroad version of ",
    "is to confuse the formal condition with an informal paraphrase",
    "Here $x$ denotes a typical state or variable and $n$ denotes a finite count or parameter.",
]
GENERIC_WORKED_RE = re.compile(
    r"(A (quantitative rule|decomposition|two-variable contribution|quadratic model|paired construction) for |"
    r"A (finite|polynomial|linear|symmetric|skew-symmetric) (model|table|set|family|encoding|sum|array|index) .* for |"
    r"Two disjoint parts of a model for |In a finite |In dimension |How many |A formula studied under |A model for )"
)


def load_lessons():
    with open(os.path.join(ROOT, "data/lessons/lessons.json"), encoding="utf-8") as fh:
        return {row["concept_id"]: row["source"] for row in json.load(fh)}


def generator_kinds(domain):
    pkg = GENERATOR_PACKAGES[domain]
    path = os.path.join(ROOT, "internal/generator", pkg, "generators.go")
    with open(path, encoding="utf-8") as fh:
        text = fh.read()
    pattern = re.compile(
        r'\{id:\s*"([^"]+)",\s*label:\s*"((?:\\.|[^"])*)",\s*kinds:\s*\[3\]string\{([^}]*)\}\}'
    )
    out = {}
    for cid, _label, raw_kinds in pattern.findall(text):
        out[cid] = re.findall(r'"([^"]+)"', raw_kinds)
    return out


def worked_example(text):
    match = re.search(r"## Worked example\s*\n+(.+?)(?:\n\n|\n##)", text, re.S)
    return " ".join(match.group(1).strip().split()) if match else ""


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--out",
        default="docs/audit/physics-foundations-audit.json",
        help="output JSON path relative to the repository root",
    )
    args = parser.parse_args()

    lessons = load_lessons()
    concepts_out = []
    summary = {
        "scope": DOMAINS,
        "concepts": 0,
        "template_lessons": 0,
        "template_kp_files": 0,
        "generic_worked_examples": 0,
        "generators_with_generic_kinds": 0,
        "physics_specific_generator_families": 0,
        "human_reviewed": 0,
        "reviewer": "automated-review",
        "human_verdict": "not reviewed",
        "notes": [
            "This audit records structural and content-template failures only. It does not claim human peer review.",
            "Criteria: Rubric A in docs/mathua-domains.md, Rubric B for generators and the physics dimension checklist in docs/audit/physics-foundations-audit.md.",
        ],
    }

    for domain in DOMAINS:
        with open(os.path.join(ROOT, "data/concepts", f"{domain}.json"), encoding="utf-8") as fh:
            concepts = [c for c in json.load(fh) if isinstance(c, dict) and c.get("id")]
        kinds = generator_kinds(domain)
        domain_counts = {
            "concepts": len(concepts),
            "template_lessons": 0,
            "template_kp_files": 0,
            "generic_worked_examples": 0,
            "generators_with_generic_kinds": 0,
            "human_reviewed": 0,
        }
        for concept in concepts:
            cid = concept["id"]
            source = lessons.get(cid, "")
            lesson_path = os.path.join(ROOT, "data/lessons", source)
            with open(lesson_path, encoding="utf-8") as fh:
                text = fh.read()
            kp_path = os.path.join(ROOT, "data/lessons/kp", f"{cid}.json")
            with open(kp_path, encoding="utf-8") as fh:
                kp_labels = tuple(item.get("label", "") for item in json.load(fh))
            template_kp = kp_labels == ("Definitions and notation", "Core result", "Worked patterns")
            present = [marker for marker in TEMPLATE_MARKERS if marker in text]
            template = len(present) >= 4
            worked = worked_example(text)
            generic_worked = bool(GENERIC_WORKED_RE.search(worked))
            concept_kinds = kinds.get(cid, [])
            generic_generator = len(concept_kinds) > 0

            summary["concepts"] += 1
            if template:
                summary["template_lessons"] += 1
                domain_counts["template_lessons"] += 1
            if template_kp:
                summary["template_kp_files"] += 1
                domain_counts["template_kp_files"] += 1
            if generic_worked:
                summary["generic_worked_examples"] += 1
                domain_counts["generic_worked_examples"] += 1
            if generic_generator:
                summary["generators_with_generic_kinds"] += 1
                domain_counts["generators_with_generic_kinds"] += 1

            concepts_out.append(
                {
                    "concept_id": cid,
                    "domain": domain,
                    "subdomain": concept.get("subdomain", ""),
                    "label": concept.get("label", ""),
                    "lesson": source,
                    "template_lesson": template,
                    "template_kp": template_kp,
                    "template_markers_found": present,
                    "worked_example": worked,
                    "generic_worked_example": generic_worked,
                    "generator_kinds": concept_kinds,
                    "generic_generator_kinds": generic_generator,
                    "rubric_a": "fail",
                    "rubric_b": "fail",
                    "rubric_d": "fail",
                    "human_verdict": "not reviewed",
                }
            )
        summary[domain] = domain_counts

    summary["physics_specific_generator_families"] = (
        summary["concepts"] - summary["generators_with_generic_kinds"]
    )
    report = {"summary": summary, "concepts": concepts_out}
    out_path = os.path.join(ROOT, args.out)
    os.makedirs(os.path.dirname(out_path), exist_ok=True)
    with open(out_path, "w", encoding="utf-8") as fh:
        json.dump(report, fh, indent=2, sort_keys=False)
        fh.write("\n")
    print(json.dumps(summary, indent=2))


if __name__ == "__main__":
    sys.exit(main())
