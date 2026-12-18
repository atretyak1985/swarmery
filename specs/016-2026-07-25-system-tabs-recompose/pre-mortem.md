# Phase 3.6 — Pre-mortem (Tech Lead)

Assume the change shipped and something is wrong. Failure modes, L/M/H × L/M/H, with mitigation.

| # | Failure mode | Likel. | Impact | Mitigation (folded into plan) | Conf |
|---|--------------|--------|--------|-------------------------------|------|
| R1 | Embedded hub's internal `navigate(routeBase/id)` still targets `/agents` or `/system-hub` (routeBase derived from `params.slug`), so selecting a row drops the outer tab / breaks the URL. | H | H | step-02/03: add explicit `routeBase?` prop; SystemShell passes `/system/agents` etc. Standalone mounts omit it → fall back to current derivation. Verified as THE core seam in 02-research. | HIGH |
| R2 | Double chrome — AgentHub `<h1>` + SystemHub `<h1>`+RoleNav render inside the shell under the outer tab bar. | H | M | HubShell `title` optional (skip `<h1>`); `embedded` suppresses SystemHub heading + standalone RoleNav. step-01/03. | HIGH |
| R3 | exactOptionalPropertyTypes build failure: new optional props (`routeBase?`, `forceCategory?`, `title?`, `hideDetailWhenUnselected?`) passed a possibly-undefined value, or spread patterns leak `undefined`. | H | M | Use the codebase idiom (memory `web-ts-exact-optional`): conditional spreads `...(x!==undefined?{prop:x}:{})`, never pass `undefined` to a plain optional. Build gate catches any miss. | HIGH |
| R4 | Agents "nothing selected → no rail" not honored — HubShell always renders the 2-pane grid; OR the full-width roster looks broken (grid classes stranded). | M | M | step-01 `hideDetailWhenUnselected`: when true & unselected, render a single-column full-width roster (no `wide:grid-cols-[…]`), reverting to split-pane on selection. Screenshot 01 verifies. | HIGH |
| R5 | Scope mismatch with brief: brief lists a richer Agents card (path/origin/tasks30d) but plan reuses the leaner existing card. User may expect the richer card. | M | L | Documented as explicit non-goal (plan README): "reuse roster as-is" governs a nav re-composition. Data exists if enrichment is later wanted. [LOW-CONFIDENCE on user intent — flagged in SUMMARY for confirmation.] | LOW |
| R6 | Header search stays visible on `/system` showing "filter by name…" but the shell uses HubShell's OWN search → two search boxes / dead header input. | M | M | step-08: pageSearch returns null for `/system` + `/system/*` (hide header input). Matches AgentHub/SystemHub which have no header placeholder. | HIGH |
| R7 | Insights badge lost — the `insightCount` badge currently on the standalone "Insights" item vanishes when collapsed. | M | L | step-06: move `...badgeFor(insightCount)` onto the single System item (fleet). Workspace already had no such badge. | HIGH |
| R8 | Old `/system` route repoint breaks the old System page's create/delete-agent surface (now unrouted). | L | M | Create-agent affordance already reachable: AgentHub's Definition tab embeds `SystemItemPanel` (edit/versions/rollback); create/delete remain available via that panel + the roster. Old page file kept (not deleted) → trivially re-routable if a gap surfaces. Flag in SUMMARY. | MED |
| R9 | Workspace `/p/:slug/system` mount: SystemShell must build `routeBase` with the slug; if it reads `params.slug` but is mounted under a splat, slug may be undefined → wrong base in workspace. | M | M | SystemShell derives `slug = params.slug`; `base = slug ? '/p/'+slug+'/system' : '/system'`. Route registered as `/p/:slug/system/*` so `:slug` is present. Verify workspace tab nav in smoke. | MED |
| R10 | Mobile bottom nav now shows a `System` item whose glyph/label duplicates the workspace Settings glyph `⚙`. Minor visual collision. | L | L | Pick a distinct glyph for the fleet System item (e.g. `☷` or keep `⚙` — Settings is workspace-only, no fleet collision). Cosmetic; no functional risk. | HIGH |

## Iteration 1 — plan adjustments applied
- **R1/R9 → explicit `routeBase` + `scopeSlug` props** added to step-02/03 and SystemShell derivation
  (was implicit in seam description; now a hard step requirement).
- **R8 → keep `pages/System.tsx` in tree** (do NOT delete the file) so a re-route is a one-liner if the
  create-agent path proves insufficient; documented, not just implied.
- **R6 → pageSearch null for `/system/*`** promoted from "optional" (02-downstream) to a required step
  (step-08) because otherwise a stale, dead header search box ships.
- **R3 → codebase exactOptional idiom** made an explicit executor instruction in every prop-adding step.

No H/H risk remains unmitigated (R1 mitigated). Two MED-confidence items (R8, R9) are verification targets
for Phase 5, not blockers. R5 is a [LOW-CONFIDENCE] user-intent flag → surface in SUMMARY, do NOT escalate
as a blocker (brief explicitly says "reuse as-is").

Exit: 1 iteration sufficient — no NEW material risk introduced by the adjustments. Proceed to Phase 4.
