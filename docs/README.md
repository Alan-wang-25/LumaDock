# 微光 LumaDock

**简体中文** · [English](./README.en.md) · [使用说明](./使用说明.md) · [English user guide](./UserGuide.en.md)

Windows 10 和 11 上的原生悬浮 Dock 与应用启动器。按 **Ctrl + Alt + 空格** 搜索并启动应用，右击图标按标题切换窗口。Dock 默认常驻，最大化窗口停在它上方。主屏应用进入全屏时，Dock 自动隐藏。

[下载最新版](https://github.com/Alan-wang-25/LumaDock/releases/latest) · [悬停放大](./hover-preview.mp4) · [启动动画](./launch-preview.mp4) · [反馈问题](https://github.com/Alan-wang-25/LumaDock/issues)

![微光 Dock 上的黑点表示应用正在运行，回收站右侧的黄点表示最小化窗口](./window-status-preview.png)

## 下载与启动

| Windows 电脑 | 下载 |
| --- | --- |
| Intel 或 AMD 64 位处理器 | [LumaDock-x64.zip](https://github.com/Alan-wang-25/LumaDock/releases/latest/download/LumaDock-x64.zip) |
| ARM 64 位处理器 | [LumaDock-arm64.zip](https://github.com/Alan-wang-25/LumaDock/releases/latest/download/LumaDock-arm64.zip) |

1. 在 Windows「设置 → 系统 → 关于」查看系统类型。更新前请先按 **Ctrl + Alt + Shift + Q** 退出旧版，已有固定项和偏好设置会保留。
2. 解压对应版本，双击其中的程序。微光使用 Go 和 Win32 原生窗口，无需管理员权限或 WebView2。
3. 单击底栏第二个图标打开应用面板。右击应用可固定到 Dock，拖动图标可调整顺序。

当前发布包未签名，Windows 可能提示未知发布者。可用 PowerShell 运行 `Get-FileHash .\LumaDock-x64.zip -Algorithm SHA256`，与 [SHA256SUMS.txt](https://github.com/Alan-wang-25/LumaDock/releases/latest/download/SHA256SUMS.txt) 中对应文件的校验值核对。ARM64 用户请替换文件名。

## 切换和还原窗口

| 图标状态 | 单击 | 右击 |
| --- | --- | --- |
| 无圆点 | 启动应用，等待窗口时图标会轻跳 | 管理固定项或推荐项 |
| 黑点（纯黑背景下为白点） | 切回普通窗口。全部最小化时，还原最近最小化的窗口 | 按标题选择该应用的任意窗口 |
| 右侧黄点 | 还原最近最小化的窗口 | 只列出该应用的最小化窗口 |

从桌面或开始菜单打开的应用也会显示在 Dock 上。比如微信最小化后，原位图标下的圆点会保留，回收站右侧出现一个黄点图标。同一应用的多个最小化窗口共用一个黄点图标。

## 顶部状态栏

开启「持续隐藏系统任务栏」后，单击顶栏左侧的「开始」可打开 Windows 开始菜单，旁边的彩色方格打开微光启动器。「窗口」菜单可以切换或还原应用窗口。普通窗口最大化时保留顶栏，全屏时上下两栏一起隐藏。

顶栏右侧显示输入法、蓝牙、网络、音量、电量和时间。单击网络、扬声器或控制中心图标，切换 **Wi-Fi、蓝牙、飞行模式**，在「声音输出」中选择默认播放设备或调节音量。单击 Wi-Fi 名称可从 Windows 列表选择网络。单击时间可查看月历。

右击 Dock，打开「偏好设置 → 顶部状态栏」，可以选择「跟随任务栏」「始终显示」或「关闭」，也能切换纯黑和磨砂样式。更多操作见 [顶部状态栏使用说明](./使用说明.md#顶部状态栏)。

![顶栏和控制中心示意图，使用示例数据和模拟字体](./topbar-preview.png)

## 自定义桌面

右击任意图标，打开「偏好设置 → Dock 背景」，可在**磨砂玻璃、纯透明、纯白、纯黑、经典灰**之间切换。选择立即生效并自动保存。纯透明会隐藏整个底框和分隔线。旧版关闭磨砂时的外观保留为经典灰。

![同一张壁纸上的五种 Dock 背景对照](./dock-backgrounds.png)

偏好设置还可以调整图标大小和底栏最大长度，开启或关闭悬停放大与自动隐藏。需要临时腾出上下栏的空间时，可按 **Ctrl + Alt + Shift + F** 切换专注模式。详见[全屏和窗口状态](./使用说明.md#全屏和窗口状态)。

- **自动补齐**优先匹配任务栏中能识别的应用，再从已安装的常用软件中补充。应用较少时底栏会缩短。手动移除的应用仍可在启动器中找到。
- **系统任务栏**默认保留。「持续隐藏系统任务栏」会隐藏所有屏幕的任务栏和托盘。旧版开启了任务栏自动隐藏的用户会沿用该开关。按 **Ctrl + Alt + Shift + T** 或右击 Dock 选择「恢复原任务栏设置」即可关闭。
- **开机自启动**默认关闭。开启后，当前用户登录 Windows 时会自动运行微光。
- **应用面板**支持分类、关键词搜索和键盘选择。安装新应用后，打开面板按 F5 刷新目录。

![应用搜索、分类和固定入口的示例](./preview.png)

预览图和动画使用示例图标与模拟背景。实际图标由 Windows 提供，磨砂效果取决于系统透明设置和桌面合成器。多显示器环境目前只在主屏显示 Dock。

## 本地文件与退出

启动器会将运行副本和偏好设置放在 `%LOCALAPPDATA%\LumaDock`。程序在本机读取 Windows 应用目录和任务栏快捷方式名称，默认不随开机启动。

右击 Dock 或托盘图标选择「退出微光」，也可以按 **Ctrl + Alt + Shift + Q**。正常退出时会恢复原任务栏设置。删除运行目录前请关闭自启动并退出。遇到任务栏没有恢复等情况，请查看 [恢复方法](./使用说明.md#只显示一条底栏)。

## 从源码构建

安装 Go 1.25 或更高版本，在仓库根目录运行以下命令。首次构建需要联网下载 Go 依赖和固定版本的资源编译工具。

```sh
go mod download
go run ./scripts
```

脚本会交叉编译 Windows x64 和 ARM64 版本，在 `dist/` 生成可执行文件、压缩包和 SHA-256 校验清单。每个压缩包包含程序、中文使用说明 `README.txt`、英文使用说明 `README.en.txt`、MIT 许可证及第三方许可声明。

Windows 程序入口位于 [main_windows.go](../main_windows.go)，原生图形和图标资源位于 [assets](../assets)。[ui](../ui) 提供可独立打开的浏览器交互预览，仅使用样例数据。

## 许可证

项目采用 [MIT 许可证](../LICENSE)。依赖的许可声明见 [ThirdPartyNotices.txt](./ThirdPartyNotices.txt)。预览中出现的第三方应用名称和标志归各自权利人所有。
