# How the mechanism works: constants quoted in the article

`numbers.md` is the source of every measured number. The few constants below
describe how the mechanism works, not what it measured, so they come from the
code as it stood on main at 96d190ff.

- A surprise index is a number from 0 to 1:
  `tools/swarmery/internal/surprise/surprise.go` (package comment, "one
  headline index 0..1").
- Up to ten runs on each side of a lesson's activation:
  `tools/swarmery/internal/lessons/effectiveness.go`, `DefaultWindowRuns = 10`.
- Fewer than five runs on either side means no answer:
  `effectiveness.go`, `MinEffectRuns = 5`.
- A drop of at least 0.05 reads as an effect:
  `effectiveness.go`, `DefaultEffectEpsilon = 0.05`.
- The three confounders (another lesson, an applied agent change, a model
  switch) and the verdict precedence: `tools/swarmery/internal/lessons/confound.go`,
  package comment.
- At most one lesson per run, one sentence plus area globs, nothing active
  until the operator accepts it: `tools/swarmery/internal/lessons/lessons.go`,
  package comment; a `low` one needs a second click: `CHANGELOG.md` (harness2
  learning upgrades entry, #705).
- The improve form ladder skill → script → subagent → hook → always-on and
  KEEP_BASE, the probe against the agent's promptfoo suite: `CHANGELOG.md`
  (same entry, #706, #709).
