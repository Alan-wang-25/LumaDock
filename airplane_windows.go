// 通过 Windows 无线电管理服务读取和设置飞行模式，保留系统对各适配器的独立策略。
package main

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
)

var (
	radioManagerClass = win.CLSID(guid("{581333F6-28DB-41BE-BC7A-FF201F12F3F6}"))
	radioManagerID    = win.IID(guid("{DB3AFBFB-08E6-46C6-AA70-BF9A34C30AB7}"))
)

// IRadioManager 不是公开 SDK 接口。服务、接口或状态不可用时，仅提供 Windows 设置入口。
type radioManager struct{ methods *[9]uintptr }

func (m *radioManager) flight() radioState {
	enabled := ^uint32(0)
	var hardware, reason uint32
	hr, _, _ := syscall.SyscallN(m.methods[5], uintptr(unsafe.Pointer(m)), // GetSystemRadioState
		uintptr(unsafe.Pointer(&enabled)), uintptr(unsafe.Pointer(&hardware)), uintptr(unsafe.Pointer(&reason)))
	if int32(hr) != 0 {
		return radioUnknown
	}
	return flightState(enabled)
}

func systemFlight(target radioState) radioInfo {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if int32(win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)) < 0 {
		return radioInfo{}
	}
	defer win.CoUninitialize()
	var p unsafe.Pointer
	if int32(win.CoCreateInstance(&radioManagerClass, nil, win.CLSCTX_LOCAL_SERVER, &radioManagerID, &p)) < 0 || p == nil {
		return radioInfo{}
	}
	m := (*radioManager)(p)
	defer syscall.SyscallN(m.methods[2], uintptr(p))
	value := radioInfo{State: m.flight()}
	if !value.canChange() || target == value.State || (target != radioOn && target != radioOff) {
		return value
	}
	var enabled uintptr
	if target == radioOff {
		enabled = 1
	}
	hr, _, _ := syscall.SyscallN(m.methods[6], uintptr(p), enabled) // SetSystemRadioState
	if int32(hr) < 0 {
		value.Message = radioSettingsHint
		return value
	}
	return confirmRadio(m.flight, target)
}

// 授权成功不代表驱动已经完成切换。只有实际回读到目标值，界面才显示成功。
func confirmRadio(read func() radioState, target radioState) radioInfo {
	var value radioInfo
	for i := 0; i < 16; i++ {
		if i > 0 {
			time.Sleep(100 * time.Millisecond)
		}
		value.State = read()
		if value.State == target {
			return value
		}
	}
	value.Message = "切换未确认，请查看设置"
	return value
}
