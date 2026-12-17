---
name: telemetry-processor
description: "Use this skill when building or fixing the live telemetry path from a drone/edge service to a browser -- WebSocket/SSE fan-out, batching and backpressure, reconnect behaviour, or Google Maps overlay rendering. Don't use it for MAVLink parsing (use mavlink-integration), edge-side Python/camera/WebSocket client code (use edge-python), or raw hardware driver work (use embedded-systems)."
version: "1.0.0"
owner: "swarmery-core"
allowed-tools: Read, Edit, Bash, Grep, Glob
docs:
  status: reviewed
  updated: 2026-12-16
---

# Purpose

Build the live telemetry path of a UAV platform: production on the edge service (project.json →
device), fan-out through the web portal (project.json → mainApp), and rendering in the browser on
Google Maps. Latency and frame rate are numbers here, not impressions — a change that has not been
load-tested is not finished.

# When to use

- You need a WebSocket or SSE endpoint that streams drone telemetry to a browser, plus the client
  hook that consumes it.
- Map markers stutter, lag, or re-render on every message and you need throttled, batched updates at
  30 FPS or better.
- A stream drops messages or fails to reconnect after a disconnect, and you need backoff, cleanup,
  and a load test proving the fix.
- The telemetry message schema changed and both the producer service and the browser consumer must
  be updated together.

# When NOT to use

- MAVLink message parsing or serial-link problems on the device side — use `mavlink-integration`.
- The edge-side Python producer (camera, WebSocket client) — use `edge-python`.
- UART, camera, GPIO, or systemd work on the edge board — use `embedded-systems`.
- Deployment manifests, Helm values, or runtime config — use `deployment` or `helm-chart-expert`.

# The pipeline

```
Drone (MAVLink) → edge service (Python) → WebSocket/SSE → web portal (Next.js) → Browser (Google Maps)
```

The message on the wire:

```typescript
interface TelemetryData {
  droneId: number;
  timestamp: number;
  position: { lat: number; lon: number; alt: number };
  attitude: { roll: number; pitch: number; yaw: number };
  velocity: { vx: number; vy: number; vz: number };
  battery: { voltage: number; current: number; remaining: number };
  status: 'IDLE' | 'ARMED' | 'FLYING' | 'LANDING' | 'ERROR';
}
```

A change to that shape is a coordinated merge: the producer ships first and stays
backward-compatible, the consumer follows.

# Targets (acceptance criteria)

| Measure | Target |
|---|---|
| End-to-end latency, edge service → browser | p99 < 100 ms |
| Frame rate at 9 drones | ≥ 30 FPS |
| Delivery | 100 consecutive messages at 5 Hz, zero loss |
| Reconnect | completes within 30 s of disconnect |
| Load test (9 drones × 5 Hz = 45 msg/s) | p99 < 100 ms, zero drops |

# Procedure

1. Decide which layer owns the change before writing anything — producer, route handler, or
   browser. Read the existing implementation on that layer first; read independent files in one
   batch rather than one per turn.
2. The transport itself — WebSocket or SSE, server and client, with the lifecycle handled on both
   ends. Validate every inbound external payload with Zod at the parse boundary.
3. Reconnect — exponential backoff (1 s initial, 30 s max, factor 2), with `AbortController` cleanup
   returned from every `useEffect` that opens a connection. Add jitter so clients do not reconnect in
   lockstep.
4. Batching — group messages per render frame (~16 ms, aligned to `requestAnimationFrame`). Above
   10 Hz, move to a binary encoding.
5. Rendering — throttle map updates to the frame cadence; never re-render the overlay per message.
6. Load test at 9 drones × 5 Hz and record p99 and drop count.
7. Metrics — message rate, latency, and connection count in Prometheus.

If p99 exceeds 100 ms, profile the fan-out path before adding anything else. If FPS falls below 30
at nine drones, fix the throttling before looking elsewhere.

# Gates

- `AbortController` (or `ws.close()`) cleanup in every hook that opens a connection — a leaked
  socket is the most common bug on this path.
- Zod validation on all inbound external data; `JSON.parse` alone proves nothing about the shape.
- Schema changes land producer-first and update both sides.
- Load test, reconnect test, and the 100-message delivery test all run before the work is done.

# Common mistakes

- Re-rendering the Google Maps overlay on every message instead of batching to the frame.
- Reconnect without backoff or without jitter — one outage becomes a storm.
- Hardcoded device hostnames; use the project's runtime env accessor instead.
- Deck.gl — this platform renders with the Google Maps 3D API.

