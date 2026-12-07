// Command mapcheck loads one or more Maps with the map core and prints each
// Map's device, Entry count and loader diagnostics. It reads no device.
//
//	go run ./cmd/mapcheck path/to/map.yaml ...
package main

import (
	"fmt"
	"os"

	"ModbusExplorer/internal/modbusmap"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: mapcheck MAP.yaml ...")
		os.Exit(2)
	}
	failed := false
	for _, path := range os.Args[1:] {
		doc, diags, err := modbusmap.Load(path)
		for _, d := range diags {
			fmt.Fprintln(os.Stderr, d)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			failed = true
			continue
		}
		fmt.Printf("%s: %q, %d entries, %d warnings\n", path, doc.Device, len(doc.Registers), len(diags))
	}
	if failed {
		os.Exit(1)
	}
}
