.PHONY: build build-web build-go copy-docs copy-probe dev test clean install install-unlocked notch-stale-check

# Repo docs snapshotted into the go:embed content dir for /api/docs.
DOCS_SRC := ../../docs
DOCS_DST := internal/docsfs/content

# Build identity stamped into the binary so every rebuild reports the commit it
# came from instead of the frozen release semver (internal/version). Empty
# outside a git checkout — version.String() then falls back to the VCS revision
# Go stamps into the build info, and to bare semver if even that is missing.
VERSION_PKG := github.com/atretyak1985/swarmery/tools/swarmery/internal/version
BUILD_ID    := $(shell git describe --tags --match 'swarmery-v*' --always --dirty 2>/dev/null)

# Where the service manager runs the daemon from, and the service it runs
# under. `swarmery install` copies the binary to ~/.swarmery/bin/swarmery on
# BOTH platforms (internal/installer: homeBinPath) and points the launchd
# plist (macOS) or the systemd --user unit (Linux) at that path; the hook
# entries `swarmery hooks install` writes into projects invoke the same path
# (internal/hookcfg: InstalledBin). So the path has no per-OS branch: installing
# anywhere else — as the Linux branch once did, into ~/.local/bin — restarts
# the service on the OLD binary and leaves every hook on it too.
UNAME_S     := $(shell uname -s)
INSTALL_BIN := $(HOME)/.swarmery/bin/swarmery
ifeq ($(UNAME_S),Linux)
SYSTEMD_UNIT  := swarmery.service
else
LAUNCHD_LABEL := com.swarmery.daemon
endif

# build: docs snapshot + vite bundle → go:embed → single binary ./swarmery
build: copy-docs copy-probe build-web build-go

# dist is pruned first: vite keeps emptyOutDir=false (web/dist/.gitkeep must
# survive for go:embed on fresh clones), so without this every build's hashed
# bundles accumulate and go:embed packs ALL of them — a long-lived checkout
# reached 211MB of stale assets and produced a 243MB daemon binary.
#
# npm ci, not npm install: the same install CI runs (swarmery-ci.yml), and it
# never rewrites package-lock.json. npm install let the local npm re-serialise
# the lockfile — an older npm drops the "libc" fields a newer one records — so
# every `make install` left a dirty lockfile in the checkout. A package.json the
# lockfile no longer matches now fails the build instead of being papered over.
#
# npm ci only when it has something to do, and never under a borrower. A phase
# run's worktree borrows this checkout's web/node_modules (a directory of links
# with a .swarmery-lent file naming the lender, internal/worktree/deplend.go; one
# link in worktrees made before 2026-12-23), and npm ci starts by deleting the tree:
# observed 2026-10-19, `make install` here wiped it under a running phase, and
# the next build died on "vite: command not found". So:
#   - the sha256 of package-lock.json is stamped into node_modules after a
#     successful npm ci; a matching stamp skips npm ci entirely (npm ci deletes
#     the stamp along with everything else, so an interrupted install never
#     leaves a stamp that lies);
#   - on a miss, every lent node_modules under the worktree roots is
#     resolved, and if any lands on THIS node_modules the build refuses and
#     names them. The roots are the daemon's own (worktree.DefaultRoot under
#     $HOME — cmd/swarmery builds its Manager without a Root) and the harness's
#     .claude/worktrees in the MAIN checkout, found through git's common dir so
#     a build run from inside a worktree still looks in the right place. The
#     comparison is on the physical path.
#   - a borrower's own build (its node_modules is lent) never runs npm ci:
#     on a stamp miss it warns and builds with the lent tree as is. It used to
#     refuse, and that refusal was permanent — a lender one lockfile bump behind
#     failed `make build` in EVERY phase worktree until someone reinstalled the
#     primary checkout by hand. Observed 2026-12-07: three verifications of one
#     web phase came back inconclusive on that refusal alone, so the phase could
#     never complete. A lent tree that really is incompatible now fails in
#     `npm run build`, on the work, which a verifier can grade.
# BUILD_WEB_DIR / BUILD_WEB_NPM / BUILD_WEB_LEND_ROOTS are overridable like
# INSTALL_STEP / INSTALL_LOCK; scripts/tests/make-build-web-stamp.test.sh points
# them at a temp dir and a fake npm. `BUILD_WEB_LEND_ROOTS=` skips the check.
BUILD_WEB_DIR        := web
BUILD_WEB_NPM        := npm
BUILD_WEB_STAMP      := .swarmery-lock-sha
GIT_COMMON_DIR        = $(shell git rev-parse --path-format=absolute --git-common-dir 2>/dev/null)
BUILD_WEB_LEND_ROOTS  = $(HOME)/.swarmery/worktrees $(if $(GIT_COMMON_DIR),$(abspath $(GIT_COMMON_DIR)/..)/.claude/worktrees)

