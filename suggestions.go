// 从本机应用目录挑选常用入口，合并中英文别名，优先展示任务栏中的应用。
package main

import (
	"regexp"
	"slices"
	"strings"
)

// 同一行中的名称共用一个位置。这里只保留应用名，不根据名称猜测启动路径。
var dockPriority = func() map[string]int {
	ranks := make(map[string]int)
	for i, names := range []string{
		"chrome googlechrome 谷歌浏览器 谷歌chrome", "edge edge浏览器", "firefox mozillafirefox 火狐浏览器",
		"微信 wechat weixin 腾讯微信", "qq 腾讯qq qqnt", "企业微信 wecom", "飞书 lark", "钉钉 dingtalk",
		"chatgpt", "豆包 doubao", "wps wpsoffice wpsoffice个人版", "word", "excel", "powerpoint",
		"日历 calendar", "记事本 notepad", "便笺 stickynotes", "设置 settings", "照片 photos",
		"visualstudiocode vscode", "cursor", "终端 terminal", "网易云音乐 neteasecloudmusic cloudmusic",
		"qq音乐 qqmusic", "spotify", "计算器 calculator", "截图工具 截图和草图 snippingtool snip&sketch",
		"outlook outlooknew outlook新版 邮件 mail", "onenote onenoteforwindows10", "notion", "obsidian",
		"teams teamsfree", "腾讯会议 voovmeeting", "telegram telegramdesktop", "discord", "slack", "zoom zoomworkplace", "whatsapp",
		"figma", "photoshop adobephotoshop", "illustrator adobeillustrator", "画图 paint", "剪映 剪映专业版 capcut",
		"onedrive", "百度网盘 baidunetdisk", "夸克网盘", "阿里云盘", "icloud", "商店 微软商店 应用商店 store",
		"天气 weather msn天气 msnweather", "地图 maps", "时钟 闹钟和时钟 clock alarms&clock", "相机 camera",
		"媒体播放器 音乐 mediaplayer groovemusic", "电影和电视 movies&tv", "视频播放器", "vlc vlcmediaplayer", "potplayer",
		"哔哩哔哩 bilibili", "爱奇艺 iqiyi", "腾讯视频", "录音机 语音录音机 soundrecorder voicerecorder",
		"手机连接 phonelink yourphone 你的手机", "待办 todo", "copilot", "claude", "codex", "deepseek",
		"githubdesktop", "dockerdesktop", "pycharm pycharmcommunityedition", "intellijidea intellijideacommunityedition",
		"sublimetext", "notepad++", "postman", "androidstudio", "blender", "canva", "画图3d paint3d",
		"brave", "opera", "vivaldi", "qq浏览器", "夸克 quark", "steam", "xbox", "clipchamp", "反馈中心 feedbackhub",
		"远程桌面连接 remotedesktopconnection", "任务管理器 taskmanager", "控制面板 controlpanel", "powershell",
	} {
		for _, name := range strings.Fields(names) {
			ranks[name] = i + 1
		}
	}
	return ranks
}()

var (
	appSuffix      = regexp.MustCompile(`(?i)(?:[\s(（_-]+(?:x64|x86|amd64|arm64|(?:32|64)[ -]?(?:bit|位)|v?[0-9]+(?:\.[0-9]+)*|classic|经典版|桌面版|电脑版)[)）]?)+$`)
	appSpaces      = strings.NewReplacer(" ", "", "(", "", ")", "", "（", "", "）", "", "-", "")
	maintenanceApp = regexp.MustCompile(`(?i)uninstall|installer|setup|update|repair|debug|readme|\bhelp\b|卸载|安装|修复|更新|帮助|调试|运行库`)
)

func appKey(name string) string {
	name = appSuffix.ReplaceAllString(strings.TrimSpace(name), "")
	name = appSpaces.Replace(strings.ToLower(name))
	for _, vendor := range []string{"microsoft", "windows"} {
		name = strings.TrimPrefix(name, vendor)
	}
	return name
}

// 只在更新应用目录或修改固定项时计算。即使存在同名快捷方式，也不会补回已移除的应用。
func recommendations(all []application, prefs preferences) []string {
	blocked := make(map[string]bool)
	for _, id := range prefs.Pins {
		blocked[id] = true
	}
	for _, id := range prefs.Excluded {
		blocked[id] = true
	}
	type choice struct {
		id, key string
		rank    int
		taskbar bool
	}
	var items []choice
	usedNames, usedRanks := map[string]bool{}, map[int]bool{}
	for _, app := range all {
		if fixed(app.ID) || app.ID == "" {
			continue
		}
		key := appKey(app.Name)
		rank := dockPriority[key]
		if key == "" || rank == 0 && (!app.onTaskbar || maintenanceApp.MatchString(app.Name)) {
			continue
		}
		if blocked[app.ID] {
			usedNames[key], usedRanks[rank] = true, true
			continue
		}
		items = append(items, choice{app.ID, key, rank, app.onTaskbar})
	}
	slices.SortStableFunc(items, func(a, b choice) int {
		if a.taskbar != b.taskbar {
			if a.taskbar {
				return -1
			}
			return 1
		}
		return a.rank - b.rank
	})
	var ids []string
	for _, item := range items {
		if usedNames[item.key] || item.rank != 0 && usedRanks[item.rank] {
			continue
		}
		ids = append(ids, item.id)
		usedNames[item.key], usedRanks[item.rank] = true, true
		if len(ids) == maxPins {
			break
		}
	}
	return ids
}
