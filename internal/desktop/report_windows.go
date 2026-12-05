package desktop

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	reportShell         = windows.NewLazySystemDLL("shell32.dll")
	parseReportItem     = reportShell.NewProc("SHParseDisplayName")
	openFolderAndSelect = reportShell.NewProc("SHOpenFolderAndSelectItems")
)

// showSavedReport opens the workbook at path in its default app, or selects it in File Explorer when reveal is true.
// It returns an error if Windows rejects the request.
func showSavedReport(path string, reveal bool) error {
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	// Windows Shell extensions may require a single-threaded COM apartment. Keep initialization,
	// the Shell call, and cleanup on the same thread without blocking Gio's event loop.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err != nil && err != windows.Errno(windows.S_FALSE) {
		return fmt.Errorf("initialize Windows Shell: %w", err)
	}
	// S_FALSE still counts as a successful COM initialization and must be balanced here.
	defer windows.CoUninitialize()
	if !reveal {
		// With no verb or arguments, ShellExecute opens the document with its associated application.
		return windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWNORMAL)
	}

	// SHParseDisplayName resolves the filesystem path to the Shell item identifier Explorer expects.
	var item unsafe.Pointer
	hr, _, _ := parseReportItem.Call(uintptr(unsafe.Pointer(file)), 0, uintptr(unsafe.Pointer(&item)), 0, 0)
	if int32(hr) < 0 {
		return fmt.Errorf("resolve workbook in File Explorer: HRESULT 0x%08X", uint32(hr))
	}
	// The Shell allocates the identifier with the COM allocator, not the Go heap.
	defer windows.CoTaskMemFree(item)
	// With no child item array, Explorer opens the parent folder and selects the supplied item.
	hr, _, _ = openFolderAndSelect.Call(uintptr(item), 0, 0, 0)
	if int32(hr) < 0 {
		return fmt.Errorf("select workbook in File Explorer: HRESULT 0x%08X", uint32(hr))
	}
	return nil
}
