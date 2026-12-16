# DESIGN.md template

A `DESIGN.md` at the project root is the direction of record: plain markdown that any later
session (or another agent) reads before touching the UI. The section list follows the
community DESIGN.md shape (theme, colour, type, components, layout, depth, do/don't,
responsive, agent guide) and adds three sections this skill needs: the subject material, the
signature move, and deliberate exceptions.

Write it in **new** and **redesign** mode after the route is picked and **before** building.
Keep it under ~200 lines; it is a contract, not an essay. If a `DESIGN.md` already exists,
update it in place and say what changed.

```markdown
# DESIGN.md — <product>

## 1. Direction
<route name> — <one paragraph: what the page should feel like, for whom, and why that fits>

## 2. Subject material
The things this design takes form from: <the mined items actually used, one line each>

## 3. Signature move
<the one thing a visitor would describe to a friend; where it appears; how it behaves>

## 4. Colour — roles
| Token | Value | Role |
|---|---|---|
| --ground | #… | page background |
| --ink | #… | body text |
| --signal | #… | primary action, signature move — nowhere else |
| --muted | #… | secondary text (≥ 4.5:1 on ground) |
| --rule | #… | dividers, borders |
Dark scheme: <values or "not supported, deliberately">

## 5. Typography
- Display: <face>, <weights>, loaded via <loader> — why: <reason from the subject>
- Text: <face>, <weights>
- Scale: ratio <r>; sizes <list or clamp() values>; body line length 45–80ch
- Rules: <e.g. tabular figures for prices; no italics in headings>

## 6. Layout
Grid, max width, spacing scale (<4/8-based list>), section rhythm, what breaks the grid and when.

## 7. Surfaces & depth
Radius: <one value>. Elevation: <how surfaces separate — rule, tint, shadow token>. Cards: <when, and when not>.

## 8. Components
Buttons, links, inputs, navigation, cards — each one line on its look and states (hover, focus, active, disabled).

## 9. Motion
The one choreographed moment: <what, duration, easing>. Feedback: <press/hover>. Reduced motion: <what replaces it>.

## 10. Responsive
What changes at <768> and <390>; what must stay above the fold.

## 11. Do / Don't
- Do: …
- Don't: <the reflexes this direction refuses, by catalogue id>

## 12. Deliberate exceptions
Reflexes this direction allows on purpose — catalogue id, where, and the reason. A scan finding listed here is a decision, not slop.
- R-? — <where> — <reason>

## 13. Agent guide
Three to five lines a future agent should follow before changing UI here: which tokens to use, what never to add, where the components live.
```