build-web:
	@set -e; cd '$(BUILD_WEB_DIR)'; \
	rm -rf dist/assets dist/index.html; \
	if command -v shasum >/dev/null 2>&1; then \
		want=$$(shasum -a 256 package-lock.json | awk '{print $$1}'); \
	else \
		want=$$(sha256sum package-lock.json | awk '{print $$1}'); \
	fi; \
	if [ -z "$$want" ]; then echo "build-web: cannot hash $(BUILD_WEB_DIR)/package-lock.json" >&2; exit 1; fi; \
	have=$$(cat 'node_modules/$(BUILD_WEB_STAMP)' 2>/dev/null || true); \
	if [ "$$want" = "$$have" ]; then \
		echo "→ build-web: node_modules already matches package-lock.json — skipping npm ci"; \
	elif [ -L node_modules ] || [ -f node_modules/.swarmery-lent ]; then \
		echo "build-web: warning: node_modules is lent from $$(cat node_modules/.swarmery-lent 2>/dev/null || (cd -P node_modules 2>/dev/null && pwd -P)) and does not match this package-lock.json — building with it as is (a borrower never runs npm ci; refresh the lender to clear this)" >&2; \
	else \
		if self=$$(cd -P node_modules 2>/dev/null && pwd -P); then \
			borrowers=$$(for root in $(BUILD_WEB_LEND_ROOTS); do \
				if [ -d "$$root" ]; then find "$$root" -maxdepth 7 -name node_modules -prune -print 2>/dev/null || true; fi; \
			done | while IFS= read -r link; do \
				if [ -L "$$link" ]; then target=$$(cd -P "$$link" 2>/dev/null && pwd -P) || continue; \
				else target=$$(cat "$$link/.swarmery-lent" 2>/dev/null) || continue; fi; \
				if [ "$$target" = "$$self" ]; then printf '  %s\n' "$$link"; fi; \
			done); \
			if [ -n "$$borrowers" ]; then \
				echo "build-web: refusing to run npm ci — $$self is lent to these worktrees (internal/worktree/deplend.go):" >&2; \
				printf '%s\n' "$$borrowers" >&2; \
				echo "npm ci would delete it under them. Remove those worktrees first, or rerun with BUILD_WEB_LEND_ROOTS= to skip this check." >&2; \
				exit 1; \
			fi; \
		fi; \
		echo "$(BUILD_WEB_NPM) ci"; \
		$(BUILD_WEB_NPM) ci; \
		printf '%s\n' "$$want" > 'node_modules/$(BUILD_WEB_STAMP)'; \
	fi; \
	echo "$(BUILD_WEB_NPM) run build"; \
	$(BUILD_WEB_NPM) run build

build-go:
	go build -ldflags "-X $(VERSION_PKG).Build=$(BUILD_ID)" -o swarmery ./cmd/swarmery

