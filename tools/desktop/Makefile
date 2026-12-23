# swarmery desktop shell (Tauri). See README.md.
#
#   make test        core logic tests and the page access tests (no window opens)
#   make build       the app for this machine (macOS: .app + .dmg; Windows: NSIS installer)
#   make universal   macOS only: one dmg for Apple Silicon and Intel
#   make universal-release   the same plus the signed update (CI; needs the updater key)
#   make universal-local     the same with the update not signed yet (release.sh app --local)
#   make updater-key         once: create the key that signs updates (README.md)
#   make dev         run the shell against the local daemon
#   make lint        cargo clippy on both crates

.PHONY: test build universal universal-release universal-local updater-key dev lint clean deps

UPDATER_KEY ?= $(HOME)/.tauri/swarmery-updater.key

deps:
	npm ci --no-audit --no-fund

test:
	cargo test --manifest-path core/Cargo.toml
	cargo test --manifest-path src-tauri/Cargo.toml

lint:
	cargo clippy --workspace --all-targets -- -D warnings

build: deps
	npx tauri build

universal: deps
	rustup target add aarch64-apple-darwin x86_64-apple-darwin
	npx tauri build --target universal-apple-darwin --bundles dmg

universal-release: deps
	rustup target add aarch64-apple-darwin x86_64-apple-darwin
	npx tauri build --target universal-apple-darwin --bundles app,dmg --config src-tauri/tauri.release.conf.json

# The update archive has the layout `tauri build` gives it, without macOS
# metadata files; desktop-release.yml signs it.
universal-local: deps
	rustup target add aarch64-apple-darwin x86_64-apple-darwin
	npx tauri build --target universal-apple-darwin --bundles app,dmg
	cd target/universal-apple-darwin/release/bundle/macos && \
		COPYFILE_DISABLE=1 tar --no-xattrs --no-mac-metadata -czf Swarmery.app.tar.gz Swarmery.app

# Never overwrites a key: apps already installed trust only the one they were
# built with.
updater-key: deps
	@if [ -e "$(UPDATER_KEY)" ]; then echo "$(UPDATER_KEY) already exists; keeping it" >&2; exit 1; fi
	npx tauri signer generate -w "$(UPDATER_KEY)"
	node scripts/set-updater-pubkey.mjs "$(UPDATER_KEY).pub"
	@echo "Next: back up $(UPDATER_KEY) and its password, then"
	@echo "  gh secret set TAURI_SIGNING_PRIVATE_KEY < $(UPDATER_KEY)"
	@echo "  gh secret set TAURI_SIGNING_PRIVATE_KEY_PASSWORD"
	@echo "and commit src-tauri/tauri.conf.json."

dev: deps
	npx tauri dev

clean:
	cargo clean
	rm -rf node_modules
