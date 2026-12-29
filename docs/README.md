# 微光 LumaDock

Windows 10 和 11 上的悬浮 Dock 与应用启动器。用鼠标滑过底栏，图标会随指针依次放大。按 **Ctrl + Alt + 空格**，可以直接搜索并启动本机应用。

[下载最新版](https://github.com/Alan-wang-25/LumaDock/releases/latest) · [查看悬浮动画](./hover-preview.mp4) · [使用说明](./使用说明.md) · [反馈问题](https://github.com/Alan-wang-25/LumaDock/issues)

![微光 Dock 的磨砂底板、固定应用和自动补齐区域](./dock-preview.png)

## 下载与启动

| Windows 电脑 | 下载 |
| --- | --- |
| Intel 或 AMD 64 位处理器 | [LumaDock-x64.zip](https://github.com/Alan-wang-25/LumaDock/releases/latest/download/LumaDock-x64.zip) |
| ARM 64 位处理器 | [LumaDock-arm64.zip](https://github.com/Alan-wang-25/LumaDock/releases/latest/download/LumaDock-arm64.zip) |

1. 在 Windows「设置 → 系统 → 关于」查看系统类型。更新前请先退出旧版。
2. 解压对应版本，双击其中的程序。微光使用 Go 和 Win32 原生窗口，无需管理员权限或 WebView2。
3. 单击底栏第二个图标打开应用面板。右击应用可固定到 Dock，拖动图标可调整顺序。

当前发布包未签名，Windows 可能提示未知发布者。可用 PowerShell 运行 `Get-FileHash .\LumaDock-x64.zip -Algorithm SHA256`，与 [SHA256SUMS.txt](https://github.com/Alan-wang-25/LumaDock/releases/latest/download/SHA256SUMS.txt) 中对应文件的校验值核对。ARM64 用户请替换文件名。

## 自定义桌面

右击 Dock 打开「偏好设置」，可以调整图标大小和底栏最大长度，开启或关闭磨砂玻璃、悬停放大与自动隐藏。

- **自动补齐**优先匹配任务栏中能识别的应用，再从已安装的常用软件中补充。应用较少时底栏会缩短。手动移除的应用仍可在启动器中找到。
- **系统任务栏**默认保留。想只显示一条底栏，可以开启「自动隐藏系统任务栏」。该选项影响所有屏幕，正常退出微光时会恢复原设置。
- **应用面板**支持分类、关键词搜索和键盘选择。安装新应用后，打开面板按 F5 刷新目录。

![应用搜索、分类和固定入口的示例](./preview.png)

预览图和动画使用示例图标与模拟背景。实际图标由 Windows 提供，磨砂效果取决于系统透明设置和桌面合成器。多显示器环境目前只在主屏显示 Dock。

## 本地文件与退出

启动器会将运行副本和偏好设置放在 `%LOCALAPPDATA%\LumaDock`。程序在本机读取 Windows 应用目录和任务栏快捷方式名称，默认不随开机启动。

右击 Dock 或托盘图标选择「退出微光」，也可以按 **Ctrl + Alt + Shift + Q**。删除运行目录前请先退出。遇到任务栏没有恢复等情况，请查看[退出和清理](./使用说明.md#退出和清理)。

## 从源码构建

安装 Go 1.25 或更高版本，在仓库根目录运行以下命令。首次构建需要联网下载 Go 依赖和固定版本的资源编译工具。

```sh
go mod download
go run ./scripts
```

脚本会交叉编译 Windows x64 和 ARM64 版本，在 `dist/` 生成可执行文件、压缩包和 SHA-256 校验清单。每个压缩包包含程序、中文使用说明、MIT 许可证及第三方许可声明。

Windows 程序入口位于 [main_windows.go](../main_windows.go)，原生图形和图标资源位于 [assets](../assets)。[ui](../ui) 提供可独立打开的浏览器交互预览，仅使用样例数据。

## 许可证

项目采用 [MIT 许可证](../LICENSE)。依赖的许可声明见 [ThirdPartyNotices.txt](./ThirdPartyNotices.txt)。预览中出现的第三方应用名称和标志归各自权利人所有。
