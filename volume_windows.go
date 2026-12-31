// 通过 Windows Core Audio 同步播放设备、主音量和静音，所有 COM 调用在后台完成。
package main

import (
	"math"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
)

var (
	deviceEnumeratorClass = win.CLSID(guid("{BCDE0395-E52F-467C-8E3D-C4579291692E}"))
	deviceEnumeratorID    = win.IID(guid("{A95664D2-9614-4F35-A746-DE8DB63617E6}"))
	volumeID              = guid("{5CDF2C82-841E-4546-9722-0CF74078229A}")
)

type audioEndpoint struct{ methods *[21]uintptr }

func (e *audioEndpoint) setVolume(percent int) bool {
	percent = max(0, min(100, percent))
	self := uintptr(unsafe.Pointer(e))
	if runtime.GOARCH == "amd64" {
		// x64 的 SyscallN 同时填充 XMM1，可按值传入单精度标量。
		value := math.Float32bits(float32(percent) / 100)
		hr, _, _ := syscall.SyscallN(e.methods[7], self, uintptr(value), 0)
		return int32(hr) >= 0
	}
	// ARM64 的 SyscallN 不填充浮点寄存器。使用设备原生音量步进接口。
	var index, total uint32
	hr, _, _ := syscall.SyscallN(e.methods[16], self, uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&total)))
	if int32(hr) < 0 || total < 2 || total > 1024 || index >= total {
		return false
	}
	delta := int((uint32(percent)*(total-1)+50)/100) - int(index)
	method := 17
	if delta < 0 {
		method = 18
		delta = -delta
	}
	for range delta {
		if hr, _, _ := syscall.SyscallN(e.methods[method], self, 0); int32(hr) != 0 {
			return int32(hr) > 0
		}
	}
	return true
}

type volumeAction struct {
	set, toggle bool
	level       int
	output      string
}

type audioResult struct {
	sound   soundInfo
	devices []playbackDevice
	listed  bool
	message string
}

func systemSound(change volumeAction, details, list bool) audioResult {
	result := audioResult{sound: soundInfo{Volume: -1}}
	if change.output != "" {
		result.message = outputSettingsHint
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if int32(win.CoInitializeEx(nil, win.COINIT_MULTITHREADED)) < 0 {
		return result
	}
	defer win.CoUninitialize()
	var ptr unsafe.Pointer
	if int32(win.CoCreateInstance(&deviceEnumeratorClass, nil, win.CLSCTX_INPROC_SERVER, &deviceEnumeratorID, &ptr)) < 0 || ptr == nil {
		return result
	}
	enum := (*shellObject)(ptr)
	defer enum.release()
	if list || change.output != "" {
		// 重新枚举，确保点击后拔出的设备不会变成列表同位置的另一个设备。
		result.devices, result.listed = activeOutputs(enum)
		if change.output != "" && result.listed {
			if outputIndex(result.devices, change.output) >= 0 {
				result.message = setDefaultOutput(enum, change.output)
			} else {
				result.message = "设备已断开，请重新选择"
			}
		}
	}
	dev := defaultOutput(enum, mediaRole)
	if dev == nil {
		return result
	}
	defer dev.release()
	result.sound = endpointVolume(dev, change)
	if details || list || change.output != "" {
		result.sound.OutputID = outputID(dev)
		if i := outputIndex(result.devices, result.sound.OutputID); i >= 0 {
			result.sound.OutputName = result.devices[i].Name
		} else {
			result.sound.OutputName = outputName(dev)
		}
	}
	return result
}

func endpointVolume(dev *shellObject, change volumeAction) soundInfo {
	none := soundInfo{Volume: -1}
	var e *audioEndpoint
	hr, _, _ := syscall.SyscallN(dev.methods[3], uintptr(unsafe.Pointer(dev)), uintptr(unsafe.Pointer(&volumeID)), 23, 0, uintptr(unsafe.Pointer(&e)))
	if int32(hr) < 0 || e == nil {
		return none
	}
	self := uintptr(unsafe.Pointer(e))
	defer syscall.SyscallN(e.methods[2], self)
	var muted uint32
	getMute := func() bool {
		ret, _, _ := syscall.SyscallN(e.methods[15], self, uintptr(unsafe.Pointer(&muted)))
		return int32(ret) >= 0
	}
	if !getMute() {
		return none
	}
	if change.set && !e.setVolume(change.level) {
		return none
	}
	if change.toggle || change.set && muted != 0 && change.level > 0 {
		if hr, _, _ = syscall.SyscallN(e.methods[14], self, uintptr(muted^1), 0); int32(hr) < 0 || !getMute() {
			return none
		}
	}
	var level float32
	hr, _, _ = syscall.SyscallN(e.methods[9], self, uintptr(unsafe.Pointer(&level)))
	if int32(hr) < 0 || !(level >= 0 && level <= 1) {
		return none
	}
	return soundInfo{Volume: int(level*100 + .5), Muted: muted != 0}
}
