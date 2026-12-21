#!/usr/bin/env bash
# install-release-pick.test.sh — scripts/install.sh picks the newest DAEMON
# release, whatever tool of this repository was released last (plan
# 097-desktop-app, AD-8, SC-13), and on Windows (Git Bash) points at the
# desktop app (SC-30).
#
# A fake `curl` on PATH answers the releases list from a fixture and serves a
# fake binary plus a matching SHA256SUMS, so the script runs end to end with
# no network and installs into a temp dir.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
SCRIPT="$ROOT/scripts/install.sh"

pass=0; fail=0
ok()  { echo "ok   $1"; pass=$((pass + 1)); }
bad() { echo "FAIL $1: $2"; fail=$((fail + 1)); }

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
bin="$work/bin"; mkdir -p "$bin"

# fake curl: the releases list → $FIXTURE (+ http code on -w); a download of
# <tag>/<asset> → a fake binary; <tag>/SHA256SUMS → its checksum line.
cat > "$bin/curl" <<'FAKE'
#!/usr/bin/env bash
out=""; url=""; code=0
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out="$2"; shift 2 ;;
    -w) code=1; shift 2 ;;
    -*) shift ;;
    *) url="$1"; shift ;;
  esac
done
echo "$url" >> "$CURL_LOG"
case "$url" in
  */releases/latest) printf '%s' '{"tag_name":"desktop-v9.9.9"}' > "$out"; [ "$code" = 1 ] && printf 200 ;;
  *"/releases?per_page="*)
    if [ -n "${FAKE_STATUS:-}" ]; then : > "$out"; printf '%s' "$FAKE_STATUS"; exit 0; fi
    cat "$FIXTURE" > "$out"; [ "$code" = 1 ] && printf 200 ;;
  */SHA256SUMS)
    asset="$(cat "$CURL_ASSET")"
    sum="$(printf 'fake-binary\n' | { sha256sum 2>/dev/null || shasum -a 256; } | cut -d' ' -f1)"
    printf '%s  %s\n' "$sum" "$asset" > "$out" ;;
  */releases/download/*)
    basename "$url" > "$CURL_ASSET"
    printf 'fake-binary\n' > "$out" ;;
  *) echo "fake curl: unexpected $url" >&2; exit 22 ;;
esac
FAKE
chmod +x "$bin/curl"

run() { # run <fixture-json> → stdout+stderr in $work/out, exit code echoed
  printf '%s' "$1" > "$work/fixture.json"
  : > "$work/curl.log"
  set +e
  PATH="$bin:$PATH" FIXTURE="$work/fixture.json" CURL_LOG="$work/curl.log" CURL_ASSET="$work/asset" \
    SWARMERY_INSTALL_DIR="$work/install" HOME="$work/home" \
    bash "$SCRIPT" > "$work/out" 2>&1
  local rc=$?
  set -e
  echo "$rc"
}

# 1. The desktop app was released last: the newest swarmery-v* still wins.
rc="$(run '[{"tag_name":"desktop-v0.1.0","draft":false},{"tag_name":"notch-v0.2.2"},{"tag_name":"swarmery-v0.2.2"},{"tag_name":"swarmery-v0.2.1"}]')"
if [ "$rc" = 0 ] && grep -q 'downloading swarmery-v0.2.2-' "$work/out" && [ -x "$work/install/swarmery" ]; then
  ok "desktop-v* released last → installs swarmery-v0.2.2"
else
  bad "desktop last" "rc=$rc $(cat "$work/out")"
fi
if grep -q '/releases/latest' "$work/curl.log"; then
  bad "no /releases/latest" "$(cat "$work/curl.log")"
else
  ok "never asks GitHub for its 'latest' release"
fi

# 2. The notch was released last.
rc="$(run '[{"tag_name":"notch-v0.3.0"},{"tag_name":"swarmery-v0.2.2"}]')"
if [ "$rc" = 0 ] && grep -q 'downloading swarmery-v0.2.2-' "$work/out"; then
  ok "notch-v* released last → installs swarmery-v0.2.2"
else
  bad "notch last" "rc=$rc $(cat "$work/out")"
fi

# 3. A daemon release is the newest: it is taken.
rc="$(run '[{"tag_name":"swarmery-v0.3.0"},{"tag_name":"desktop-v0.1.0"},{"tag_name":"swarmery-v0.2.2"}]')"
if [ "$rc" = 0 ] && grep -q 'downloading swarmery-v0.3.0-' "$work/out"; then
  ok "newest swarmery-v* first → installs it"
else
  bad "daemon newest" "rc=$rc $(cat "$work/out")"
fi

# 4. No daemon release at all: a clear refusal, nothing installed.
rm -rf "$work/install"
rc="$(run '[{"tag_name":"desktop-v0.1.0"},{"tag_name":"notch-v0.2.2"}]')"
if [ "$rc" = 1 ] && grep -q 'no swarmery-v\* release found' "$work/out" && [ ! -e "$work/install/swarmery" ]; then
  ok "no daemon release → refuses"
else
  bad "no daemon release" "rc=$rc $(cat "$work/out")"
fi

# 5. Rate limit keeps its message (the desktop app keys on it).
rc="$(FAKE_STATUS=403 run '[]')"
if grep -q 'rate-limited' "$work/out"; then ok "403 → rate-limited message"; else bad "rate limit" "$(cat "$work/out")"; fi

# 6. Git Bash on Windows: refusal that points at the desktop app.
cat > "$bin/uname" <<'FAKE'
#!/usr/bin/env bash
case "$1" in -s) echo MINGW64_NT-10.0-22631 ;; -m) echo x86_64 ;; *) echo MINGW64_NT ;; esac
FAKE
chmod +x "$bin/uname"
rc="$(run '[]')"
if [ "$rc" = 1 ] && grep -q 'desktop app' "$work/out" && grep -q 'releases?q=desktop-v' "$work/out"; then
  ok "Windows (Git Bash) → points at the desktop app"
else
  bad "windows message" "rc=$rc $(cat "$work/out")"
fi
rm -f "$bin/uname"

echo "── $pass passed, $fail failed"
[ "$fail" -eq 0 ]
