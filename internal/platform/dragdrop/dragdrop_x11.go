//go:build linux && !android && !nox11 && cgo

package dragdrop

/*
#cgo pkg-config: x11

int windgateX11Setup(unsigned long target);
void windgateX11Loop(void);
int windgateX11StartDrag(void);
*/
import "C"

import (
	"strings"
	"sync"
)

var x11 struct {
	sync.Mutex
	once sync.Once
	drop func([]string)
}

func EnableX11(window uintptr, onDrop func(paths []string), onHover func(over bool)) {
	if window == 0 {
		return
	}

	x11.once.Do(func() {
		setHover(onHover)
		x11.Lock()
		x11.drop = onDrop
		x11.Unlock()

		if C.windgateX11Setup(C.ulong(window)) != 0 {
			return
		}

		go C.windgateX11Loop()
		setBackend(startX11Drag)
	})
}

func startX11Drag() error {
	if C.windgateX11StartDrag() != 0 {
		return ErrReleased
	}

	return nil
}

//export windgateX11URIs
func windgateX11URIs() *C.char {
	uris, err := stagedURIs()

	if err != nil {
		return nil
	}

	return C.CString(uris)
}

//export windgateX11Drop
func windgateX11Drop(data *C.char, length C.int) {
	paths := parseURIList(strings.NewReader(C.GoStringN(data, length)))

	x11.Lock()
	drop := x11.drop
	x11.Unlock()

	if drop != nil && len(paths) > 0 {
		go drop(paths)
	}
}
