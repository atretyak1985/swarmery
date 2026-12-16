---
name: edge-python
description: "Use this skill when writing or reviewing the edge service's Python -- picamera2 camera pipelines, the WebSocket client that talks to the portal, telemetry JSON formatting, or systemd unit files on a Raspberry Pi 5. Don't use it for MAVLink protocol parsing (use mavlink-integration), raw UART/GPIO driver code with no transport concern (use embedded-systems), or WebSocket fan-out past the device (use telemetry-processor)."
version: "1.0.0"
owner: "swarmery-core"
allowed-tools: Read, Edit, Bash, Grep, Glob
docs:
  status: reviewed
  updated: 2026-12-16
---

# Purpose

Write Python 3.11+ for the edge service (project.json → device), the Raspberry Pi 5 runtime: camera
pipelines, the WebSocket client that talks to the portal, telemetry formatting, and systemd units.

The device is not present in CI, and the portal is not present on the device. Both absences are
design constraints: hardware calls need a `MOCK_MODE=true` path, and the JSON emitted must match a
consumer contract that cannot be seen from here — so assert it in a test.

# When to use

- Implementing or fixing a camera pipeline, GPIO routine, or sensor read in the edge service that
  must run in CI without hardware.
- Giving the edge device's WebSocket connection to the portal a reconnect strategy with exponential
  backoff.
- Making telemetry JSON leaving the device match the consumer contract on the portal side, verified
  by a schema assertion test.
- Writing a systemd unit for the edge service with correct restart behaviour after a crash.

# When NOT to use

- MAVLink message parsing or protocol-layer work — use `mavlink-integration`.
- Raw UART, camera, GPIO, or systemd driver code with no transport concern above it — use
  `embedded-systems`.
- WebSocket fan-out past the edge device, or map visualisation — use `telemetry-processor`.
- Deploy manifests or container changes — use `deployment` or `helm-chart-expert`.
- Hardware wiring or electrical faults — these are not software; escalate instead.

# Required environment

- Libraries: picamera2, gpiozero/lgpio, `websockets`, pymavlink.
- Hardware: Raspberry Pi 5 — GPIO, camera, UART, I2C/SPI.
- Service: systemd-managed, with a restart policy.
- Consumer: the web portal (project.json → mainApp) receives telemetry and camera streams.
- `MOCK_MODE=true` is how CI runs; a Pi is not reachable from here.

# Targets (acceptance criteria)

| Area | Criterion |
|---|---|
| Test suite | `MOCK_MODE=true make test` passes in < 30 s |
| GPIO | Toggle test passes without exception in MOCK_MODE |
| Camera | `picamera2.capture_array()` returns a non-empty frame at the configured resolution (or the mock equivalent) |
| WebSocket | Connected message received within 5 s of startup; reconnect 1 s initial / 30 s max / factor 2, ERROR log after 5 consecutive failures |
| Telemetry | JSON schema matches the portal consumer contract, proven by a schema assertion test |
| systemd | Unit sets `Restart=on-failure`, `RestartSec=1` |
| CPU | < 30% during telemetry processing on the Pi |

# Procedure

1. Work out which of the areas above the task touches, then read the existing module and its test
   together before writing — the edge service usually already has a pattern for it.
2. Design async first: all I/O through asyncio, blocking library calls wrapped in
   `asyncio.to_thread()`, and a `MOCK_MODE` branch beside every hardware call rather than bolted on
   afterwards. A tight loop without an `await` is a CPU spike on this board, not a style question.
3. Verify in mock mode, then on hardware when a board is available. Deeper driver guidance lives in
   the `embedded-systems` skill; compose with it when the task needs that depth.
4. Escalate rather than iterate when the same hardware test fails twice, when CPU passes 30%
   (profile first), or when the reconnect loop exceeds five consecutive failures (surface the
   connection status).

# Gates

