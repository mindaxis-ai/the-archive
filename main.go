package main

import (
	"embed"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"log"
	"os"
	"path/filepath"
)

//go:embed all:web/dist
var assets embed.FS

func main() {
	home, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	root := filepath.Join(home, "The Archive")
	if os.Getenv("ARCHIVE_HOME") != "" {
		root = os.Getenv("ARCHIVE_HOME")
	}
	app, err := openDB(root)
	if err != nil {
		log.Fatal(err)
	}
	defer app.db.Close()
	defer app.StopBridge()
	if err = wails.Run(&options.App{Title: "藏经阁 · The Archive", Width: 1340, Height: 870, MinWidth: 900, MinHeight: 640, AssetServer: &assetserver.Options{Assets: assets}, Bind: []interface{}{app}, OnStartup: app.start}); err != nil {
		log.Fatal(err)
	}
}
