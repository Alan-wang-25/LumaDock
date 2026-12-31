# LumaDock

[简体中文](./README.md) · **English** · [User guide](./UserGuide.en.md) · [中文使用说明](./使用说明.md)

LumaDock is a native dock and app launcher for Windows 10 and 11. Press **Ctrl + Alt + Space** to search your apps, or right-click an icon to switch windows by title. By default, maximized windows leave room for the dock. Full-screen apps on the primary display hide it.

[Download](https://github.com/Alan-wang-25/LumaDock/releases/latest) · [Hover animation](./hover-preview.mp4) · [Launch animation](./launch-preview.mp4) · [Report a problem](https://github.com/Alan-wang-25/LumaDock/issues)

![LumaDock showing black dots under running apps and a yellow dot for each group of minimized windows to the right of the Recycle Bin](./window-status-preview.png)

## Get started

| Windows processor | Download |
| --- | --- |
| Intel or AMD, 64-bit | [LumaDock-x64.zip](https://github.com/Alan-wang-25/LumaDock/releases/latest/download/LumaDock-x64.zip) |
| ARM64 | [LumaDock-arm64.zip](https://github.com/Alan-wang-25/LumaDock/releases/latest/download/LumaDock-arm64.zip) |

1. Check **Settings → System → About → System type** in Windows. If you're upgrading, press **Ctrl + Alt + Shift + Q** to quit the previous version. Your pins and preferences carry over.
2. Extract the ZIP and run the included executable. LumaDock uses Go and Win32 and runs without administrator privileges or WebView2.
3. Click the four colored squares to open the launcher. Right-click an app and choose **固定到 Dock** to pin it. Drag pinned icons to rearrange them.

The interface is in Simplified Chinese. The [English guide](./UserGuide.en.md) pairs the on-screen labels with their meanings.

Windows may show an unknown publisher warning because the binaries are unsigned. To check a download, run `Get-FileHash .\LumaDock-x64.zip -Algorithm SHA256` in PowerShell and compare the result with [SHA256SUMS.txt](https://github.com/Alan-wang-25/LumaDock/releases/latest/download/SHA256SUMS.txt). Substitute the ARM64 filename if needed.

## Switch and restore windows

| App icon | Click | Right-click |
| --- | --- | --- |
| No dot | Launch the app. Its icon bounces while the window opens. | Manage pins or suggestions. |
| Black dot (white on a black background) | Return to a visible window, or restore the most recently minimized one if all are minimized. | Choose from all windows for this app. |
| Yellow dot on the right | Restore the most recently minimized window. | Choose from minimized windows only. |

Apps opened from the desktop or Start menu also appear in the dock. If you minimize three browser windows, the browser keeps its dot and gets one yellow-dot icon to the right of the Recycle Bin. Right-click that icon to pick a window by title.

## Top status bar

When LumaDock hides the Windows taskbar, click **开始** (Start) on the left of the top bar to open the Windows Start menu. The colored squares open LumaDock's launcher. Click **窗口** (Windows) to switch between open windows. Maximized windows leave space for the bar. Full-screen apps hide both the bar and the dock.

The right side shows the input language, Bluetooth, network, volume, battery and clock. Click the network, speaker or Control Center icon to toggle **Wi-Fi, Bluetooth and airplane mode**, select the default sound output or adjust volume. Click the Wi-Fi name to choose a network in Windows. Click the clock for a calendar.

Open **偏好设置 → 顶部状态栏** (Preferences → Top status bar) to choose when the bar appears and switch between black and frosted glass. See the [top bar guide](./UserGuide.en.md#top-status-bar) for details.

![Top bar and Control Center preview with sample data and simulated fonts](./topbar-preview.png)

## Customize your desktop

Right-click any dock icon and open **偏好设置 → Dock 背景** (Preferences → Dock background). Choose **Frosted glass, Transparent, White, Black or Classic gray**. Your choice takes effect immediately and is saved automatically. Transparent hides the background, border and dividers. Classic gray keeps the look of the previous version with blur turned off.

![Five dock backgrounds on the same wallpaper](./dock-backgrounds.png)

Preferences also lets you adjust icon size, maximum width, hover magnification and auto-hide. Press **Ctrl + Alt + Shift + F** to toggle Focus mode and temporarily reclaim the space used by both bars.

- **Suggestions** use taskbar shortcuts and installed apps. Open the launcher and press **F5** after installing a new app.
- **Start at sign-in** is optional. Enable **开机自启动** to launch LumaDock when you sign in to Windows.
- **Keep the Windows taskbar hidden** hides the taskbar and system tray on every display. It is off on a fresh install. If you enabled taskbar auto-hide in an earlier version, that setting carries over. Press **Ctrl + Alt + Shift + T** or select **恢复原任务栏设置** to turn it off.

![Launcher with an app search box, categories and pinned apps](./preview.png)

The previews use sample icons and backgrounds. LumaDock gets your icons from Windows. Blur depends on system transparency settings and graphics support. The dock appears on the primary display only.

## Quit or remove LumaDock

The launcher places a working copy and settings in `%LOCALAPPDATA%\LumaDock`. To remove it, disable start at sign-in, then right-click the dock and choose **退出微光** (Quit), or press **Ctrl + Alt + Shift + Q**. Wait for LumaDock to exit before deleting the folder. A normal exit restores the previous taskbar settings. See [taskbar recovery](./UserGuide.en.md#restore-the-windows-taskbar) if you need help.

## Build from source

Install Go 1.25 or later and run these commands from the repository root. The first build needs internet access to fetch Go modules and the pinned Windows resource compiler.

```sh
go mod download
go run ./scripts
```

The script cross-compiles the x64 and ARM64 executables and writes both ZIP files and a SHA-256 checksum list to `dist/`. Each archive includes the app, the English and Chinese guides, the MIT license and third-party notices.

Start with [main_windows.go](../main_windows.go) for the Windows entry point and [assets](../assets) for the native icons. Open [ui/index.html](../ui/index.html) locally for a browser demo with sample data.

## License

LumaDock is available under the [MIT license](../LICENSE). See [ThirdPartyNotices.txt](./ThirdPartyNotices.txt) for dependency licenses. Third-party app names and logos belong to their respective owners.
