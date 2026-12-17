---
description: Thin entry point for `/seo-geo [site-url|repo-path]` — checks the argument shape only, then hands control to the `seo-geo` skill. No run logic lives here.
argument-hint: "[site-url|repo-path]"
docs:
  status: draft
  updated: 2026-12-14
---

# /seo-geo — audit and set up SEO and GEO for a web project

## Usage

```
/seo-geo [site-url|repo-path]
```

Examples:

- `/seo-geo`
- `/seo-geo https://example.com`
- `/seo-geo ../storefront`

## What it does — and does not do

This is a **thin proxy**. It reads `$ARGUMENTS`, checks the shape of the one optional argument, and
delegates everything else to the `seo-geo` skill (`plugins/web-pack/skills/seo-geo/SKILL.md`),
which owns the audit, the recommendation, the pull requests and the verification.

It does **not** fetch the site, read the repository, or decide what to change. If guidance on what
good SEO looks like ever appears here, it leaked out of the skill and belongs back there.

## Argument parsing

One optional positional:

1. Starts with `http://` or `https://` → the live site to measure.
2. Otherwise → a repository path; it must be an existing directory. A path that does not exist →
   an error naming it, and stop.
3. Omitted → the current repository; the skill finds the domain in it or asks.

More than one positional → print the usage line and stop.

## Delegation

Hand control to the `seo-geo` skill with the site URL or the repository path. The skill starts with
its audit step and changes nothing until the owner agrees to its recommendation.

## Related

- `plugins/web-pack/skills/seo-geo/SKILL.md` — the procedure, rules and verification, including the
  "Quick fixes" section for single-page meta tags and Core Web Vitals.
- `plugins/architecture-pack/commands/visualize.md` — the thin-proxy command format this file follows.

# How to use

## What it does

You have a website and want it found by search engines and cited by AI assistants. This command
checks that the address or path you gave is well formed, then starts the `seo-geo` skill, which
audits the repository and the live site, recommends what to fix, and implements it as draft pull
requests once you agree.

## When to use it

- You are starting SEO work on a project and want an audit before any change.
- A search console reports duplicate, excluded or missing pages and you want them sorted out.
- You want a stable entry point for a headless or scheduled audit run.

## When not to use it

- You need one meta tag or a page-speed fix — the `seo-geo` skill's "Quick fixes" section covers
  that without the full audit workflow.
- You are working on landing-page conversion — use the `landing-page` skill.

## How to invoke

```
/seo-geo [site-url|repo-path]
```

Type it in an interactive session, or send it as the prompt of a headless run.

## Worked example

`/seo-geo https://example.com` checks that the argument is a URL and starts the skill. The skill
fetches the home page, a content page, `robots.txt` and the sitemap, reads the routes in the
repository, and replies with what exists, what is missing and three proposed pull requests. Nothing
is changed until you answer yes.
