package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
	goruntime "runtime"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:web/dist
var assets embed.FS

func buildAppMenu(app *App) *menu.Menu {
	m := menu.NewMenu()
	if goruntime.GOOS != "darwin" {
		return m
	}
	appMenu := m.AddSubmenu("藏经阁")
	appMenu.AddText("关于藏经阁", nil, func(_ *menu.CallbackData) {
		if app.ctx != nil {
			wailsruntime.EventsEmit(app.ctx, "open-about")
		}
	})
	appMenu.AddSeparator()
	appMenu.AddText("隐藏藏经阁", keys.CmdOrCtrl("h"), func(_ *menu.CallbackData) {
		if app.ctx != nil {
			wailsruntime.Hide(app.ctx)
		}
	})
	appMenu.AddText("退出藏经阁", keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) {
		if app.ctx != nil {
			wailsruntime.Quit(app.ctx)
		}
	})
	m.Append(menu.EditMenu())
	return m
}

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
	if err = wails.Run(&options.App{
		Title:       "藏经阁",
		Width:       1340,
		Height:      870,
		MinWidth:    900,
		MinHeight:   640,
		Menu:        buildAppMenu(app),
		AssetServer: &assetserver.Options{Assets: assets},
		Bind:        []interface{}{app},
		OnStartup:   app.start,
	}); err != nil {
		log.Fatal(err)
	}
}
