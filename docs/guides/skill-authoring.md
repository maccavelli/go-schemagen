<!-- markdownlint-disable MD013 -->
# Skill authoring conventions

Authority: the fleet decision recorded as 0032-MADR-adopt-agent-skills-standard.md in the dotfiles repo.
Standard: the Agent Skills spec (agentskills.io/specification); validator `agentskills`
from the `skills-ref` package. These four conventions govern new and growing skills;
existing skills are exempt unless edited.

## 1. Three-tier progressive disclosure

- Catalog: `description` ≤ 1024 chars, third person, verb-led, ends with a "Use when…" clause.
- Body: ≤ 500 lines and ≤ 5000 tokens, loaded on activation.
- Resources: detail in `references/` (one level deep; a file over 100 lines gets a
  contents list at top), executable logic in `scripts/`, templates in `assets/`.

Good: `madr-and-plan-writing` keeps the format rules in SKILL.md and the MADR v4
template in `references/madr-4.md`.
Bad: a 900-line SKILL.md carrying a spec that belongs in `references/`.

## 2. Degrees of freedom

Fragile, sequence-dependent steps get the exact command plus "Do not modify the command
or add flags." Tolerant steps get prose heuristics naming what varies. Calibrate per
step, not per skill.

## 3. Defaults, not menus; imperative voice

Instructions are imperative: "Run X", "Do not Y". One default tool per decision point;
alternatives get one line only. Descriptions are third person.

Good: "Use pdfplumber. For scanned PDFs, use pdf2image+pytesseract."
Bad: "Use pypdf, pdfplumber, PyMuPDF, or pdf2image as you prefer."

## 4. Gotchas

Any skill may carry a `## Gotchas` section: environment-specific facts that defy
reasonable assumptions. When agent behavior is corrected in real use, fold the
correction into that section in the same session that discovered it.

Fleet-native instances: `working-with-files` ("grep, sed and awk fail silently…
treat an empty result as unproven"); MADR 0013's lesson that a hook calling the
wrong executable name fails quietly.
