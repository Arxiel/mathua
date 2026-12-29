#!/usr/bin/env python3
"""Guard against template-generated lessons and generic labeled generators.

Checks the 18 newer 50-concept domains for the old generic lesson prose, the
generic KP label triplet and the generic `kinds [3]string` generator shape.
Exit status is non-zero when any concept still matches those signatures.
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
    "logic",
    "category_theory",
    "algebraic_geometry",
    "functional_analysis",
    "differential_geometry",
    "game_theory",
    "information_theory",
    "continuum_fluid_mechanics",
    "financial_math",
    "actuarial_math",
    "math_biology",
    "signal_control",
    "operations_research",
]
GENERATOR_PACKAGES = {
    "classical_mechanics": "classicalmechanics",
    "electromagnetism": "electromagnetism",
    "thermodynamics_statmech": "thermostatmech",
    "quantum_mechanics": "quantummechanics",
    "mathematical_physics": "mathematicalphysics",
    "logic": "logic",
    "category_theory": "categorytheory",
    "algebraic_geometry": "algebraicgeometry",
    "functional_analysis": "functionalanalysis",
    "differential_geometry": "differentialgeometry",
    "game_theory": "gametheory",
    "information_theory": "informationtheory",
    "continuum_fluid_mechanics": "continuumfluids",
    "financial_math": "financialmath",
    "actuarial_math": "actuarialmath",
    "math_biology": "mathbiology",
    "signal_control": "signalcontrol",
    "operations_research": "operationsresearch",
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
GENERIC_KP_LABELS = ("Definitions and notation", "Core result", "Worked patterns")
OLD_GENERIC_FRAGMENTS = [
    "A finite model for %s has",
    "A paired construction for %s offers",
    "A quantitative rule for %s has value",
    "A quadratic model for %s has value",
    "Two disjoint parts of a model for %s",
    "A finite array in a model for %s",
]


def load_json(path):
    with open(os.path.join(ROOT, path), encoding="utf-8") as fh:
        return json.load(fh)


OLD_GENERIC_KINDS = (
    "subsets", "functions", "pairs", "linear", "quadratic", "sum_n", "sum_sq",
    "choose_k", "power", "multiples", "disjoint", "difference", "grid",
    "symmetric", "skew", "poly_dim", "rank_index", "double_plus", "exponential",
    "geo_sum", "binom_small", "half_cube", "square_shift", "sum_three",
    "product_three", "factorial", "injections", "sum_odd", "triple_choose",
    "linear_two", "power_minus",
)
OLD_GENERIC_KINDS_RE = re.compile(
    r'kinds\s*:\s*\[3\]string\{[^}]*"(?:' + "|".join(OLD_GENERIC_KINDS) + r')"'
)


def package_is_generic(domain):
    pkg = GENERATOR_PACKAGES[domain]
    path = os.path.join(ROOT, "internal/generator", pkg)
    if not os.path.isdir(path):
        return True
    for name in os.listdir(path):
        if not name.endswith(".go") or name.endswith("_test.go"):
            continue
        text = open(os.path.join(path, name), encoding="utf-8").read()
        if OLD_GENERIC_KINDS_RE.search(text):
            return True
        if any(fragment in text for fragment in OLD_GENERIC_FRAGMENTS):
            return True
    return False


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--out",
        default="",
        help="optional JSON output path; relative paths resolve from the repository root",
    )
    args = parser.parse_args()

    lessons = {row["concept_id"]: row["source"] for row in load_json("data/lessons/lessons.json")}
    findings = []
    summary = {"domains": {}, "concepts": 0, "issues": 0}

    for domain in DOMAINS:
        concepts = load_json(f"data/concepts/{domain}.json")
        concerns = [c for c in concepts if isinstance(c, dict) and c.get("id")]
        generic_package = package_is_generic(domain)
        domain_summary = {
            "concepts": len(concerns),
            "template_lessons": 0,
            "template_kp_files": 0,
            "generic_generator_package": generic_package,
        }
        for concept in concerns:
            cid = concept["id"]
            issues = []
            source = lessons.get(cid, "")
            lesson_path = os.path.join(ROOT, "data/lessons", source)
            text = open(lesson_path, encoding="utf-8").read() if source and os.path.exists(lesson_path) else ""
            markers = [marker for marker in TEMPLATE_MARKERS if marker in text]
            if len(markers) >= 4:
                issues.append("template_lesson")
                domain_summary["template_lessons"] += 1
            kp_path = os.path.join(ROOT, "data/lessons/kp", f"{cid}.json")
            if os.path.exists(kp_path):
                labels = tuple(item.get("label", "") for item in json.load(open(kp_path, encoding="utf-8")))
                if labels == GENERIC_KP_LABELS:
                    issues.append("template_kp")
                    domain_summary["template_kp_files"] += 1
            if generic_package:
                issues.append("generic_generator_package")
            summary["concepts"] += 1
            if issues:
                summary["issues"] += 1
                findings.append(
                    {
                        "concept_id": cid,
                        "domain": domain,
                        "lesson": source,
                        "issues": issues,
                        "template_markers_found": markers,
                    }
                )
        summary["domains"][domain] = domain_summary

    report = {"summary": summary, "findings": findings}
    if args.out:
        out_path = args.out if os.path.isabs(args.out) else os.path.join(ROOT, args.out)
        os.makedirs(os.path.dirname(out_path), exist_ok=True)
        with open(out_path, "w", encoding="utf-8") as fh:
            json.dump(report, fh, indent=2)
            fh.write("\n")
    print(json.dumps(summary, indent=2))
    return 1 if findings else 0


if __name__ == "__main__":
    sys.exit(main())
