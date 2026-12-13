//go:build windows

package trash

import (
	"fmt"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32                 = windows.NewLazySystemDLL("shell32.dll")
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	procSHFileOperationW    = shell32.NewProc("SHFileOperationW")
	procSHQueryRecycleBinW  = shell32.NewProc("SHQueryRecycleBinW")
	procGetDiskFreeSpaceExW = kernel32.NewProc("GetDiskFreeSpaceExW")
)

const (
	foDelete          = 0x0003
	fofSilent         = 0x0004
	fofNoConfirmation = 0x0010
	fofAllowUndo      = 0x0040
	fofNoErrorUI      = 0x0400

	// Windows sizes the recycle bin per volume, by default 5-10% of the
	// drive. A payload above that limit cannot be recycled: with
	// FOF_ALLOWUNDO and no confirmation UI, Windows deletes it for good
	// without telling anyone. The batch is refused before that can happen.
	trashQuotaRatio = 0.10
)

// shFileOp mirrors SHFILEOPSTRUCTW. Only used on 64-bit Windows, where the
// natural Go layout matches the C struct (56 bytes).
type shFileOp struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// shQueryRBInfo mirrors SHQUERYRBINFO.
type shQueryRBInfo struct {
	cbSize      uint32
	i64Size     int64
	i64NumItems int64
}

// move sends one path to the recycle bin through the shell.
func move(path string) error {
	from, err := windows.UTF16FromString(path)
	if err != nil {
		return err
	}
	// pFrom must be a double-null-terminated list. UTF16FromString already
	// ends with one null, so a single extra null closes the list.
	from = append(from, 0)

	op := shFileOp{
		wFunc:  foDelete,
		pFrom:  &from[0],
		fFlags: fofSilent | fofNoConfirmation | fofAllowUndo | fofNoErrorUI,
	}
	ret, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	runtime.KeepAlive(from)

	if ret != 0 {
		return fmt.Errorf("trash: SHFileOperation failed with 0x%X", ret)
	}
	if op.fAnyOperationsAborted != 0 {
		return fmt.Errorf("trash: the shell aborted the operation")
	}
	return nil
}

// ensureCapacity refuses a batch that the recycle bin cannot hold.
func ensureCapacity(paths []string) error {
	perVolume := make(map[string]int64, 2)
	for _, p := range paths {
		vol := volumeRoot(p)
		if vol == "" {
			continue
		}
		perVolume[vol] += PathSize(p)
	}
	for vol, size := range perVolume {
		if size == 0 {
			continue
		}
		used, err := trashUsage(vol)
		if err != nil {
			continue // 查不到配额时不阻断，交给 SHFileOperation 报错
		}
		capacity, err := volumeCapacity(vol)
		if err != nil || capacity == 0 {
			continue
		}
		quota := int64(float64(capacity) * trashQuotaRatio)
		if used+size > quota {
			return fmt.Errorf("%w: %s needs %s, the trash already holds %s of about %s",
				ErrTrashFull, vol, humanSize(size), humanSize(used), humanSize(quota))
		}
	}
	return nil
}

// trashUsage reports how much one volume's recycle bin currently holds.
func trashUsage(root string) (int64, error) {
	info := shQueryRBInfo{cbSize: uint32(unsafe.Sizeof(shQueryRBInfo{}))}
	var rootPtr *uint16
	if root != "" {
		u, err := windows.UTF16PtrFromString(root)
		if err != nil {
			return 0, err
		}
		rootPtr = u
	}
	ret, _, _ := procSHQueryRecycleBinW.Call(
		uintptr(unsafe.Pointer(rootPtr)),
		uintptr(unsafe.Pointer(&info)),
	)
	runtime.KeepAlive(rootPtr)
	if ret != 0 {
		return 0, fmt.Errorf("trash: SHQueryRecycleBin failed with 0x%X", ret)
	}
	return info.i64Size, nil
}

// volumeCapacity reports the total size of the volume hosting root.
func volumeCapacity(root string) (int64, error) {
	u, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return 0, err
	}
	var freeForCaller, total, totalFree uint64
	ret, _, callErr := procGetDiskFreeSpaceExW.Call(
		uintptr(unsafe.Pointer(u)),
		uintptr(unsafe.Pointer(&freeForCaller)),
		uintptr(unsafe.Pointer(&total)),
		uintptr(unsafe.Pointer(&totalFree)),
	)
	runtime.KeepAlive(u)
	if ret == 0 {
		return 0, callErr
	}
	return int64(total), nil
}

// volumeRoot returns "C:\" for a path on C:.
func volumeRoot(p string) string {
	vol := filepath.VolumeName(p)
	if vol == "" {
		return ""
	}
	return vol + `\`
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
