//go:build windows

package ui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
)

const appName = "scp4win"

// installed reports whether this is the copy the MSI installed, in
// %LOCALAPPDATA%\Programs\scp4win, and not the portable exe. A portable copy
// cannot update itself: the MSI would install a second copy next to it.
func installed() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "scp4win")
	return strings.EqualFold(filepath.Clean(filepath.Dir(exe)), filepath.Clean(dir))
}

// checkForUpdates runs from the menu; see updatecheck.go.
func (me *Explorer) checkForUpdates() {
	if me.busy {
		return
	}
	checkUpdates(updateHooks{
		version: me.version,
		owner:   func() ui.Parent { return me.wnd },
		modal:   func(o *ui.VarOptsModal) *ui.Modal { return newModal(me.wnd, o) },
		msgBox: func(text string, flags co.MB) co.ID {
			id, _ := me.wnd.Hwnd().MessageBox(text, appName, flags)
			return id
		},
		quit: func() {
			me.wnd.Hwnd().PostMessage(co.WM_CLOSE, 0, 0)
		},
	})
}
