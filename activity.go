// 将桌面窗口映射到应用，识别最小化、占满工作区和全屏状态，动态入口不写入固定项。
package main

import (
	"fmt"
	"image"
	"slices"
	"strings"
)

type appWindow struct {
	handle                      uintptr
	pid                         uint32
	appPID, parentPID           uint32
	title, class, path, modelID string
	minimized                   bool
}

func sameWindow(a, b appWindow) bool {
	// 仍能通过进程辨认的窗口只变更标题时，保留悬停动画和当前布局。
	if a.path != "" && a.class != "ApplicationFrameWindow" {
		a.title, b.title = "", ""
	}
	return a == b
}

type windowActivity struct {
	byID               map[string]appWindow
	groups             map[string][]appWindow
	minGroups          map[string][]appWindow
	icons              map[string]string
	launched           map[uint32]string
	running, minimized []string
}

const (
	moreRunning    = "windows:running"
	moreMinimized  = "windows:minimized"
	maxWindowGroup = 8
	maxDockItems   = maxPins + 4 + 2*maxWindowGroup
)

func transientID(id string) bool {
	return strings.HasPrefix(id, "windows:")
}

func minimizedID(id string) string {
	return "windows:min:" + id
}

func shellSurface(class string) bool {
	switch class {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "NotifyIconOverflowWindow", "MultitaskingViewFrame", "XamlExplorerHostIslandWindow", "Windows.UI.Composition.DesktopWindowContentBridge", "DV2ControlHost",
		"#32768", "tooltips_class32", "IME", "MSCTFIME UI", "SysShadow", "Windows.UI.Input.InputSite.WindowClass":
		return true
	}
	return false
}

// 允许用隐藏窗口管理主界面的软件，也允许无标题的自绘窗口。排除菜单、工具条和附属弹窗。
type windowTraits struct {
	explicitApp, tool, noActivate, visibleOwner bool
	titled, framed, minimized                   bool
	width, height                               int
}

func (w windowTraits) isApplication() bool {
	if w.explicitApp {
		return true
	}
	if w.tool || w.noActivate || w.visibleOwner {
		return false
	}
	if w.minimized {
		return true
	}
	if w.width < 16 || w.height < 16 {
		return false
	}
	return w.titled || w.framed || w.width >= 160 && w.height >= 96
}

func coversWorkArea(frame, work image.Rectangle, tolerance int) bool {
	return !frame.Empty() && !work.Empty() && work.Inset(tolerance).In(frame)
}

type windowMode uint8

const (
	windowNormal windowMode = iota
	windowFilled
	windowOverDock
	windowFullscreen
)

// 任务栏和顶栏都隐藏时，工作区可能和屏幕一样大。最大化窗口的隐形边框还会超出屏幕。
// 结合客户区和系统最大化样式，避免把 Word 等普通办公窗口当成全屏游戏。
func windowCoverage(frame, client, work, monitor, reserved image.Rectangle, tolerance int, maximizedFrame bool) windowMode {
	if coversWorkArea(frame, monitor, tolerance) && (client.Empty() || coversWorkArea(client, monitor, tolerance)) &&
		!(maximizedFrame && coversWorkArea(work, monitor, tolerance)) {
		return windowFullscreen
	}
	if coversWorkArea(frame, work, tolerance) {
		// 部分应用自行计算最大化尺寸。允许系统边框越界，只有内容明显侵占 Dock 才启用底边唤出。
		if reserved.Empty() || !client.Empty() && client.Max.Y > reserved.Min.Y+4*tolerance {
			return windowOverDock
		}
		return windowFilled
	}
	return windowNormal
}

func programStem(path string) string {
	i := strings.LastIndexAny(path, `\/`)
	name := path[i+1:]
	if len(name) > 4 && strings.EqualFold(name[len(name)-4:], ".exe") {
		name = name[:len(name)-4]
	}
	return name
}

// 先比较应用标识和快捷方式的目标路径，名称匹配只作回退。
type windowMatcher struct {
	model, path, name map[string]string
	family            map[int]string
	primary           map[string]string
	products          map[string]string
}

func (m windowMatcher) dockID(id string) string {
	if preferred := m.primary[id]; preferred != "" {
		return preferred
	}
	return id
}

