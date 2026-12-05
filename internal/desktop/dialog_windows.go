package desktop

import (
	"fmt"
	"unicode/utf16"
	"unsafe"

	"gioui.org/app"
	"golang.org/x/sys/windows"
)

var (
	// Restrict lookup to the Windows system directory, not application or working directories.
	commonDialogs = windows.NewLazySystemDLL("comdlg32.dll")
	openDialog    = commonDialogs.NewProc("GetOpenFileNameW")
	dialogError   = commonDialogs.NewProc("CommDlgExtendedError")
)

// openFileName mirrors the Windows OPENFILENAMEW layout on 64-bit systems.
// The fields must follow the Win32 ABI rather than Go's usual struct packing preferences.
type openFileName struct {
	size             uint32
	owner            windows.Handle
	instance         windows.Handle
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

// selectFile opens the Windows file picker on Gio's native thread, owned by the Gio window.
// It returns a filesystem path, an empty path on cancel, or the picker error.
func selectFile(view app.ViewEvent, title, extension string) (string, error) {
	const (
		hideReadOnly  = 0x00000004
		noChangeDir   = 0x00000008
		pathMustExist = 0x00000800
		fileMustExist = 0x00001000
		explorer      = 0x00080000
		maxPath       = 32768 // Buffer for a Windows extended-length path, including its terminator.
	)
	// Windows expects a NUL-terminated UTF-16 title.
	label, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return "", err
	}
	pattern := "*." + extension
	// Win32 takes alternating display names and patterns, with an extra NUL after the last pair.
	filter := utf16.Encode([]rune("Files (" + pattern + ")\x00" + pattern + "\x00\x00"))
	file := make([]uint16, maxPath)
	params := openFileName{
		size:        uint32(unsafe.Sizeof(openFileName{})),
		owner:       windows.Handle(view.(app.Win32ViewEvent).HWND),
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
		return windows.UTF16ToString(file), nil
	}
	// CommDlgExtendedError distinguishes cancellation (zero) from a failure to show or use the picker.
	code, _, _ := dialogError.Call()
	if code != 0 {
		return "", fmt.Errorf("Windows file picker error 0x%04X", code)
	}
	return "", nil
}
