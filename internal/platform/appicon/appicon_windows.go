package appicon

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	imageIcon      = 1
	loadFromFile   = 0x10
	messageSetIcon = 0x80
	iconSmall      = 0
	iconBig        = 1
	baseDPI        = 96
	smallSide      = 16
	bigSide        = 32
)

var (
	user32          = windows.NewLazySystemDLL("user32.dll")
	loadImage       = user32.NewProc("LoadImageW")
	sendMessage     = user32.NewProc("SendMessageW")
	destroyIcon     = user32.NewProc("DestroyIcon")
	getDpiForWindow = user32.NewProc("GetDpiForWindow")
	owned           = map[uintptr]bool{}
)

func Apply(window uintptr, path string) error {
	name, err := windows.UTF16PtrFromString(path)

	if err != nil {
		return fmt.Errorf("appicon: path: %w", err)
	}

	dpi := uintptr(baseDPI)

	if getDpiForWindow.Find() == nil {
		if value, _, _ := getDpiForWindow.Call(window); value != 0 {
			dpi = value
		}
	}

	for _, slot := range []struct{ kind, side uintptr }{{iconSmall, smallSide}, {iconBig, bigSide}} {
		side := slot.side * dpi / baseDPI
		handle, _, callErr := loadImage.Call(0, uintptr(unsafe.Pointer(name)), imageIcon, side, side, loadFromFile)

		if handle == 0 {
			return fmt.Errorf("appicon: load: %w", callErr)
		}

		previous, _, _ := sendMessage.Call(window, messageSetIcon, slot.kind, handle)

		if owned[previous] {
			destroyIcon.Call(previous)
			delete(owned, previous)
		}

		owned[handle] = true
	}

	return nil
}
