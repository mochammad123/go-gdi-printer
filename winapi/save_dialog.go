package winapi

import (
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	modComdlg32             = syscall.NewLazyDLL("comdlg32.dll")
	modOle32                = syscall.NewLazyDLL("ole32.dll")
	procGetSaveFileNameW    = modComdlg32.NewProc("GetSaveFileNameW")
	procGetForegroundWindow = ModUser32.NewProc("GetForegroundWindow")
	procCoInitializeEx      = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize      = modOle32.NewProc("CoUninitialize")
)

type openFileNameW struct {
	LStructSize       uint32
	_                 uint32
	HwndOwner         uintptr
	HInstance         uintptr
	LpstrFilter       *uint16
	LpstrCustomFilter *uint16
	NMaxCustFilter    uint32
	NFilterIndex      uint32
	LpstrFile         *uint16
	NMaxFile          uint32
	_                 uint32
	LpstrFileTitle    *uint16
	NMaxFileTitle     uint32
	_                 uint32
	LpstrInitialDir   *uint16
	LpstrTitle        *uint16
	Flags             uint32
	NFileOffset       uint16
	NFileExtension    uint16
	LpstrDefExt       *uint16
	LCustData         uintptr
	LpfnHook          uintptr
	LpTemplateName    *uint16
	PvReserved        uintptr
	DwReserved        uint32
	FlagsEx           uint32
}

const (
	ofnOverwritePrompt = 0x00000002
	ofnNoChangeDir     = 0x00000008
	ofnPathMustExist   = 0x00000800
	ofnExplorer        = 0x00080000
)

var saveDialogMu sync.Mutex

// ChoosePDFSavePath shows the native Save As dialog and returns the selected .pdf path.
// ok is false when the user cancels the dialog.
func ChoosePDFSavePath(defaultPath string) (string, bool) {
	saveDialogMu.Lock()
	defer saveDialogMu.Unlock()

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if r, _, _ := procCoInitializeEx.Call(0, 2); int32(r) >= 0 {
		defer procCoUninitialize.Call()
	}

	titleW, _ := syscall.UTF16PtrFromString("Simpan PDF")
	defExtW, _ := syscall.UTF16PtrFromString("pdf")
	dirW, _ := syscall.UTF16PtrFromString(filepath.Dir(defaultPath))

	fileUTF16, _ := syscall.UTF16FromString(defaultPath)
	fileBuf := make([]uint16, 1024)
	if len(fileUTF16) > len(fileBuf) {
		fileUTF16 = fileUTF16[:len(fileBuf)]
		fileUTF16[len(fileUTF16)-1] = 0
	}
	copy(fileBuf, fileUTF16)

	filter := pdfFilter()

	var ofn openFileNameW
	ofn.LStructSize = uint32(unsafe.Sizeof(ofn))
	if hwnd, _, _ := procGetForegroundWindow.Call(); hwnd != 0 {
		ofn.HwndOwner = hwnd
	}
	ofn.LpstrFilter = &filter[0]
	ofn.LpstrFile = &fileBuf[0]
	ofn.NMaxFile = uint32(len(fileBuf))
	ofn.LpstrInitialDir = dirW
	ofn.LpstrTitle = titleW
	ofn.LpstrDefExt = defExtW
	ofn.NFilterIndex = 1
	ofn.Flags = ofnOverwritePrompt | ofnNoChangeDir | ofnPathMustExist | ofnExplorer

	r, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", false
	}

	selected := strings.TrimSpace(syscall.UTF16ToString(fileBuf))
	if selected == "" {
		return "", false
	}
	if strings.TrimSpace(filepath.Ext(selected)) == "" {
		selected += ".pdf"
	}
	return selected, true
}

func pdfFilter() []uint16 {
	var out []uint16
	for _, part := range []string{"PDF (*.pdf)", "*.pdf", "Semua File (*.*)", "*.*", ""} {
		u, _ := syscall.UTF16FromString(part)
		out = append(out, u...)
	}
	out = append(out, 0)
	return out
}
