//go:build windows

package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	ofnAllowMultiSelect = 0x00000200
	ofnExplorer         = 0x00080000
	ofnFileMustExist    = 0x00001000
	ofnPathMustExist    = 0x00000800
	ofnNoChangeDir      = 0x00000008
	ofnHideReadOnly     = 0x00000004
)

// ChooseFiles asks the person at this computer for one or more existing files
// and returns the absolute paths of exactly what they selected. Browsers hide
// those paths from web pages, so the local service has to ask for itself.
func ChooseFiles(title, initial string) ([]string, error) {
	_, _, _ = procCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED
	defer procCoUninitialize.Call()

	// A multi-select result is a directory followed by one name per file; the
	// buffer needs room for thousands of paths in long folders.
	buffer := make([]uint16, 1<<19)
	owner, _, _ := procGetForegroundWindow.Call()
	var initialDir *uint16
	if info, err := os.Stat(initial); err == nil && info.IsDir() {
		initialDir = utf16Ptr(initial)
	}

	dialog := openFileNameW{
		lStructSize:     uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:       owner,
		lpstrFile:       &buffer[0],
		nMaxFile:        uint32(len(buffer)),
		lpstrInitialDir: initialDir,
		lpstrTitle:      utf16Ptr(title),
		flags:           ofnAllowMultiSelect | ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir | ofnHideReadOnly,
	}
	result, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&dialog)))
	if result == 0 {
		if code, _, _ := procCommDlgExtendedError.Call(); code != 0 {
			return nil, fmt.Errorf("open file dialog failed (error 0x%x)", code)
		}
		return nil, ErrPickerCancelled
	}
	paths := parseOpenFileNames(buffer)
	if len(paths) == 0 {
		return nil, ErrPickerCancelled
	}
	return paths, nil
}

// parseOpenFileNames understands both shapes GetOpenFileNameW can return: one
// full path for a single selection, or a folder followed by the chosen names.
func parseOpenFileNames(buffer []uint16) []string {
	var parts []string
	start := 0
	for index, value := range buffer {
		if value != 0 {
			continue
		}
		if index == start {
			break // the second terminating NUL
		}
		parts = append(parts, syscall.UTF16ToString(buffer[start:index]))
		start = index + 1
	}
	if len(parts) == 0 {
		return nil
	}
	if len(parts) == 1 {
		return []string{filepath.Clean(parts[0])}
	}
	paths := make([]string, 0, len(parts)-1)
	for _, name := range parts[1:] {
		paths = append(paths, filepath.Join(parts[0], name))
	}
	return paths
}

// openFileNameW mirrors OPENFILENAMEW from commdlg.h. Go's field alignment
// follows the C compiler's for the pointer-sized fields, so lStructSize is the
// size Windows expects on both 32- and 64-bit builds.
type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

var (
	comdlg32                 = syscall.NewLazyDLL("comdlg32.dll")
	procGetOpenFileNameW     = comdlg32.NewProc("GetOpenFileNameW")
	procCommDlgExtendedError = comdlg32.NewProc("CommDlgExtendedError")
	procGetForegroundWindow  = user32.NewProc("GetForegroundWindow")
)