# install: rebuild, then replace the service-managed binary and restart it.
# The binary is swapped via atomic rename (mv) so it never overwrites the
# running executable in place ("Text file busy" / ETXTBSY). The service
# definition itself (plist / unit file, with the env baked into it) is left
# alone — that is `swarmery install`'s job. If no service is loaded yet,
# install the binary and point to that setup command.
#
# Linux probes LoadState rather than `is-enabled`: the question is whether the
# user manager knows the unit at all (the twin of `launchctl print` succeeding),
# and a unit the operator disabled from login start but left running must still
# be restarted onto the new binary. The echo runs the installed binary's own
# `version` so the line proves which build the service came back up on.
#
# Route knobs: with SWARMERY_ROUTE_PHASERUN and/or SWARMERY_ROUTE_POLICY set
# in the environment, the restart branch is replaced by
# `swarmery install --route-phaserun=… --route-policy=…`, which rewrites the
# service definition with them baked in (every other baked var is preserved)
# and reloads the service — a kickstart alone would never pick them up.
# docs/routing-active.md is the runbook. Unset, the recipe is unchanged.
ROUTE_INSTALL_FLAGS := $(strip \
	$(if $(SWARMERY_ROUTE_PHASERUN),--route-phaserun='$(SWARMERY_ROUTE_PHASERUN)') \
	$(if $(SWARMERY_ROUTE_POLICY),--route-policy='$(SWARMERY_ROUTE_POLICY)'))

# install holds a machine-wide lock around the whole build + swap + restart, so a
# second `make install` waits for the first instead of racing it. Observed
# 2026-10-19: two sessions ran it seconds apart in one checkout, the second's
# `npm ci` wiped web/node_modules under the first's vite build, and that build
# died on "Cannot find module '../lightningcss.darwin-arm64.node'". The lock is
# per machine, not per checkout: every install replaces the same $(INSTALL_BIN)
# and restarts the same service, and worktrees can share a lent node_modules.
#
# The lock is the pid file $(INSTALL_LOCK)/pid, created by the SHELL with
# noclobber (`set -C`, an open with O_CREAT|O_EXCL in dash and bash alike):
# exactly one racer can create it. The directory is only its container. It is
# made with `mkdir -p` and is never removed, so no exit status of mkdir(1) is
# trusted.
#
# Two reasons it is not mkdir(1) or flock. macOS ships no flock. And mkdir(1)
# is not a lock everywhere: uutils coreutils 0.10.0, Ubuntu 26.04's default
# mkdir, exits 0 after the mkdir syscall returned EEXIST when another process
# created the same path at the same moment. Observed 2026-11-04 under strace on
# the ubuntu-26.04 CI runner: `mkdir(...) = -1 EEXIST`, then `exit_group(0)`.
# In an ubuntu:26.04 container, 104 of 300 races had both mkdirs succeed; GNU
# mkdir had 0 of 3000. With mkdir as the lock, two installs ran at once.
#
# Release and takeover remove only the pid file, never the directory. A
# `rm -rf` of the directory could delete a pid file that the next holder had
# just created in it. A pid file whose pid is gone (a killed run) is taken over.
# An empty one is a holder between the create and the write, and is waited on
# like any other. The waiter rebuilds once it gets the lock — it may be on a
# newer commit than the run it waited for.
#
# INSTALL_STEP is the goal run under the lock; scripts/tests/make-install-lock.test.sh
# points it (and INSTALL_LOCK) at a cheap target to exercise the lock alone.
INSTALL_LOCK := $(HOME)/.swarmery/make-install.lock
INSTALL_STEP := install-unlocked

install:
	@mkdir -p $(dir $(INSTALL_LOCK))
	@lock='$(INSTALL_LOCK)'; \
	while :; do \
		mkdir -p "$$lock" 2>/dev/null; \
		if (set -C; echo $$$$ > "$$lock/pid") 2>/dev/null; then break; fi; \
		holder=$$(cat "$$lock/pid" 2>/dev/null); \
		if [ -n "$$holder" ] && ! kill -0 "$$holder" 2>/dev/null; then \
			echo "→ taking over a stale install lock (pid $$holder is gone)"; \
			rm -f "$$lock/pid"; \
			continue; \
		fi; \
		echo "→ another make install holds $$lock (pid $${holder:-?}) — waiting"; \
		sleep 5; \
	done; \
	trap 'rm -f "$$lock/pid"' EXIT; \
	trap 'exit 130' INT TERM; \
	$(MAKE) --no-print-directory $(INSTALL_STEP)

