# 3. Saved devices are a modbustui Targets file; UI state is separate

#exclude-all-tags

Date: 2026-12-05

## Status

Accepted

## Context

ModbusExplorer has to remember earlier connections: host, port, unit ID and the Map used. The
start screen lists them, and one click reconnects with the Map loaded.

modbustui already defines a Targets file, a versioned YAML list (`schema: 1`). Each device has a
name, a `host:port`, a unit ID, a Map and an optional group. `kmsScan targets` writes one from a
site's `db_<SITE>.csv`, and the KMS rig's config on atik includes `db_KMSRIG.csv`. modbustui
reads Targets files with `--targets`. In workbench that support is on `feat/map-verify`, in
`cmd/modbustui` (`package main`), and is not on `main` yet.

ModbusExplorer also needs per-device UI state that a Targets file does not carry: the groups the
user built and when the device was last used.

There were four options: an app-only JSON holding everything; a Targets file plus a separate
state file; a Targets file alone; or a file beside the executable.

## Decision

ModbusExplorer stores its saved devices as a modbustui Targets file at
`<UserConfigDir>/ModbusExplorer/targets.yaml` (on Windows,
`%AppData%\ModbusExplorer\targets.yaml`). It reads and writes the file through the shared map
core (ADR 2). Per-device UI state lives in an app-owned JSON file in the same folder, keyed by
device name. A Map is referenced from the Targets file by name or by a path relative to that
folder.

## Consequences

The rig's device list can be generated with `kmsScan targets` from `db_KMSRIG.csv` and dropped
in. The same file opens in modbustui.

The Targets file is now a contract between three tools: kmsScan writes it, modbustui reads it,
and ModbusExplorer reads and writes it. ModbusExplorer may only write fields the schema defines.
Anything else belongs in the state file.

The Targets loader has to move into the shared module, so `feat/map-verify` must be merged in
workbench, or its loader taken across, before the extraction.

Renaming a device in the Targets file orphans its UI state. That costs a rebuilt group layout
and loses no data.

Write unlock is never stored in either file (see CONTEXT.md, Write unlock).
