# Modbus Explorer

## About

Modbus explorer is a lightweight cross platform GUI for interrogating Modbus TCP devices.

It supports reading and writing registers and converting from the native u16 data types to many other types.
Enter the address and port of your device and press Connect. Once connected any number of registers can be polled.

<img width="1241" height="770" alt="image" src="https://github.com/user-attachments/assets/89b00367-1525-41e4-aa96-7ec365ba2b44" />

### Data Conversion
Click the data type to select the data type to convert to.

<img width="165" height="334" alt="image" src="https://github.com/user-attachments/assets/0bd7e7d9-4185-4bf3-a811-2e23fed40a1d" />

### Polling Rate
Choose a polling rate for a group of registers

<img width="197" height="339" alt="image" src="https://github.com/user-attachments/assets/8a29b976-614e-483c-9c20-b5161fa4ea86" />

## Additional read/write groups

Read disparate groups and write to registers by adding extra groups using the + buttons:

<img width="912" height="543" alt="image" src="https://github.com/user-attachments/assets/91c07f1a-7aa8-46ba-a3e8-44aa42a89e51" />


## Maps, saved devices and safe writes

A **Map** is a register map in modbustui's YAML format (`schema: 1`). With a Map loaded,
registers show by name with engineering values and units, and the search box finds an
Entry by name, description, bit name or address (`33` or `0x0021`). **Add** puts it in a
**View**, which polls it. Address groups still read exact address ranges, with or without
a Map. The Start Register and raw-write Register fields take decimal or `0x` hex and show the
same address in the other base underneath (`33` shows `= 0x0021`).

Every device you connect to is remembered on the start screen as a **Saved device**,
with its Map. Click it to reconnect with the Map loaded and your Views restored.

Writes are off by default. Every connection starts **Read-only**. To write, switch on
**Enable writes** in the side panel. A red banner stays up while writes are on. Every
write then shows what it will send, including the raw words, and asks you to confirm.
Writes turn off again when you disconnect. A register the Map marks read-only cannot be
written, not even from an Address group.

Your settings live in `%AppData%\ModbusExplorer\` on Windows and
`~/.config/ModbusExplorer/` on Linux:

- `maps/` holds the Maps. Opening a Map file copies it here.
- `targets.yaml` holds the Saved devices, in modbustui's Targets format.
- `device-state.json` holds each device's Views.

Set `MODBUSEXPLORER_CONFIG_DIR` to use another folder, for a portable copy or for tests.

To open the app already connected to a Saved device, for a desktop shortcut on site:

```
ModbusExplorer.exe --connect "CATL MBMU (01_01_01_20)"
```

It connects the same way as clicking the device on the start screen: Map loaded, Views
restored, Read-only.

## Development

```bash
cd frontend && npm ci && npm run build && cd ..   # go test needs frontend/dist (embedded)
go test ./...                          # backend and map core
go run ./testServer -port 5020         # demo device for testdata/maps/demo-bms.yaml
go run ./cmd/mapcheck MAP.yaml         # validate a Map offline
cd frontend && npm run lint && npm run build
wails build -platform windows/amd64 -ldflags "-X main.version=$(git describe --always)"
scripts/deploy-atik.sh --help          # push a build to a Windows+WSL laptop over ssh
```

## Installation

### Windows

Standalone .exe and an installer are provided.

### Ubuntu

Binaries for ubuntu 24 and 22 are provided. 
Due to a change in the included  webkit2gtk-4.0 with these distros the correct one should be chosen. 
If you're on a version of ubuntu older than 24 then the 22 build should work.
Download the binary - navigate to the location in a terminal and make the file executable by running the command 
`chmod +x ModbusExplorer-ubuntu24`
to allow execution of the file. 
The file can now be double clicked in file explorer to run.
