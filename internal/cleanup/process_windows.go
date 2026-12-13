//go:build windows

package cleanup

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const th32csSnapProcess = 0x00000002

// processEntry32 mirrors PROCESSENTRY32W.
type processEntry32 struct {
	dwSize              uint32
	cntUsage            uint32
	th32ProcessID       uint32
	th32DefaultHeapID   uintptr
	th32ModuleID        uint32
	cntThreads          uint32
	th32ParentProcessID uint32
	pcPriClassBase      int32
	dwFlags             uint32
	szExeFile           [windows.MAX_PATH]uint16
}

var (
	kernel32                     = windows.NewLazySystemDLL("kernel32.dll")
	procCreateToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32First           = kernel32.NewProc("Process32FirstW")
	procProcess32Next            = kernel32.NewProc("Process32NextW")
)

// processRunning reports the first matching process image name. Comparison
// ignores case and a trailing .exe, because rule tables should not have to
// care which form a platform uses.
func processRunning(names []string) (string, bool) {
	if len(names) == 0 {
		return "", false
	}
	want := make(map[string]bool, len(names))
	for _, n := range names {
		want[strings.ToLower(strings.TrimSuffix(n, ".exe"))] = true
	}

	snap, _, _ := procCreateToolhelp32Snapshot.Call(th32csSnapProcess, 0)
	if snap == 0 || windows.Handle(snap) == windows.InvalidHandle {
		return "", false
	}
	defer windows.CloseHandle(windows.Handle(snap))

	var entry processEntry32
	entry.dwSize = uint32(unsafe.Sizeof(entry))
	ret, _, _ := procProcess32First.Call(snap, uintptr(unsafe.Pointer(&entry)))
	for ret != 0 {
		exe := windows.UTF16ToString(entry.szExeFile[:])
		if want[strings.ToLower(strings.TrimSuffix(exe, ".exe"))] {
			return exe, true
		}
		ret, _, _ = procProcess32Next.Call(snap, uintptr(unsafe.Pointer(&entry)))
	}
	return "", false
}
