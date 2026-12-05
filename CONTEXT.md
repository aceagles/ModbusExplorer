# ModbusExplorer

#exclude-all-tags

A desktop app (Wails: Go backend, React frontend) for reading and writing Modbus TCP devices. It
shows registers by name from a Map, and is meant to be usable by someone who did not write it —
first user Josh, on the KMS test rig laptop atik.

It shares its map language with modbustui (`aceagles/workbench`, `cmd/modbustui`). Where a term
below matches one in modbustui's CONTEXT.md, it means the same thing.

## Language

### Maps

**Map**:
One register map for one device: a modbustui YAML file, `schema: 1`.
_Avoid_: tag file, register list, map CSV

**Entry**:
One named item in a Map — address, kind, type, scaling, unit, access, and optionally an enum or
bitfield. It can span several registers.
_Avoid_: tag, register

**Import**:
Converting a CSV in another format (a sites-repo driver `tags.csv`) into a Map, once, with the map
core's importer. The result is saved and used as a Map; the CSV is not loaded again.
_Avoid_: load CSV, open CSV

**Maps folder**:
`<UserConfigDir>/ModbusExplorer/maps/`. Opening a Map copies it here, and a Saved device names it.
Opening a file with the same name again replaces the copy.
_Avoid_: map library, map cache

**Map core**:
The shared Go module (`github.com/aceagles/modbusmap`) that loads, searches, imports, decodes and
plans reads for Maps. modbustui and ModbusExplorer both use it.
_Avoid_: map library, parser

### Reading

**View**:
A polled list of Entries, picked from search, that the read planner reads in as few requests as is
safe. A bitfield Entry shows its set bits by name.
_Avoid_: map group, watch list, group

**Address group**:
A polled read of an exact kind, start address and quantity, read as one request whether or not a
Map covers it. This is what the app called a Read group before Maps.
_Avoid_: read group, group, address tile (modbustui's word for the same thing)

### Devices

**Saved device**:
One remembered device — name, host:port, unit ID and Map — listed on the start screen.
_Avoid_: connection, profile, target (modbustui's CLI word for the address alone)

**Targets file**:
The modbustui YAML list (`schema: 1`) that holds the Saved devices; kmsScan can generate one from
a site db.
_Avoid_: connections file, device list

**Device state**:
The app's own per-Saved-device UI layout (groups, last used), kept beside the Targets file.
_Avoid_: session, workspace

### Writing

**Read-only**:
The state every connection opens in: the backend refuses all writes.
_Avoid_: safe mode, locked

**Write unlock**:
A deliberate, per-session action that allows writes until disconnect; a banner shows while it is
on. It is never saved with a connection.
_Avoid_: write mode, armed

**Write confirmation**:
The dialog every write passes through, naming host, unit ID, the Entry or address, the value and
the raw words to be sent.
_Avoid_: are-you-sure, prompt

**Map-guarded write**:
A raw-address write checked against the loaded Map: refused when the address lies in an Entry
whose access is `r` (the default when a Map omits access), warned when no Entry covers it.
_Avoid_: protected write

## Relationships

- A device session has at most one **Map**; a **Map** has many **Entries**.
- An **Import** produces one **Map**.
- The **Map core** is the only code that reads a **Map** or performs an **Import**.
- A **Targets file** holds many **Saved devices**; each names at most one **Map** and has at most
  one **Device state**.
- Every connection starts **Read-only**; a **Write unlock** lasts until disconnect; every write
  passes a **Write confirmation**.

## Example dialogue

> **Dev:** "Josh clicks the MBMU **Saved device** — does it open with writes on, like last time?"
> **Adam:** "No. Every connection is **Read-only**. **Write unlock** is per session and never saved."
> **Dev:** "He adds *Single cell over-voltage warning level 1* from search. Where does it go?"
> **Adam:** "Search lands on the bitfield **Entry** that holds the bit, and he adds that to a **View**.
> If he wants register 0 raw, that's an **Address group**."
> **Dev:** "And a raw write to 0x0381 from an Address group?"
> **Adam:** "It's a **Map-guarded write**. The **Map** marks 0x0381 `rw`, so it goes to **Write
> confirmation**. If the Map said `r`, it would be refused."

## Flagged ambiguities

- "Group" used to mean the address-range read. It is now an **Address group**; Entries go in a
  **View**.

- Vendor Maps (CATL, NR and any built from a vendor dossier or a site's deployed configs) never go
  into this repo, the `modbusmap` module or a release build. Both are public. Their source of truth
  is sites-repo, next to the dossier. Test Maps here are synthetic.

- "Offset" in a Map is in engineering units, added after the multiplier. In a sites-repo CSV it is
  in raw units, added before. Only the Import converts between them (modbustui ADR 1).
- "Address" in a Map is always the 0-based protocol address; a vendor's own number is
  `doc_address` and is never used to address a device (modbustui ADR 3).
