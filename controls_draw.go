// 绘制控制中心的无线电开关、音量滑块及可分页的声音输出列表。点击区域与设备 ID 绑定。
package main

import (
	"fmt"
	"image"
	"image/color"
)

func (c *canvas) airplaneIcon(x, y, size int) {
	c.glyph(x, y, size, rgb(0xffffff), []float32{
		10.5, 8, 10.5, 3.5, -1, 12, -2, 13.5, 3.5, 13.5, 8, 22.5, 14,
		22.5, 16.6, 13.5, 13.2, 13.3, 19.1, 16.5, 21.5, 16.5, 23.5, 12, 22.3,
		7.5, 23.5, 7.5, 21.5, 10.7, 19.1, 10.5, 13.2, 1.5, 16.6, 1.5, 14,
	})
}

func (c *canvas) popCard(x, y, w, h int, key, hover string) {
	r := c.box(x, y, w, h)
	fill := rgb(0x3c3d50)
	if key != "" {
		if hover == key {
			fill = rgb(0x50516a)
		}
		c.bind(r, key, "")
	}
	c.round(r, 13, rgb(0x505165))
	c.round(r.Inset(max(1, c.px(1))), 12, fill)
}

func (c *canvas) popLink(r image.Rectangle, key, hover string) {
	if key == hover {
		c.round(r, 9, rgb(0x50516a))
	}
	c.bind(r, key, "")
}

func radioColor(kind radioKind, state radioState) color.RGBA {
	if state != radioOn {
		return rgb(0x686a7e)
	}
	if kind == flightMode {
		return rgb(0xe88a24)
	}
	return rgb(0x2386ff)
}

func (c *canvas) drawRadio(y int, kind radioKind, data barState, hover string, standalone bool) {
	white, dim := rgb(0xffffff), rgb(0xd5d6e2)
	r, label := data.Radios[kind], radioLabels[kind]
	key := label.action
	if standalone || kind == flightMode || !r.canChange() && !r.Changing {
		key += "Settings"
	}
	accent := radioColor(kind, r.State)
	end := 307
	if r.canChange() || r.Changing {
		end = 235
		toggle := label.action + "Toggle"
		x := 251
		if r.State == radioOn {
			x += 20
		}
		if data.Radios.busy() {
			accent = rgb(0x686a7e)
		} else {
			// 状态在按下和松开之间改变时，取消该次点击。
			c.bind(c.box(235, y, 72, 54), toggle, r.State.key())
			if hover == toggle {
				c.round(c.box(242, y+9, 60, 36), 18, rgb(0x595d76))
			}
		}
		c.round(c.box(248, y+14, 46, 26), 13, accent)
		c.round(c.box(x, y+17, 20, 20), 10, white)
	}
	if !r.Changing {
		c.popLink(c.box(17, y+4, end-17, 46), key, hover)
		c.text(c.box(end-25, y, 22, 54), "›", 21, dim, false)
	}
	c.round(c.box(25, y+10, 34, 34), 17, radioColor(kind, r.State))
	switch kind {
	case wifiRadio:
		n := networkInfo{}
		if r.State == radioOn || r.State == radioUnknown && data.Network.Kind == "wifi" {
			n = networkInfo{Kind: "wifi", Signal: -1}
			if data.Network.Kind == "wifi" {
				n.Signal = data.Network.Signal
			}
		}
		c.networkIcon(33, y+17, n)
	case bluetoothRadio:
		c.bluetoothIcon(32, y+17, 20, r.State)
	case flightMode:
		c.airplaneIcon(32, y+17, 20)
	}
	c.text(c.box(70, y+6, end-97, 22), label.name, 14, white, true)
	c.text(c.box(70, y+28, end-97, 20), r.detail(kind, data.Network), 12, dim, true)
}

func (s radioState) key() string {
	if s == radioOn {
		return "on"
	}
	return "off"
}

