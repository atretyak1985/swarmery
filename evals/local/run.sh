#!/usr/bin/env bash
# The agent suite on a Claude subscription: promptfooconfig.yaml's tests with every
# model call, the judge's included, sent through `claude -p`
# (providers/claude-cli.js). Then the gate CI applies to a run with an API key.
#
#   bash evals/local/run.sh [suite...]      # suite: a file name in evals/agents, no .yaml
#
# EVALS_OUT names the results file (default: a temp file, printed at the end).
# Spends subscription quota. One sample per case: repeat before calling a flip a regression.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
evals=$(dirname "$here")
repo=$(dirname "$evals")
out=${EVALS_OUT:-$(mktemp -d "${TMPDIR:-/tmp}/evals.XXXXXX")/results.json}
command -v claude >/dev/null || { echo "run.sh: claude is not on PATH" >&2; exit 2; }

# The models are the config's own, so the two ways to run the suite cannot drift.
model_of() { # <label>
  awk -v label="$1" '/^ *- id: anthropic:messages:/ { sub(/.*messages:/, ""); id = $0 }
    $1 == "label:" && $2 == label { print id; exit }' "$evals/promptfooconfig.yaml"
}
judge=$(awk '/^defaultTest:/ { on = 1 } on && /id: anthropic:messages:/ { sub(/.*messages:/, ""); print; exit }' "$evals/promptfooconfig.yaml")
haiku=$(model_of haiku-tier)
opus=$(model_of opus-tier)
[ -n "$haiku" ] && [ -n "$opus" ] && [ -n "$judge" ] || {
  echo "run.sh: could not read the models from promptfooconfig.yaml" >&2
  exit 2
}

suites=("$@")
if [ ${#suites[@]} -eq 0 ]; then
  while IFS= read -r s; do suites+=("$s"); done < <(sed -n 's|^  - file://agents/\(.*\)\.yaml$|\1|p' "$evals/promptfooconfig.yaml")
fi
for s in "${suites[@]}"; do
  [ -f "$evals/agents/$s.yaml" ] || { echo "run.sh: no suite $s in evals/agents" >&2; exit 2; }
done

# Suites spell their files as ../../plugins/…, resolved against the config's own
# directory, so the generated config has to live here.
cfg="$here/suite.gen.yaml"
trap 'rm -f "$cfg"' EXIT
cli="file://$evals/providers/claude-cli.js"
{
  echo "description: swarmery agent suite on a subscription"
  echo "prompts: [\"file://$evals/prompts/agent-chat.json\"]"
  echo "providers:"
  echo "  - { id: \"$cli\", label: opus-tier, config: { model: $opus, effort: high } }"
  echo "  - { id: \"$cli\", label: haiku-tier, config: { model: $haiku } }"
  echo "defaultTest: { options: { provider: { id: \"$cli\", config: { model: $judge } } } }"
  echo "tests:"
  for s in "${suites[@]}"; do echo "  - file://$evals/agents/$s.yaml"; done
} >"$cfg"

cd "$evals"
[ -d node_modules/promptfoo ] || npm ci --no-audit --no-fund
# promptfoo exits non-zero when a case fails; the gate below says which failures block.
npx promptfoo eval -c "$cfg" -o "$out" --no-cache -j 4 --no-progress-bar || true
echo "results: $out"
bash "$repo/scripts/eval-gate.sh" "$out"
