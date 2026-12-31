// 定义控制中心的无线开关状态、提示和声音输出分页，供界面与 Windows 后台共用。
package main

import (
	"fmt"
	"slices"
)

type radioKind int

const (
	wifiRadio radioKind = iota
	bluetoothRadio
	flightMode
	radioCount
)

var radioLabels = [radioCount]struct{ name, action, settings string }{
	wifiRadio:      {"Wi-Fi", "wifi", "ms-settings:network-wifi"},
	bluetoothRadio: {"蓝牙", "bluetooth", "ms-settings:bluetooth"},
	flightMode:     {"飞行模式", "flight", "ms-settings:network-airplanemode"},
}

// 前四项与 Windows.Devices.Radios.RadioState 的数值一致。
type radioState uint32

const (
	radioUnknown radioState = iota
	radioOn
	radioOff
	radioDisabled
	radioAbsent
	radioChecking
)

type radioInfo struct {
	State    radioState
	Changing bool
	Message  string
}

type radioStates [radioCount]radioInfo

func (s radioStates) busy() bool {
	for _, r := range s {
		if r.Changing {
			return true
		}
	}
	return false
}

func (r radioInfo) canChange() bool {
	return !r.Changing && r.Message == "" && (r.State == radioOn || r.State == radioOff)
}

func (r radioInfo) detail(kind radioKind, n networkInfo) string {
	if r.Changing {
		return "正在切换…"
	}
	if r.Message != "" {
		return r.Message
	}
	switch r.State {
	case radioChecking:
		return "正在读取…"
	case radioOn:
		if kind == wifiRadio {
			if n.Kind == "wifi" {
				if n.Name != "" {
					return n.Name
				}
				return "已连接"
			}
			return "已开启 · 选择网络"
		}
		return "已开启"
	case radioOff:
		return "已关闭"
	case radioDisabled:
		return "已被系统或硬件禁用"
	case radioAbsent:
		return "未检测到适配器"
	default:
		return "请在系统设置中查看"
	}
}

type radioChange struct {
	kind   radioKind
	target radioState // radioUnknown 代表只读
}

func (s *radioStates) begin(kind radioKind) radioChange {
	if s.busy() || !s[kind].canChange() {
		return radioChange{}
	}
	target := radioOn
	if s[kind].State == radioOn {
		target = radioOff
	}
	s[kind].Changing = true
	return radioChange{kind, target}
}

// 飞行模式由系统统一管理，系统无线总开关关闭时才是飞行模式开启。
func flightState(enabled uint32) radioState {
	switch enabled {
	case 0:
		return radioOn
	case 1:
		return radioOff
	default:
		return radioUnknown
	}
}

type playbackDevice struct {
	ID, Name string
}

const outputsPerPage = 6

type outputPanel struct {
	devices           []playbackDevice
	page              int
	changing, message string
	loaded, failed    bool
}

func (o outputPanel) pages() int {
	return max(1, (len(o.devices)+outputsPerPage-1)/outputsPerPage)
}

func (o outputPanel) visible() []playbackDevice {
	start := max(0, min(o.page, o.pages()-1)) * outputsPerPage
	return o.devices[start:min(start+outputsPerPage, len(o.devices))]
}

func outputIndex(devices []playbackDevice, id string) int {
	return slices.IndexFunc(devices, func(v playbackDevice) bool { return id != "" && v.ID == id })
}

func (o outputPanel) has(id string) bool {
	return outputIndex(o.devices, id) >= 0
}

// 首次加载定位到当前设备。后续刷新保留用户翻到的页，避免鼠标下方的条目突然换页。
func (o *outputPanel) update(devices []playbackDevice, current string, ok bool) bool {
	changed := !o.loaded || o.failed == ok || !slices.Equal(o.devices, devices)
	if !o.loaded || o.failed {
		o.page = max(0, outputIndex(devices, current)) / outputsPerPage
	}
	o.devices, o.loaded, o.failed = devices, true, !ok
	o.page = min(o.page, o.pages()-1)
	return changed
}

func (o outputPanel) height() int {
	return 100 + max(1, min(len(o.devices), outputsPerPage))*42
}

func (o outputPanel) currentName(s soundInfo) string {
	switch {
	case o.changing != "":
		return "正在切换…"
	case s.OutputName != "":
		return s.OutputName
	case s.Volume >= 0:
		return "选择播放设备"
	default:
		return "查看可用设备"
	}
}

// 同名的设备仍按端点 ID 选择。编号放在最前面，长名称省略后也能区分。
func labelOutputs(devices []playbackDevice) {
	counts, seen := map[string]int{}, map[string]int{}
	for _, v := range devices {
		counts[v.Name]++
	}
	for i, v := range devices {
		if counts[v.Name] > 1 {
			seen[v.Name]++
			devices[i].Name = fmt.Sprintf("%d · %s", seen[v.Name], v.Name)
		}
	}
}
