package backdrop

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	attributeDarkMode     = 20
	attributeBackdropType = 38
	backdropAuto          = 0
	backdropNone          = 1
	backdropMica          = 2
	backdropAcrylic       = 3
	firstBackdropBuild    = 22621
)

var (
	dwmapi             = windows.NewLazySystemDLL("dwmapi.dll")
	setWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	backdropTypes      = map[string]uint32{None: backdropNone, Mica: backdropMica, Acrylic: backdropAcrylic}
)

func Supported() bool {
	return setWindowAttribute.Find() == nil && windows.RtlGetVersion().BuildNumber >= firstBackdropBuild
}

func Apply(window uintptr, kind string) error {
	if !Supported() {
		return ErrUnsupported
	}

	dark := uint32(1)
	setAttribute(window, attributeDarkMode, dark)

	value, ok := backdropTypes[kind]

	if !ok {
		value = backdropAuto
	}

	if result := setAttribute(window, attributeBackdropType, value); result != 0 {
		return fmt.Errorf("%w: %#x", ErrUnsupported, result)
	}

	return nil
}

func setAttribute(window uintptr, attribute, value uint32) uintptr {
	result, _, _ := setWindowAttribute.Call(window, uintptr(attribute), uintptr(unsafe.Pointer(&value)), unsafe.Sizeof(value))
	return result
}