install-unlocked: build
	mkdir -p $(dir $(INSTALL_BIN))
	cp -f swarmery $(INSTALL_BIN).new
	mv -f $(INSTALL_BIN).new $(INSTALL_BIN)
ifneq ($(ROUTE_INSTALL_FLAGS),)
	$(INSTALL_BIN) install $(ROUTE_INSTALL_FLAGS)
	@echo "→ reinstalled the service with $(ROUTE_INSTALL_FLAGS) ($$($(INSTALL_BIN) version))"
else ifeq ($(UNAME_S),Linux)
	@if systemctl --user show -p LoadState $(SYSTEMD_UNIT) 2>/dev/null | grep -qx 'LoadState=loaded'; then \
		systemctl --user restart $(SYSTEMD_UNIT) && \
		echo "→ restarted $(SYSTEMD_UNIT) on the new binary ($$($(INSTALL_BIN) version))"; \
	else \
		echo "→ installed $(INSTALL_BIN); no systemd --user unit loaded — run '$(INSTALL_BIN) install' to set up auto-start"; \
	fi
else
	@if launchctl print gui/$$(id -u)/$(LAUNCHD_LABEL) >/dev/null 2>&1; then \
		launchctl kickstart -k gui/$$(id -u)/$(LAUNCHD_LABEL) && \
		echo "→ restarted $(LAUNCHD_LABEL) on the new binary ($$($(INSTALL_BIN) version))"; \
	else \
		echo "→ installed $(INSTALL_BIN); service not loaded — run '$(INSTALL_BIN) install' to set up launchd auto-start"; \
	fi
	@$(MAKE) --no-print-directory notch-stale-check
endif

# notch-stale-check: the notch companion is installed by its own Makefile, so a
# daemon upgrade can leave an older notch build running against it. A notch that
# predates a change to how clients authenticate shows "Daemon offline" with a
# healthy daemon. This only warns: installing the notch stays its own target.
NOTCH_SRC := ../notch
NOTCH_BIN := $(HOME)/Applications/Swarmery Notch.app/Contents/MacOS/SwarmeryNotch

notch-stale-check:
	@if [ -x "$(NOTCH_BIN)" ] && [ -d "$(NOTCH_SRC)/Sources" ] && \
		[ -n "$$(find "$(NOTCH_SRC)/Sources" "$(NOTCH_SRC)/Package.swift" -newer "$(NOTCH_BIN)" -print -quit 2>/dev/null)" ]; then \
		echo "⚠ the installed notch is older than $(NOTCH_SRC) — run 'make -C $(NOTCH_SRC) install' or it may show the daemon as offline"; \
	fi

# copy-docs: snapshot the repo docs into internal/docsfs/content for go:embed.
# The copies are gitignored (.gitkeep keeps the embed pattern valid without
# them, e.g. in CI — /api/docs then serves an empty list).
#
# Guides are FLATTENED into the same embed root rather than kept in a subdir:
# readDocs (internal/api/docs.go) walks one level and skips directories, so a
# nested copy would simply never be served. The `guide-` filename prefix is
# what survives flattening, and it is also the dashboard's grouping key — the
# rail splits Guides from Reference on it.
#
# The guides are copied by `find`, not by a `guide-*.md` glob appended to the
# cp above: make's shell has no nullglob, so an empty guides dir would hand cp
# the literal pattern, cp would fail, and `make build` / `make dev` would break
# with it. find matching nothing is simply a no-op — and adding a guide still
# needs no Makefile edit.
#
# Ukrainian translations live next to their English sources, in a `uk/` subdir
# with the same file name, and are snapshotted into $(DOCS_DST)/uk/ — the one
# subdir readDocs never lists: /api/docs?lang=uk only swaps an English doc's
# text for its uk twin, so the English file stays the source of truth for slugs,
# order and existence. Every translation is optional: a missing file (or a
# missing uk dir) is skipped, never an error, and the old uk snapshot is pruned
# first so DELETING a stale translation really takes it off the dashboard — the
# page then falls back to English with a note.
DOCS_UK_DST := $(DOCS_DST)/uk
DOCS_UK_SRC := $(DOCS_SRC)/uk/ONBOARDING.md $(DOCS_SRC)/uk/WORKFLOW.md $(DOCS_SRC)/uk/EXTENDING.md $(DOCS_SRC)/uk/NEUTRALITY.md $(DOCS_SRC)/uk/PLUGINS.md $(DOCS_SRC)/uk/MODS.md docs/uk/concepts.md docs/uk/retro.md docs/uk/usage.md docs/uk/api-project-config.md
copy-docs:
	cp $(DOCS_SRC)/ONBOARDING.md $(DOCS_SRC)/WORKFLOW.md $(DOCS_SRC)/EXTENDING.md $(DOCS_SRC)/NEUTRALITY.md $(DOCS_SRC)/PLUGINS.md $(DOCS_SRC)/MODS.md docs/concepts.md docs/retro.md docs/usage.md docs/api-project-config.md docs/settings.md $(DOCS_DST)/
	find docs/guides -maxdepth 1 -name 'guide-*.md' -exec cp {} $(DOCS_DST)/ \;
	mkdir -p $(DOCS_UK_DST)
	find $(DOCS_UK_DST) -maxdepth 1 -name '*.md' -delete
	for f in $(DOCS_UK_SRC); do if [ -f "$$f" ]; then cp "$$f" $(DOCS_UK_DST)/; fi; done
	if [ -d docs/guides/uk ]; then find docs/guides/uk -maxdepth 1 -name 'guide-*.md' -exec cp {} $(DOCS_UK_DST)/ \; ; fi

