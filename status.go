// 排版主屏顶栏、控制中心和月历，绘制开始按钮、无线开关及声音输出选择器。
package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"
	"unicode/utf8"

	"golang.org/x/image/vector"
)

const barHeight = 30
const popWidth = 324

type batteryInfo struct {
	Present, Plugged, Charging bool
	Percent, Minutes           int
}

func (p batteryInfo) level() string {
	if p.Percent < 0 || p.Percent > 100 {
		return "—"
	}
	return fmt.Sprintf("%d%%", p.Percent)
}

func (p batteryInfo) description() string {
	switch {
	case !p.Present:
		return "无电池"
	case p.Charging:
		return "正在充电"
	case p.Plugged:
		return "已接通电源"
	case p.Minutes > 0 && p.Minutes < 60:
		return fmt.Sprintf("预计可用 %d 分钟", p.Minutes)
	case p.Minutes > 0:
		return fmt.Sprintf("预计可用 %d 小时 %d 分钟", p.Minutes/60, p.Minutes%60)
	default:
		return "正在使用电池供电"
	}
}

type networkInfo struct {
	Kind, Name string
	Signal     int
}

type soundInfo struct {
	Volume               int // -1 代表没有可用的默认播放设备或读取失败
	Muted                bool
	OutputID, OutputName string
}

type barState struct {
	App, Language, InputName string
	Day, Clock               string
	Power                    batteryInfo
	Network                  networkInfo
	Radios                   radioStates
	Sound                    soundInfo
}

func dayLabel(t time.Time) string {
	return fmt.Sprintf("%d月%d日 周%c", t.Month(), t.Day(), []rune("日一二三四五六")[t.Weekday()])
}

// 图标在小块独立画布上光栅化。曲线和折线使用同一套 24 单位坐标。
func (c *canvas) glyph(x, y, size int, ink color.RGBA, shapes ...[]float32) {
	r := c.box(x, y, size, size)
	z := vector.NewRasterizer(r.Dx(), r.Dy())
	sx, sy := float32(r.Dx())/24, float32(r.Dy())/24
	for _, path := range shapes {
		z.MoveTo(path[0]*sx, path[1]*sy)
		for i := 2; i < len(path); {
			if path[i] == -1 {
				z.QuadTo(path[i+1]*sx, path[i+2]*sy, path[i+3]*sx, path[i+4]*sy)
				i += 5
			} else {
				z.LineTo(path[i]*sx, path[i+1]*sy)
				i += 2
			}
		}
		z.ClosePath()
	}
	z.Draw(c.RGBA, r, image.NewUniform(ink), image.Point{})
}

func (c *canvas) networkIcon(x, y int, n networkInfo) {
	white := rgb(0xffffff)
	if n.Kind == "wired" || n.Kind == "other" {
		c.round(c.box(x+1, y+2, 17, 12), 3, white)
		c.round(c.box(x+3, y+4, 13, 8), 1, rgb(0x343747))
		c.round(c.box(x+8, y+13, 3, 3), 1, white)
		c.round(c.box(x+5, y+16, 9, 2), 1, white)
		return
	}
	off := n.Kind != "wifi"
	for i, ring := range [][]float32{
		{0, 8, -1, 12, -2.3, 24, 8, 21.6, 10.6, -1, 12, 2.6, 2.4, 10.6},
		{4.2, 12.4, -1, 12, 5.7, 19.8, 12.4, 17.5, 15, -1, 12, 10.3, 6.5, 15},
		{8.2, 16.8, -1, 12, 13.5, 15.8, 16.8, 12, 21.2},
	} {
		ink := white
		if off || i == 0 && n.Signal >= 0 && n.Signal < 62 || i == 1 && n.Signal >= 0 && n.Signal < 32 {
			ink = fade(ink, 100)
		}
		c.glyph(x, y, 19, ink, ring)
	}
	if off {
		c.glyph(x, y, 19, white, []float32{2, 3, 3.6, 1.4, 22, 19.8, 20.4, 21.4})
	}
}

