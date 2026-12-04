package main

/*
#cgo darwin LDFLAGS: -framework AppKit -framework UniformTypeIdentifiers
#include <stdlib.h>
#include "dialogs_darwin.h"
*/
import "C"

import (
	"fmt"
	"runtime"
	"unsafe"
)

// init pins main to the initial OS thread, as required for AppKit event handling.
func init() { runtime.LockOSThread() }

// initializeDialogs starts the native AppKit application on the main thread.
func initializeDialogs() { C.OATStart() }

// selectFile shows a native open panel for the extension, returning an empty path on cancel.
func selectFile(title, extension string) (string, error) {
	cTitle, cExtension := C.CString(title), C.CString(extension)
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cExtension))
	var path *C.char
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

// notify presents a native alert containing either a completed file path or a processing error.
func notify(title, message string, failed bool) {
	cTitle, cMessage := C.CString(title), C.CString(message)
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cMessage))
	severity := C.int(0)
	if failed {
		severity = 1
	}
	C.OATNotify(cTitle, cMessage, severity)
}
