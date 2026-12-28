//go:build windows

package xinhelper

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// ApplyResourceLimits 给 xin-helper 进程加一道资源硬上限作为兜底：
//
//   - 进程优先级降到空闲（IDLE_PRIORITY_CLASS），系统其它程序永远优先；
//   - Windows Job Object CPU 硬上限 10%（每秒最多 100ms CPU 时间）；
//   - Job Object 内存上限 384 MiB，防泄漏拖垮整机。
//
// 这些是纵深防御：主路径做到零全局钩子、零模拟 Ctrl+C、零自动剪贴板写入；
// 仅用户主动点「快速插入」时才整段粘贴，并在完整备份后原样还原剪贴板。
// 即便未来某处出现异常循环或泄漏，也不会拖慢系统或吃光内存。
// Job 分配失败（例如已被外层 Job 限制）时静默降级，不影响启动。
func ApplyResourceLimits() {
	const (
		idlePriorityClass                 = 0x00000040
		jobObjectExtendedLimitInformation = 9
		jobObjectCpuRateControlInfo       = 15
		jobLimitProcessMemory             = 0x00000100
		jobLimitJobMemory                 = 0x00000200
		cpuRateControlEnable              = 0x00000001
		cpuRateControlHardCap             = 0x00000004
		cpuRateTenPercent                 = 1000 // 百分比 × 100
		memoryLimitBytes                  = 384 << 20
	)

	user32 := windows.NewLazySystemDLL("kernel32.dll")
	procSetPriorityClass := user32.NewProc("SetPriorityClass")
	procGetCurrentProcess := user32.NewProc("GetCurrentProcess")
	procCreateJobObjectW := user32.NewProc("CreateJobObjectW")
	procAssignProcessToJobObject := user32.NewProc("AssignProcessToJobObject")
	procSetInformationJobObject := user32.NewProc("SetInformationJobObject")
	procCloseHandle := user32.NewProc("CloseHandle")

	self, _, _ := procGetCurrentProcess.Call()
	prioResult, _, _ := procSetPriorityClass.Call(self, idlePriorityClass)
	prioOK := prioResult != 0

	job, _, _ := procCreateJobObjectW.Call(0, 0)
	if job == 0 {
		Debugf("resource limits: priority=%v job=unavailable", prioOK)
		return
	}
	defer procCloseHandle.Call(job)

	assignResult, _, _ := procAssignProcessToJobObject.Call(job, self)
	assigned := assignResult != 0
	memOK, cpuOK := false, false
	if assigned {
		ext := jobobjectExtendedLimitInformation{
			BasicLimitInformation: jobobjectBasicLimitInformation{
				LimitFlags:            jobLimitProcessMemory | jobLimitJobMemory,
				MaximumWorkingSetSize: 0, // 不额外限制工作集
			},
			ProcessMemoryLimit: memoryLimitBytes,
			JobMemoryLimit:     memoryLimitBytes,
		}
		memResult, _, _ := procSetInformationJobObject.Call(
			job, jobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&ext)), unsafe.Sizeof(ext),
		)
		memOK = memResult != 0

		cpu := jobobjectCpuRateControlInformation{
			ControlFlags: cpuRateControlEnable | cpuRateControlHardCap,
			CpuRate:      cpuRateTenPercent,
		}
		cpuResult, _, _ := procSetInformationJobObject.Call(
			job, jobObjectCpuRateControlInfo,
			uintptr(unsafe.Pointer(&cpu)), unsafe.Sizeof(cpu),
		)
		cpuOK = cpuResult != 0
	}
	Debugf("resource limits: idle-priority=%v job=%v cpu10%%=%v mem384MiB=%v", prioOK, assigned, cpuOK, memOK)
}

// 以下结构与 Windows SDK winnt.h 的 x64 布局一致。
type jobobjectBasicLimitInformation struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	_                       uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	_                       uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobobjectExtendedLimitInformation struct {
	BasicLimitInformation jobobjectBasicLimitInformation
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

type jobobjectCpuRateControlInformation struct {
	ControlFlags uint32
	CpuRate      uint32
}
