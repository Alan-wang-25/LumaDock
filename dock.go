// 计算悬浮栏布局、底边唤出范围、图标动画与点击区域，绘制分隔线和状态点。
package main

import (
	"image"
	"math"
	"slices"
	"time"
	"unicode/utf8"
)

type interfaceState struct {
	prefs                                       preferences
	all                                         []application
	apps                                        map[string]application
	icons                                       map[string]*image.RGBA
	pins, suggestions, autoIDs, results         []string
	activeIDs, minIDs                           []string
	launches                                    map[string]*launchMotion
	matcher                                     windowMatcher
	activity                                    windowActivity
	query                                       string
	notice                                      string
	group, first, selected, offset              int
	panelOpen, options, collapsed, hotkey, busy bool
	hovered, pressed                            target
	dragging                                    bool
	dropID                                      string
	dock, panel                                 canvas
	plate                                       image.Rectangle
	revealUntil                                 time.Time
	blurActive                                  bool
	autostart                                   bool
	restoreHotkey                               bool
	startupError                                string
	size                                        int
	motion                                      dockMotion
	backing                                     dockBackground
	rest                                        [maxDockItems]dockSprite
}

// 底板在图标高度之外还需要上下内边距 28 和离屏幕底边的间距 10。
const dockPlateExtra = 38

// 按用户选定的常规尺寸留出固定空间，动画、应用增减和临时缩小图标都不改变工作区。
func (p preferences) dockReservation(scale float64) int32 {
	if p.AutoHide {
		return 0
	}
	return int32(math.Ceil(float64(p.Size+dockPlateExtra+6) * scale))
}

// 工作区底边可能在系统任务栏上方，持续隐藏任务栏时还可能与屏幕底边相差几个像素。
func dockEdge(work, monitor image.Rectangle, scale float64) image.Rectangle {
	strip := work.Intersect(monitor)
	if strip.Empty() {
		return image.Rectangle{}
	}
	strip.Min.Y = max(strip.Min.Y, strip.Max.Y-int(math.Ceil(4*scale)))
	if monitor.Max.Y-strip.Max.Y <= 8 {
		strip.Max.Y = monitor.Max.Y
	}
	return strip
}

// 已唤出后，底板、图标之间的透明空隙、放大图标和底板下方都属于停留范围。
func (s *interfaceState) overDock(pt image.Point, work image.Rectangle) bool {
	if s.plate.Empty() {
		return false
	}
	origin := image.Pt((work.Min.X+work.Max.X-s.dock.Bounds().Dx())/2, work.Max.Y-s.dock.Bounds().Dy())
	local := pt.Sub(origin)
	area := s.plate
	area.Max.Y = s.dock.Bounds().Max.Y
	return local.In(area) || s.dockHit(local).action == "dock"
}

// 仅底边可从隐藏状态唤出。短暂延时允许指针从底边移入图标，并穿过菜单间隙。
func (s *interfaceState) edgeReveal(now time.Time, atEdge, over bool) bool {
	if atEdge || s.dragging || s.pressed.action == "dock" || !s.revealUntil.IsZero() && over {
		s.revealUntil = now.Add(600 * time.Millisecond)
	}
	if !now.Before(s.revealUntil) {
		s.revealUntil = time.Time{}
		return false
	}
	return true
}

func (s *interfaceState) syncPins() {
	s.pins = nil
	for _, id := range s.prefs.Pins {
		if _, ok := s.apps[id]; ok && !fixed(id) {
			s.pins = append(s.pins, id)
		}
	}
	s.suggestions = recommendations(s.all, s.prefs)
	s.matcher = newWindowMatcher(s.all, append(slices.Clone(s.pins), s.suggestions...))
	// 固定项和自动推荐共用同一套去重规则，不覆盖原始配置。
	duplicate := func(id string) bool { return s.matcher.dockID(id) != id }
	s.pins = slices.DeleteFunc(s.pins, duplicate)
	s.suggestions = slices.DeleteFunc(s.suggestions, duplicate)
	for id, motion := range s.launches {
		if primary := s.matcher.dockID(id); primary != id {
			delete(s.launches, id)
			s.launches[primary] = motion
		}
	}
	s.filter()
}

func (s *interfaceState) filter() {
	s.results, s.first = filterApps(s.all, s.pins, categories[s.group], s.query, 7)
	s.offset = 0
	s.selected = -1
}

func (s *interfaceState) dockIDs() []string {
	ids := append([]string{"files", "launcher"}, s.pins...)
	ids = append(ids, s.autoIDs...)
	ids = append(ids, "downloads", "trash")
	return append(ids, s.minIDs...)
}

