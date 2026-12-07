# 2. The map core is a public Go module shared with modbustui

#exclude-all-tags

Date: 2026-12-05

## Status

Accepted, not yet implemented. For now the core is copied into `internal/`; see
[ADR 4](0004-interim-copy-of-map-core.md).

## Context

The code that loads, searches, imports, decodes and plans reads for Maps lives in
`aceagles/workbench`. That repo is private. The loader and search are in `internal/modbusmap`, the
driver-CSV importer is in `internal/modbuscsv`, and decoding, write encoding and the read planner
are in modbustui's `package main`. Altogether this is about 3,000 lines, and it imports only the
standard library and `gopkg.in/yaml.v3`.

ModbusExplorer is a public repo with public GitHub release builds. Go forbids importing another
module's `internal/` packages, and a public repo's CI cannot fetch a private module without a
token.

There were four options:

- Copy the code into ModbusExplorer, held to modbustui by shared conformance fixtures, as
  modbustui ADR 5 does for Android.
- Import a private workbench module through a CI token.
- Move ModbusExplorer into workbench.
- Extract the code into a new public module that both repos import.

## Decision

Extract the map core into a new public Go module, `github.com/aceagles/modbusmap`, with packages
for loading and search, CSV import, decoding and encoding, and read planning. It also holds the
conformance fixtures from modbustui ADR 5. workbench and ModbusExplorer both depend on tagged
versions of it. ModbusExplorer keeps no copy of map-core code.

## Consequences

A fix to decoding or scaling lands once, and both tools pick it up with a version bump. Any
behaviour difference between the two tools is then a pinned-version difference, which is visible
in `go.mod`.

modbustui has to be refactored first. Its decoder and planner leave `package main`, and workbench
switches its imports to the new module. This work happens in workbench, before ModbusExplorer's
map steps can start.

The new module starts as a fresh repository with no workbench history. workbench's `modbuscsv`
test data holds real sites-repo register CSVs (Gotion BAMS, PE inverter gen3) and their golden
Maps. Those are replaced with synthetic fixtures that exercise the same cases before anything is
published.

The Map schema and the map core's API become public. Changing them means a new module version,
and both repos must move together.

This also unblocks the gomobile route that modbustui ADR 5 kept as a fallback, because the core
is no longer in `package main`. The Kotlin port and its fixtures are not affected.
