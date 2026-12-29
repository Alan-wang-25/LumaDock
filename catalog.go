// 负责本地应用的分类、关键词过滤，以及固定图标的排序和去重。
package main

import (
	"regexp"
	"slices"
	"strings"
)

type application struct {
	ID, Name            string
	pidl                []byte
	parsingName         string
	path                string
	group               string
	onTaskbar           bool
	modelID, targetPath string
}

var categories = []string{"全部", "办公", "开发工具", "社交", "浏览器", "工具", "影音", "创意", "其他"}
var rules = []struct {
	group   string
	pattern *regexp.Regexp
}{
	{"开发工具", regexp.MustCompile(`(?i)pycharm|visual studio|vscode|开发|终端|terminal|powershell|git\b|github|docker|postman|node\.js|idea|android studio|sublime|cursor|zed\b|命令提示|jetbrains|xterminal|python|数据库`)},
	{"社交", regexp.MustCompile(`(?i)聊天|微信|wechat|weixin|^qq$|teams|钉钉|dingtalk|飞书|telegram|discord|slack|zoom|whatsapp|腾讯会议`)},
	{"办公", regexp.MustCompile(`(?i)office|word|excel|powerpoint|outlook|邮件|钉盘|wps|onenote|notion|日历|calendar|便笺|笔记|记事本|notepad|文档|pdf|备忘录|chatgpt|豆包|copilot`)},
	{"影音", regexp.MustCompile(`(?i)音乐|music|视频|播放器|player|spotify|电视|剪辑|剪映|录音|vlc|电影|网易云|哔哩|bilibili|爱奇艺|播客`)},
	{"创意", regexp.MustCompile(`(?i)画图|paint|照片|相机|camera|photo|设计|illustrator|adobe|figma|blender|剪取|截图|snip|画板|canva|绘图`)},
	{"浏览器", regexp.MustCompile(`(?i)chrome|firefox|edge\b|浏览器|brave|opera|vivaldi|browser`)},
	{"工具", regexp.MustCompile(`(?i)工具|系统|设置|文件|压缩|资源|商店|时钟|计算器|安全|控制|地图|天气|管理|远程|电脑|助手|云盘|输入法|闹钟|服务|zip|rar|calculator|explorer|clock|store|windows|onedrive|连接|驱动|下载|回收站`)},
}

func category(name string) string {
	for _, r := range rules {
		if r.pattern.MatchString(name) {
			return r.group
		}
	}
	return "其他"
}

func fixed(id string) bool {
	return id == "files" || id == "launcher" || id == "downloads" || id == "trash" || transientID(id)
}

// 首次成功读取目录时设置默认固定项，用户清空后的空列表和旧版顺序均原样保留。
func (s *interfaceState) setCatalog(apps []application, loaded bool) bool {
	s.all = apps
	s.apps = map[string]application{"launcher": {ID: "launcher", Name: "应用程序"}}
	for _, app := range apps {
		s.apps[app.ID] = app
	}
	s.syncPins()
	if loaded && len(apps) > 4 && s.prefs.Pins == nil && s.prefs.AutoFill && len(s.suggestions) > 0 {
		n := min(8, len(s.suggestions))
		s.prefs.Pins = slices.Clone(s.suggestions[:n])
		s.pins = slices.Clone(s.prefs.Pins)
		s.suggestions = s.suggestions[n:]
		s.filter()
		return true
	}
	return false
}

func ordered(pins []string, id, before string, remove bool) []string {
	if id == before || fixed(id) {
		return pins
	}
	next := make([]string, 0, len(pins)+1)
	for _, p := range pins {
		if p != id {
			next = append(next, p)
		}
	}
	if remove {
		return next
	}
	if len(next) >= maxPins {
		return pins
	}
	index := slices.Index(next, before)
	if index < 0 {
		index = len(next)
	}
	return slices.Insert(next, index, id)
}

func filterApps(all []application, pins []string, group, query string, columns int) ([]string, int) {
	words := strings.Fields(strings.ToLower(query))
	var list []string
	if group == "全部" && len(words) == 0 {
		list = append(list, pins[:min(columns, len(pins))]...)
	}
	first := len(list)
outer:
	for _, a := range all {
		if group != "全部" && a.group != group || slices.Contains(list[:first], a.ID) {
			continue
		}
		lower := strings.ToLower(a.Name)
		for _, word := range words {
			if !strings.Contains(lower, word) {
				continue outer
			}
		}
		list = append(list, a.ID)
	}
	return list, first
}
