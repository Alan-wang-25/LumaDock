// 跟踪每个应用从启动请求到首个窗口出现的过程，按实际时间计算起跳、回弹和收尾。
package main

import (
	"math"
	"slices"
	"time"
)

const (
	jumpPeriod  = 700 * time.Millisecond
	jumpFlight  = 625 * time.Millisecond
	jumpRelease = 160 * time.Millisecond
	// 仅对启动后没有可识别窗口的程序兜底，正常情况以实际窗口出现为准。
	launchTimeout = 12 * jumpPeriod
)

type launchMotion struct {
	started, landing time.Time
	height, from     float64
	pid              uint32
	ready            bool
}

// 第一次跳得高一些，后续轻跳；每次落地略作停顿。高度按图标边长归一化。
func (m *launchMotion) sample(now time.Time) (height float64, done bool) {
	age := max(time.Duration(0), now.Sub(m.started))
	if m.ready {
		// 从屏幕上最后显示的高度向下收尾。即使窗口在上升途中出现，也不会再往上跳。
		if m.landing.IsZero() {
			m.landing, m.from = now, m.height
		}
		elapsed := max(0, now.Sub(m.landing))
		if elapsed >= jumpRelease || m.from == 0 {
			return 0, true
		}
		t := float64(elapsed) / float64(jumpRelease)
		return m.from * (1 - t*t*(3-2*t)), false
	}
	if age >= launchTimeout {
		return 0, true
	}
	phase := float64(age%jumpPeriod) / float64(jumpFlight)
	if phase >= 1 {
		return 0, false
	}
	amplitude := .38 + .18*math.Exp(-1.25*float64(age/jumpPeriod))
	phase += .055 * math.Sin(math.Pi*phase)
	return amplitude * math.Pow(math.Sin(math.Pi*phase), 1.42), false
}

func (s *interfaceState) beginLaunch(id string, now time.Time) *launchMotion {
	id = s.matcher.dockID(id)
	if _, open := s.activity.byID[id]; open || id == "launcher" || id == "downloads" || id == "trash" || transientID(id) {
		return nil
	}
	if s.launches == nil {
		s.launches = make(map[string]*launchMotion)
	}
	m := &launchMotion{started: now}
	s.launches[id] = m
	s.syncActive()
	return m
}

// 从应用面板启动一个尚未固定的程序时，先给它一个临时位置，等窗口出现后沿用这个位置。
func (s *interfaceState) syncActive() {
	ids := s.activeIDs[:0]
	for id := range s.launches {
		if _, known := s.apps[id]; known && !fixed(id) && !slices.Contains(s.pins, id) {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b string) int { return s.launches[b].started.Compare(s.launches[a].started) })
	for _, id := range s.activity.running {
		if s.launches[id] == nil {
			ids = append(ids, id)
		}
	}
	s.activeIDs = ids
}

func (s *interfaceState) advanceLaunches(now time.Time) (dirty, finished bool) {
	for id, m := range s.launches {
		height, done := m.sample(now)
		if done {
			delete(s.launches, id)
			finished, dirty = true, true
		} else if m.height != height {
			m.height = height
			dirty = true
		}
	}
	if finished {
		s.syncActive()
	}
	return dirty, finished
}

// 优先保留已显示图标的位置。推荐项变成运行项时，不把鼠标下的图标移到分组开头。
func retainSlots(ids, previous []string) {
	for i, old := range previous[:min(len(previous), len(ids))] {
		if ids[i] == old || old == moreRunning || ids[i] == moreRunning {
			continue
		}
		if j := slices.Index(ids, old); j >= 0 {
			ids[i], ids[j] = ids[j], ids[i]
		}
	}
}
