# Slop catalogue

The defaults that make an interface read as "nobody decided anything here", in three tiers.
Ids marked **(scan)** are detected statically by `scripts/slop-scan.mjs`; the rest are judged
from screenshots and the census.

How to read a tier:

- **Floor** — never ships, in any direction, for any reason. These are about the reader, not
  about taste.
- **Reflex** — a model default. Allowed only when the direction *chose* it and says why in
  `DESIGN.md` → *Deliberate exceptions*. "It looked nice" is not a reason; "the product is a
  Tailwind theme marketplace, the default palette is the subject" is.
- **Finish** — craft details that separate good from very good. They never block; they go in the
  P3 part of a review.

Each entry: **what it is → why models do it → what to do instead.**

---

## Floor

**F-1 Tokens only.** Colours and font families in components come from declared tokens
(CSS custom properties, the theme config), never literals scattered through markup. → One-off
literals are how a direction erodes in a week. → Declare it once, name it by role.

**F-2 Visible focus (scan: `SL-OUTLINE-NONE`).** Every interactive element has a visible focus
style; `outline: none` only beside a `:focus-visible` replacement. → Removed because the default
ring "looks ugly". → Design the focus ring as part of the direction.

**F-3 Reduced motion (scan: `SL-NO-REDUCED-MOTION`).** Any animation has a
`prefers-reduced-motion` path, and the content is readable with scripts off. → Motion is added
last and tested by nobody who gets motion-sick. → Wrap motion in `motion-safe` / a media query.

**F-4 No invented facts (scan: `SL-CLAIM`).** No made-up metrics ("10,000+ teams"), ratings,
testimonials with stock names, logo walls of companies that are not customers, case counts.
→ A landing page "needs" social proof and the model fills the slot. → Use only what the
operator can source; otherwise leave a marked placeholder (`[REAL QUOTE NEEDED]`) or drop the
section. An empty slot is honest; a fake one is a liability.

**F-5 Contrast.** Body text ≥ 4.5:1, large text ≥ 3:1, including grey text on tinted
surfaces and text over images. → Low-contrast grey reads as "refined" in a thumbnail. → Check
the rendered pairs, not the palette swatches.

**F-6 No horizontal overflow at 390 px.** → Fixed widths, long words, `100vw` inside a
scrollbar. → `min-width: 0` on grid children, `overflow-wrap: anywhere` on long tokens, clip
on `html`/`body` with `overflow-x: clip` rather than `hidden`.

**F-7 The job is above the fold.** At 1280×800 the visitor sees the headline, one sentence
that says what this is, and the primary action. → Heroes grow to fill the screen with
atmosphere. → Atmosphere may share the fold, never own it.

**F-8 Real controls.** A form that says "thanks" must have sent something; a button that looks
clickable must do something. → Mock interactions left from the build.

---

## Reflex

**R-1 Purple-to-blue gradient (scan: `SL-GRAD-PURPLE`).** The hero wash of indigo into blue or
violet into pink. → The highest-probability "tech" colour in the training data. → Derive the
palette from the subject (`direction-method.md` §3); if a gradient survives, it should be made
of the direction's own colours and do a job (show depth, a time of day, a material).

**R-2 Gradient text (scan: `SL-GRAD-TEXT`).** `bg-clip-text text-transparent` on the headline.
→ Decoration standing in for hierarchy. → Let size, weight, face and space carry the headline.

**R-3 The framework accent (scan: `SL-DEFAULT-ACCENT`).** `indigo-600` buttons, the stock
slate/zinc greys. → It is the colour nobody chose. → A named accent from the subject; replace
the default palette rather than extend it, so default classes fail loudly.

**R-4 Eyebrow over every heading (scan: `SL-EYEBROW`).** A small tracked-out uppercase label
("INTRODUCING", "FEATURES") above each section title. → It fills vertical space and looks
"designed". → Delete it; if a section needs a label, it needs a better heading.

**R-5 One coloured or italic word in the headline.** "Build *faster* than ever". → A cheap
emphasis move, now so common it reads as a template. → Emphasis by structure, or none.

**R-6 Default type (scan: `SL-FONT-DEFAULT`, `SL-FONT-FASHION` info).** Inter / Roboto /
system stack for everything; or the second wave models reach for once told "not Inter" (Space
Grotesk, Instrument Serif italics, Playfair, Fraunces, Geist, DM Sans). → Safe, legible,
everywhere. → Pick type for the subject's voice (`direction-method.md` §4). A second-wave face
is fine when the direction names why.

**R-7 The card recipe (scan: `SL-CARD-RECIPE`).** `rounded-2xl shadow-lg p-6` on every surface;
cards inside cards. → One recipe is easy to repeat. → Surfaces differ by role: a rule, a
background shift, a border, whitespace. One radius for the whole system, chosen.

**R-8 Three features in a row with icon tiles.** Three equal cards, each a rounded-square icon
above a two-word title and a sentence. → The canonical SaaS section. → Ask what the content
actually is: a sequence (number it), a comparison (table it), one big idea (give it the room).

**R-9 Emoji as icons (scan: `SL-EMOJI-ICON`).** 🚀 🔒 ✨ as feature glyphs. → A placeholder
that shipped. → One coherent icon set drawn for the direction's line weight, or no icons.

**R-10 Glow blobs and glass (scan: `SL-GLOW-BLOB`, `SL-GLASS` info).** Blurred colour orbs
behind content; frosted panels on nothing. → Fills empty space with "depth". → Empty space is
allowed to be empty; glass needs something behind it worth seeing.

**R-11 Motion everywhere (scan: `SL-TRANSITION-ALL`).** Fade-up on every section, hover lift on
every card, `transition: all`. → Each one is cheap. → One deliberate motion moment
(`direction-method.md` §5); feedback on direct manipulation is always fine.

**R-12 The template page order.** Hero → logos → three features → testimonial → pricing with
the middle plan raised → FAQ accordion → email capture → footer. → It is the median landing
page. → Order by the visitor's questions for *this* product. Many pages need half of these.

**R-13 Stock copy (scan: `SL-COPY`).** Empower, unlock, supercharge, seamless, elevate,
transform, next-level, all-in-one, effortless. → Words that fit any product. → Concrete nouns,
numbers the operator can source, the product's own vocabulary, a human sentence.

**R-14 Dot-joined meta and status dots.** "Fast · Secure · Free", glowing green "live" dots,
glued arrows "Learn more →" on every link. → Texture without information.

**R-15 The fashionable-dark palette.** Near-black with a single acid accent (lime, electric
cyan); or the newer cream-paper + terracotta "editorial" look. → The second-wave default once
purple is banned. → Fine if the subject leads there; suspicious if it is chosen for a product
with no reason to look like a magazine or a terminal.

**R-16 Drawn browser windows and fake UI.** Three traffic-light dots framing a screenshot,
a hand-drawn dashboard instead of the real product. → It signals "software" without showing it.
→ Show the real product, cropped to the part that matters.

---

## Finish

- **Type details** — real quotes and apostrophes, en-dashes in ranges, tabular figures in tables
  and prices, `text-wrap: balance` on headings, line length 45–80 characters for body text.
- **Rhythm** — one spacing scale, vertical rhythm that holds between sections, optical (not
  mathematical) alignment of icons and large type.
- **States** — hover, active, disabled, loading, empty and error states drawn in the same
  direction as the rest; empty states that tell the visitor what to do.
- **Images** — consistent treatment (crop, colour grade, frame), sized correctly, `alt` that
  says what the image is for.
- **Details that reward a second look** — a footer that is not an afterthought, a 404 in voice,
  a favicon that matches the signature move.
