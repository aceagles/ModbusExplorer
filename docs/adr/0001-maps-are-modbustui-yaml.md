# 1. Maps are modbustui YAML; CSV comes in by import

#exclude-all-tags

Date: 2026-12-05

## Status

Accepted

## Context

ModbusExplorer needs a register map per device so that registers show by name, type, scale and
unit. The first target is the KMS test rig: a CATL MBMU, NR PCS units and an RMU.

Several map formats already exist. modbustui (`aceagles/workbench`) reads YAML Maps (`schema: 1`),
and Maps for CATL and NR are already written in that format. sites-repo carries driver CSVs
(`pkg/plant/*/tags.csv`) whose offset is in raw units, applied before the scale. The CATL vendor
dossier CSV has its offset in engineering units, and it describes address ranges and repeated
blocks in prose. Choosing the wrong offset convention gives a value that looks plausible and is
wrong. The CATL rack current already shows this: the sim map and `tags.csv` disagree by a
factor of ten.

There were four options: read YAML only; read YAML and CSV natively; define a ModbusExplorer CSV;
or read YAML and import CSV through the shared importer.

## Decision

ModbusExplorer reads Maps in modbustui's YAML format, `schema: 1`, and no other map format. A CSV
enters only by Import: the shared map core converts it to a Map once, and the Map is what is
saved and reused. ModbusExplorer defines no map format of its own.

## Consequences

A Map written for modbustui opens in ModbusExplorer unchanged, and the reverse holds too. There
is one scaling formula and one place to fix a mistranslated register.

Josh cannot open a raw `tags.csv` and keep using it as is. The app imports it into a Map, and
the original file is not loaded again.

The formats ModbusExplorer can import are whatever the map core imports. Today that is the
sites-repo driver CSV. The CATL dossier converter is not in workbench `main`, so dossier CSVs
still need translating with modbustui tooling first.

A change to the schema is a change to both tools. It goes through the shared module (ADR 2).
