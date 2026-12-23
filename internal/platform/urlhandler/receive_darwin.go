//go:build darwin && cgo

package urlhandler

/*
#cgo LDFLAGS: -framework AppKit -framework Foundation
*/
import "C"

import "github.com/northlighthq/windgate/internal/platform/instance"

//export windgateOpenURL
func windgateOpenURL(link *C.char) {
	instance.Deliver([]string{C.GoString(link)})
}
