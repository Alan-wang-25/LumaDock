// 为同一产品的快捷方式和窗口选择统一的 Dock 入口，保留每个真实窗口的独立身份。
package main

import "strings"

// 启动器、首页和实际窗口可能使用不同的进程名。只认明确的产品标识，不用图标或网页标题猜测。
func appProduct(name, path, model string) string {
	switch appKey(name) {
	case "微信", "腾讯微信", "微信pc版", "wechat", "weixin":
		return "wechat"
	case "爱奇艺", "爱奇艺视频", "爱奇艺客户端", "爱奇艺视频客户端", "爱奇艺pc版", "爱奇艺播放器", "爱奇艺iqiyi", "iqiyi爱奇艺", "iqiyi", "iqiyivideo", "qiyivideo":
		return "iqiyi"
	case "雷神加速器", "雷神网游加速器", "雷神游戏加速器", "雷神加速器客户端", "雷神加速器pc版", "雷神加速器leigod", "leigod雷神加速器", "leigod", "leigodacc", "leigodaccelerator", "leigodgamebooster":
		return "leigod"
	case "steam":
		return "steam"
	}
	switch strings.ReplaceAll(strings.ToLower(programStem(path)), "_", "") {
	case "wechat", "weixin":
		return "wechat"
	case "qyclient", "qyclient64", "qyplayer", "qyplayer64", "qyplayerclient", "qyfragment", "qykernel", "qyvideo", "qyapp",
		"iqiyi", "iqiyiapp", "iqiyivideo", "iqiyiclient", "iqiyiplayer", "qiyiapp", "qiyivideo", "qiyiclient", "qiyiplayer":
		return "iqiyi"
	case "leigod", "leigod64", "leigodacc", "leigodaccelerator", "leigodclient", "leigodlauncher", "leigodgamebooster", "雷神加速器":
		return "leigod"
	case "steam", "steamwebhelper":
		// 游戏快捷方式也可能指向 Steam.exe，保留它们各自的启动目标。
		if name == "" {
			return "steam"
		}
	}
	dir := strings.ReplaceAll(strings.ToLower(path), "/", "\\")
	if strings.Contains(dir, "\\iqiyi video\\lstyle\\") || strings.Contains(dir, "\\iqiyi video\\iqiyi\\") {
		return "iqiyi"
	}
	if strings.Contains(dir, "\\leigod\\") || strings.Contains(dir, "\\雷神加速器\\") || strings.Contains(dir, "\\leigod accelerator\\") {
		return "leigod"
	}
	model = strings.ToLower(model)
	if model == "iqiyi" || model == "iqiyi.desktop" || strings.HasPrefix(model, "iqiyi.video.") || strings.HasPrefix(model, "qiyivideo_") {
		return "iqiyi"
	}
	if model == "leigod" || strings.HasPrefix(model, "com.leigod.") || strings.HasPrefix(model, "leigod.") {
		return "leigod"
	}
	return ""
}

func shortcutIdentity(a application) string {
	if product := appProduct(a.Name, a.targetPath, a.modelID); product != "" {
		return product
	}
	if a.modelID != "" {
		return "model:" + strings.ToLower(a.modelID)
	}
	// 同一宿主可能启动多个不同的应用，只有名称和目标都一致时才合并快捷方式。
	path := strings.ToLower(a.targetPath)
	if strings.HasSuffix(path, ".exe") {
		return "target:" + path + "\x00" + appKey(a.Name)
	}
	return ""
}

func windowProduct(w appWindow) string {
	if w.path == "" || strings.EqualFold(programStem(w.path), "ApplicationFrameHost") {
		return appProduct(w.title, w.path, w.modelID)
	}
	return appProduct("", w.path, w.modelID)
}
