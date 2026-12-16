# Direction method

How a run gets from a brief to a direction nobody else would have produced. The method is
deliberately subject-first: a style catalogue picks from a menu everyone else has; the subject
is the one input only this product has.

---

## §1 Mine the subject

Write down **at least ten concrete things** from the product's world. Nouns you could
photograph, hold or hear — not adjectives.

Look in six places:

| Source | Prompt | Example (a neighbourhood bakery ordering app) |
|---|---|---|
| Materials | What is it made of, touched with, wrapped in? | flour-dusted kraft paper, enamel trays, string |
| Artefacts | What documents, tools, signs exist in this world? | the chalkboard menu, the paper order ticket on a spike, the oven timer |
| Places & time | Where and when does it happen? | 5 a.m. ovens, the queue on Saturday, a shop window |
| People & ritual | What do the users actually do, in what order? | pre-order the night before, pick up warm, the "last ones" call |
| Vernacular type | What lettering already lives there? | hand-painted window signage, rubber-stamped dates |
| Sound & motion | How does it move? | dough rising slowly, a bell on the door |

Bad mining: "warm, friendly, artisanal, trustworthy". That is the brief restated, and it
leads straight to the cream-and-terracotta reflex. Good mining gives you things to *steal
form from*: the order ticket's perforated edge, the oven timer's numerals, the chalkboard's
dusty white on near-black.

If the product is abstract (a developer API, a finance tool), mine its *users'* world and its
*metaphors in actual use*: the terminal, the ledger, the shipping manifest, the lab notebook,
the trading-floor ticker — and pick the one this product's users would recognise as theirs.

## §2 Three routes on five axes

Each route takes a position on five axes. **Two routes must differ on at least three axes**, or
they are one route.

| Axis | One end ↔ the other |
|---|---|
| **Type voice** | one family, many weights ↔ a loud display face against a quiet text face; humanist ↔ geometric ↔ grotesque ↔ serif ↔ mono ↔ slab |
| **Colour strategy** | monochrome + one signal colour ↔ two-colour print ↔ full palette from a photograph; light ↔ dark ↔ mid-tone ground |
| **Density** | one idea per screen, vast space ↔ dense, information-rich, newspaper or instrument panel |
| **Structure** | strict column grid ↔ asymmetric, overlapping, broken grid; scrolling story ↔ single dashboard-like surface |
| **Motion temperament** | still and typographic ↔ one choreographed moment ↔ continuous ambient (ticker, slow drift) |

For each route write:

- **Name** — two or three words from the mined material ("Order Ticket", "5 a.m. Oven").
- **Source** — which mined items it comes from.
- **Positions** on the five axes.
- **Palette** — 4–6 hex values with roles (ground, ink, signal, muted, rule), derived per §3.
- **Type** — display and text faces, with the reason per §4, and how they are loaded.
- **Signature move** — the one thing a visitor would describe to a friend. Concrete: "prices
  printed on perforated tickets that tear off when added to the order", not "playful details".
- **Refuses** — two reflexes from `slop-catalog.md` this route explicitly will not use.
- **Risk** — the one way it could go wrong (legibility, novelty wearing off, build cost).

Make at least one route **uncomfortable** — further from the safe middle than you would pick
by default. It is often the one that wins, and if it is not, it shows the operator how far the
range goes.

## §3 Palette from the subject

1. Pull 8–12 colours from the mined material (a photo of it, or its known colours: enamel
   white, oven black, kraft brown, ticket pink).
2. Pick a **ground** and an **ink** that pass contrast (F-5) — most of the page is these two.
3. Pick **one signal colour** for the primary action and the signature move. Only one.
4. Add a **muted** and a **rule** colour for secondary text and dividers.
5. Write each as a token named by role (`--ground`, `--ink`, `--signal`), not by hue.

Check: if you swap in the framework's default palette, does the page change character? If
not, the palette is not doing anything.

## §4 Type for the voice

- Start from the vernacular type mined in §1: what does lettering look like in this world?
  Signage, forms, instruments, packaging, handwriting.
- One display face with character, one text face that reads well at 16–18 px. Or one family
  used with discipline. Never three.
- A type scale with a clear ratio (1.25 for dense UI, 1.333–1.5 for editorial). Display sizes
  are allowed to be big: `clamp()` from mobile to desktop.
- Prefer faces the project can legally load (open licences, or ones it already has). Say how
  they load (the project's font loader, `@font-face`, a link tag). Never assume a face is
  installed on the reader's machine.
- Watch R-6: the first face that comes to mind is the one every other model picks.

## §5 One motion moment

Pick **one** place where motion carries meaning — the signature move is the usual candidate —
and choreograph it (duration, easing, order). Everything else is still, apart from direct
feedback (press, hover on real controls, focus). Every motion gets a reduced-motion path (F-3).

## §6 Self-check before building

- **Brand-blind test**: cover the logo and the name. Could this be one of three named
  competitors? If yes, the signature move is not strong enough.
- **Slop audit**: read the route against `slop-catalog.md`. Count the reflexes it uses without
  a reason. More than one → revise.
- **The squint test**: squint at the plan (or a rough wireframe). Is there one clear first thing
  to look at?
- **The material test**: can you point to which mined item each major choice came from? A choice
  with no source is probably a reflex.
