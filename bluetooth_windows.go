// 通过 Windows.Devices.Radios 读取和切换 Wi-Fi、蓝牙，协调飞行模式。仅在点击开关后请求权限，不扫描或保存附近设备。
package main

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	comBase         = windows.NewLazySystemDLL("combase.dll")
	roInit          = comBase.NewProc("RoInitialize")
	roUninit        = comBase.NewProc("RoUninitialize")
	roFactory       = comBase.NewProc("RoGetActivationFactory")
	makeHString     = comBase.NewProc("WindowsCreateString")
	freeHString     = comBase.NewProc("WindowsDeleteString")
	iidRadioStatics = guid("{5FB6A12E-67CB-46AE-AAE9-65919F86EFF4}")
	iidAsyncInfo    = guid("{00000036-0000-0000-C000-000000000046}")
)

const (
	radioKindWiFi      = 1
	radioKindBluetooth = 3
	radioAccessAllowed = 1
	radioReadTimeout   = 4 * time.Second
	radioSettingsHint  = "请在系统设置中切换"
)

// WinRT 接口的前六项来自 IInspectable。所有接口和异步操作均在创建它的线程上释放。
type radioObject struct{ methods *[12]uintptr }

func (o *radioObject) release() {
	if o != nil {
		syscall.SyscallN(o.methods[2], uintptr(unsafe.Pointer(o)))
	}
}

func (o *radioObject) get(slot int, result unsafe.Pointer) bool {
	hr, _, _ := syscall.SyscallN(o.methods[slot], uintptr(unsafe.Pointer(o)), uintptr(result))
	return int32(hr) >= 0
}

func (o *radioObject) at(slot int, value uint32) *radioObject {
	var out *radioObject
	hr, _, _ := syscall.SyscallN(o.methods[slot], uintptr(unsafe.Pointer(o)), uintptr(value), uintptr(unsafe.Pointer(&out)))
	if int32(hr) < 0 {
		return nil
	}
	return out
}

// 在当前线程上启动 IRadioStatics.GetRadiosAsync 或 RequestAccessAsync。
func startRadioQuery(apartment uintptr, method int) *radioObject {
	for _, p := range []*windows.LazyProc{roInit, roUninit, roFactory, makeHString, freeHString} {
		if p.Find() != nil {
			return nil
		}
	}
	hr, _, _ := roInit.Call(apartment)
	if int32(hr) < 0 {
		return nil
	}
	var operation *radioObject
	defer func() {
		if operation == nil {
			roUninit.Call()
		}
	}()
	const class = "Windows.Devices.Radios.Radio"
	var name uintptr
	hr, _, _ = makeHString.Call(uintptr(unsafe.Pointer(wide(class))), uintptr(len(class)), uintptr(unsafe.Pointer(&name)))
	if int32(hr) < 0 {
		return nil
	}
	defer freeHString.Call(name)
	var factory *radioObject
	hr, _, _ = roFactory.Call(name, uintptr(unsafe.Pointer(&iidRadioStatics)), uintptr(unsafe.Pointer(&factory)))
	if int32(hr) < 0 || factory == nil {
		return nil
	}
	defer factory.release()
	if !factory.get(method, unsafe.Pointer(&operation)) {
		operation = nil
	}
	return operation
}

type radioOperation struct {
	op, info *radioObject
	deadline time.Time
}

func newRadioOperation(op *radioObject, timeout time.Duration) radioOperation {
	var info *radioObject
	if op != nil {
		hr, _, _ := syscall.SyscallN(op.methods[0], uintptr(unsafe.Pointer(op)), uintptr(unsafe.Pointer(&iidAsyncInfo)), uintptr(unsafe.Pointer(&info)))
		if int32(hr) < 0 {
			info = nil
		}
	}
	return radioOperation{op, info, time.Now().Add(timeout)}
}

func (a *radioOperation) release() {
	a.info.release()
	a.op.release()
	*a = radioOperation{}
}

// IAsyncInfo.Status 为 Completed 时才能调用 IAsyncOperation.GetResults。
func (a *radioOperation) poll(result unsafe.Pointer) (done, success bool) {
	var status uint32
	if a.info == nil || !a.info.get(7, unsafe.Pointer(&status)) {
		return true, false
	}
	if status == 0 {
		if time.Now().Before(a.deadline) {
			return false, false
		}
		syscall.SyscallN(a.info.methods[9], uintptr(unsafe.Pointer(a.info))) // Cancel
		return true, false
	}
	return true, status == 1 && a.op.get(8, result)
}

func awaitRadio(op *radioObject, result unsafe.Pointer) bool {
	a := newRadioOperation(op, radioReadTimeout)
	defer a.release()
	for {
		if done, ok := a.poll(result); done {
			return ok
		}
		time.Sleep(40 * time.Millisecond)
	}
}

func (o *radioObject) state() radioState {
	var state radioState
	if !o.get(9, unsafe.Pointer(&state)) || state > radioDisabled {
		return radioUnknown
	}
	return state
}