// 固定项优先，其次是推荐区实际选中的快捷方式。只合并 Dock 入口，不修改用户的固定顺序和启动目标。
func newWindowMatcher(apps []application, preferred []string) windowMatcher {
	m := windowMatcher{
		model: map[string]string{}, path: map[string]string{}, name: map[string]string{},
		family: map[int]string{}, primary: map[string]string{}, products: map[string]string{},
	}
	rank := make(map[string]int, len(preferred))
	for i, id := range preferred {
		rank[id] = len(preferred) - i
	}
	add := func(keymap map[string]string, key, id string) {
		if key != "" && (keymap[key] == "" || rank[id] > rank[keymap[key]]) {
			keymap[key] = id
		}
	}
	identities := make(map[string]string)
	for _, a := range apps {
		if fixed(a.ID) {
			continue
		}
		if key := shortcutIdentity(a); key != "" {
			identities[a.ID] = key
			add(m.products, key, a.ID)
		}
	}
	for _, a := range apps {
		if fixed(a.ID) {
			continue
		}
		id := a.ID
		if primary := m.products[identities[id]]; primary != "" && primary != id {
			m.primary[id] = primary
			id = primary
		}
		add(m.model, strings.ToLower(a.modelID), id)
		if strings.HasSuffix(strings.ToLower(a.targetPath), ".exe") {
			add(m.path, strings.ToLower(a.targetPath), id)
		}
		key := appKey(a.Name)
		add(m.name, key, id)
		if group := dockPriority[key]; group > 0 && (m.family[group] == "" || rank[id] > rank[m.family[group]]) {
			m.family[group] = id
		}
	}
	return m
}

var processAliases = map[string]string{
	"msedge": "edge", "code": "vscode", "winword": "word", "powerpnt": "powerpoint",
	"wxwork": "wecom", "systemsettings": "settings", "msteams": "teams", "olk": "outlook",
	"applicationframehost": "", "winstoreapp": "store", "photosapp": "photos", "microsoft.photos": "photos",
	"calculatorapp": "calculator", "screenclippinghost": "snippingtool", "mspaint": "paint",
	"microsoftstickynotes": "stickynotes", "msclock": "clock", "cloudmusic": "neteasecloudmusic",
	"wps": "wpsoffice", "et": "wpsoffice", "wpp": "wpsoffice", "lark": "飞书", "weixin": "wechat",
}

func (m windowMatcher) exact(w appWindow) string {
	if w.class == "CabinetWClass" || w.class == "ExploreWClass" {
		return "files"
	}
	if id := m.products[windowProduct(w)]; id != "" {
		return id
	}
	if id := m.model[strings.ToLower(w.modelID)]; id != "" {
		return id
	}
	return m.path[strings.ToLower(w.path)]
}

func (m windowMatcher) byName(w appWindow) string {
	stem := strings.ToLower(programStem(w.path))
	if alias, ok := processAliases[stem]; ok {
		stem = alias
	}
	if stem == "settings" {
		return "settings"
	}
	key := appKey(stem)
	if id := m.name[key]; id != "" {
		return id
	}
	if id := m.family[dockPriority[key]]; id != "" {
		return id
	}
	// 不从文档名猜测进程身份，仅为没有可用身份的宿主窗口匹配完整应用名称。
	if stem == "" {
		return m.name[appKey(w.title)]
	}
	return ""
}

// Shell 返回的进程比名称猜测更可靠。托管应用使用内容进程关联启动，切换窗口仍用外层句柄和 PID。
func (s *interfaceState) matchWindow(w appWindow, launched map[uint32]string) string {
	pid := w.appPID
	if pid == 0 {
		pid = w.pid
	}
	direct := s.matcher.dockID(s.activity.launched[pid])
	var child string
	for id, motion := range s.launches {
		if motion.pid == 0 {
			continue
		}
		// 启动进程或它创建的主窗口都能结束动画。窗口有自己的应用标识时仍保留原归属。
		switch motion.pid {
		case pid:
			direct = id
		case w.parentPID:
			child = id
		default:
			continue
		}
		motion.ready = true
	}
	if id := s.matcher.exact(w); id != "" {
		return id
	}
	if _, known := s.apps[direct]; !known {
		if id := s.matcher.byName(w); id != "" {
			return id
		}
		// 一些启动器创建子进程显示主窗口。只有无法独立识别时才继承其入口。
		direct = child
	}
	if _, known := s.apps[direct]; known && pid != 0 {
		launched[pid] = direct
		return direct
	}
	return ""
}

// 未注册到开始菜单的便携应用也可能为每个窗口单独创建进程。
func (w appWindow) temporaryID() string {
	if product := windowProduct(w); product != "" {
		return "windows:product:" + product
	}
	switch {
	case w.modelID != "":
		return "windows:model:" + strings.ToLower(w.modelID)
	case strings.EqualFold(programStem(w.path), "ApplicationFrameHost"):
		return fmt.Sprintf("windows:frame:%x", w.handle)
	case w.path != "":
		return "windows:exe:" + strings.ToLower(w.path)
	default:
		return fmt.Sprintf("windows:app:%d", w.pid)
	}
}

