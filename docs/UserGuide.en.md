# LumaDock 0.3.3 user guide

[中文使用说明](https://github.com/Alan-wang-25/LumaDock/blob/main/docs/使用说明.md) · The Chinese guide is also available as `README.txt` in the ZIP.

LumaDock adds a floating dock to the bottom of your primary display. It keeps your wallpaper and desktop icons in place. On a fresh install, the Windows taskbar stays visible and automatic startup is off.

The app uses Simplified Chinese. This guide includes the labels you'll see on screen.

## Install or update

1. Open **Settings → System → About** in Windows 10 or 11. Check **System type**. Download the **x64** ZIP for a 64-bit Intel or AMD PC, or **ARM64** for a Windows PC with an ARM64 processor.
2. Download the matching ZIP and `SHA256SUMS.txt` from the [same release](https://github.com/Alan-wang-25/LumaDock/releases). The executables are unsigned, so Windows may display an unknown publisher warning. In PowerShell, run `Get-FileHash .\LumaDock-x64.zip -Algorithm SHA256` in your download folder. Use the ARM64 filename if appropriate. If the hash differs from the matching entry, discard the download.
3. If you're upgrading, quit the old version with **Ctrl + Alt + Shift + Q** and wait for it to exit. Your pins and appearance settings carry over. If you previously enabled taskbar auto-hide in LumaDock, read the taskbar section below before upgrading.
4. Extract the ZIP. Double-click `LumaDock-x64.exe` or `LumaDock-arm64.exe`. You can run it as a standard user without WebView2. Icons load in batches as Windows supplies them.
5. Once the dock appears, you can move or delete the extracted folder. The launcher runs a copy from `%LOCALAPPDATA%\LumaDock\LumaDock.exe`. Press **Win + R**, paste that path and press **Enter** to start it again.

## Top status bar

Right-click the dock and open **偏好设置 → 顶部状态栏** (Preferences → Top status bar). The bar defaults to **纯黑** (solid black). Select **磨砂** (frosted glass) for a translucent dark background. Blur depends on Windows transparency settings.

| Mode | Behavior |
| --- | --- |
| 跟随任务栏 (Follow taskbar) | The default. The bar appears once LumaDock successfully hides the Windows taskbar with **持续隐藏系统任务栏**. Windows auto-hide alone does not trigger this mode. |
| 始终显示 (Always show) | Keep the bar visible even with the Windows taskbar in place. |
| 关闭 (Off) | Hide the bar and release its reserved space. Dock and taskbar settings stay unchanged. |

On your primary display, maximized windows leave about 30 logical pixels for the top bar and a separate strip for the dock by default. A full-screen foreground app hides both. Leaving full screen restores the bar. If it fails to appear, select the desired mode again in Preferences. Quitting normally releases both reserved areas.

| Click | Action |
| --- | --- |
| White Windows logo or 开始 (Start) at the far left | Open the Windows Start menu while the taskbar is hidden. Narrow displays show just the logo. |
| Colored squares, app name or 窗口 (Windows) | Open the launcher, list the current app's windows or list all recognized windows. Pick a title to switch or restore. |
| 显示 (Display), or right-click an empty part of the bar | Change the style, show or hide battery information, open Preferences, restore the Windows taskbar or quit. |
| Input indicator | Request a keyboard layout for the foreground app. Some apps ignore requests. Use **Win + Space** if needed. The indicator may stay the same when you switch between English and Chinese within one input method. |
| Bluetooth icon beside Wi-Fi | Check Bluetooth power and use the switch. Select **添加或管理蓝牙设备** (Add or manage Bluetooth devices) or right-click the icon to open Windows Bluetooth settings. |
| Network, speaker or Control Center | Open Control Center. Right-click the network or speaker icon on the bar for Windows network or sound settings. |
| Battery | Check charge, power source and remaining time when available, or open power settings. Systems without a detected battery omit this item. |
| Date and time | Open the calendar. Use the arrow keys to change months, **Home** to return to this month and **Esc** to close the popup. |

### Control Center

Click the Control Center icon on the right of the top bar. The switches are on the right of the first three rows. Click a name on the left for details or settings.

| Control | Action |
| --- | --- |
| Wi-Fi | Toggle the Wi-Fi radio, even when Ethernet is connected. Click **Wi-Fi** to choose a network in the Windows list. Right-click for Wi-Fi settings. |
| 蓝牙 (Bluetooth) | Toggle Bluetooth. Click the name, then **添加或管理蓝牙设备** to connect or pair devices in Windows. Turning Bluetooth off disconnects Bluetooth mice, keyboards and headphones. |
| 飞行模式 (Airplane mode) | Toggle Windows airplane mode. This can disconnect you. Windows may remember separate Wi-Fi and Bluetooth preferences for airplane mode. Each switch reflects its own system state. |
| 声音输出 (Sound output) | Click the heading or device name and select a connected speaker, headset or display. A check mark identifies the default playback device. For more than six devices, use the scroll wheel, arrow keys or page buttons. Click the back arrow or press Backspace to return. |
| Volume | Drag the slider to change the master volume or click the speaker to mute or unmute. Right-click the slider or select **声音设置** (Sound settings) below the device list for Windows settings. |

Changing playback output leaves microphone settings and dedicated communications devices alone. Apps set to use a particular output may continue playing there. Connect a Bluetooth headset in Windows before selecting it as an output.

Windows may ask for permission the first time you switch Wi-Fi or Bluetooth. LumaDock requests the current Wi-Fi name and signal only while Control Center is open. It does not probe internet access or save network names. Some Windows 11 versions require location permission. If the name is unavailable, you may see **已连接** (Connected). Windows handles passwords and Bluetooth pairing.

Click the relevant name to open Windows settings if an adapter is missing, multiple adapters of the same kind are present or Windows restricts direct switching. The system interfaces for airplane mode and default audio output can vary by Windows version. Check Windows settings if LumaDock cannot confirm the change.

To access third-party tray icons, press **Ctrl + Alt + Shift + T** to restore the Windows taskbar. The top bar only shows selected system indicators.

## If a window does not appear

- **Starting LumaDock again** brings up the launcher if LumaDock is already running. A quick restart may take a moment while the previous copy exits. If LumaDock reports that the running copy is unresponsive, press **Ctrl + Alt + Shift + Q** and reopen it.
- **Clicking an app in the main section** checks its windows again. If the last used window has closed, LumaDock looks for another window of the same app before using the original shortcut. Yellow dots only restore existing windows.
- **If a shortcut is missing**, open the launcher and press **F5**. If an update replaced the shortcut, pin the new entry from the launcher. If Windows restores a window behind another app, use **Alt + Tab** to switch to it.

## Change the dock background

Right-click any dock icon and choose **偏好设置** (Preferences). Find **Dock 背景** (Dock background) just below the icon size setting. Click a swatch to apply and save the style immediately. Your icon positions and sizes stay the same.

| On-screen label | Appearance |
| --- | --- |
| 磨砂玻璃 (Frosted glass) | The default. Windows blurs the wallpaper behind the rounded dock while icons stay sharp. |
| 纯透明 (Transparent) | Only icons and status dots remain. The dock has no border, background shadow or dividers. Clicks in the gaps pass through to the desktop or window underneath. |
| 纯白 (White) | A solid white background with rounded corners and light gray dividers. |
| 纯黑 (Black) | A solid black background with rounded corners and white dots under running apps. |
| 经典灰 (Classic gray) | A translucent dark gray background. If you turned off frosted glass in an earlier version, this preserves that look. |

If Windows blur is unavailable, Frosted glass uses a translucent, textured surface. Check **Settings → Personalization → Colors → Transparency effects** on Windows 11. Graphics drivers, Windows versions and remote sessions can affect the result.

## Find and organize apps

Click the four colored squares, the second icon from the left, or press **Ctrl + Alt + Space**. The same icon in the system tray also opens the launcher. If another app owns the shortcut, use either icon.

- Type part of an app name or several words separated by spaces. Use the arrow keys to select an app, **Enter** to open it and **Esc** to dismiss the launcher.
- Choose a category to narrow the results. Categories come from app names. Select **全部** (All) if an app is missing from the category you expected.
- Press **F5** in the launcher after installing an app. LumaDock reads the Windows app catalog and falls back to Start menu shortcuts if necessary. For a portable app, try adding a Start menu shortcut and refreshing.
- Right-click an app and choose **固定到 Dock** (Pin to Dock), or drag it into the pinned section. Drag pinned icons left or right to reorder them. File Explorer, the launcher, Downloads and the Recycle Bin have fixed positions.
- Choose **从 Dock 移除** (Remove from Dock) to remove a pin or suggestion. For a running app, **取消固定（关闭后隐藏）** unpins it and keeps it visible until you close it. **关闭后不再推荐** stops suggestions for that app after you close it. You can still find the app in the launcher and pin it again.

## Understand the dots

| Indicator | Click | Right-click |
| --- | --- | --- |
| No dot | Launch an app with no detected window. | See available pin or suggestion commands. |
| Black dot in the main section (white on a black background) | Return to the most recently used non-minimized window. If all windows are minimized, restore the most recently minimized one. | Choose from every window of this app. |
| Yellow dot to the right of the Recycle Bin | Restore the most recently minimized window. | Choose from this app's minimized windows only. |

For example, minimize a single WeChat window. Its original icon keeps its dot and a second icon with a yellow dot appears on the right. Click either to restore the same window. The yellow icon disappears, and the main icon keeps its dot until you close the last window.

If you minimize several windows of one app, they share one yellow icon. Hover to see the title of a single window or the number of minimized windows. Right-click and select a title to restore a particular window. The menu marks the current window with a check, labels minimized windows **已最小化** and numbers identical titles. Each browser window uses its active tab's title.

If several windows were already minimized when LumaDock started, Windows determines the initial order. Use the right-click menu to choose a specific one. When a section runs out of space, click **…** for the remaining entries.

## Launch animation and full-screen apps

The icon of a newly launched app bounces about once every 0.7 seconds. It settles when LumaDock detects the window or a launch failure. For a slow, background-only or unrecognized app, the animation ends after at most 12 cycles, about 8.4 seconds. LumaDock continues watching for windows. Switching or restoring an existing window does not restart the animation.

An app opened from the desktop, Start menu or another program also appears in the dock. Unpinned apps get temporary positions even with suggestions turned off. Closing the last window removes the temporary entry.

**Maximized windows** such as Word and WPS normally stop above the dock. Windows reserves a strip at the bottom of the primary display based on icon size and display scaling. Hover and launch animations keep the reserved height constant. If you previously enabled **自动隐藏 Dock**, turn it off in Preferences to keep the dock visible.

**Full-screen apps** on the primary display hide both bars and disable edge activation. Leave full screen to restore the layout. **Ctrl + Alt + Space** can open the launcher over a full-screen app.

**Focus mode** helps when an app has no full-screen option. Maximize the app, then press **Ctrl + Alt + Shift + F** or right-click the dock and choose **专注模式（收起上下栏）**. This hides both LumaDock bars and releases their reserved space across apps. The app's own title bar, toolbars and Windows taskbar settings stay unchanged. Repeat the shortcut or open the launcher to leave Focus mode. The mode resets on restart. Its menu item is unavailable if another app owns the shortcut.

If Windows cannot reserve space or a maximized app ignores the work area and covers the dock, move the pointer to the bottom edge of the primary work area to reveal the dock. With the Windows taskbar visible at the bottom, aim just above it. Some custom or borderless windows may be hard to distinguish from full-screen apps.

## Preferences

Right-click the dock or tray icon and choose **偏好设置** (Preferences). You can also use the three-dot button in the launcher's upper-right corner. Choose **完成** (Done) to return to the launcher.

| On-screen label | What it controls |
| --- | --- |
| Dock 最大长度 | Maximum dock width. The default is 92% of the primary work area. Use − or + for 50–96%, or **自适应** for automatic sizing. |
| 图标大小 | Preferred icon size. LumaDock removes suggestions first, then shrinks icons if space is still tight. |
| Dock 背景 | Select frosted glass, transparent, white, black or classic gray. |
| 顶部状态栏 | Choose when to show the top status bar and select solid black or frosted glass. |
| 自动补齐应用 | Fill spare space with suggested apps. Turning this off keeps running and minimized apps visible. |
| 悬停放大 | Magnify nearby icons as you move the pointer. Pause over an icon to see its name, even with magnification off. |
| 持续隐藏系统任务栏 | Keep Windows taskbars and the system tray hidden on all displays. See recovery steps below. |
| 自动隐藏 Dock | Release the dock's reserved space and collapse to a handle when the pointer leaves. Move to the bottom edge of the work area to reveal the dock, even when a maximized window hides the handle. |
| 开机自启动 | Start LumaDock when the current Windows user signs in. |
| 深色应用面板 | Use a dark theme for the launcher and preferences. |
| 刷新应用 | Reload the list of installed apps. |
| 退出微光 | Quit LumaDock and restore the previous taskbar settings. |

On the first successful scan, LumaDock can pin up to eight apps. It prioritizes recognizable Windows taskbar shortcuts and then common installed apps. Suggestions use local app names and shortcuts. LumaDock leaves your Windows pins and usage history alone.

## Start at sign-in

Enable **开机自启动** in Preferences. This adds a `LumaDock` entry under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` pointing to the working copy. Disabling the option removes that entry. Quitting the app leaves the setting in place. If it does not start at the next sign-in, check **Settings → Apps → Startup** in Windows.

## Restore the Windows taskbar

**持续隐藏系统任务栏** hides the taskbar and system tray on every display, including when the pointer reaches the screen edge. This applies to upgrades that carried over the old taskbar auto-hide option. The dock itself appears only on the primary display.

1. Press **Ctrl + Alt + Shift + T** or right-click the dock and choose **恢复原任务栏设置** (Restore previous taskbar settings). This turns off persistent hiding. If the shortcut is unavailable, turn off **持续隐藏系统任务栏** in Preferences.
2. Quitting normally also restores the original settings, including Windows auto-hide if it was already on. If you leave persistent hiding enabled, LumaDock applies it again the next time it starts.
3. While persistent hiding is on, a second LumaDock process runs with `--taskbar-recovery`. It tries to restore the taskbar if the main process exits unexpectedly. If both processes were terminated, reopen LumaDock and select **恢复原任务栏设置**.
4. If the taskbar is still missing, press **Ctrl + Shift + Esc**, right-click **Windows Explorer** in Task Manager and select **Restart**. Then check Windows taskbar auto-hide settings.

## Quit, reset or uninstall

- **Quit** with **退出微光** or **Ctrl + Alt + Shift + Q**. If the shortcut is unavailable, press **Win + R** and run `"%LOCALAPPDATA%\LumaDock\LumaDock.exe" --quit`.
- **Reset dock preferences** by quitting and moving `%LOCALAPPDATA%\LumaDock\settings.json` to a backup location. Start LumaDock again to load defaults. The sign-in option is managed separately.
- **Uninstall** by turning off start at sign-in, restoring the taskbar and quitting. Wait for LumaDock processes to exit in Task Manager, then delete `%LOCALAPPDATA%\LumaDock`. Keep the folder while LumaDock is running. Deleting the extracted download alone leaves the working copy and preferences in place.

## Privacy and limits

Window matching runs locally using Windows events, visible windows, executable paths and app identifiers. Window titles are used for menus and labels and are not saved in preferences. If taskbar recovery fails, LumaDock keeps a `taskbar.restore` marker for a later attempt.

Apps that run only in the tray or background may have no detectable window. Windows can restrict switching to elevated apps or system windows. Specialized launchers can also make matching unreliable. This version has been cross-compiled and checked with simulated window states. Testing on physical Windows PCs is still pending.
