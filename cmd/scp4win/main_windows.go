// Command scp4win is the scp4win explorer for Windows.
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"runtime/debug"

	"github.com/maussoft/scp4win/internal/config"
	"github.com/maussoft/scp4win/internal/demo"
	"github.com/maussoft/scp4win/internal/diag"
	"github.com/maussoft/scp4win/internal/logging"
	"github.com/maussoft/scp4win/internal/ui"
	"github.com/maussoft/scp4win/internal/update"
	wui "github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

// version is set at build time by release.sh (-ldflags -X main.version=...).
var version = "dev"

func main() {
	runtime.LockOSThread() // the Win32 GUI is single-threaded

	demoMode := flag.Bool("demo", false, "show a sample cloud for screenshots, without using your settings")
	flag.Parse()

	dir, err := config.Dir()
	if err != nil {
		wui.MsgError(nil, "scp4win", "No settings folder", err.Error())
		os.Exit(1)
	}
	var logs []slog.Handler
	logFile, closeLog, err := logging.Setup(dir)
	if err != nil {
		wui.MsgError(nil, "scp4win", "Could not open the log file", err.Error())
	} else {
		defer closeLog()
		logs = append(logs, slog.Default().Handler())
	}
	diag.Start("scp4win", version, update.Verify, logs...)
	commit := ""
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" {
				commit = s.Value
			}
		}
	}
	slog.Info("start", "version", version, "commit", commit, "go", runtime.Version(), "settings", dir, "log", logFile,
		"demo", *demoMode)
	defer func() {
		if r := recover(); r != nil {
			diag.Crash(r, debug.Stack())
			wui.MsgError(nil, "scp4win", "scp4win crashed", fmt.Sprintf("%v\n\nDetails are in %s", r, logFile))
			os.Exit(2)
		}
	}()

	// OLE (not only COM) is needed for drag and drop to Windows Explorer.
	if err := win.OleInitialize(); err != nil {
		slog.Error("OleInitialize", "err", err)
	}
	defer win.OleUninitialize()

	if *demoMode {
		// The sample cloud has settings of its own, in a temporary folder.
		d, err := demo.Start()
		if err != nil {
			slog.Error("start demo", "err", err)
			wui.MsgError(nil, "scp4win", "Could not start the demo", err.Error())
			os.Exit(1)
		}
		code := ui.Run(d.Dir, d.Config, version, d.RemoteConfig)
		d.Close()
		diag.Exit(code)
	}

	cfg, err := config.Load(dir)
	if err != nil {
		slog.Error("read settings", "err", err)
		wui.MsgError(nil, "scp4win", "Could not read settings", err.Error())
		cfg = &config.Config{}
	}
	code := ui.Run(dir, cfg, version, config.Profile.RemoteConfig)
	diag.Exit(code)
}
