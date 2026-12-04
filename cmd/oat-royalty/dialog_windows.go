package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	commonDialogs = syscall.NewLazyDLL("comdlg32.dll")
	openDialog    = commonDialogs.NewProc("GetOpenFileNameW")
	dialogError   = commonDialogs.NewProc("CommDlgExtendedError")
	messageBox    = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
)

// openFileName mirrors the Windows OPENFILENAMEW layout on 64-bit systems.
// The fields must follow the Win32 ABI rather than Go's usual struct packing preferences.
type openFileName struct {
	size             uint32
	owner            syscall.Handle
	instance         syscall.Handle
	filter           *uint16
	customFilter     *uint16
	maxCustomFilter  uint32
	filterIndex      uint32
	file             *uint16
	maxFile          uint32
	fileTitle        *uint16
	maxFileTitle     uint32
	initialDirectory *uint16
	title            *uint16
	flags            uint32
	fileOffset       uint16
	extensionOffset  uint16
	defaultExtension *uint16
	customData       uintptr
	hook             uintptr
	templateName     *uint16
	reserved         uintptr
	reservedFlags    uint32
	flagsEx          uint32
}

// initializeDialogs keeps the dialog and its extended error query on the same Windows thread.
func initializeDialogs() { runtime.LockOSThread() }

// selectFile opens the Windows desktop file picker directly and returns an empty path on cancel.
func selectFile(title, extension string) (string, error) {
	const (
		hideReadOnly  = 0x00000004
		noChangeDir   = 0x00000008
		pathMustExist = 0x00000800
		fileMustExist = 0x00001000
		explorer      = 0x00080000
		maxPath       = 32768 // Buffer for a Windows extended-length path, including its terminator.
	)
	label, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return "", err
	}
	pattern := "*." + extension
	// Win32 takes alternating display names and patterns, with an extra NUL after the last pair.
	filter := utf16.Encode([]rune("Files (" + pattern + ")\x00" + pattern + "\x00\x00"))
	file := make([]uint16, maxPath)
	params := openFileName{
		size:        uint32(unsafe.Sizeof(openFileName{})),
		filter:      &filter[0],
		filterIndex: 1,
		file:        &file[0],
		maxFile:     uint32(len(file)),
		title:       label,
		flags:       hideReadOnly | noChangeDir | pathMustExist | fileMustExist | explorer,
	}
	// GetOpenFileNameW fills the UTF-16 path in the caller-owned buffer; it starts no shell or console.
	ok, _, _ := openDialog.Call(uintptr(unsafe.Pointer(&params)))
	if ok != 0 {
		return syscall.UTF16ToString(file), nil
	}
	// CommDlgExtendedError distinguishes cancellation (zero) from a failure to show or use the picker.
	code, _, _ := dialogError.Call()
	if code != 0 {
		return "", fmt.Errorf("Windows file picker error 0x%04X", code)
	}
	return "", nil
}

// notify shows a modal Win32 message box with an information or error icon and no console.
func notify(title, message string, failed bool) {
	const (
		iconError     = 0x00000010
		iconInfo      = 0x00000040
		setForeground = 0x00010000
	)
	// Explicit terminators leave these valid Windows strings even if an input-derived message contains a NUL.
	caption := utf16.Encode([]rune(title + "\x00"))
	text := utf16.Encode([]rune(message + "\x00"))
	flags := uintptr(setForeground | iconInfo)
	if failed {
		flags = setForeground | iconError
	}
	// MessageBoxW runs its own modal event loop until the user acknowledges the result.
	messageBox.Call(0, uintptr(unsafe.Pointer(&text[0])), uintptr(unsafe.Pointer(&caption[0])), flags)
}