// 以图标尺寸决定间距，两端各留一格间距，组与组之间另留分隔线的位置。
func naturalWidth(count, size int, grouped, minimized bool) int {
	gap := (size*28 + 50) / 100
	width := count*(size+gap) + gap + size/3
	if grouped {
		width += size / 2
	}
	if minimized {
		width += size / 2
	}
	return width
}

// 长度设置只约束上限。先按首选图标大小选取自动项，固定项单独放不下时才缩小。
func (s *interfaceState) fitDock(screen int) int {
	limit := screen - 24
	if s.prefs.DockWidth != 0 {
		limit = min(limit, screen*s.prefs.DockWidth/100)
	}
	limit = max(100, limit)
	s.size = s.prefs.Size
	// 为窗口留出空间，优先收起自动补齐项；极窄屏幕通过「更多」菜单访问剩余窗口。
	minSlots := max(1, min(maxWindowGroup, limit/(4*s.size)))
	s.minIDs = windowGroup(s.activity.minimized, minSlots, moreMinimized)
	count := len(s.pins) + 4 + len(s.minIDs)
	openSlots := max(2, min(max(maxWindowGroup, maxPins-len(s.pins)), limit*100/(min(36, s.size)*128)-count))
	var previous [maxDockItems]string
	oldCount := copy(previous[:], s.autoIDs)
	s.autoIDs = append(s.autoIDs[:0], windowGroup(s.activeIDs, openSlots, moreRunning)...)
	minimized := len(s.minIDs) > 0
	if s.prefs.AutoFill {
		for _, id := range s.suggestions {
			if len(s.autoIDs)+len(s.pins) >= maxPins || naturalWidth(count+len(s.autoIDs)+1, s.size, true, minimized) > limit {
				break
			}
			if _, open := s.activity.byID[id]; !open && s.launches[id] == nil {
				s.autoIDs = append(s.autoIDs, id)
			}
		}
	}
	retainSlots(s.autoIDs, previous[:oldCount])
	n := len(s.autoIDs)
	for s.size > 1 && naturalWidth(count+n, s.size, n > 0, minimized) > limit {
		s.size--
	}
	return naturalWidth(count+n, s.size, n > 0, minimized)
}

func (c *canvas) dockDivider(line image.Rectangle, style dockStyle) {
	switch style {
	case styleClear:
		return
	case styleWhite:
		c.round(line, 0, fade(rgb(0x000000), 46))
	case styleBlack:
		c.round(line, 0, fade(rgb(0xffffff), 76))
	default:
		c.round(line, 0, fade(rgb(0x050507), 175))
		c.round(line.Add(image.Pt(c.px(1), 0)), 0, fade(rgb(0xffffff), 41))
	}
}

func (c *canvas) dockDot(dot image.Rectangle, style dockStyle, minimized bool) {
	ink, rim := rgb(0x060608), fade(rgb(0xffffff), 90)
	switch style {
	case styleBlack:
		ink, rim = rgb(0xffffff), fade(rgb(0x000000), 0)
	case styleWhite:
		rim = fade(rgb(0x000000), 36)
	case styleClear:
		// 同时适配明暗壁纸，避免黑点隐入深色区域。
		rim = fade(rgb(0xffffff), 205)
	}
	if minimized {
		ink = rgb(0xffcf26)
		if style == styleClear {
			rim = fade(rgb(0x251b04), 140)
		}
	}
	if rim.A != 0 {
		c.round(dot.Inset(-max(1, c.px(1))), 5, rim)
	}
	c.round(dot, 4, ink)
}

