package winapi

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	MB_YESNO       = 0x00000004
	MB_ICONWARNING = 0x00000030
	IDYES          = 6
)

// ConfirmUninstall shows a Yes/No confirmation dialog. Returns true if user chose Yes.
func ConfirmUninstall() bool {
	titleW, _ := syscall.UTF16PtrFromString("Uninstall Knitto Print Service")
	msgW, _ := syscall.UTF16PtrFromString("Hapus Knitto Print Service dari komputer ini?\n\n• Auto-start dimatikan\n• Shortcut dihapus\n• Folder instalasi dihapus\n\nService akan berhenti sekarang.")
	ret, _, _ := ProcMessageBoxW.Call(0, uintptr(unsafe.Pointer(msgW)), uintptr(unsafe.Pointer(titleW)), uintptr(MB_YESNO|MB_ICONWARNING))
	return int32(ret) == IDYES
}

// RemoveShortcuts deletes Desktop, Startup, and Start Menu shortcuts.
func RemoveShortcuts() {
	if userProfile := os.Getenv("USERPROFILE"); userProfile != "" {
		_ = os.Remove(filepath.Join(userProfile, "Desktop", "Knitto Print Service.lnk"))
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		_ = os.Remove(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "Knitto Print Service.lnk"))
		_ = os.Remove(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Knitto Print Service.lnk"))
	}
}

// UninstallService removes auto-start registry, shortcuts, and the install folder.
// If currently running from the install folder, folder deletion is scheduled
// via cmd after exit (a running exe cannot delete itself).
func UninstallService() error {
	_ = SetAutoStart(false)
	RemoveShortcuts()

	targetDir := GetPermanentAppDir()
	exe, err := os.Executable()
	runningFromTarget := err == nil && strings.HasPrefix(strings.ToLower(filepath.Clean(exe)), strings.ToLower(filepath.Clean(targetDir)))

	if runningFromTarget {
		cmd := exec.Command("cmd", "/C", "timeout /t 2 /nobreak >nul & rmdir /s /q \""+targetDir+"\"")
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("gagal menjadwalkan penghapusan folder: %w", err)
		}
		return nil
	}
	if err := os.RemoveAll(targetDir); err != nil {
		return fmt.Errorf("gagal menghapus folder '%s': %w", targetDir, err)
	}
	return nil
}
