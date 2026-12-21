# swarmery desktop shell (Tauri). See README.md.
#
#   make test        core logic tests (any OS, no webview needed)
#   make build       the app for this machine (macOS: .app + .dmg; Windows: NSIS installer)
#   make universal   macOS only: one dmg for Apple Silicon and Intel
#   make dev         run the shell against the local daemon
#   make lint        cargo clippy on both crates

.PHONY: test build universal dev lint clean deps

deps:
	npm ci --no-audit --no-fund

test:
	cargo test --manifest-path core/Cargo.toml

lint:
	cargo clippy --workspace --all-targets -- -D warnings

build: deps
	npx tauri build

universal: deps
	rustup target add aarch64-apple-darwin x86_64-apple-darwin
	npx tauri build --target universal-apple-darwin --bundles dmg

dev: deps
	npx tauri dev

clean:
	cargo clean
	rm -rf node_modules
