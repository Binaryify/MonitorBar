<p align="center"><img src="resources/icon.png" width="128" alt=""></p>

<h1 align="center">MonitorBar</h1>

<p align="center">macOS 菜单栏 / Windows 托盘里的显示器管理工具，一份 Go 代码，两端原生界面。<br>
A menu bar (macOS) and tray (Windows) app to manage your monitor — <a href="#english">English</a></p>

<p align="center"><a href="https://awesomemygo.dev/apps/monitorbar"><img src="https://awesomemygo.dev/badge.svg" alt="Listed on Awesome MyGo"></a></p>

<p align="center">
<img src="docs/screenshots/overview.png" width="270" alt="概览">
<img src="docs/screenshots/modes.png" width="270" alt="分辨率">
<img src="docs/screenshots/activity.png" width="270" alt="屏幕时间">
</p>

## 为什么做这个

REDMI 显示器不支持 DDC/CI。

Mac 上常见的显示器工具（MonitorControl、BetterDisplay、Lunar 等）都靠 DDC/CI 控制显示器，所以在 REDMI 显示器上切换不了输入源，也调不了音量。

不过 REDMI 显示器内置澎湃 OS，开机时会在局域网提供一个遥控接口。MonitorBar 通过这个接口切换输入源（包括 DP 和 USB-C）、调节音量，不依赖 DDC/CI。软件调光、色温、分辨率、屏幕时间这些通用功能也一起做了进去，并且有 Mac 和 Windows 两个版本：两台电脑接在同一台显示器上时，在任意一台上都能一键切到另一台。