// 一次枚举同时读取两种无线电。同类设备不唯一时不写入，防止关闭错误的网卡。
func systemAdapters(change radioChange) radioStates {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	op := startRadioQuery(1, 6) // RO_INIT_MULTITHREADED
	if op == nil {
		return radioStates{}
	}
	defer roUninit.Call()
	var list *radioObject
	if !awaitRadio(op, unsafe.Pointer(&list)) || list == nil {
		return radioStates{}
	}
	defer list.release()
	var count uint32
	if !list.get(7, unsafe.Pointer(&count)) || count > 128 {
		return radioStates{}
	}
	var radios [radioCount]*radioObject
	var values radioStates
	for i := uint32(0); i < count; i++ {
		device := list.at(6, i)
		if device == nil {
			return radioStates{}
		}
		defer device.release()
		var raw uint32
		if !device.get(11, unsafe.Pointer(&raw)) {
			return radioStates{}
		}
		var kind radioKind
		switch raw {
		case radioKindWiFi:
			kind = wifiRadio
		case radioKindBluetooth:
			kind = bluetoothRadio
		default:
			continue
		}
		if radios[kind] != nil {
			values[kind].Message = "多个适配器，请进入设置"
		}
		radios[kind] = device
	}
	for _, k := range []radioKind{wifiRadio, bluetoothRadio} {
		if radios[k] == nil {
			values[k].State = radioAbsent
		} else if values[k].Message == "" {
			values[k].State = radios[k].state()
		}
	}
	k, target := change.kind, change.target
	if (target != radioOn && target != radioOff) || !values[k].canChange() || values[k].State == target {
		return values
	}
	device := radios[k]
	var access uint32
	if !awaitRadio(device.at(6, uint32(target)), unsafe.Pointer(&access)) || access != radioAccessAllowed {
		values[k] = radioInfo{State: device.state(), Message: radioSettingsHint}
		return values
	}
	values[k] = confirmRadio(device.state, target)
	return values
}

// 启用飞行模式时 Windows 可能保留蓝牙或 Wi-Fi 的开关选择，切换后重新枚举。
func systemRadios(change radioChange) radioStates {
	if change.kind == flightMode && change.target != radioUnknown {
		flight := systemFlight(change.target)
		values := systemAdapters(radioChange{})
		values[flightMode] = flight
		return values
	}
	values := systemAdapters(change)
	values[flightMode] = systemFlight(radioUnknown)
	return values
}

// 权限请求由窗口线程发起并通过定时器检查。普通轮询及驱动调用都放在后台。
type radioController struct {
	permission radioOperation
	access     uint32
	reading    bool
	sequence   uint64
	pending    radioChange
	next       time.Time
}

func (c *radioController) endPermission() {
	if c.permission.op != nil {
		c.permission.release()
		roUninit.Call()
	}
}

func (d *desktop) toggleRadio(kind radioKind) {
	if d.closing() {
		return
	}
	c := &d.top.radio
	change := d.top.data.Radios.begin(kind)
	if change.target == radioUnknown {
		return
	}
	c.sequence++
	d.repaintStatusPop()
	if kind == flightMode || c.access == radioAccessAllowed {
		d.queryRadios(change)
		return
	}
	// 有些 Windows 版本会显示授权窗口，不能在消息线程同步等待。
	c.pending = change
	op := startRadioQuery(0, 9) // RO_INIT_SINGLETHREADED
	c.permission = newRadioOperation(op, time.Minute)
	if op == nil || win.SetTimer(d.hwnd, radioTimer, 100, 0) == 0 {
		c.endPermission()
		d.radioDenied(radioSettingsHint)
	}
}

func (d *desktop) checkRadioPermission() {
	c := &d.top.radio
	if c.permission.op == nil || d.closing() {
		win.KillTimer(d.hwnd, radioTimer)
		return
	}
	var access uint32
	done, ok := c.permission.poll(unsafe.Pointer(&access))
	if !done {
		return
	}
	win.KillTimer(d.hwnd, radioTimer)
	c.endPermission()
	if !ok || access != radioAccessAllowed {
		hint := radioSettingsHint
		if access == 2 {
			hint = "未授权，请查看系统设置"
		} else if access == 3 {
			hint = "系统限制了无线开关"
		}
		d.radioDenied(hint)
		return
	}
	c.access = access
	d.queryRadios(c.pending)
}

func (d *desktop) radioDenied(hint string) {
	b := &d.top
	k := b.radio.pending.kind
	b.data.Radios[k].Changing = false
	b.data.Radios[k].Message = hint
	d.repaintStatusPop()
	if b.popKind == "" {
		d.notify(radioLabels[k].name + "切换失败，" + hint)
	}
}

func (d *desktop) refreshRadios(now time.Time, force bool) {
	b := &d.top
	c := &b.radio
	if c.reading || b.data.Radios.busy() || !b.visible || d.closing() {
		return
	}
	if !now.Before(c.next) || force && (b.popKind == "bluetooth" || b.popKind == "controls") {
		d.queryRadios(radioChange{})
	}
}

func (d *desktop) queryRadios(change radioChange) {
	b := &d.top
	c := &b.radio
	read := change.target == radioUnknown
	if read {
		c.reading = true
	}
	seq := c.sequence
	go func() {
		values := systemRadios(change)
		d.post(func() {
			if read {
				c.reading = false
			}
			// 不让点击开关之前发出的旧读请求覆盖本次切换的结果。
			if seq != c.sequence {
				return
			}
			old := b.data.Radios
			for k, v := range values {
				if v.canChange() && old[k].State == v.State && (read || radioKind(k) != change.kind) {
					values[k].Message = old[k].Message
				}
			}
			delay := 6 * time.Second
			if b.popKind == "bluetooth" || b.popKind == "controls" {
				delay = 2 * time.Second
			}
			if !read {
				delay = 500 * time.Millisecond
				b.nextNet, b.nextSound = time.Time{}, time.Time{}
				v := &values[change.kind]
				if v.State != change.target {
					if v.Message == "" {
						v.Message = radioSettingsHint
					}
					c.access = 0
					if b.popKind == "" {
						d.notify(radioLabels[change.kind].name + "切换失败，" + v.Message)
					}
				}
			}
			c.next = time.Now().Add(delay)
			b.data.Radios = values
			if old != values && b.visible {
				d.repaintBar()
				d.repaintStatusPop()
			}
		})
	}()
}
