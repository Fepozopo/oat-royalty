package desktop

/*
#cgo darwin LDFLAGS: -framework AppKit -framework UniformTypeIdentifiers
#include <stdlib.h>
#include "dialogs_darwin.h"
*/
import "C"

import (
	"fmt"
	"unsafe"

	"gioui.org/app"
)

// selectFile shows an application-modal AppKit open panel on Gio's native thread.
// It returns a filesystem path, an empty path on cancel, or the picker error.
func selectFile(_ app.ViewEvent, title, extension string) (string, error) {
	cTitle, cExtension := C.CString(title), C.CString(extension)
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cExtension))
	var path *C.char
	// The bridge copies the filesystem representation so it survives closing the AppKit panel.
	switch C.OATPick(cTitle, cExtension, &path) {
	case 0:
		return "", nil
	case 1:
		defer C.free(unsafe.Pointer(path))
		return C.GoString(path), nil
	default:
		return "", fmt.Errorf("could not select a file in the macOS open panel")
	}
}