func (s *interfaceState) drawDock(width int, scale float64) {
	c := &s.dock
	screen := int(float64(width) / scale)
	bar := s.fitDock(screen)
	size := s.size
	w := min(screen, bar+max(76, size+10))
	// 给跳动和放大叠加时的图标及名称留足透明空间，底板在屏幕上的位置不变。
	h := size*2 + 84
	if s.collapsed {
		s.resetHover()
		clear(s.rest[:])
		s.plate = image.Rectangle{}
		c.start(min(160, screen), 17, scale)
		c.round(c.box(8, 7, min(144, screen-16), 5), 3, fade(rgb(0xffffff), 238))
		return
	}
	ids := s.dockIDs()
	clear(s.rest[len(ids):])
	if c.scale != scale || len(c.targets) != len(ids) || s.dragging {
		s.resetHover()
	}
	c.start(w, h, scale)
	x := (w - bar) / 2
	y := h - dockPlateExtra - size
	plate := c.box(x, y, bar, size+28)
	if plate != s.plate {
		s.resetHover()
	}
	s.plate = plate
	style := s.prefs.Background
	s.backing.paint(c, s.plate, style, s.blurActive)
	gap := (size*28 + 50) / 100
	firstAuto := 2 + len(s.pins)
	firstMin := len(ids) - len(s.minIDs)
	var positions [maxDockItems]int
	for i := range ids {
		positions[i] = x + gap + i*(size+gap)
		if len(s.autoIDs) > 0 && i >= firstAuto {
			positions[i] += size / 2
		}
		if i >= firstMin-2 {
			positions[i] += size / 3
		}
		if i >= firstMin {
			positions[i] += size / 2
		}
	}
	labelX := -1
	labelLift := 0
	left := x + 1
	prevRight := 0
	for i, id := range ids {
		x = positions[i]
		item := &s.motion.items[i]
		item.base = c.box(x, y+13, size, size)
		item.lift = 0
		if m := s.launches[id]; m != nil {
			item.lift = m.height * float64(size) * scale
		}
		icon := item.box()
		if s.motion.label == id {
			labelX = x + size/2
		}
		if id == "downloads" || i == firstMin || i == firstAuto && len(s.autoIDs) > 0 {
			mid := (prevRight + icon.Min.X) / 2
			line := image.Rect(mid, c.px(y+10), mid+c.px(1), c.px(y+size+18))
			c.dockDivider(line, style)
		}
		prevRight = icon.Max.X
		name := s.apps[id].Name
		pic := s.icons[s.iconID(id)]
		if s.rest[i].source != pic {
			s.rest[i] = dockSprite{}
		}
		if id == moreRunning || id == moreMinimized {
			c.round(icon, max(2, size/4), rgb(0x50535b))
			for j := 1; j <= 3; j++ {
				cx, cy := icon.Min.X+j*icon.Dx()/4, icon.Min.Y+icon.Dy()/2
				r := max(1, icon.Dx()/16)
				c.round(image.Rect(cx-r, cy-r, cx+r, cy+r), r, rgb(0xffffff))
			}
		} else if (icon == item.base || item.lift > 0) && pic != nil {
			s.rest[i].paint(c, icon, id, pic, math.Round(item.lift)-item.lift)
		} else {
			c.icon(icon, id, name, pic)
		}
		right := (w-bar)/2 + bar - 1
		if i+1 < len(ids) {
			right = (x + size + positions[i+1]) / 2
		}
		c.bind(c.box(left, y+1, right-left, size+26), "dock", id)
		if _, running := s.activity.byID[id]; running || id == moreRunning || id == moreMinimized || id == "launcher" && s.panelOpen {
			side := c.px(min(6, max(4, (size+5)/10)))
			cx := (icon.Min.X + icon.Max.X - side) / 2
			cy := c.px(y+size+21) - side/2
			dot := image.Rect(cx, cy, cx+side, cy+side)
			c.dockDot(dot, style, i >= firstMin)
		}
		if s.dragging && s.dropID == id {
			mark := c.box(left-1, y+13, 3, size)
			if style == styleWhite || style == styleClear {
				c.round(mark.Inset(-c.px(1)), 2, rgb(0xffffff))
				c.round(mark, 1, rgb(0x1773e1))
			} else {
				c.round(mark, 1, rgb(0xffffff))
			}
		}
		left = right
	}
	if s.notice != "" {
		tw := min(w-6, utf8.RuneCountInString(s.notice)*14+32)
		tip := c.box((w-tw)/2, 4, tw, 31)
		c.round(tip, 10, rgb(0x21283b))
		c.text(tip.Inset(c.px(4)), s.notice, 13, rgb(0xffffff), false)
	} else if labelX >= 0 && !s.dragging {
		name := s.apps[s.motion.label].Name
		tw := min(w-6, 276, utf8.RuneCountInString(name)*13+24)
		tx := max(3, min(w-tw-3, labelX-tw/2))
		for i := range ids {
			item := s.motion.items[i]
			if item.lift > 0 && item.base.Max.X > c.px(tx) && item.base.Min.X < c.px(tx+tw) {
				labelLift = max(labelLift, int(math.Round(item.lift/scale)))
			}
		}
		ty := y - 37 - labelLift
		if s.prefs.Zoom {
			ty -= size * 36 / 100
		}
		tip := c.box(tx, ty, tw, 29)
		c.round(tip, 9, rgb(0xf9faff))
		c.text(tip.Inset(c.px(4)), name, 13, rgb(0x202431), false)
	}
}