# Failure modes

| Failure | Recovery |
|---|---|
| Message loss under load (drops at 45 msg/s) | Check server-side buffer size and fan-out concurrency before increasing batch interval |
| FPS degradation (Google Maps re-renders on every message) | Throttle to requestAnimationFrame cadence and batch position updates |
| Reconnect storm (multiple clients reconnect simultaneously) | Add jitter to initial backoff delay |
| Schema drift (edge service sends field not in TypeScript interface) | Add a Zod runtime validator on the web-portal consumer to catch mismatches early |
| SSE endpoint returns 401 but EventSource cannot send auth headers | Use cookie-based auth or pass a token as a query param |
| Memory leak from uncleaned WebSocket connections | Verify AbortController/ws.close() in useEffect cleanup |

# Browser verification (Playwright MCP)

Use the browser to confirm the one thing no test asserts: that the Google Maps overlay actually
renders and live telemetry actually moves on it. `browser_console_messages` and
`browser_network_requests` tell you whether the stream is flowing.

1. `browser_navigate` to the map/telemetry view (confirm a live target first — never assume a URL is up).
2. `browser_snapshot` + `browser_take_screenshot` to confirm the overlay and drone markers render.
3. `browser_network_requests` — confirm the WebSocket/SSE connection is open and messages arrive;
   watch for reconnect storms or 401s on the stream.
4. `browser_console_messages` — catch Maps API errors, Zod validation failures, or
   uncleaned-connection warnings.
5. Watch marker movement over time: throttled but live, no stale positions, no per-message jank.

Guardrails: snapshot before acting; use simulated or seeded telemetry — never command real drones.
`browser_run_code_unsafe` / `browser_evaluate` are for local and staging targets only, never
production. Always `browser_close` when finished. The browser proves render and liveness; the load
test remains the throughput gate.

# Related skills

- `mavlink-integration` — the protocol layer before telemetry reaches the stream.
- `edge-python` — the Python producer side, including camera and socket client code on the device.
- `embedded-systems` — hardware-layer faults under the MAVLink link.

# How to use

## What it does

This skill builds the live telemetry path for a drone platform: the WebSocket or SSE fan-out on the
server, the client hooks that consume it, and the map overlay that renders drone positions. It
treats latency and frame rate as pass/fail numbers, not impressions — every change ends with a load
test and a measured p99.

## When to use it

- You need a WebSocket or SSE endpoint that streams drone telemetry to a browser, plus the client
  hook that consumes it.
- Map markers stutter, lag, or re-render on every message and you need throttled, batched updates at
  30 FPS or better.
- A stream drops messages or fails to reconnect after a disconnect, and you need backoff, cleanup,
  and a load test proving the fix.
- The telemetry message schema changed and both the producer service and the browser consumer must
  be updated together.

## When not to use it

- MAVLink message parsing or serial-link problems on the device side — use `mavlink-integration`.
- UART, camera, GPIO, or systemd work on the edge board, or the Python producer itself — use
  `embedded-systems` or `edge-python`.
- Deployment manifests, Helm values, or runtime config that only happen to touch telemetry — use
  `deployment`.

## How to invoke

```
Skill(skill: "uav-pack:telemetry-processor")
```

Address the feature in one sentence; the skill owns the change end to end, including the load test.

## Inputs

- The telemetry feature to implement, in one sentence — required.
- A reference to an existing implementation plan or step file — optional.

## What you get back

Modified or created source files in the streaming service and the web app, plus a report listing
every file touched with a one-line description, the load-test result (drone count, message rate,
p99 latency, drop count), the measured frame rate, and whether reconnect was tested.

## Worked example

```
Skill(skill: "uav-pack:telemetry-processor")
"Optimize WebSocket message batching for the 9-drone scenario"

The skill finds that the map re-renders on every message at 45 messages per
second, adds a batcher aligned to the render frame (~16 ms) that groups
messages by drone id, wires it into the telemetry hook, then load-tests.

You get back:
  apps/<mainApp>/src/lib/telemetry/batcher.ts   new frame-aligned batcher
  apps/<mainApp>/src/hooks/useTelemetry.ts      hook now consumes the batcher
  Load test: 9 drones x 5 Hz, p99 42 ms (was 87 ms), 0 drops
  FPS at target load: 32 (was 24)
  Reconnect tested: yes, within 3 s
```

## Related

- `mavlink-integration` — the protocol layer before telemetry reaches the stream.
- `edge-python` — the Python producer side, including camera and socket client code on the device.