func (c *canvas) speaker(x, y int, v soundInfo, ink color.RGBA) {
	c.glyph(x, y, 20, ink, []float32{1, 9, 5.4, 9, 11.5, 4, 11.5, 20, 5.4, 15, 1, 15})
	if v.Volume < 0 {
		c.text(c.box(x+11, y+1, 10, 18), "?", 12, ink, false)
	} else if v.Muted || v.Volume == 0 {
		c.glyph(x, y, 20, ink, []float32{14, 9, 15.6, 7.4, 18.5, 10.4, 21.4, 7.4, 23, 9, 20, 12, 23, 15, 21.4, 16.6, 18.5, 13.6, 15.6, 16.6, 14, 15, 17, 12})
	} else {
		c.glyph(x, y, 20, ink, []float32{14, 9, 15.6, 7.5, -1, 20, 12, 15.6, 16.5, 14, 15, -1, 17.1, 12, 14, 9})
		if v.Volume > 40 {
			c.glyph(x, y, 20, ink, []float32{17.6, 5.8, 19.1, 4.3, -1, 26.6, 12, 19.1, 19.7, 17.6, 18.2, -1, 23.4, 12, 17.6, 5.8})
		}
	}
}

func (c *canvas) batteryIcon(x, y int, p batteryInfo) {
	ink := rgb(0xffffff)
	if p.Charging {
		ink = rgb(0x67e493)
	} else if p.Percent >= 0 && p.Percent <= 15 && !p.Plugged {
		ink = rgb(0xff6358)
	}
	c.round(c.box(x, y, 23, 12), 3, rgb(0xc2c2c7))
	c.round(c.box(x+1, y+1, 21, 10), 2, rgb(0x212129))
	c.round(c.box(x+24, y+4, 2, 4), 1, rgb(0xb9b9bf))
	if p.Percent > 0 && p.Percent <= 100 {
		c.round(c.box(x+2, y+2, max(1, min(19, (19*p.Percent+50)/100)), 8), 1, ink)
	}
	if p.Charging {
		shape := []float32{15, 0, 4, 14, 11, 14, 8, 24, 20, 9, 13, 9}
		c.glyph(x+4, y-2, 16, rgb(0x111526), shape)
		c.glyph(x+6, y, 12, rgb(0xffffff), shape)
	}
}

func (c *canvas) languageIcon(x, y int, language string) {
	c.round(c.box(x, y, 23, 16), 4, rgb(0xf1f1f4))
	size := 12
	if utf8.RuneCountInString(language) > 1 {
		size = 10
	}
	c.text(c.box(x+1, y+1, 21, 14), language, size, rgb(0x0d0d13), false)
}

func (c *canvas) bluetoothIcon(x, y, size int, state radioState) {
	ink := rgb(0xffffff)
	if state != radioOn {
		ink = fade(ink, 155)
	}
	// 分段描绘符号，保留上下两个三角形内侧的空隙。
	c.glyph(x, y, size, ink,
		[]float32{10.6, 0, 12.8, 2, 12.8, 22, 10.6, 24},
		[]float32{10.6, 0, 19.2, 7.1, 6.2, 18.9, 4.7, 17.2, 15.8, 7.2, 10.6, 3},
		[]float32{10.6, 24, 10.6, 21, 15.8, 16.8, 4.7, 6.8, 6.2, 5.1, 19.2, 16.9})
	if state == radioOff || state == radioDisabled {
		c.glyph(x, y, size, rgb(0xffffff), []float32{2, 3.4, 3.4, 2, 22, 20.6, 20.6, 22})
	}
}

// 估算中英文混排标题的宽度，实际省略号仍交给系统字体引擎绘制。
func appTitleWidth(title string) int {
	n := 14
	for _, ch := range title {
		switch {
		case ch == ' ' || ch == 'i' || ch == 'l' || ch == 't':
			n += 5
		case ch >= 'A' && ch <= 'Z' || ch == 'm' || ch == 'w':
			n += 11
		case ch < 128:
			n += 8
		default:
			n += 14
		}
	}
	return min(174, max(46, n))
}

