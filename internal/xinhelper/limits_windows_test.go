//go:build windows

package xinhelper

import (
	"testing"
	"unsafe"
)

// 结构尺寸必须与 Windows SDK x64 的 winnt.h 一致，
// 否则 SetInformationJobObject 会失败或读到错位字段。
func TestJobObjectStructLayout(t *testing.T) {
	cases := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"JOBOBJECT_BASIC_LIMIT_INFORMATION", unsafe.Sizeof(jobobjectBasicLimitInformation{}), 64},
		{"IO_COUNTERS", unsafe.Sizeof(ioCounters{}), 48},
		{"JOBOBJECT_EXTENDED_LIMIT_INFORMATION", unsafe.Sizeof(jobobjectExtendedLimitInformation{}), 144},
		{"JOBOBJECT_CPU_RATE_CONTROL_INFORMATION", unsafe.Sizeof(jobobjectCpuRateControlInformation{}), 8},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s size = %d, want %d", c.name, c.got, c.want)
		}
	}
}
