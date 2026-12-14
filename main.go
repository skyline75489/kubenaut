package main

import (
	"flag"
	"fmt"
	"log"
	"runtime"
	"time"

	"github.com/skyline75489/kubenaut/internal/app"
	"github.com/skyline75489/kubenaut/internal/brand"
	"github.com/skyline75489/kubenaut/internal/helm"
	"github.com/skyline75489/kubenaut/internal/kube"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
)

var (
	flagKubeconfig = flag.String("kubeconfig", "", "Path to kubeconfig file")
	flagVersion    = flag.Bool("version", false, "Print version information and exit")
)

func main() {
	flag.Parse()

	if brand.Version == "dev" {
		if pv := mygo.App.Version(); pv != "" {
			brand.Version = pv
		}
	}

	if *flagVersion {
		fmt.Println(brand.FullVersionString())
		return
	}

	client, err := kube.NewClient(*flagKubeconfig)
	if err != nil {
		log.Printf("kubeconfig warning: %v", err)
	}

	var helmClient *helm.Client
	if client != nil {
		ctxName, _ := client.ActiveContext()
		helmClient = helm.NewClient(client.KubeconfigEnvValue(), ctxName)
	} else {
		helmClient = helm.NewClient(kube.DefaultKubeconfigPath(), "")
	}

	mygo.App.SetName(brand.Name)
	mygo.App.SetVersion(brand.ShortVersion())
	mygo.App.SetLanguages("en", "zh-Hans")

	kubeApp := app.New(client, helmClient)
	kubeApp.SetExplicitKubeconfig(*flagKubeconfig)
	kubeApp.SetInitialKubeconfigError(err)
	kubeApp.BindPreferences(app.NewMyGoPrefStore())

	mygo.App.WhenReady(func() {
		kubeApp.SetHasWindow(true)
		trafficY := (app.EmbeddedTitleBarHeight - 14) / 2 // 16px: vertically centers 14px macOS traffic lights
		wa := mygo.Screen.PrimaryDisplay().WorkArea
		bounds := app.InitialWindowBounds(wa.Width, wa.Height)
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:                brand.Name,
			Width:                bounds.Width,
			Height:               bounds.Height,
			MinWidth:             bounds.MinWidth,
			MinHeight:            bounds.MinHeight,
			TitleBarStyle:        mygo.TitleBarHidden,
			TitleBarHeight:       app.EmbeddedTitleBarHeight,
			TrafficLightPosition: &mygo.Point{X: 16, Y: trafficY},
			BackgroundColor:      kubeApp.WindowBackgroundColor(),
			StateKey:             "main",
			Content:              ui.View(kubeApp.View),
		})

		if iconPNG := app.BrandIconPNG(128); len(iconPNG) > 0 {
			_ = win.SetIcon(iconPNG)
			if runtime.GOOS == "darwin" {
				_ = mygo.App.Dock.SetIcon(iconPNG)
			}
		}
		kubeApp.AttachTray(win)

		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
			kubeApp.MarkQuitting()
		})
		mygo.App.OnQuitCanceled(func() {
			kubeApp.ClearQuitting()
		})
		mygo.App.OnActivate(func(hasVisibleWindows bool) {
			if !hasVisibleWindows {
				kubeApp.BringWindowToFront()
			}
		})
		win.OnClose(func(e *mygo.CloseEvent) {
			if kubeApp.ShouldHideOnClose() {
				e.PreventDefault()
				win.Hide()
			}
		})

		// Fallback safety poll only when Watch streams are unavailable (ActiveWatches == 0)
		go func() {
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for range ticker.C {
				if kubeApp.AutoRefreshEnabled() && kubeApp.ActiveWatchesCount() == 0 {
					kubeApp.Refresh()
				}
			}
		}()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