- Every hardware interaction respects `MOCK_MODE=true` and returns synthetic data.
- WebSocket reconnect uses exponential backoff: 1 s initial, 30 s max, ×2.
- A schema assertion test proves the telemetry JSON matches the consumer contract.
- Type hints on all functions; docstrings on all public APIs.
- Hardware unavailable degrades gracefully: synthetic data plus a WARNING log.
- No bare `except:`.

# Common mistakes

- A new hardware path with no `MOCK_MODE` check — CI fails on the hardware call.
- Tight loops without `await asyncio.sleep()`.
- Reconnect without backoff.
- Leftover `print()` debugging in committed code.

# Failure modes

| Failure | Recovery |
|---|---|
| MOCK_MODE missing | New hardware code does not check `MOCK_MODE`; CI fails on the hardware call. Add the check first. |
| Schema drift | The edge service sends a field the portal contract lacks. The schema assertion test catches this. |
| CPU spike on the Pi | A tight loop without `await asyncio.sleep()`. Profile and add cooperative yields. |
| WebSocket flood | A reconnect loop without backoff. Use the parameters above. |

# Related skills

- `embedded-systems` — compose with it for the hardware layer underneath (UART, GPIO, camera
  init); this skill covers the transport and formatting built on top of it.
- `mavlink-integration` — defer to it for MAVLink message parsing and command sequencing.
- `telemetry-processor` — defer to it once telemetry leaves the device and needs streaming/fan-out
  to a browser.

# How to use

## What it does

This skill writes the Python that runs on a Raspberry Pi 5 edge device: camera capture with
picamera2, WebSocket clients that talk to a web portal, and telemetry formatting and systemd unit
files. Every hardware call it writes has a `MOCK_MODE=true` branch, so the code still passes tests
on a machine with no Pi attached.

## When to use it

- You need a camera pipeline or telemetry WebSocket client implemented in the edge service and it
  must run in CI without hardware.
- The edge device's WebSocket connection to the portal needs a reconnect strategy with exponential
  backoff.
- Telemetry JSON leaving the device has to match the consumer contract on the portal side, verified
  by a schema assertion test.
- A systemd unit for the edge service needs correct restart behaviour after a crash.

## When not to use it

- MAVLink message parsing or protocol-layer work — use `mavlink-integration`.
- Raw UART, camera, or GPIO driver code with no transport concern — use `embedded-systems`.
- WebSocket fan-out past the edge device, or map visualisation — use `telemetry-processor`.
- Deploy manifests or container changes for the edge service — use `deployment`.

## How to invoke

```
Skill(skill: "uav-pack:edge-python")
```

Describe the feature or fix in one line. Add hardware context — GPIO pins, camera resolution, UART
settings — if the task depends on it.

## Inputs

- Feature or fix description for the edge service — required.
- Hardware context (pins, camera config, serial settings) — optional, but it removes guesswork.

## What you get back

Python source files and their tests, edited in place. A report listing each changed file, the
result of `MOCK_MODE=true make test`, whether hardware tests ran or were skipped and why, the
schema assertion result, and CPU usage on the device when it was measured. Untested hardware paths
are marked `[LOW-CONFIDENCE]`.

## Worked example

```
Skill(skill: "uav-pack:edge-python")
"Implement picamera2 capture at 720p with MOCK_MODE fallback"

→ reads the existing capture module and its test file together
→ writes an async capture path; MOCK_MODE returns a synthetic 720p frame
→ runs MOCK_MODE=true make test (passes in under 30s)
→ reports: files changed, mock tests pass, hardware tests skipped (no device)
```

You end up with a capture function that returns a non-empty frame at the configured resolution on
real hardware and a synthetic frame everywhere else — with type hints, docstrings, and no bare
`except:`.

## Related

- `embedded-systems` — broader Pi-side work including UART drivers and resource monitoring.
- `mavlink-integration` — the protocol layer above the serial link.
- `telemetry-processor` — streaming and fan-out once telemetry leaves the device.
