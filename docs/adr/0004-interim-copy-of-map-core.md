# 4. Interim: ModbusExplorer carries a copy of the map core

#exclude-all-tags

Date: 2026-12-05

## Status

Accepted. Temporary; ends when ADR 2's public module exists.

## Context

ADR 2 puts the map core in a public module shared with modbustui. Building it means merging a
workbench branch, creating a GitHub repository and refactoring modbustui. On 2026-12-05 norman,
the machine doing the work, had no ssh key that GitHub accepted, and Josh needed the app on the
KMS rig as soon as possible.

## Decision

Until the public module exists, ModbusExplorer carries a copy of the map core. The copy is taken
from workbench `feat/map-verify`. It holds `internal/modbusmap`, `internal/targets` and
`internal/mbtest` as they are. Decoding, write encoding, the read planner and `Kind` are moved
out of modbustui's `package main` into `internal/mbcore`. Tests that drive modbustui's own
transport or command-line parsing are left out. Nothing vendor-derived is copied.

## Consequences

A fix to map decoding now has to be made in both repositories until the copy is replaced. The
copy is not kept in sync automatically.

Replacing it is ADR 2's work. That work is easier now, because `internal/mbcore` already shows
what leaves `package main`.

ModbusExplorer's `go.mod` moves to Go 1.26 to match the copied code.