# copy-probe: snapshot the channel-probe harness (script + fixture plugin) into
# internal/channelprobe/script/ for go:embed, so `swarmery account doctor
# --probe` and the daemon's version-change ticker run it from the installed
# binary, which has no path to the repo. The copies are gitignored; the
# committed .gitkeep keeps `//go:embed all:script` valid without them (CI).
PROBE_DST := internal/channelprobe/script
copy-probe:
	rm -rf $(PROBE_DST)/cc-channel-probe.sh $(PROBE_DST)/fixtures
	mkdir -p $(PROBE_DST)/fixtures
	cp ../../scripts/tests/cc-channel-probe.sh $(PROBE_DST)/
	cp -R ../../scripts/tests/fixtures/cc-channel-probe $(PROBE_DST)/fixtures/

# dev: run the API daemon and the vite dev server (proxying /api to :7777).
# The proxy forwards the dev origin
# (http://localhost:5173) as Origin and Host, which the daemon's D4 fences only
# accept once opted in (internal/api/origin.go) — so it is, on top of whatever
# SWARMERY_TRUSTED_ORIGINS already holds in the calling shell.
dev: copy-docs copy-probe
	SWARMERY_TRUSTED_ORIGINS="$${SWARMERY_TRUSTED_ORIGINS:+$${SWARMERY_TRUSTED_ORIGINS},}http://localhost:5173,http://127.0.0.1:5173" \
		go run ./cmd/swarmery serve & \
	cd web && npm run dev; \
	kill %1 2>/dev/null

# test: an explicit -timeout, because go test's 10 m default is a per-package
# bound and internal/api (1223 serial tests) outgrows it under contention.
# Measured 2026-10-19 with go test -json + scripts/tests/go-test-durations.sh:
# 435 s with no burners (shared box, load avg 49-148 on 16 CPUs) and 719 s
# under scripts/tests/under-load.sh (load avg 135-239). 30 m leaves 2.5x
# headroom over the loaded figure; swarmery-ci.yml passes the same bound.
# The settings doc check fails when docs/settings.md no longer matches the
# registry in internal/settings (regenerate: go run ./cmd/settingsdoc).
test:
	go vet ./...
	go run ./cmd/settingsdoc -check
	go test -timeout 30m ./...

# clean: the docs prune is `-type f` because content/uk/ keeps its own .gitkeep,
# and find cannot -delete a directory that is not empty.
clean:
	rm -f swarmery
	find web/dist -mindepth 1 ! -name .gitkeep -delete
	find $(DOCS_DST) -type f ! -name .gitkeep -delete
	rm -rf $(PROBE_DST)/cc-channel-probe.sh $(PROBE_DST)/fixtures
