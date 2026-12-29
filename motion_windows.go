// 悬停与启动跳动共享主屏刷新节奏，每次只排队一帧，动画静止后不再唤醒窗口。
package main

import (
	"time"

	"github.com/lxn/win"
)

type hoverClock struct {
	timer    *time.Timer
	deadline time.Time
	period   time.Duration
}

func (f *hoverClock) refreshRate() {
	dc := win.GetDC(0)
	hz := int32(0)
	if dc != 0 {
		hz = win.GetDeviceCaps(dc, win.VREFRESH)
		win.ReleaseDC(0, dc)
	}
	if hz < 30 || hz > 500 {
		hz = 60
	}
	f.period = time.Second / time.Duration(min(hz, 144))
}

func (d *desktop) moveDock(hit target, x int) {
	now := time.Now()
	if d.pointDock(hit, x, now) {
		d.startFrames(now)
	}
}

func (d *desktop) startFrames(now time.Time) {
	if !d.frames.deadline.IsZero() {
		return
	}
	if d.frames.period == 0 {
		d.frames.refreshRate()
	}
	d.scheduleFrame(now.Add(min(8*time.Millisecond, d.frames.period)))
}

func (d *desktop) scheduleFrame(at time.Time) {
	f := &d.frames
	f.deadline = at
	wait := max(time.Millisecond, time.Until(at))
	if f.timer == nil {
		hwnd := d.hwnd
		f.timer = time.AfterFunc(wait, func() {
			if !d.closing() {
				win.PostMessage(hwnd, wmHoverFrame, 0, 0)
			}
		})
	} else {
		f.timer.Reset(wait)
	}
}

// 绘图仍在窗口线程执行。按上次预定的时间安排下一帧，慢帧过后跳过过期的帧。
func (d *desktop) hoverFrame() {
	f := &d.frames
	if f.deadline.IsZero() || d.closing() {
		return
	}
	now := time.Now()
	dirty, more := d.advanceHover(now)
	moved, finished := d.advanceLaunches(now)
	visible := win.IsWindowVisible(d.hwnd)
	if (dirty || moved) && (visible || finished) {
		d.repaintDock()
	}
	if finished {
		d.requestIcons()
		d.scheduleHide()
	}
	if !more && len(d.launches) == 0 {
		f.deadline = time.Time{}
		return
	}
	if !visible {
		d.scheduleFrame(now.Add(150 * time.Millisecond))
		return
	}
	next := f.deadline.Add(f.period)
	if now := time.Now(); next.Before(now) {
		next = next.Add((now.Sub(next)/f.period + 1) * f.period)
	}
	d.scheduleFrame(next)
}
