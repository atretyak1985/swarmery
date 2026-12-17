---
name: seo-geo
version: "1.0.0"
owner: "swarmery-core"
description: "Use when asked to set up, audit or improve SEO or GEO (being found and cited by search engines and AI assistants) for a website or web app, usually via /seo-geo: canonical, robots.txt, sitemap, noindex, Open Graph, JSON-LD, answer-first content, a search console's page-indexing report, duplicate hosts, meta tags, structured data, or Core Web Vitals (LCP/CLS/INP) on a single page. NOT for landing-page conversion work (landing-page) or translation coverage (i18n)."
allowed-tools: Read, Write, Edit, Bash, Grep, Glob
color: teal
docs:
  status: draft
  updated: 2026-12-14
---

# Purpose

Take a web project from "nobody checked what search engines see" to a verified technical base,
structured data and answer-first pages, in three small pull requests the owner approves one by one.

## Core principle

Measure the live site and read the repo before proposing anything, and call a change done only when
it is verified on a built server. Search engines read what production serves, so a plan written from
assumptions fixes problems the site does not have and misses the ones it does.

The work is three steps in order: audit, recommendation, implementation after the owner says yes.
The project's own instructions (`CLAUDE.md`, reply language, commit style) win over this skill where
they differ.

## Quick fixes (single page, no full audit)

Not every request needs the three-PR workflow below. When the ask is narrower — one page's meta
tags, one piece of structured data, or a Core Web Vitals regression — fix it directly instead of
opening a full audit:

- **Meta tags.** Unique `<title>` and `<meta name="description">` per page (under 160 characters,
  primary keyword near the front), Open Graph (`og:title`, `og:description`, `og:image`, `og:type`),
  Twitter Card (`summary_large_image`), canonical URL, `hreflang` pairs for each supported language.
  Use the project's existing head-management library (e.g. `react-helmet-async`, framework metadata
  APIs) rather than hand-rolled `<head>` mutation.
- **Structured data.** One `@graph` or a single `@type` block per page, built from facts already on
  the page — no invented `datePublished`, ratings, or `FAQPage` entries. Escape `<` when serialising;
  every URL absolute.
- **Core Web Vitals.** LCP < 2.5s (preload the hero image/font, avoid client-only hero rendering),
  CLS < 0.1 (reserve space for images and embeds, avoid layout-shifting web fonts), INP < 200ms
  (defer non-critical JS, keep animation off the main thread). Measure before and after — a vitals
  fix with no before/after number is a guess wearing a checklist.
- **Images.** WebP where supported, descriptive `alt` text, lazy-load below-fold images, preload the
  hero image.
- **Heading hierarchy.** Single `h1` per page, no skipped levels.

This still follows the skill's core principle — measure first, change only what the measurement
calls for — but skips the owner recommendation step for a change this narrow. Still verify with the
checks in "Verification" below before reporting done.

## Step 1. Audit (change nothing)

| Look at | How | What it decides |
|---|---|---|
| Live site | `curl` the home page, one content page, `/robots.txt`, `/sitemap.xml`; find `<title>`, description, `canonical`, `robots`, `og:`, `og:image`, `ld+json`, the `lang` attribute | What exists and what is missing |
| Text without JS | Whether the main text is in the HTML `curl` returns | Whether crawlers that do not run JS can read the page |
| Host variants | `curl -o /dev/null -w '%{http_code} %{redirect_url}'` for `http://`, `www.` and the main host | Whether a duplicate host answers 200 |
| Framework version | The docs of the installed version, from `node_modules` or the repo, not from memory | The exact metadata, sitemap and redirect API |
| Base URL | Existing environment variables and which of them exist at build time | One source for absolute URLs |
| Routes | Every page file: public, private, feature-flagged, redirect | Index, close or leave out |
| Brand | Domain, logo, titles, manifest | One spelling; if they differ, ask the owner |
| Search console | Ask the owner whether a property exists and what its page-indexing report lists (reasons and URLs) | Real problems instead of guessed ones |

With no access to either the repo or the site, say so and ask for access. A plan without
measurements is not an audit.

## Step 2. Recommendation

One message to the owner:

1. **The unit of search and citation.** Which page answers one user question (a section, an article,
   a product card). That page gets its own title, description, canonical and an answer at the top.
2. **What you propose**, as the three pull requests of step 3, and what each one will show.
3. **What you deliberately leave out**, and why.
4. **What the owner does by hand.**

End by asking whether to start. "Fast, just give me the PRs" does not skip the audit and is not an
answer to that question: the audit is short, and the yes is for a specific recommendation.

## Rules that hold in every project

- **Use what the repo has.** No new dependencies for validation, schema typing or tests when the
  project already has its own way.
- **Do not change the rendering strategy to get a URL.** When the domain variable is absent at
  build: an explicit override, then the existing variable, then a constant with the production
  domain. Static pages stay static.
- **Mark up only what is true and visible.** No invented `datePublished`, `dateModified`,
  `lastModified`, ratings, authors or FAQ. No data means no field. Do not add `FAQPage`.
- **Private pages get `noindex, follow`**, not only a `robots.txt` disallow: a disallowed page can
  still be indexed by its URL.
- **Close API paths in `robots.txt`.** They carry no meta tag; an `X-Robots-Tag` header is there
  when needed.
