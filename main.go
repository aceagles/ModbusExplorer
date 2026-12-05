package main

import (
	"embed"
	"os"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

// version is stamped at build time: -ldflags "-X main.version=<git describe>".
var version = "dev"

func main() {
	// Create an instance of the app structure
	app := NewApp()
	app.launchDevice = launchDevice(os.Args[1:])

	// Create application with options
	err := wails.Run(&options.App{
		Title:  "ModbusExplorer " + version,
		Width:  1248,
		Height: 768,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup:        app.startup,
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}

// launchDevice returns the Saved device named by "--connect NAME" or
// "--connect=NAME", so a shortcut can open the app already connected.
func launchDevice(args []string) string {
	for i, a := range args {
		switch {
		case a == "--connect" && i+1 < len(args):
			return args[i+1]
		case strings.HasPrefix(a, "--connect="):
			return strings.TrimPrefix(a, "--connect=")
		}
	}
	return ""
}
