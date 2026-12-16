package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"runtime/debug"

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

	if code := runProtected(runApp); code != 0 {
		os.Exit(code)
	}
}

// runProtected runs fn with top-level panic recovery: panics are written to the
// shared crash log and stderr, and the process exits non-zero without losing
// the diagnostic stack.
func runProtected(fn func() error) (code int) {
	defer func() {
		if r := recover(); r != nil {
			path, writeErr := app.WriteCrashReport("main", r, debug.Stack())
			fmt.Fprintf(os.Stderr, "%s crashed: %v\n", brand.Name, r)
			if path != "" {
				fmt.Fprintf(os.Stderr, "Crash report: %s\n", path)
			}
			if writeErr != nil {
				fmt.Fprintf(os.Stderr, "Failed to write crash report: %v\n", writeErr)
			}
			code = 1
		}
	}()
	if err := fn(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", brand.Name, err)
		return 1
	}
	return 0
}

func runApp() error {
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

	// Register OS-level file open handler (e.g. share-sheet on mobile).
	mygo.App.OnOpenFile(func(path string) { kubeApp.HandleOpenFile(path) })

	mygo.App.WhenReady(func() {
		kubeApp.SetHasWindow(true)

		// Power lifecycle: suspend live updates when the app is backgrounded,
		// resume when foregrounded. This prevents unnecessary CPU / battery use
		// on mobile and respects the OS power model.
		mygo.Power.OnSuspend(func() { kubeApp.SuspendLiveUpdates() })
		mygo.Power.OnResume(func() { kubeApp.ResumeLiveUpdates() })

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
			if err := win.SetIcon(iconPNG); err != nil {
				log.Printf("kubenaut: set window icon: %v", err)
			}
			if runtime.GOOS == "darwin" {
				if err := mygo.App.Dock.SetIcon(iconPNG); err != nil {
					log.Printf("kubenaut: set dock icon: %v", err)
				}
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
		kubeApp.StartAutoRefreshFallback()
	})

	return mygo.App.Run()
}