- **A sitemap lists only pages that return 200, are indexable and are their own canonical.** A
  feature-flagged page enters it only when the flag is on in production.
- **One host.** A duplicate (`www`, `http`) gets a permanent redirect; canonical alone leaves the
  duplicate crawlable.
- **Non-production hosts are not indexed.** When one image serves both production and a staging
  host, decide per request by host or environment: an `X-Robots-Tag: noindex` header and a closed
  `robots.txt` on everything that is not the production domain.
- **AI crawlers are the owner's decision.** List search and user-triggered crawlers separately from
  training crawlers by their published user-agent names, and ask whether training crawlers are
  allowed.
- **A brand change is about visible text.** Do not rename storage keys, cookies, API paths, package
  names, environment variables or branches. Leave an unclear string as it is and list it in the
  report.
- **Only on request:** `llms.txt`, third-party analytics, new language versions.
- **Do not promise GEO results.**

## Step 3. Implementation (after the yes)

Three draft pull requests in sequence, each from the fresh default branch, in a branch or worktree.
Open the next one when the previous is merged if it depends on it (structured data usually depends
on the site-URL module). Do not merge them yourself. Leave uncommitted work in the main checkout
alone.

1. **Technical base.** Site-URL module, brand constants, title template, canonical and `og:url` on
   every page, `robots.txt`, sitemap, `noindex` on private pages, a default social image, the
   duplicate-host redirect.
2. **Structured data.** One `@graph` per page built by pure functions: `WebSite` and `Organization`
   on the home page, `BreadcrumbList` and the type that fits the content on content pages. Escape
   `<` when serialising. Every URL absolute.
3. **Answers at the top of pages, as a pilot on one section.** Each page gets two or three sentences
   of direct answer, a specific title and a description of 120 to 160 characters. Take the shape of
   the answer from the kind of content, and its facts only from the text already on the page. The
   existing text stays below. Put a table of all new copy in the pull request for proofreading. Ask
   about the remaining sections after the pilot.

**Do not stack a pull request on a base that is not the default branch.** CI configured for the
default branch does not run on it, and merging it lands in the intermediate branch and never
reaches the default one.

## Verification (required before reporting)

On a production build served locally, with a script, not by eye.

1. Type-check, lint, then **build, then tests**. A build may regenerate tracked files that tests
   read; this matters most after copy changes.
2. Fetch the sitemap; for every URL assert status 200, canonical equal to the sitemap entry, and no
   `noindex`.
3. On one page of each type: title, description, canonical, `og:image` and the social card are
   present. Re-check a page that sets its own Open Graph fields: frameworks often replace the
   inherited object instead of merging it, which drops the image and the site name.
4. Parse every JSON-LD block as JSON and assert that no URL is relative.
5. Host redirect: request with each `Host` header; only the duplicate redirects.
6. Once the owner has merged and deployed, repeat items 2 and 3 against production; until then,
   mark that in the report as not verified.

## Report and hand-off

State what was checked and how, what could not be checked (for example pages that need a database),
and what the owner does by hand:

- Submit the sitemap to the search engines' webmaster consoles, **only once production serves it**.
- Request indexing for a few key pages.
- Check that the CDN or firewall does not block the AI crawlers that were allowed.

Reading a page-indexing report: redirects, `noindex` on private pages and font files under "not
indexed" are expected. A 404 needs a redirect only if the page moved. Odd 404 paths made of text
from a page (a phonetic transcription in slashes, a lone symbol) are the crawler guessing links
from text: confirm that no `href` contains them and leave them.

# How to use

## What it does

This skill audits what a website serves to search engines and AI assistants, tells the owner what
is worth fixing, and then implements it as three draft pull requests: a technical base, structured
data, and short answers at the top of pages. Every change is verified on a production build before
it is reported.

## When to use it

- A site is live and nobody has checked its canonical tags, sitemap or robots rules.
- A search console lists pages as duplicates, excluded or not found, and you need to know which of those matter.
- The owner wants the site to be cited by AI assistants and asks what that takes.
- A site answers on two hosts and both return the same pages.

## When not to use it

- You are improving conversion on a landing page — use `landing-page`.
- You are checking translation coverage — use `i18n`.

## How to invoke

```
Skill(skill: "web-pack:seo-geo")
```

Or type `/seo-geo [site URL or repo path]`. With no argument the skill works on the current
repository and finds the domain in it.

## Inputs

- Site URL or repository path — optional; defaults to the current repository.
- The search console's page-indexing report — optional, asked from the owner during the audit.
- The owner's decision on training crawlers and on the brand spelling — asked when they matter.

## What you get back

After the audit: one message listing what exists, what is missing, the three proposed pull
requests, what is left out and what the owner does by hand. After the yes: draft pull requests, each
with the checks that were run and their results, and a list of what could not be verified.

## Worked example

`/seo-geo https://example.com` on a catalogue site. The audit finds no canonical tags, no
sitemap, a `www` host that answers 200 with the same pages, and account pages that are open to
indexing. The recommendation names the product page as the unit of search and proposes three pull
requests. After the owner agrees, the first one adds the site-URL module, canonical, `robots.txt`,
a sitemap, `noindex` on account pages and the `www` redirect; a script then confirms that every
sitemap URL returns 200 and is its own canonical. The owner merges it, and the structured-data pull
request is opened next.