func (s *interfaceState) setWindows(windows []appWindow) {
	for id := range s.apps {
		if transientID(id) {
			delete(s.apps, id)
		}
	}
	state := windowActivity{
		byID: map[string]appWindow{}, groups: map[string][]appWindow{}, minGroups: map[string][]appWindow{},
		icons: map[string]string{}, launched: map[uint32]string{},
	}
	previous := make(map[string]bool, len(s.activity.running))
	for _, id := range s.activity.running {
		previous[id] = true
	}
	for _, w := range windows {
		id := s.matchWindow(w, state.launched)
		if id == "" {
			id = w.temporaryID()
			name := programStem(w.path)
			if name == "" || strings.EqualFold(name, "ApplicationFrameHost") {
				name = w.title
			}
			if name == "" {
				name = "未命名窗口"
			}
			if _, known := s.apps[id]; !known || !w.minimized {
				s.apps[id] = application{ID: id, Name: name, targetPath: w.path}
			}
		}
		// 主区表示应用仍在运行。即使所有窗口都已最小化，也保留一个应用入口。
		if len(state.groups[id]) == 0 && id != "files" && !previous[id] && !slices.Contains(s.pins, id) {
			state.running = append(state.running, id)
		}
		state.groups[id] = append(state.groups[id], w)
		if w.minimized {
			// 右侧按应用分组，窗口句柄只用于菜单选择，不再决定图标数量。
			mid := minimizedID(id)
			if len(state.minGroups[mid]) == 0 {
				state.icons[mid] = id
				state.minimized = append(state.minimized, mid)
			}
			state.minGroups[mid] = append(state.minGroups[mid], w)
			continue
		}
		last := s.activity.byID[id]
		if _, chosen := state.byID[id]; !chosen || last.handle == w.handle && last.pid == w.pid {
			state.byID[id] = w
		}
	}
	for _, mid := range state.minimized {
		group := state.minGroups[mid]
		orderMinimized(group, s.activity.minGroups[mid])
		state.byID[mid] = group[0]
		id := state.icons[mid]
		// 主区优先切回普通窗口。全部最小化时，两个入口都还原最近最小化的窗口。
		if _, normal := state.byID[id]; !normal {
			state.byID[id] = group[0]
		}
		name := s.apps[id].Name
		if len(group) > 1 {
			name = fmt.Sprintf("%s · %d 个最小化窗口", name, len(group))
		} else if group[0].title != "" {
			name = group[0].title
		}
		s.apps[mid] = application{ID: mid, Name: name}
	}
	// 新出现的应用优先获得有限的显示位置，已有应用保持原来的顺序。
	for _, id := range s.activity.running {
		if _, open := state.byID[id]; open && !slices.Contains(s.pins, id) {
			state.running = append(state.running, id)
		}
	}
	// 记住已经出现过的窗口，避免快速隐藏、切换或最小化时动画再度起跳。
	for id, motion := range s.launches {
		if len(state.groups[id]) != 0 {
			motion.ready = true
		}
	}
	s.activity = state
	s.syncActive()
	s.apps[moreRunning] = application{ID: moreRunning, Name: "更多已打开的应用"}
	s.apps[moreMinimized] = application{ID: moreMinimized, Name: "更多最小化窗口"}
}

// 左键优先回到该应用最近使用的普通窗口，右键列表仍保留稳定的窗口顺序。
func (a *windowActivity) remember(handle uintptr) {
	if handle == 0 {
		return
	}
	for id, group := range a.groups {
		for _, w := range group {
			if w.handle == handle && !w.minimized {
				a.byID[id] = w
				return
			}
		}
	}
}

// 点击时只复查该应用的窗口。上次扫描后窗口可能已经关闭、隐藏到托盘或被还原。
// 发生变化时更新快照，复用正常的分组和最近窗口排序，避免对失效句柄发出切换请求。
func (s *interfaceState) recheckWindows(id string, snapshot []appWindow, probe func(appWindow) (live, minimized bool)) ([]appWindow, bool) {
	group := s.activity.groups[s.iconID(id)]
	changed := false
	for _, w := range group {
		live, minimized := probe(w)
		if live && minimized == w.minimized {
			continue
		}
		i := slices.Index(snapshot, w)
		if i < 0 {
			continue
		}
		if !changed {
			snapshot = slices.Clone(snapshot)
			changed = true
		}
		if !live {
			snapshot = slices.Delete(snapshot, i, i+1)
		} else {
			snapshot[i].minimized = minimized
		}
	}
	if changed {
		s.setWindows(snapshot)
	}
	return snapshot, changed
}

// 最小化前后共用同一张应用图标，避免切换时短暂显示文字占位或重复请求 Shell。
func (s *interfaceState) iconID(id string) string {
	if source := s.activity.icons[id]; source != "" {
		return source
	}
	return s.matcher.dockID(id)
}

func (s *interfaceState) dockIconIDs() []string {
	ids := s.dockIDs()
	for i, id := range ids {
		ids[i] = s.iconID(id)
	}
	return ids
}

func windowGroup(ids []string, limit int, more string) []string {
	if len(ids) <= limit {
		return ids
	}
	return append(ids[:limit-1:limit-1], more)
}

func (s *interfaceState) overflow(id string) []string {
	switch id {
	case moreRunning:
		if i := slices.Index(s.autoIDs, id); i >= 0 && i < len(s.activeIDs) {
			return s.activeIDs[i:]
		}
	case moreMinimized:
		if i := slices.Index(s.minIDs, id); i >= 0 && i < len(s.activity.minimized) {
			return s.activity.minimized[i:]
		}
	}
	return nil
}
