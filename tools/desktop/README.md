# Swarmery desktop

The swarmery dashboard in its own window on **macOS** and **Windows**: it opens
already unlocked, stays in the tray with a badge of what needs you, sends system
notifications, and on a new machine installs the swarmery daemon in one click.
Plan: [`specs/097-desktop-app/`](../../specs/097-desktop-app/README.md).

The app is a thin [Tauri 2](https://tauri.app) shell. It does **not** contain
the daemon: it connects to the `swarmery` service already running on the
machine (macOS) or inside WSL2 (Windows), and shows the same dashboard the
daemon serves on `http://127.0.0.1:7777`. The dashboard in a browser keeps
working exactly as before; `swarmery open` and the notch still open the
browser.

## Install

Download from the [releases page](https://github.com/atretyak1985/swarmery/releases?q=desktop-v)
(tags `desktop-vX.Y.Z`) and check the file against `SHA256SUMS` from the same release:

| OS                                                 | File                                       | Check                                           |
| -------------------------------------------------- | ------------------------------------------ | ----------------------------------------------- |
| macOS 12 Monterey or newer, Apple Silicon or Intel | `Swarmery-<version>-macos-universal.dmg`   | `shasum -a 256 Swarmery-*.dmg`                  |
| Windows 10 (1809+) or 11, x64, with WSL2           | `Swarmery-<version>-windows-x64-setup.exe` | `Get-FileHash -Algorithm SHA256 Swarmery-*.exe` |

Windows on ARM is not built; the x64 installer under emulation is untested.

### First launch

- **macOS** — open the dmg, drag Swarmery to Applications and open it. Since
  0.1.1 the app is signed and notarized by Apple; the system may ask once whether
  to open an app downloaded from the internet. If it says "Not Opened", you have
  0.1.0 or a build made without the Apple certificate: download the current
  version, or press **Done** and choose **Open Anyway** in **System Settings →
  Privacy & Security**.
- **Windows** — the installer is not signed, so SmartScreen shows "Windows
  protected your PC": click **More info** → **Run anyway**. The installer is
  per-user (no admin prompt) and installs Microsoft Edge WebView2 itself if the
  machine lacks it.

### What happens on first launch

| Situation                                                       | What you see                                                                                                                                                                                                                                                        |
| --------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The daemon runs                                                 | The dashboard, unlocked. Nothing is installed or replaced.                                                                                                                                                                                                          |
| No daemon on this machine (`~/.swarmery/bin/swarmery` missing)  | A first-run screen with one **Install** button: it runs the copy of `scripts/install.sh` built into the app (the latest `swarmery-v*` release, checksum-verified), then `swarmery install` (launchd / `systemd --user`), shows the output, and opens the dashboard. |
| The daemon is installed but does not answer                     | What failed, `swarmery status` to check, **Try again**.                                                                                                                                                                                                             |
| The daemon is too old (its `/api/health` lacks `desktopBridge`) | Its version and how to update it (`make install` from source, or reinstall the release).                                                                                                                                                                            |
| Windows without WSL2                                            | How to install WSL2 (`wsl --install`).                                                                                                                                                                                                                              |
| Windows with several WSL2 distributions that have the daemon    | A one-time choice; change it later from the tray menu.                                                                                                                                                                                                              |

On first launch the app never replaces an installed daemon. Later it replaces
one only through the update button, after you confirm (next section).

## Updates

The app reads the public list of GitHub **releases** (not commits) at start-up,
once a day, and when you press **Check now**. A newer version shows up in
**Settings → Updates** and in the tray menu. Nothing is downloaded until you
press the button and confirm the system dialog.

| What                                                        | How it updates                                                                                                                                                                         |
| ----------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The app (`desktop-v*`)                                      | Downloads the update, checks its signature against the key built into the app, replaces itself, restarts.                                                                              |
| The daemon (`swarmery-v*`), which also serves the dashboard | Runs the built-in `install.sh` (checksum-verified) and `swarmery install`, waits for the new version to answer, loads the dashboard again. The service keeps its port and environment. |
| A daemon built from source                                  | From `main`, not from releases: the daemon rebuilds itself. Works in a browser too; see [the daemon's README](../swarmery/README.md#updating-from-settings).                           |

Restarting the daemon can interrupt agents working at that moment, and closes
terminals opened in the dashboard. On Windows updating the app does the same,
because the daemon in WSL2 runs only while the app runs.

When the app cannot install a release itself (a build without the updater key,
or a release without `latest.json`), the button opens the release page.

### Windows: the daemon lives in WSL2

The daemon does not run natively on Windows. The app talks to it inside one
WSL2 distribution: commands go through `wsl.exe -d <distro>`, HTTP to
`http://127.0.0.1:<port>`. The distribution needs systemd
(`[boot]` / `systemd=true` in `/etc/wsl.conf`; on by default in the Ubuntu that
`wsl --install` sets up). WSL stops an idle distribution, so the app keeps it
running while the app runs — **quitting the app stops the daemon's background
work in WSL2**, and the app warns before it quits. Closing the window only hides
it to the tray.

## Using it

- Closing the window keeps the app in the tray (menu bar on macOS).
- The tray icon shows how many items wait in **Needs you** (polled every 5 s),
  turns amber while an approval or an agent question waits, and becomes a grey
  ring while the daemon does not answer. Clicking it opens **Needs you**.
- System notifications follow the dashboard's own notification toggles
  (Settings → notifications) and fire only while the window is hidden; clicking
  one opens the approval or the session.
- When the dashboard session expires or the link token is rotated, the app
  unlocks the window again by itself — no banner, no reload, no browser.
- The app's own screens and tray menu speak English or Ukrainian: the system
  language until the dashboard first opens, then the dashboard's language.
- On macOS the dashboard's background runs up to the top edge of the window,
  behind the traffic lights; drag the window by that top strip. A daemon whose
  dashboard predates this keeps the system title bar.
- On macOS the project tabs sit in that strip, and the dashboard draws the window
  buttons itself: grey until the pointer is over them. While no dashboard is
  loaded the system's own buttons are back.
- Settings live in `~/Library/Application Support/com.swarmery.desktop/settings.json`
  (macOS) or `%APPDATA%\com.swarmery.desktop\settings.json` (Windows): language,
  chosen WSL distribution, last update check. Nothing secret is stored there.
- `SWARMERY_PORT` changes the daemon port the app connects to (default 7777).

## Development

Needs Rust (stable) and Node 22. On Linux the shell also builds (WebKitGTK
4.1 dev packages), which is handy for `cargo check`; Linux is not a release
target.

```bash
cd tools/desktop
make test        # core logic tests + which page may call which command
make lint        # clippy, warnings are errors
make dev         # run the shell against your local daemon
make build       # .app/.dmg on macOS, NSIS installer on Windows
make universal   # macOS: one dmg for arm64 + x86_64
```

Layout:

- `core/` — every decision, without a GUI dependency: daemon target and
  commands, `/api/health` probe, first-run state machine, unlock URL and the
  window's navigation rule, bridge message checks, tray badge and icon, release
  hint, settings file, strings, the built-in install script (`include_bytes!`
  of `scripts/install.sh` — there is no copy here), WSL2 parsing. Tests in
  `core/tests/` run on any OS with fake commands and HTTP.
- `src-tauri/` — the Tauri binding: window, tray, notifications, dialogs. A new
  command goes into `src/commands.rs` too (and a `ui_*` one into
  `capabilities/ui.json`): Tauri refuses a page any command it was not granted.
- `ui/` — the app's own static screens (first run, status, distro choice).
- `strings/{en,uk}.json` — the app's strings, shared by Rust and `ui/`.

The dashboard side of the bridge is
[`tools/swarmery/web/src/lib/desktopBridge.ts`](../swarmery/web/src/lib/desktopBridge.ts);
the contract is [`contracts/desktop-bridge.md`](../../specs/097-desktop-app/contracts/desktop-bridge.md).
The daemon announces the bridge version as `desktopBridge` in `/api/health`.

Security model: the window shows only the daemon's origin and the app's own
pages; any other http(s) link opens in the system browser, any other scheme is
refused. Native commands answer only the daemon's exact origin
(`http://127.0.0.1:<port>`, granted at run time) or the app's own pages. The
unlock URL lives in memory only; no ticket, session or link token crosses the
bridge.

### Bridge commands for updates

Additive to bridge version 1; none takes an argument, and all answer only the
daemon's origin.

| Command                       | Effect                                                                                            |
| ----------------------------- | ------------------------------------------------------------------------------------------------- |
| `update_status`               | Returns `UpdateStatus` (`core/src/update.rs`): versions, what is available, progress, last error. |
| `update_check`                | Reads the releases list, then the same answer.                                                    |
| `update_app`, `update_daemon` | Ask for the update. The shell shows its own confirmation, so the page alone cannot start one.     |

The event `swarmery://updates` carries no data and means "read `update_status`
again".

## Update signing key

Updates are signed with a key of our own (minisign, free; it is not an Apple or
Microsoft certificate). Set it up once, before the first release:

```bash
scripts/release.sh setup   # on a branch, not on main
```

It asks for a password, writes `~/.tauri/swarmery-updater.key`, sets the GitHub
secrets `TAURI_SIGNING_PRIVATE_KEY` and `TAURI_SIGNING_PRIVATE_KEY_PASSWORD`, and
commits and pushes the public key in `tauri.conf.json`. **Back up the key and its password**: installed
apps trust only the key they were built with, so without it every user has to
download the next version by hand. The release workflow refuses to run until the
key is set up.

## Apple signing

With an Apple Developer membership the release is signed and notarized, and macOS
opens it without the "Not Opened" warning. Set it up once:

1. **Certificate.** Keychain Access → Certificate Assistant → **Request a
   Certificate From a Certificate Authority** → save to disk. On
   [developer.apple.com → Certificates](https://developer.apple.com/account/resources/certificates/add)
   choose **Developer ID Application** (only the Account Holder can; the App Store
   certificate does not work), upload the request, open the downloaded file. In
   Keychain Access export the certificate with its private key as a `.p12` file
   with a password.
2. **Notarization key.** [App Store Connect → Users and Access → Integrations](https://appstoreconnect.apple.com/access/integrations/api)
   → Team Keys → a new key with the **Developer** role. Download `AuthKey_<ID>.p8`
   (Apple offers it once) and copy the **Issuer ID** from the same page.
3. `scripts/release.sh apple <certificate.p12> <AuthKey_ID.p8> <issuer id>`

It checks the certificate and stores five GitHub secrets (`APPLE_*`). Without
them releases stay unsigned.

## Releases

In Claude Code, `/release` does all of it: the version, the PR, the merge, the
build and the published release.

### Building on your own Mac

GitHub's macOS runners can be busy for a long time. Once, in a terminal:

```bash
scripts/release.sh local-setup <certificate.p12> <AuthKey_ID.p8> <issuer id>
```

It takes the same files as `release.sh apple`, asks for the certificate's
password, checks it, and keeps the files in `~/.tauri/swarmery-release` and the
password in Keychain. Then every release is:

```bash
scripts/release.sh app --local    # or: app 0.2.0 --local
```

It raises the version in a PR, waits for every check except the macOS ones (their
tests run on this Mac first), merges, cancels the build GitHub starts, builds,
signs and notarizes the app here and publishes the release. The new tag starts
the release workflow, which skips macOS, signs the update (the updater key's
password stays in GitHub secrets) and adds the Windows installer and
`latest.json`. If it stops after the merge, run it again: it continues with the
version already in `main`.

### On GitHub

```bash
scripts/release.sh app            # the next patch version; or: app 0.2.0
scripts/release.sh daemon         # the same for the daemon and its dashboard
```

After one confirmation it raises the version in a PR, waits for the checks,
merges with your admin rights and waits for the release. By hand:

Merging a PR that raises `version` in `src-tauri/tauri.conf.json` releases that
version; any other merge releases nothing (`scripts/release-version.sh`). Pushing
a `desktop-vX.Y.Z` tag equal to that `version` does the same by hand. Either way
it runs `.github/workflows/desktop-release.yml`: a universal dmg, the
Windows installer, their signed update files, `SHA256SUMS` and, last,
`latest.json`, which makes installed apps offer the version. Raising the version is the operator's call. CI for every
change: `.github/workflows/desktop-ci.yml` (macOS and Windows).