func (c *canvas) drawStatus(width int, scale float64, data barState, logo *image.RGBA, hover string, glass, hideBattery bool) {
	w := int(float64(width) / scale)
	c.startPixels(width, int(math.Round(barHeight*scale)), scale)
	white, base := rgb(0xffffff), rgb(0x040405)
	if glass {
		base = fade(rgb(0x121323), 163)
	}
	c.round(c.Bounds(), 0, base)
	box := func(x, n int, key string) {
		r := c.box(x, 0, n, barHeight)
		c.bind(r, key, "")
		if key == hover {
			c.round(c.box(x, 2, n, 26), 6, fade(white, 42))
		}
	}
	right := w - 11
	next := func(n int, key string) int { right -= n; box(right, n, key); return right }
	clock := data.Clock
	tw := 56
	if w >= 525 {
		clock = data.Day + "  " + clock
		tw = 164
	}
	x := next(tw, "calendar")
	c.text(c.box(x+3, 0, tw-6, 30), clock, 14, white, false)
	if w < 145 {
		return
	}
	x = next(36, "controls") + 9
	for i := 0; i < 2; i++ {
		c.round(c.box(x, 7+i*9, 18, 7), 4, white)
		c.round(c.box(x+1+11*i, 8+i*9, 5, 5), 3, rgb(0x18181d))
	}
	if data.Power.Present && !hideBattery {
		if w >= 402 {
			x = next(76, "battery")
			c.text(c.box(x+2, 0, 39, 30), data.Power.level(), 12, white, false)
			c.batteryIcon(x+43, 9, data.Power)
		} else if w >= 362 {
			c.batteryIcon(next(36, "battery")+5, 9, data.Power)
		}
	}
	if w >= 260 {
		gap := 36
		if w < 324 {
			gap = 28
		}
		c.speaker(next(gap, "sound")+(gap-20)/2, 5, data.Sound, white)
		x = next(gap, "network") + (gap-19)/2
		if data.Radios[flightMode].State == radioOn && (data.Network.Kind == "offline" || data.Network.Kind == "") {
			c.airplaneIcon(x, 5, 19)
		} else {
			c.networkIcon(x, 5, data.Network)
			if data.Radios[flightMode].State == radioOn && w >= 360 {
				c.airplaneIcon(next(30, "flight")+6, 6, 18)
			}
		}
		c.bluetoothIcon(next(gap-4, "bluetooth")+(gap-22)/2, 6, 18, data.Radios[bluetoothRadio].State)
		c.languageIcon(next(gap+3, "language")+(gap-20)/2, 7, data.Language)
	}
	// 左上角直达系统开始菜单，微光启动器继续使用彩色方格。
	left := 40
	if right >= 274 {
		left = 74
		c.text(c.box(33, 0, 36, 30), "开始", 14, white, false)
	}
	box(0, left, "start")
	for i := range 4 {
		c.round(c.box(12+i%2*9, 7+i/2*9, 7, 7), 0, white)
	}
	if right >= left+36 {
		box(left, 32, "launcher")
		if logo != nil {
			c.icon(c.box(left+7, 6, 18, 18), "launcher", "", logo)
		}
		left += 33
	}
	available := right - left - 6
	if available >= 64 {
		n := appTitleWidth(data.App)
		if available >= 142 {
			n = min(n, available-96)
		} else {
			n = min(n, available)
		}
		box(left, n, "active")
		c.text(c.box(left+6, 0, n-10, 30), data.App, 14, white, true)
		if available >= 142 {
			for i, key := range []string{"windows", "display"} {
				x = left + n + 48*i
				box(x, 48, key)
				c.text(c.box(x, 0, 48, 30), []string{"窗口", "显示"}[i], 14, white, false)
			}
		}
	}
}

