// 查询当前用户的电源、网络和键盘布局，只在打开控制中心时向 WLAN 服务请求连接详情。
package main

import (
	"fmt"
	"strings"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	readPower     = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemPowerStatus")
	listKeyboards = user32.NewProc("GetKeyboardLayoutList")
	imeName       = windows.NewLazySystemDLL("imm32.dll").NewProc("ImmGetDescriptionW")
	wlan          = windows.NewLazySystemDLL("wlanapi.dll")
	openWLAN      = wlan.NewProc("WlanOpenHandle")
	queryWLAN     = wlan.NewProc("WlanQueryInterface")
	freeWLAN      = wlan.NewProc("WlanFreeMemory")
	closeWLAN     = wlan.NewProc("WlanCloseHandle")
)

func systemPower() batteryInfo {
	var v struct {
		ac, flags, level, saver byte
		seconds, full           uint32
	}
	ok, _, _ := readPower.Call(uintptr(unsafe.Pointer(&v)))
	if ok == 0 || v.flags == 255 || v.flags&128 != 0 {
		return batteryInfo{}
	}
	p := batteryInfo{Present: true, Plugged: v.ac == 1, Charging: v.flags&8 != 0, Percent: int(v.level)}
	if v.seconds != 0xffffffff {
		p.Minutes = int(v.seconds / 60)
	}
	return p
}

// GetAdaptersAddresses 不需要扫描周围网络或联网探测。忽略没有网关的虚拟网卡。
func systemNetwork(details bool) networkInfo {
	size := uint32(15 * 1024)
	flags := uint32(windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST | windows.GAA_FLAG_SKIP_DNS_SERVER | windows.GAA_FLAG_INCLUDE_GATEWAYS)
	for tries := 0; tries < 3 && size > 0 && size <= 4<<20; tries++ {
		buf := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, first, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if err != nil {
			return networkInfo{}
		}
		state := networkInfo{Kind: "offline", Signal: -1}
		for a := first; a != nil; a = a.Next {
			if a.OperStatus != windows.IfOperStatusUp || a.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK || a.IfType == windows.IF_TYPE_TUNNEL {
				continue
			}
			if a.IfType == windows.IF_TYPE_IEEE80211 {
				state.Kind = "wifi"
				if details && a.AdapterName != nil {
					if id, err := windows.GUIDFromString(windows.BytePtrToString(a.AdapterName)); err == nil {
						state.Name, state.Signal = wifiDetails(&id)
					}
				}
				return state
			}
			if a.FirstGatewayAddress == nil {
				continue
			}
			if a.IfType == windows.IF_TYPE_ETHERNET_CSMACD {
				state.Kind = "wired"
			} else if state.Kind == "offline" {
				state.Kind = "other"
			}
		}
		return state
	}
	return networkInfo{}
}

type wifiConnection struct {
	State, Mode        uint32
	Profile            [256]uint16
	Length             uint32
	SSID               [32]byte
	BSSType            uint32
	BSSID              [6]byte
	PHY, Index, Signal uint32
}

func wifiDetails(id *windows.GUID) (string, int) {
	for _, p := range []*windows.LazyProc{openWLAN, queryWLAN, freeWLAN, closeWLAN} {
		if p.Find() != nil {
			return "", -1
		}
	}
	var client uintptr
	var version, size uint32
	ok, _, _ := openWLAN.Call(2, 0, uintptr(unsafe.Pointer(&version)), uintptr(unsafe.Pointer(&client)))
	if ok != 0 || client == 0 {
		return "", -1
	}
	defer closeWLAN.Call(client, 0)
	var info *wifiConnection
	const currentConnection = 7
	ok, _, _ = queryWLAN.Call(client, uintptr(unsafe.Pointer(id)), currentConnection, 0, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&info)), 0)
	if ok != 0 || info == nil {
		return "", -1
	}
	defer freeWLAN.Call(uintptr(unsafe.Pointer(info)))
	if uintptr(size) < unsafe.Sizeof(*info) || info.State != 1 || info.Length > 32 {
		return "", -1
	}
	name := strings.ToValidUTF8(string(info.SSID[:info.Length]), "�")
	name = strings.Join(strings.Fields(strings.ReplaceAll(name, "\x00", "")), " ")
	if name == "" {
		name = windows.UTF16ToString(info.Profile[:])
	}
	return name, min(int(info.Signal), 100)
}

// 优先切换前台应用中拥有输入焦点的控件，取不到焦点时退回到主窗口。
func keyboardFocus(hwnd win.HWND) win.HWND {
	thread := win.GetWindowThreadProcessId(hwnd, nil)
	var info windows.GUIThreadInfo
	info.Size = uint32(unsafe.Sizeof(info))
	if thread != 0 && windows.GetGUIThreadInfo(thread, &info) == nil && info.Focus != 0 {
		if focus := win.HWND(info.Focus); windowPID(focus) == windowPID(hwnd) {
			return focus
		}
	}
	return hwnd
}

func keyboardFor(hwnd win.HWND) windows.Handle {
	if hwnd == 0 {
		return 0
	}
	thread := win.GetWindowThreadProcessId(keyboardFocus(hwnd), nil)
	if thread == 0 {
		return 0
	}
	return windows.GetKeyboardLayout(thread)
}

func keyboardName(layout windows.Handle) (string, string) {
	if layout == 0 {
		return "—", "语言设置"
	}
	locale := win.LCID(layout & 0xffff)
	var buf [128]uint16
	localized := func(kind win.LCTYPE) string {
		if win.GetLocaleInfo(locale, kind, &buf[0], int32(len(buf))) <= 1 {
			return ""
		}
		return windows.UTF16ToString(buf[:])
	}
	code := strings.ToUpper(localized(win.LOCALE_SISO639LANGNAME))
	name := localized(0x2) // LOCALE_SLANGUAGE
	if imeName.Find() == nil {
		if n, _, _ := imeName.Call(uintptr(layout), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); n > 0 && n < uintptr(len(buf)) {
			name = windows.UTF16ToString(buf[:n])
		}
	}
	if name == "" {
		name = fmt.Sprintf("键盘 %04X", locale)
	}
	switch code {
	case "ZH":
		code = "中"
		if strings.Contains(name, "拼音") {
			code = "拼"
		}
	case "JA":
		code = "日"
	case "KO":
		code = "韩"
	case "":
		code = "键"
	}
	return code, name
}
