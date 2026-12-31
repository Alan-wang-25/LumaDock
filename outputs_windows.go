// 枚举可用的播放端点，按稳定的设备 ID 切换默认输出，并回读 Windows 的实际选择。
package main

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	friendlyNameKey = propertyKey{guid("{A45C254E-DF1C-4EFD-8020-67D146A850E0}"), 14}
	clearVariant    = windows.NewLazySystemDLL("ole32.dll").NewProc("PropVariantClear")
	policyClass     = win.CLSID(guid("{870AF99C-171D-4F9E-AF0D-E63DF40C2BC9}"))
	policyID        = win.IID(guid("{F8679F50-850A-41CF-9C72-430F290290C8}"))
)

const (
	consoleRole        = 0
	mediaRole          = 1
	outputSettingsHint = "请在声音设置中切换"
)

func defaultOutput(enum *shellObject, role uintptr) *shellObject {
	var dev *shellObject
	// IMMDeviceEnumerator.GetDefaultAudioEndpoint(eRender, role)
	hr, _, _ := syscall.SyscallN(enum.methods[4], uintptr(unsafe.Pointer(enum)), 0, role, uintptr(unsafe.Pointer(&dev)))
	if int32(hr) < 0 {
		return nil
	}
	return dev
}

func outputID(dev *shellObject) string {
	var id *uint16
	hr, _, _ := syscall.SyscallN(dev.methods[5], uintptr(unsafe.Pointer(dev)), uintptr(unsafe.Pointer(&id)))
	if int32(hr) < 0 || id == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(id))
	return windows.UTF16PtrToString(id)
}

func outputName(dev *shellObject) string {
	var store *shellObject
	// IMMDevice.OpenPropertyStore(STGM_READ)
	hr, _, _ := syscall.SyscallN(dev.methods[4], uintptr(unsafe.Pointer(dev)), 0, uintptr(unsafe.Pointer(&store)))
	if int32(hr) < 0 || store == nil {
		return ""
	}
	defer store.release()
	// PROPVARIANT 的联合体从偏移 8 开始。只读取 VT_LPWSTR，并释放所有成功返回的类型。
	var value struct {
		tag      win.VARTYPE
		reserved [3]uint16
		text     *uint16
		extra    uintptr
	}
	hr, _, _ = syscall.SyscallN(store.methods[5], uintptr(unsafe.Pointer(store)),
		uintptr(unsafe.Pointer(&friendlyNameKey)), uintptr(unsafe.Pointer(&value)))
	if int32(hr) < 0 {
		return ""
	}
	defer clearVariant.Call(uintptr(unsafe.Pointer(&value)))
	if value.tag != win.VT_LPWSTR || value.text == nil {
		return ""
	}
	return strings.Join(strings.Fields(windows.UTF16PtrToString(value.text)), " ")
}

func activeOutputs(enum *shellObject) ([]playbackDevice, bool) {
	var list *shellObject
	// IMMDeviceEnumerator.EnumAudioEndpoints(eRender, DEVICE_STATE_ACTIVE)
	hr, _, _ := syscall.SyscallN(enum.methods[3], uintptr(unsafe.Pointer(enum)), 0, 1, uintptr(unsafe.Pointer(&list)))
	if int32(hr) < 0 || list == nil {
		return nil, false
	}
	defer list.release()
	var count uint32
	hr, _, _ = syscall.SyscallN(list.methods[3], uintptr(unsafe.Pointer(list)), uintptr(unsafe.Pointer(&count)))
	if int32(hr) < 0 || count > 1024 {
		return nil, false
	}
	devices := make([]playbackDevice, 0, count)
	for i := uint32(0); i < count; i++ {
		var dev *shellObject
		hr, _, _ = syscall.SyscallN(list.methods[4], uintptr(unsafe.Pointer(list)), uintptr(i), uintptr(unsafe.Pointer(&dev)))
		if int32(hr) < 0 || dev == nil {
			continue
		}
		id, name := outputID(dev), outputName(dev)
		dev.release()
		if id == "" {
			continue
		}
		if name == "" {
			name = fmt.Sprintf("播放设备 %d", i+1)
		}
		devices = append(devices, playbackDevice{ID: id, Name: name})
	}
	labelOutputs(devices)
	return devices, count == 0 || len(devices) > 0
}

// IPolicyConfig 是系统内部接口。接口缺失或操作受限时保留系统声音设置入口。
type audioPolicy struct{ methods *[15]uintptr }

func currentOutputID(enum *shellObject, role uintptr) string {
	dev := defaultOutput(enum, role)
	if dev == nil {
		return ""
	}
	defer dev.release()
	return outputID(dev)
}

func setDefaultOutput(enum *shellObject, id string) string {
	var ptr unsafe.Pointer
	if int32(win.CoCreateInstance(&policyClass, nil, win.CLSCTX_INPROC_SERVER, &policyID, &ptr)) < 0 || ptr == nil {
		return outputSettingsHint
	}
	policy := (*audioPolicy)(ptr)
	defer syscall.SyscallN(policy.methods[2], uintptr(ptr))
	// 仅写入普通播放与多媒体角色，不操作通信角色或录制设备。
	for _, role := range []uintptr{mediaRole, consoleRole} {
		if currentOutputID(enum, role) == id {
			continue
		}
		hr, _, _ := syscall.SyscallN(policy.methods[13], uintptr(ptr), uintptr(unsafe.Pointer(wide(id))), role)
		if int32(hr) < 0 {
			return outputSettingsHint
		}
	}
	for i := 0; i < 10; i++ {
		if i > 0 {
			time.Sleep(100 * time.Millisecond)
		}
		if currentOutputID(enum, mediaRole) == id && currentOutputID(enum, consoleRole) == id {
			return ""
		}
	}
	return "切换未确认，请查看声音设置"
}
