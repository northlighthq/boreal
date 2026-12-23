package alert

import "golang.org/x/sys/windows"

const iconError = 0x10

func Show(title, message string) {
	text, err := windows.UTF16PtrFromString(message)

	if err != nil {
		return
	}

	caption, err := windows.UTF16PtrFromString(title)

	if err != nil {
		return
	}

	windows.MessageBox(0, text, caption, iconError)
}
