// 按鼠标到每个图标的距离计算放大和位移，用实际帧间隔平滑跟随与回落。
package main

import (
	"image"
	"math"
	"time"
)

type iconMotion struct {
	base              image.Rectangle
	grow, shift, lift float64
}

func (m iconMotion) box() image.Rectangle {
	extra := int(math.Round(m.grow))
	left := int(math.Round(m.shift - float64(extra)*.5))
	up := int(math.Round(m.lift))
	return image.Rect(m.base.Min.X+left, m.base.Min.Y-extra-up, m.base.Max.X+left+extra, m.base.Max.Y-up)
}

type dockMotion struct {
	items         [maxDockItems]iconMotion
	pointer       int
	last, labelAt time.Time
	label         string
}

func (s *interfaceState) resetHover() {
	s.motion = dockMotion{}
	if s.hovered.action == "dock" {
		s.hovered = target{}
	}
}

// 命中范围沿用静止时的水平分区，避免图标横移造成反复切换。
// 鼠标上移到放大后突出的部分时也保留命中。
func (s *interfaceState) dockHit(pt image.Point) target {
	if hit := s.dock.hit(pt); hit.action != "" {
		return hit
	}
	if pt.Y < s.plate.Min.Y+s.dock.px(1) {
		for i, t := range s.dock.targets {
			if pt.In(s.motion.items[i].box()) {
				return t
			}
		}
	}
	return target{}
}

// 只更新目标，不在鼠标消息中绘图。切换应用时保留每个图标当前的动画进度。
func (s *interfaceState) pointDock(hit target, x int, now time.Time) bool {
	m := &s.motion
	if hit == s.hovered && (hit.action != "dock" || !s.prefs.Zoom || x == m.pointer) {
		return false
	}
	if hit != s.hovered || m.label == "" {
		// 略过快速扫过的图标，鼠标稍作停留后再显示名称。
		m.labelAt = now.Add(90 * time.Millisecond)
	}
	s.hovered = hit
	m.pointer = x
	if m.last.IsZero() {
		m.last = now
	}
	return true
}

// 在图标中心放大约 41%，相邻图标依距离轻微抬起、向外让位。远端保持静止。
func magnification(distance, size float64) (float64, float64) {
	if math.Abs(distance) >= 4 {
		return 0, 0
	}
	square := distance * distance
	return size * .41 * math.Exp(-1.07*square), size * .25 * distance * math.Exp(.38*(1-square))
}

// 使用指数衰减消除不同刷新率造成的速度差。像素位置不变时跳过绘制，静止后停止请求帧。
func (s *interfaceState) advanceHover(now time.Time) (dirty, more bool) {
	m := &s.motion
	if m.last.IsZero() {
		return false, false
	}
	dt := max(0, now.Sub(m.last).Seconds())
	m.last = now
	over := s.hovered.action == "dock" && !s.dragging && !s.collapsed
	label := ""
	if over {
		if now.Before(m.labelAt) {
			more = true
		} else {
			label = s.hovered.id
		}
	}
	dirty = m.label != label
	m.label = label
	n := len(s.dock.targets)
	if n > 0 && s.prefs.Zoom && !s.dragging && !s.collapsed {
		size := float64(s.size) * s.dock.scale
		center := func(i int) float64 {
			r := m.items[i].base
			return float64(r.Min.X+r.Max.X) * .5
		}
		pointer := max(center(0), min(center(n-1), float64(m.pointer)))
		tau := .032
		if !over {
			tau = .045
		}
		blend := 1 - math.Exp(-dt/tau)
		for i := 0; i < n; i++ {
			item := &m.items[i]
			var grow, shift float64
			if over {
				grow, shift = magnification((center(i)-pointer)/(1.28*size), size)
			}
			if item.grow == grow && item.shift == shift {
				continue
			}
			before := item.box()
			item.grow += (grow - item.grow) * blend
			item.shift += (shift - item.shift) * blend
			if math.Abs(item.grow-grow) < .12 && math.Abs(item.shift-shift) < .12 {
				item.grow, item.shift = grow, shift
			} else {
				more = true
			}
			dirty = dirty || before != item.box()
		}
	}
	if !more {
		m.last = time.Time{}
	}
	return dirty, more
}