func popHeight(kind string, outputs outputPanel) int {
	switch kind {
	case "calendar":
		return 312
	case "battery":
		return 151
	case "bluetooth":
		return 156
	case "outputs":
		return outputs.height()
	default:
		return 364
	}
}

func volumeAt(r image.Rectangle, x int) int {
	return max(0, min(100, int(math.Round(float64(x-r.Min.X)*100/float64(max(1, r.Dx()-1))))))
}

func (c *canvas) drawStatusPop(kind string, data barState, date, now time.Time, scale float64, hover string, battery bool, outputs outputPanel) {
	h := popHeight(kind, outputs)
	c.start(popWidth, h, scale)
	white, dim := rgb(0xffffff), rgb(0xd5d6e2)
	c.round(c.Bounds(), 0, rgb(0x292a3a))
	card := func(x, y, w, h int, key string) {
		c.popCard(x, y, w, h, key, hover)
	}
	if kind == "outputs" {
		c.drawOutputs(outputs, data.Sound, hover)
		return
	}
	if kind == "calendar" {
		c.drawCalendar(date, now, hover)
		return
	}
	if kind == "bluetooth" {
		card(12, 12, 300, 63, "")
		c.drawRadio(16, bluetoothRadio, data, hover, true)
		hint := "设备配对和连接由 Windows 管理"
		if data.Radios[bluetoothRadio].State == radioOn {
			hint = "关闭蓝牙会断开蓝牙鼠标、键盘和耳机"
		}
		c.text(c.box(12, 77, 300, 28), hint, 12, dim, false)
		card(12, 108, 300, 36, "bluetoothSettings")
		c.text(c.box(12, 108, 300, 36), "添加或管理蓝牙设备", 14, white, false)
		return
	}
	p := data.Power
	if kind == "battery" {
		card(12, 12, 300, 83, "")
		c.text(c.box(26, 19, 212, 26), "电池  "+p.level(), 16, white, true)
		c.batteryIcon(267, 26, p)
		c.round(c.box(26, 51, 272, 6), 3, rgb(0x242532))
		if p.Percent > 0 && p.Percent <= 100 {
			c.round(c.box(26, 51, 272*min(100, p.Percent)/100, 6), 3, rgb(0x62dc98))
		}
		c.text(c.box(26, 61, 272, 28), p.description(), 13, dim, true)
		card(12, 103, 300, 36, "powerSettings")
		c.text(c.box(12, 103, 300, 36), "电源和电池设置", 14, white, false)
		return
	}
	c.drawControls(data, outputs, hover, battery)
}

func (c *canvas) drawCalendar(date, now time.Time, hover string) {
	white, dim := rgb(0xffffff), rgb(0xbcbecf)
	c.text(c.box(21, 12, 162, 34), date.Format("2006 年 1 月"), 17, white, true)
	for i, key := range []string{"prev", "today", "next"} {
		x := 179 + i*43
		r := c.box(x, 12, 41, 34)
		if hover == key {
			c.round(r, 8, rgb(0x45465a))
		}
		c.bind(r, key, "")
		c.text(r, []string{"‹", "今天", "›"}[i], []int{22, 13, 22}[i], white, false)
	}
	for i, v := range []rune("一二三四五六日") {
		c.text(c.box(15+i*42, 48, 42, 30), string(v), 13, dim, false)
	}
	first := time.Date(date.Year(), date.Month(), 1, 12, 0, 0, 0, date.Location())
	start := (int(first.Weekday()) + 6) % 7
	for i := 0; i < 42; i++ {
		day := first.AddDate(0, 0, i-start)
		x, y := 15+i%7*42, 80+i/7*36
		ink := white
		if day.Month() != first.Month() {
			ink = rgb(0x787b91)
		}
		if day.Year() == now.Year() && day.YearDay() == now.YearDay() {
			c.round(c.box(x+6, y+2, 30, 30), 15, rgb(0x2484ff))
			ink = white
		}
		c.text(c.box(x, y, 42, 34), day.Format("2"), 14, ink, false)
	}
}
