---
name: i18n
description: "Use this skill when adding user-facing strings to a component, auditing translation coverage between languages, fixing hardcoded strings, or restructuring translation keys. Triggers: new UI text, i18next/react-i18next translation files, en/uk key parity. Don't use it for the UI component work itself (use ui-developer) or search-engine metadata (use seo-geo)."
version: "1.0.0"
owner: "swarmery-core"
color: teal
docs:
  status: reviewed
  updated: 2026-12-16
---

# Purpose

Keep user-facing text in the project's web apps fully translated and consistent across the
supported languages (e.g. English `en` and Ukrainian `uk` — see the project's `CLAUDE.md`).

# When to use

- Adding new user-facing strings to components.
- Auditing translation coverage (en vs uk).
- Fixing missing or inconsistent translation keys.
- Restructuring translation files for better maintainability.
- Reviewing components for hardcoded strings.
- After any UI change that introduces new text.

# When NOT to use

- The UI component itself needs rework, not just its text — use `ui-developer`.
- Search-engine metadata, structured data, or Core Web Vitals — use `seo-geo`.
- Conversion-rate or landing-page layout work — use `landing-page`.

# Technology stack

- Library: `react-i18next` with `i18next`.
- Translation files: `src/i18n/en.ts` and `src/i18n/uk.ts`.
- Language detection: querystring (`?lng=`), localStorage (project-prefixed key, e.g.
  `<project>_lang`), browser navigator.
- HTML sync: `<html lang>` attribute updates on language change.

# Key principles

- Never hardcode user-facing strings — always use `t()` from `useTranslation()`.
- Keys must exist in both languages — en and uk must have identical key structures.
- Nested keys for organization — group by feature/section (e.g., `hero.title`, `pricing.plan1.name`).
- Interpolation for dynamic values — use `{{variable}}` syntax, not string concatenation.
- Pluralization support — use i18next plural rules where needed.
- Keep translations human-readable — avoid overly technical keys.

# Procedure

1. **Audit current state.** Read `src/i18n/en.ts` and `src/i18n/uk.ts`, compare key structures, grep
   components for `useTranslation` usage, grep for hardcoded strings (text outside `t()` calls).
2. **Identify gaps.** Missing keys in uk that exist in en (or vice versa); hardcoded strings in JSX
   that should use `t()`; inconsistent key naming patterns; unused translation keys.
3. **Fix issues.** Add missing translations to both language files; replace hardcoded strings with
   `t()` calls; restructure keys if naming is inconsistent; remove unused keys.
4. **Validate.** Verify all components use `useTranslation()`; verify key parity between en and uk;
   check interpolation variables match between languages.

# Translation key conventions

```typescript
// Good: grouped by feature, descriptive
hero: {
  title: "Smart Pet Health Monitoring",
  subtitle: "Keep your pet healthy with real-time tracking",
  cta: "Get Started"
}

// Bad: flat, ambiguous
title1: "Smart Pet Health Monitoring"
heroButton: "Get Started"
```

Naming rules: camelCase for keys; group by section/feature as top-level namespace; descriptive names
(`pricing.plan1.price` not `p1p`); suffix with context (`submitButton`, `errorMessage`,
`placeholder`); keep consistent across languages.

# Self-check

- [ ] All user-facing strings use `t()` — no hardcoded text
- [ ] en.ts and uk.ts have identical key structures
- [ ] No unused translation keys remain
- [ ] Interpolation variables match between languages
- [ ] Keys follow naming conventions
- [ ] `<html lang>` syncs on language change
- [ ] Language switcher works correctly

# Related skills

- `ui-developer` — React component patterns with i18n; ensures design accommodates different text
  lengths.
- `code-reviewer` — validates i18n coverage in a broader quality gate.
- `seo-geo` — multilingual `hreflang` tags and metadata coordination.
- `landing-page` — every new CTA string this skill adds needs to be translatable there too.

# How to use

## What it does

This skill keeps user-facing text in a web app fully translated and consistent. It compares
language files key by key, finds strings hardcoded in JSX instead of going through `t()`, and fixes
both sides so every language has the same key structure.

## When to use it

- You added new text to a component and need the keys created in every language file.
- You want to know whether one language has drifted behind another.
- You suspect components still render literal strings instead of `t()` calls.
- Your translation keys have grown flat or inconsistent and need regrouping by feature.

## When not to use it

- You need the UI feature itself built — use `implementation-agent` or `ui-developer`, then run this
  skill on the result.
- The problem is React rendering or component structure, not text — use `ui-developer`.
- You want a full quality gate across build, lint, and tests — use `code-reviewer`.

## How to invoke

```
Skill(skill: "web-pack:i18n")
```

State the i18n task in plain words. It reads your translation files first, so you do not need to
list them.

## Inputs

- Task description — what you want audited, added, or restructured — required.
- Scope hint — a section, route, or component folder to limit the sweep — optional; it covers the
  whole app by default.

## What you get back

Edited language files and components: missing keys added to every language, hardcoded strings
replaced with `t()` calls, unused keys removed, and inconsistent keys regrouped. A closing report
lists which keys were added or moved and any gaps that could not close automatically, such as text
that needs a human translator.

## Worked example

```
Skill(skill: "web-pack:i18n")
"add translations for the new pricing section"
```

Reads both language files, finds the literal strings in the pricing components, adds a `pricing`
namespace with matching keys to each language, and swaps the literals for `t()` calls. It then
checks that interpolation variables like `{{count}}` appear identically in both languages.

## Related

- `ui-developer` — when the component itself needs rework, not just its text.
- `seo-geo` — when translated meta tags and structured data are the concern.
- `code-reviewer` — when you want i18n coverage checked as part of a broader gate.
