---
name: iot-data
description: "Use this skill when designing IoT data models for wearable/sensor health metrics, planning a BLE (Bluetooth Low Energy) communication protocol, architecting a device-to-cloud telemetry pipeline, or defining health-alert rules. Triggers: sensor reading schema, BLE packet format, time-series health data, anomaly/alert thresholds. Don't use it for the REST ingestion endpoints or storage schema once the data model is settled (use architect), or encryption/threat modelling (use security-auditor)."
version: "1.0.0"
owner: "swarmery-core"
color: teal
docs:
  status: reviewed
  updated: 2026-12-16
---

# Purpose

Design the data architecture for a smart pet-wearable health monitor (e.g. a collar) that tracks
activity, heart rate, temperature, GPS location, and other biometrics: what a sensor reading looks
like, how it travels over Bluetooth Low Energy, where it lands, and when it should raise an alert.

# When to use

- Modelling time-series health or telemetry readings and needing a schema that covers every sensor
  type planned to ship.
- Defining a BLE packet format that must stay small enough to keep the device's battery alive.
- Planning the path from device to app to backend to time-series storage, including offline
  buffering when the phone is out of range.
- Designing alert rules with thresholds, durations, and severities rather than raw value
  comparisons.

# When NOT to use

- The REST endpoints that receive the uploaded batches, the storage schema and indexes once the
  data model is settled, or system-wide component boundaries beyond the data path — use `architect`.
- Encryption, key handling, and a threat model of the device fleet — use `security-auditor`.

# Typical device capabilities

- Heart rate monitoring — optical sensor, continuous or periodic.
- Temperature — skin/ambient temperature.
- Activity tracking — accelerometer/gyroscope (steps, activity level, sleep).
- GPS location — periodic location updates.
- Battery level — device health monitoring.
- BLE communication — data sync to mobile app.

# Key principles

- Edge-first processing — pre-process on device, send summaries not raw data.
- Battery-conscious design — minimize BLE transmissions, batch data.
- Offline resilience — buffer data on device when phone is out of range.
- Time-series optimization — health data is inherently time-series.
- Privacy by design — minimize PII, encrypt at rest and in transit.
- Veterinary standards — health thresholds should be breed/species-aware.

# Data architecture

## Health metric schema

```typescript
interface HealthReading {
  deviceId: string;
  petId: string;
  timestamp: Date;
  type: MetricType;
  value: number;
  unit: string;
  confidence: number; // sensor confidence 0-1
  metadata?: Record<string, unknown>;
}

type MetricType =
  | 'heart_rate'      // bpm
  | 'temperature'     // celsius
  | 'activity_level'  // 0-100 scale
  | 'steps'           // count per interval
  | 'sleep_quality'   // 0-100 scale
  | 'gps_location'    // lat/lng
  | 'battery_level';  // percentage
```

## BLE data format

```typescript
// Compact binary format for BLE transmission
interface BLEPacket {
  version: number;     // protocol version
  deviceId: Uint8Array; // 6 bytes
  sequence: number;    // packet sequence for ordering
  readings: CompactReading[];
  checksum: number;
}

interface CompactReading {
  type: number;       // 1 byte metric type
  timestamp: number;  // 4 bytes, seconds since epoch
  value: number;      // 4 bytes, float32
  confidence: number; // 1 byte, 0-255 mapped to 0-1
}
```

## Data pipeline

```
Device (sensors)
  → Edge processing (on-device averaging)
  → BLE sync to mobile app
  → Local storage (SQLite/Realm)
  → API upload (batched, when online)
  → Backend processing
  → Time-series DB (TimescaleDB/InfluxDB)
  → Alert engine
  → Dashboard/Reports
```

# Alert system design

```typescript
interface AlertRule {
  metricType: MetricType;
  condition: 'above' | 'below' | 'change_rate';
  threshold: number;
  duration: number;    // minutes the condition must persist
  severity: 'info' | 'warning' | 'critical';
  species: 'dog' | 'cat' | 'all';
  breedGroup?: string; // breed-specific thresholds
}

// Example rules
const defaultRules: AlertRule[] = [
  { metricType: 'heart_rate', condition: 'above', threshold: 160, duration: 5, severity: 'warning', species: 'dog' },
  { metricType: 'temperature', condition: 'above', threshold: 39.5, duration: 10, severity: 'critical', species: 'all' },
  { metricType: 'activity_level', condition: 'below', threshold: 10, duration: 120, severity: 'info', species: 'all' },
];
```

# Self-check

- [ ] Data models support all planned sensor types
- [ ] BLE protocol is battery-efficient (minimal packet size)
- [ ] Offline buffering strategy defined
- [ ] Time-series storage plan appropriate for scale
- [ ] Alert thresholds are species/breed-aware
- [ ] Data encryption at rest and in transit
- [ ] Privacy compliance (GDPR, pet data ownership)
- [ ] API contracts defined for mobile-to-backend sync

# Related skills

- `architect` — system-level IoT architecture, REST API design for device data ingestion, and
  schema design for health data storage, once this skill's reading schema is agreed.
- `security-auditor` — IoT security review, encryption, and threat modelling.

# How to use

## What it does

This skill designs the data side of a connected-device product: what a sensor reading looks like,
how it travels over Bluetooth Low Energy, where it lands, and when it should raise an alert. Bring
the device and the metrics; it returns schemas, a compact wire format, a pipeline sketch, and
threshold rules that survive real battery and connectivity limits.

## When to use it

- You are modelling time-series health or telemetry readings and need a schema that covers every
  sensor type you plan to ship.
- You are defining a BLE packet format and want it small enough to keep the device's battery alive.
- You are planning the path from device to app to backend to time-series storage, including offline
  buffering when the phone is out of range.
- You need alert rules with thresholds, durations, and severities rather than raw value comparisons.

## When not to use it

- For the REST endpoints that receive the uploaded batches, the storage schema and indexes once the
  data model is settled, or system-wide component boundaries beyond the data path — use `architect`.
- For encryption, key handling, and a threat model of the device fleet — use `security-auditor`.

## How to invoke

```
Skill(skill: "iot-pack:iot-data")
```

Mention the sensors, the sync path, and any constraint already known — battery target, sample rate,
expected device count. The more of that stated up front, the less has to be assumed.

## Inputs

- The task — what to design: data model, BLE protocol, pipeline, or alert rules. Required.
- Sensor list and sample rates — which metrics the device produces and how often. Optional, but
  shapes the schema.
- Constraints — battery budget, packet size limits, offline window, expected scale. Optional.

## What you get back

Design artifacts: typed interfaces for readings and packets, a pipeline diagram from sensor to
dashboard, and alert rules as data. Closes with a quality checklist covering sensor coverage, packet
efficiency, offline buffering, storage fit, threshold correctness, encryption, privacy compliance,
and API contracts.

## Worked example

```
Skill(skill: "iot-pack:iot-data")
"plan the BLE sync protocol for a wearable that samples heart rate every 30s
and must survive 8 hours offline"
```

You get a compact binary packet layout with a version byte, sequence number for ordering,
per-reading type/timestamp/value/confidence fields, and a checksum — plus an on-device averaging
step so 8 hours of 30-second samples batch into a handful of transmissions instead of nine hundred.

## Related

- `architect` — once the reading schema is agreed and the storage layout, or the ingestion
  endpoints the mobile client posts batches to, is needed.
- `tech-lead` — when the design needs to be carried through to working code across layers.
