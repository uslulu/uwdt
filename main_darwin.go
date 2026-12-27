//go:build darwin

package main

/*
#cgo LDFLAGS: -framework UniformTypeIdentifiers
// Wails uses UTType for native file dialogs when the SDK provides it.
*/
import "C"

import (
	"embed"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"

	"pwdtt/backend"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--recover-dns" {
		if err := backend.RecoverDNSDarwin(); err != nil {
			println(err.Error())
			os.Exit(1)
		}
		return
	}
	// Привилегированный режим настройки туннеля (запускается от root через osascript).
	// Перехватываем до инициализации GUI.
	if len(os.Args) > 1 && os.Args[1] == "--wg-helper" {
		backend.RunWGHelperDarwin(os.Args[2:])
		return
	}
	// Окно ручной капчи ВК — отдельный процесс со своим циклом событий
	if len(os.Args) > 2 && os.Args[1] == "--captcha-window" {
		backend.RunCaptchaWindowDarwin(os.Args[2:])
		return
	}

	if len(os.Args) > 1 && os.Args[1] == "--vk-account-window" {
		backend.RunVKAccountWindowDarwin()
		return
	}

	app := backend.NewApp()

	err := wails.Run(&options.App{
		Title:     "UWDT",
		Width:     900,
		Height:    600,
		MinWidth:  800,
		MinHeight: 550,
		Frameless: false,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 250, G: 249, B: 245, A: 1},
		OnStartup:        app.Startup,
		OnShutdown:       app.Shutdown,
		Bind:             []interface{}{app},
		Mac: &mac.Options{
			TitleBar: &mac.TitleBar{
				TitlebarAppearsTransparent: false,
				HideTitle:                  false,
				HideTitleBar:               false,
				FullSizeContent:            false,
				UseToolbar:                 false,
				HideToolbarSeparator:       false,
			},
			About: &mac.AboutInfo{
				Title:   "UWDT",
				Message: "UWDT, создан на основе PWDTT (luminescq). Распространяется по лицензии GPL",
			},
		},
	})
	if err != nil {
		panic(err)
	}
}