func (c *canvas) drawControls(data barState, outputs outputPanel, hover string, battery bool) {
	white, dim := rgb(0xffffff), rgb(0xd5d6e2)
	c.popCard(12, 12, 300, 162, "", hover)
	for kind := range radioCount {
		y := 12 + int(kind)*54
		if kind != 0 {
			c.round(c.box(70, y, 225, 1), 0, rgb(0x54566c))
		}
		c.drawRadio(y, kind, data, hover, false)
	}
	c.popCard(12, 183, 300, 101, "", hover)
	c.popLink(c.box(17, 187, 290, 48), "outputs", hover)
	s := data.Sound
	level := fmt.Sprintf("%d%%", s.Volume)
	if s.Muted {
		level = "已静音"
	}
	if s.Volume < 0 {
		level = "不可用"
	}
	c.text(c.box(26, 190, 175, 22), "声音输出", 14, white, true)
	c.text(c.box(26, 212, 249, 20), outputs.currentName(s), 12, dim, true)
	c.text(c.box(226, 190, 53, 22), level, 13, dim, false)
	c.text(c.box(278, 187, 22, 48), "›", 21, dim, false)
	c.round(c.box(26, 241, 272, 30), 15, rgb(0x252636))
	if s.Volume < 0 || outputs.changing != "" {
		if outputs.changing == "" {
			c.bind(c.box(26, 241, 272, 30), "soundSettings", "")
			c.text(c.box(26, 241, 272, 30), "打开声音设置", 13, white, false)
		}
	} else {
		c.bind(c.box(26, 237, 41, 38), "mute", "")
		c.bind(c.box(67, 237, 216, 38), "slider", "")
		v := s.Volume
		if s.Muted {
			v = 0
		}
		cx := 67 + (215*v+50)/100
		ink := white
		if v > 0 {
			c.round(c.box(26, 241, cx-10, 30), 15, white)
			ink = rgb(0x2e3041)
		}
		c.speaker(32, 246, s, ink)
		c.round(c.box(cx-14, 242, 28, 28), 14, rgb(0xbcbcc8))
		c.round(c.box(cx-13, 243, 26, 26), 13, white)
	}

	w := 300
	if battery {
		w = 146
		p := data.Power
		c.popCard(166, 293, w, 59, "battery", hover)
		c.round(c.box(177, 305, 34, 34), 17, rgb(0x32ad6c))
		c.batteryIcon(181, 316, p)
		c.text(c.box(220, 300, 82, 23), "电池", 14, white, true)
		c.text(c.box(220, 323, 82, 21), p.level(), 12, dim, true)
	}
	c.popCard(12, 293, w, 59, "language", hover)
	c.round(c.box(24, 305, 34, 34), 17, rgb(0x57596e))
	c.text(c.box(24, 305, 34, 34), data.Language, 15, white, false)
	c.text(c.box(67, 300, w-62, 23), "输入法", 14, white, true)
	c.text(c.box(67, 323, w-62, 21), data.InputName, 12, dim, true)
}

func (c *canvas) drawOutputs(o outputPanel, sound soundInfo, hover string) {
	white, dim := rgb(0xffffff), rgb(0xd5d6e2)
	c.popLink(c.box(10, 8, 37, 32), "controls", hover)
	c.text(c.box(10, 7, 37, 32), "‹", 25, white, false)
	c.text(c.box(50, 8, 140, 32), "声音输出", 16, white, true)
	if o.pages() > 1 {
		if o.page > 0 {
			c.popLink(c.box(198, 8, 32, 32), "outputPrev", hover)
			c.text(c.box(198, 8, 32, 32), "‹", 21, white, false)
		}
		c.text(c.box(230, 8, 50, 32), fmt.Sprintf("%d/%d", o.page+1, o.pages()), 12, dim, false)
		if o.page+1 < o.pages() {
			c.popLink(c.box(280, 8, 32, 32), "outputNext", hover)
			c.text(c.box(280, 8, 32, 32), "›", 21, white, false)
		}
	}
	y := o.height() - 52
	c.popCard(12, 46, 300, y-46, "", hover)
	if len(o.devices) == 0 {
		hint := "正在读取播放设备…"
		if o.failed {
			hint = "读取失败，请查看声音设置"
		} else if o.loaded {
			hint = "没有可用的播放设备"
		}
		c.text(c.box(20, 46, 284, 44), hint, 13, dim, false)
	}
	for i, dev := range o.visible() {
		top := 49 + i*42
		r := c.box(16, top, 292, 40)
		if dev.ID == sound.OutputID {
			c.round(r, 10, rgb(0x2557a0))
			c.glyph(25, top+11, 18, white, []float32{2, 12, 4.5, 9.5, 9.5, 14.5, 20, 4, 22.5, 6.5, 9.5, 19.5})
		} else if hover == dev.ID {
			c.round(r, 10, rgb(0x51536a))
		}
		if o.changing == "" {
			c.bind(r, "selectOutput", dev.ID)
		} else if o.changing == dev.ID && dev.ID != sound.OutputID {
			c.text(c.box(20, top, 27, 40), "…", 16, white, false)
		}
		c.text(c.box(50, top, 247, 40), dev.Name, 13, white, true)
	}
	if o.message != "" {
		c.text(c.box(14, y+6, 204, 38), o.message, 12, rgb(0xffcb85), true)
	}
	c.popLink(c.box(222, y+9, 90, 32), "soundSettings", hover)
	c.text(c.box(222, y+9, 90, 32), "声音设置 ›", 13, rgb(0x92c6ff), false)
}