MonitorBar 只在 REDMI 显示器 G Pro 27U 2026 上测试过，不保证在你的显示器上能正常工作：不同型号的接口、信号源编号可能不一样。如果不能用，可以借助 AI 编程工具来适配：先运行 `MonitorBar --probe` 看看它识别到了什么，再让 AI 参照下面的[适配其他显示器](#适配其他显示器)一节修改代码。

## 功能

| 分页 | 功能 |
| --- | --- |
| 概览 | 当前分辨率与刷新率、**切换输入源**、软件亮度、**显示器音量**、场景（日间 / 阅读 / 观影 / 夜间） |
| 画面 | 场景、**跟随 MacBook 内屏亮度**、**按时间自动切换白天 / 夜晚场景**、色温（减少蓝光）、一键恢复、**亮度与音量快捷键** |
| 分辨率 | 当前模式、**一键切换 4K 160Hz / 1080p 320Hz**（澎湃 OS 双模显示器）、刷新率切换，HiDPI（仅 macOS，含系统设置里没有的）与标准分辨率列表 |
| 屏幕时间 | 今日亮屏与使用时长，最近 7 天柱状图 |

- **切换输入源、调音量不需要 DDC/CI**：澎湃 OS 显示器（如 REDMI 显示器 G Pro 27U 2026）在局域网提供遥控接口，MonitorBar 自动发现并使用它。Mac 和 Windows 接在同一台显示器的不同接口上时，两边都能一键切到对方。
- **一键切换 320Hz 竞技模式**：G Pro 27U 这类双模显示器在 4K 160Hz 和 1080p 320Hz 之间切换要换 EDID，原本只能在显示器菜单里操作。连上澎湃 OS 局域网接口时，「分辨率」页一键切换，不用碰显示器；切换后系统会在几秒内重新识别显示器。
- **支持 DDC/CI 的显示器**：自动用 DDC/CI 调硬件背光，切换输入源、调音量，并显示对比度、锐度、RGB 增益等显示器回应的设置。
- **软件调光与色温**通过显卡的 Gamma 表实现，任何连接线、任何显示器都能用。
- **HiDPI 模式**（macOS）：外接显示器在「系统设置」里被略掉的缩放模式（比如 1024×768 按 2048×1536 渲染），MonitorBar 通过 CGS 一并列出，可以直接切换，无需管理员权限或额外的配置文件；切换后读回确认，显示器没接受就保持原模式。每个分辨率组先列 3 种，点「显示其余 N 种」展开，当前模式显示在「分辨率」页顶部。
- **组合亮度**（支持 DDC/CI 的显示器）：一个滑块管到底，50% 以上调硬件背光，50% 以下背光停在最低、改用软件调光继续压暗，比显示器自身的最低亮度更暗。
- **快捷键**：默认 ⌃⌥↑ / ⌃⌥↓ 调亮度、⌃⌥⇧↑ / ⌃⌥⇧↓ 调音量（Windows 上是 Ctrl+Alt），在「画面」页点一下就能录制新的组合键，或按 Delete 清除；F1–F12 可以单独作为快捷键。显示器的每个输入源也可以录制一个快捷键（默认未设置），按下即切换；多台显示器各自录制，打开「同步」后同一个组合键可以让每台切到各自的输入源。「静音 / 取消静音」同样可以录制（比如 F10），再按一次恢复静音前的音量。「立即熄屏」也可以录制快捷键（默认未设置），松开按键后执行；「熄屏方式」可选**息屏**（系统熄屏，按任意键或移动鼠标唤醒）或**断电**（通过 DDC/CI 关闭当前显示器，REDMI 等澎湃 OS 显示器改按局域网遥控的电源键，按键不会唤醒，再按一次快捷键或电源按钮开启），面板右上角的电源按钮同样按此执行。
- **接管键盘亮度键 / 音量键**（macOS，高级选项）：两个开关可独立设置。开启亮度键后，不按 fn 即可用 F1/F2 调节外接显示器亮度；开启音量键后，声音输出到显示器时可用 F10 静音、F11/F12 调节音量。需要在「隐私与安全性 → 辅助功能」中允许 MonitorBar，没有权限时面板底部会提示，点「去授权」即可；MacBook 内屏的亮度键照常生效，开启「跟随内屏亮度」时亮度键交给跟随功能。
- **跟随内屏亮度**（MacBook + 支持 DDC/CI 的外接显示器）：内屏开启 macOS 自动亮度时，外接显示器的背光随之平滑调节，可设定外接亮度范围；手动调整会保留到内屏亮度下次变化。
- **多显示器**：接了两台及以上显示器时，面板顶部可以切换要管理的显示器，每台各自记住亮度、色温和局域网遥控；打开「同步」后，亮度、色温、场景、音量、静音和切换输入源（含快捷键）同时作用于所有显示器，适合两台显示器一起切到另一台电脑。两台同型号的澎湃 OS 显示器无法自动区分，配对不对时在「⋯ → 局域网遥控」里改。
- **自定义场景**：点「场景」卡片右上角的「+」，把当前亮度、色温及支持的对比度、锐度和 RGB 增益保存成场景（最多 8 个），在「画面 → 我的场景」中重命名或删除；自动切换的白天、夜晚场景也可以选自定义场景。
- **自动切换**：在「画面」里打开后，到了设定的白天、夜晚开始时间就自动切换到对应场景（默认 07:00「日间」、19:00「夜间」，场景可选）。只在时段交替时切换，中途的手动调整会保留到下一次交替。
- **自动更新**：定期检查 GitHub 上的新版本，在更新窗口里显示更新说明，可以安装、跳过这个版本或稍后提醒；更新包经签名校验，只下载变化的部分。
- 显示器不支持的功能不会出现在界面上。
- **输入源联动镜像**（MacBook + 支持 DDC/CI 的外接显示器，默认关闭）：和另一台电脑共用显示器时，切到对方前先让外接显示器镜像内屏，避免 macOS 留着一块看不见的扩展桌面；切回 Mac 后恢复原来的排列和模式。在「画面」页开启并选择两台电脑各自的输入源，限制见 [说明](docs/input-aware-mirroring.md)。
- **键鼠跟随输入源**（一台 Mac + 一台 Windows，默认关闭）：两台电脑共用一台显示器和一套键鼠，在 MonitorBar 里切换输入源后，键盘鼠标跟着画面到另一台，不需要 USB 切换器，设置方法见[下文](#键鼠跟随输入源)。
- **外观**：默认深色，可在「⋯ → 外观」中改为浅色或跟随系统。
- **多语言**：简体中文和英文，跟随系统语言，也可在「⋯ → 语言」中切换。文案在 `locales/` 下（`en.json` 为源语言），改动后运行 `go tool mygo generate` 重新生成 `catalog_gen.go`。
- 单个可执行文件，无 webview，空闲时不占 CPU；中文界面，深色主题。

### 完整画面场景

自定义场景保存硬件亮度、软件调暗、色温，以及显示器支持的 DDC/CI 对比度、锐度和 RGB 增益；输入源、音量、分辨率与刷新率不受影响。每台显示器首次成功完整读取 DDC/CI 时保存独立的持久基线。内置场景保留预设亮度与色温，其余画面控制恢复基线。「恢复默认」恢复整份基线，并非显示器出厂重置。同步开启时，每台显示器恢复自己的基线；未记录或不支持的控制保持不变。旧版场景仍可使用。

### 键鼠跟随输入源

键鼠插在哪台电脑上都可以，按键和鼠标操作经局域网加密传给另一台。两台电脑都要运行 MonitorBar，并在同一网络内。第一次设置时，两台电脑各需要能操作一次（可以临时换插键鼠）：

1. Mac：在「键鼠」页打开开关，允许「辅助功能」权限，记下显示的地址。
2. Windows：打开同一个开关，填写 Mac 的地址，点「连接」。
3. 两边会显示同一个 6 位数字，各点一次「一样，配对」。只需要配对一次。
4. 在两台电脑上各自选好「另一台电脑的输入源」。

之后用面板按钮或输入源快捷键切换，键鼠就会跟随。切回来时，用传过去的键鼠操作另一台的 MonitorBar 即可，建议给两台都录制输入源快捷键。

- 「立即切过去」把画面和键鼠一起切到另一台电脑；页面下方有完整的使用说明。
- 随时按 **Ctrl+Alt+Shift+Esc** 收回键鼠。直接使用另一台电脑自己的键鼠，或者网络断开时，也会自动收回；10 秒内恢复连接会自动接上。
- 切到另一台电脑后，它关机、重启或锁屏，键鼠会先回来；有人在那台电脑上登录（MonitorBar 需要开机自启）或解锁后，键鼠自动再过去，不用来回切换。期间在 Mac 上点过鼠标、切回本机或按了收回快捷键，就不会再过去。
- 只有在 MonitorBar 里切换才会跟随，用显示器的实体按键或遥控器切换时不会，此时可以按一次对应的输入源快捷键，让键鼠跟过去。
- 可以打开「到另一台时互换 Ctrl 与 ⌘」（默认关闭）：打开后，在 Windows 键盘上按 Ctrl+C，到 Mac 上就是 ⌘C。开关对从本机传出去的键盘生效，两台电脑各自设置。
- **锁屏和管理员窗口**：默认情况下，传来的键鼠不能操作 Windows 的锁屏、UAC 弹窗和以管理员身份运行的窗口（例如很多游戏）。遇到锁屏或 UAC 时键鼠会自动回到原来的电脑，登录或解锁后再自动过去。在 Windows 上打开「锁屏和管理员窗口也能用」就没有这些限制，开机后不用先登录也能直接输密码。它会安装后台服务 `MonitorBarInput`（位于 `C:\Program Files\MonitorBar Input`，以 SYSTEM 身份运行，只连接安装时已配对的电脑，不记录按键），安装、移除、更新服务和解除配对时 Windows 会要求管理员确认。卸载 MonitorBar 前请先关闭它；忘了关也会在下次开机时自行移除。
- Mac 有密码框处于输入状态时，macOS 不允许其他程序读取按键。
- 不包含剪贴板和文件共享。

### 普通显示器也能用

不是澎湃 OS、也不支持 DDC/CI 的显示器同样可以用 MonitorBar，只是功能少一些：

| 显示器 | 可用 | 不可用 |
| --- | --- | --- |
| 澎湃 OS 显示器 | 输入源、音量、软件调光、色温、场景、分辨率、屏幕时间 | 硬件背光（除非同时支持 DDC/CI） |
| 支持 DDC/CI 的显示器 | 全部功能，亮度调的是硬件背光 | — |
| 两者都不支持的普通显示器 | 软件调光、色温、场景与自动切换、分辨率与刷新率、屏幕时间 | 切换输入源、调音量、硬件背光、跟随内屏亮度 |

软件调光只是让画面变暗，背光亮度不变，所以调得很暗时对比度会下降。不确定显示器支持哪些通道时，运行 `MonitorBar --probe` 查看。

## 安装

从 [Releases](https://github.com/binaryify/MonitorBar/releases) 或 [CI 产物](https://github.com/binaryify/MonitorBar/actions) 下载：

- **macOS**（Apple Silicon / Intel，macOS 12+）：打开 `.dmg`，把 MonitorBar 拖进「应用程序」。应用没有经过苹果公证，首次打开需右键 → 打开。第一次连接显示器时允许「查找本地网络上的设备」。
- **Windows 10 / 11**：把 `MonitorBar.exe` 和同目录的 `icon.png` 放到任意文件夹（推荐 `%LOCALAPPDATA%\Programs\MonitorBar`）后运行。托盘图标默认在 `^` 溢出区，可拖到任务栏常驻。

开机自启：默认关闭，由用户自己选择开启——面板右上角「⋯」→「登录时启动」，或命令行 `MonitorBar --open-at-login on`（`off` 关闭）。

## 命令行

```bash
MonitorBar --show                 # 启动并打开面板（程序已运行时，再次启动也会打开面板）
MonitorBar --probe                # 打印每台显示器的接口、分辨率、DDC/CI 读数，以及局域网上找到的所有澎湃 OS 显示器
MonitorBar --open-at-login on     # 开机自启（off 关闭）
MonitorBar --update               # 检查并安装新版本
```

## 工作原理

MonitorBar 有三条控制显示器的通道，启动时在后台探测，哪条可用就用哪条：

| 通道 | 能做什么 | 条件 |
| --- | --- | --- |
| 局域网遥控 | 切换输入源、调音量 | 澎湃 OS 显示器，与电脑在同一网络 |
| DDC/CI | 硬件背光、输入源、音量、对比度等 | 显示器支持 DDC/CI（部分需在显示器菜单开启） |
| 显卡 Gamma 表 | 软件调光、色温 | 任何显示器 |

输入源和音量优先走局域网，其次 DDC/CI；亮度有 DDC/CI 时调硬件背光，否则用软件调光。

- **局域网遥控**：澎湃 OS 的 6095 端口提供 `getsources`（信号源列表）、`changesource2`（按编号切换，能切到 DP / USB-C）、`getvolume`、`keyevent`（遥控按键，音量 ±1）。首次启动扫描所在 /24 网段找到显示器，之后记住地址。
- **DDC/CI**：macOS 通过 IOAVService 读写显示器的 I2C 总线（Apple Silicon）；Windows 通过系统的 Monitor Configuration API（dxva2）。输入源列表取自显示器的 MCCS 能力字符串。
- **macOS**：通过 [purego](https://github.com/ebitengine/purego) 调用 CoreGraphics、IOKit、AppKit（无 cgo）。
- **Windows**：通过 `syscall` 调用 user32、gdi32、dxva2、powrprof。

## 平台差异

- **软件调光**：Windows 只接受离标准曲线不远的 Gamma（最暗约 50%），更暗时退到允许的最暗并保留色温比例，面板会提示。macOS 无此限制。退出时两端都会恢复原始曲线。
- **跟随内屏亮度**：仅 macOS（读取 DisplayServices 的内屏亮度），且需外接显示器支持 DDC/CI 背光；Windows 暂不支持。
- **亮屏统计**：macOS 读显示器休眠状态；Windows 以「空闲时长 ≥ 电源计划的关闭显示器时间」推断。
- **面板位置**：从溢出区打开时面板贴在图标上方；拿不到图标位置时（如再次启动程序打开）贴在屏幕右下角。
- 数据保存在 `~/Library/Application Support/MonitorBar`（macOS）或 `%APPDATA%\MonitorBar`（Windows）。

<p align="center"><img src="docs/screenshots/windows.png" width="300" alt="Windows 11 上的面板"><br><sub>Windows 11 上的面板</sub></p>

## 开发

基于 [mygo](https://mygo.egoist.dev/)，需要 Go 1.27+（`go` 会自动下载对应工具链）。

```bash
go tool mygo dev                                         # 开发，改动后自动重启
go test ./...                                            # 无窗口的界面测试与单元测试
MONITORBAR_SNAPSHOTS=docs/screenshots go test -run TestSnapshots .   # 重新生成截图
go tool mygo build -platform darwin/universal,windows/amd64          # 打包两端（可在 Mac 上交叉编译 Windows 版）
```

发布：先在 `CHANGELOG.md` 写好这个版本的说明（更新窗口会显示它），中文在前、英文在后，再推送版本标签。CI 会用仓库 Secret `MYGO_UPDATER_PRIVATE_KEY` 签名更新包，用 `MACOS_CERTIFICATE`（自签名证书，不能更换，否则用户要重新授权辅助功能）签名 macOS 应用，打包 macOS dmg、Windows zip 与更新包，并创建 GitHub Release。

```bash
git tag v1.0.0 && git push origin v1.0.0
```

| 路径 | 职责 |
| --- | --- |
| `main.go` / `app.go` | 入口、托盘图标、弹出面板的尺寸与位置 |
| `store.go` | 状态与动作：只在主线程读写，网络请求在 goroutine 中，结果经 `post` 回到主线程 |
| `panel.go` / `tabs.go` / `widgets.go` / `icons.go` | 界面 |
| `internal/mitv` | 澎湃 OS 局域网接口与发现 |
| `internal/display` | 平台层：显示器信息、分辨率、Gamma、DDC/CI、亮屏与空闲时间 |
| `keyboard.go` / `internal/kvm` | 键鼠跟随输入源：配对与加密连接、两端的键鼠拦截和注入 |
| `internal/inputservice` | Windows 后台服务：在锁屏、UAC 和管理员窗口上共享键鼠，经命名管道听 MonitorBar 指挥 |
| `internal/usage` | 屏幕时间，每 30 秒采样，保留 60 天 |
| `internal/schedule` | 自动切换：按设定时间判断白天或夜晚 |

## 适配其他显示器

先运行 `MonitorBar --probe`，它会打印显示器名称、原生分辨率、DDC/CI 的读数与能力字符串，以及局域网发现结果。再按情况修改：

- **支持 DDC/CI，但某些设置不对**：VCP 编码在 `internal/display/ddc.go`，输入源名称在 `InputName`（个别型号与 MCCS 不一致的，加到 `inputOverrides`），面板显示哪些设置在 `store.go` 的 `controlCatalog`。
- **DDC/CI 没有响应**：先在显示器菜单里找 DDC/CI 开关。macOS 的读写协议在 `internal/display/ddc_darwin.go`，Windows 在 `ddc_windows.go`。注意部分 Mac 的 HDMI 口不传 DDC/CI，可改用 DP 或 USB-C 连接。
- **其他品牌的局域网接口**：参照 `internal/mitv` 写一个新的通道，在 `store.go` 里接入输入源和音量的路由（`sources`、`selectInput`、`setVolume`）。

## 致谢

- [mygo](https://github.com/egoist/mygo)：Go 桌面应用框架
- [LGwebOS-menubar](https://github.com/gabrielgreco1/LGwebOS-menubar)：界面设计的灵感来源
- [DuoInput](https://github.com/Eginn-33/DuoInput)（MIT，© 2026 VIATREE LLC）：「键鼠跟随输入源」的键位表与两端键鼠拦截、注入的实现移植自它，许可证见 [LICENSE-DuoInput](internal/kvm/LICENSE-DuoInput)
- 图标风格参考 [Lucide](https://lucide.dev)

## English

REDMI monitors do not support DDC/CI, so the usual tools (MonitorControl, BetterDisplay, Lunar) cannot switch their inputs. They run HyperOS, though, whose LAN remote API can, DP and USB-C included. MonitorBar manages an external monitor from the macOS menu bar or the Windows notification area. It switches inputs and changes volume over the LAN remote API of Xiaomi HyperOS monitors, or over DDC/CI on monitors that support it (backlight and picture controls too), dims and warms the picture through the gamma table, switches resolutions and refresh rates, and tracks screen time. Monitors with neither HyperOS nor DDC/CI work too, with fewer features: dimming, color temperature, scenes, resolutions and screen time still work, while input switching, volume and hardware backlight do not. It is one Go codebase built with [mygo](https://mygo.egoist.dev/), drawing native UI on both platforms; the Windows build cross-compiles from a Mac. See [Development](#开发) for build commands.


Custom scenes save hardware brightness, software dimming, warmth, and supported DDC/CI contrast, sharpness and RGB gains. Input, volume, resolution and refresh rate stay unchanged. Each display keeps a persistent baseline from its first successful full DDC/CI read. Built-in scenes use their preset brightness and warmth and restore the other picture controls from that baseline. **Restore Defaults** restores the complete captured baseline, not factory settings. With sync enabled, each display restores its own baseline. Missing or unsupported controls stay unchanged, and older scenes remain compatible.

**Keyboard and mouse follow the input** (off by default) lets a Mac and a Windows PC on one display share one keyboard and mouse: switch the input in MonitorBar and they go along, encrypted over the local network. Turn it on under **Keyboard & Mouse** on both computers, enter the Mac's address on Windows, compare the 6-digit code, and choose the other computer's input on each. Ctrl+Alt+Shift+Esc brings them back at any time. Switching with the display's own buttons doesn't move them. To reach the Windows lock screen, UAC prompts and windows running as administrator, turn on the background service on Windows, which is off by default. Parts are ported from [DuoInput](https://github.com/Eginn-33/DuoInput) (MIT).

## 许可证

[MIT](LICENSE)
