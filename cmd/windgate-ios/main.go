package main

/*
#include <stdint.h>
#include <stdlib.h>

typedef void (*windgate_event)(const char *event);

static void windgate_emit(windgate_event callback, const char *event) {
	callback(event);
}
*/
import "C"

import (
	"encoding/json"
	"unsafe"

	"github.com/windgatesh/windgate/internal/bridge"
)

var app *bridge.Bridge

//export WindgateStart
func WindgateStart(callback C.windgate_event) {
	app = bridge.New(func(event bridge.Event) {
		data, err := json.Marshal(event)

		if err != nil {
			return
		}

		text := C.CString(string(data))
		defer C.free(unsafe.Pointer(text))
		C.windgate_emit(callback, text)
	})
}

//export WindgateCall
func WindgateCall(method, input *C.char) *C.char {
	return C.CString(string(app.Call(C.GoString(method), []byte(C.GoString(input)))))
}

//export WindgateFrame
func WindgateFrame(id *C.char, offset C.int32_t, size *C.int32_t) unsafe.Pointer {
	return copyOut(app.Frame(C.GoString(id), int(offset)), size)
}

//export WindgatePreview
func WindgatePreview(id *C.char, size *C.int32_t) unsafe.Pointer {
	return copyOut(app.Preview(C.GoString(id)), size)
}

func copyOut(data []byte, size *C.int32_t) unsafe.Pointer {
	*size = C.int32_t(len(data))

	if len(data) == 0 {
		return nil
	}

	return C.CBytes(data)
}

//export WindgateFree
func WindgateFree(pointer unsafe.Pointer) {
	C.free(pointer)
}

func main() {}
