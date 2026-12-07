// Command testServer serves the synthetic demo-bms registers over Modbus TCP
// for hand-testing ModbusExplorer. Open testdata/maps/demo-bms.yaml in the
// app and connect to 127.0.0.1 on the chosen port, unit 1.
package main

import (
	"flag"
	"fmt"
	"log"

	"ModbusExplorer/internal/demoserver"
)

func main() {
	port := flag.Int("port", 5020, "TCP port to listen on")
	flag.Parse()
	addr := fmt.Sprintf("0.0.0.0:%d", *port)
	if _, err := demoserver.Start(addr); err != nil {
		log.Fatalf("start server: %v", err)
	}
	log.Printf("demo-bms test server on %s", addr)
	select {}
}
