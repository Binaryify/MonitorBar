# 更新日志

## 1.18.2

- 「键鼠」页：另一台电脑还没连上时，「立即切过去」不能再点，连上后自动恢复。只想先把画面切过去（例如去那台电脑上登录），请用「概览」里的输入源或输入源快捷键，连上后键鼠会自动跟过去

**English**

- Keyboard & Mouse tab: Switch Now is disabled until the other computer is connected. To switch only the picture first, for example to sign in there, use the inputs in Overview or their shortcuts; the keyboard and mouse follow once it connects

## 1.18.1

- 修复：把 Mac 的键鼠切到 Windows 后，在游戏里移动鼠标无法转动视角。Windows 上开着「锁屏和管理员窗口也能用」时，更新后还要在「键鼠」页点一次「更新后台服务」

**English**

- Fixed: with the Mac's keyboard and mouse on Windows, moving the mouse didn't turn the view in games. If "Also on the lock screen and in administrators' windows" is on, also click "Update the service" on the Keyboard & Mouse tab after updating

## 1.18.0

- macOS：更新后不用再重新授权辅助功能。应用改用固定的证书签名，「键鼠跟随输入源」和「接管键盘亮度键 / 音量键」的权限会一直保留。**升级到这个版本时还需要最后授权一次**：点面板底部的「去授权」，再在系统设置里打开 MonitorBar
- Windows：新增「锁屏和管理员窗口也能用」（默认关闭，在「键鼠」页）。打开后，Mac 的键鼠可以直接在 Windows 的开机登录和锁屏界面输密码、点 UAC 弹窗、操作以管理员身份运行的程序（例如很多游戏）；从这些程序切回 Mac 时，键鼠也会跟着走。它会安装一个开机启动的后台服务，安装和移除时 Windows 会要求管理员确认。服务只连接已配对的那台 Mac，不记录按键
- 「键鼠跟随输入源」从「画面」页移到单独的「键鼠」页，状态、设置和使用说明分开显示
- 键鼠跟随输入源：切到另一台电脑后，它重启或锁屏，登录（需要开机自启）或解锁后键鼠会自动跟过去，不用切回来再切过去；期间在 Mac 上点过鼠标，就当作你还在用 Mac，不会过去。两台都要升级到这个版本。没打开上面的选项时，锁屏上输入密码仍要用那台电脑自己的键盘
- macOS：缺少辅助功能权限时，面板每一页的底部都会提示，点「去授权」就会重新请求，不用再到系统设置里手动移除和添加
- 新增更新窗口：发现新版本时先显示更新说明，可以安装、跳过这个版本或稍后提醒，也可以让以后的更新自动安装
- 修复：Windows 上最前面是管理员权限的程序（例如很多游戏）时，切到 Mac 后键鼠仍留在 Windows 且没有提示。现在即使没打开上面的选项，也会先让它退到后面再切，做不到时会说明原因

**English**

- macOS: updates no longer lose the Accessibility permission, as the app is now signed with a certificate of its own. **Updating to this version asks for it one last time**: click Allow at the bottom of the panel, then turn MonitorBar on in System Settings
- Windows: new option "Also on the lock screen and in administrators' windows" (off by default, on the Keyboard & Mouse tab). The Mac's keyboard and mouse can then type the password at the sign-in and lock screens, answer UAC prompts, and use programs running as administrator, as many games do; switching from those back to the Mac takes them along too. It installs a background service that starts with Windows, for which Windows asks for an administrator's consent, as it does to remove it. The service connects to the paired Mac only and records no keys
- "Keyboard and mouse follow the input" moved from the Picture tab to one of its own, with its status, settings and help apart
- Keyboard and mouse follow the input: when the other computer restarts or gets locked, they go back to it by themselves once you sign in (with MonitorBar opening at login) or unlock it, unless you clicked something on the Mac meanwhile. Both computers need this version. Without the option above, typing the password still takes that computer's own keyboard
- macOS: without the Accessibility permission, every tab of the panel says so and offers to ask for it again, with nothing to remove and add by hand
- New update window: shows the release notes of a new version, which you can install, skip or be reminded of later, or have future ones installed automatically
- Fixed: with a program running as administrator in front on Windows, as many games do, switching to the Mac left the keyboard and mouse on Windows without a word. Even without the option above, MonitorBar now moves in front of it first, or says why it could not

## 1.17.0

- 新增「键鼠跟随输入源」（一台 Mac + 一台 Windows，默认关闭）：两台电脑共用一台显示器和一套键鼠，在 MonitorBar 里切换输入源，键盘鼠标就跟着画面到另一台，不需要 USB 切换器。两台都要升级到这个版本，在「画面」页打开开关并核对 6 位数字配对一次；点标题旁的「?」查看使用说明，随时按 Ctrl+Alt+Shift+Esc 收回键鼠。用显示器实体按键切换时不会跟随，也不能操作 Windows 的锁屏、UAC 弹窗和管理员窗口。部分实现移植自 [DuoInput](https://github.com/Eginn-33/DuoInput)
- 修复：Windows 上点托盘图标打开面板时，如果焦点正好被其他窗口抢走，MonitorBar 会闪退

## 1.16.0

- 新增浅色外观：在「⋯ → 外观」里选择浅色、深色或跟随系统，默认仍是深色（#28，感谢 @marktiwnzhao）
- 「接管键盘亮度、音量键」拆成两个开关，可以只接管音量键，把亮度键留给 MacBook 内屏；原来的设置会沿用（#25，感谢 @dingdinglz）
- 新增「输入源联动镜像」（MacBook + 支持 DDC/CI 的外接显示器，默认关闭）：和另一台电脑共用显示器时，切到对方前先镜像内屏，避免 macOS 留着一块看不见的扩展桌面，切回 Mac 后恢复原来的排列和模式；只在部分硬件上验证过，遇到问题欢迎反馈（#24，感谢 @StarryGuli）
- 支持 DDC/CI 的显示器重新连接、暂时读不到能力列表时，保留上次的输入源和快捷键；输入源快捷键改为每台显示器各自录制，打开「同步」后同一个组合键可以让每台切到各自的输入源，未打开时只对面板当前选中的显示器生效，以前录制的仍可使用（#27，感谢 @marktiwnzhao）
- 跟随内屏亮度时，外接显示器的背光变化更快、更平滑；显示器响应慢时不再卡住面板
- 修复：竖屏使用的 4K 显示器被标成 2K，预览图现在按实际方向和比例显示（#29，感谢 @marktiwnzhao）
- 修复：macOS 26 及以上，面板和箭头会随点击菜单栏图标的位置偏移（#30，感谢 @marktiwnzhao 反馈）；升级到 [MyGo 0.11.1](https://github.com/egoist/mygo/releases/tag/v0.11.1)

## 1.15.0

- 新增「立即熄屏」快捷键：在「画面」页快捷键卡片里录制任意组合键（默认未设置），松开按键后关闭显示器（#26，感谢 @KevinD9527）
- 新增「熄屏方式」，快捷键和面板右上角的电源按钮都按它执行：「息屏」（默认）是系统熄屏，所有屏幕一起关闭，按任意键或移动鼠标唤醒；「断电」通过 DDC/CI 关闭当前显示器，打开「同步」时关闭所有显示器，按键不会唤醒，再按一次开启。澎湃 OS 显示器没有 DDC/CI，改用局域网遥控的电源键。部分显示器关闭后不再响应，需要用机身按键开机

## 1.14.2

- 修复：澎湃 OS 显示器在显示电脑画面时 Wi-Fi 会进入省电休眠、不再回应，启动或重新检测时找不到局域网遥控，音量和输入源随之消失；现在会持续尝试最多 8 秒把上次连接的显示器唤醒，扫描局域网时也为刚醒来、回应较慢的显示器多等一会儿

## 1.14.1

- 升级到 [MyGo 0.9.0](https://github.com/egoist/mygo/releases/tag/v0.9.0)：macOS 上原生弹出框跟随应用的浅色/深色外观，隐藏或最小化后再显示的窗口立即绘制；滚动条改为 VS Code 编辑器的样式
- Windows：英文系统上中文统一用一种字体，数字和英文换行正确
- 自动更新：服务器短暂出错时自动重试，更多情况下能看到更新说明

## 1.14.0

- 自定义场景会保存整份画面：除亮度、色温外，还记住显示器回应的对比度、锐度和 RGB 增益；每台显示器首次完整读取 DDC/CI 时保存一份基线，内置场景只恢复自己预设的亮度与色温，其余从基线恢复；「画面」新增「恢复默认」按钮，恢复整份基线（不是显示器出厂重置），打开面板时会重新读一次，反映显示器实体按钮的改动；输入源、音量、分辨率与刷新率不受影响，旧版场景仍可使用（#22，感谢 @StarryGuli）
- macOS 外接显示器可以切到系统设置里没有的 HiDPI 模式：这类缩放模式原本只有 CGS 能看到，现在一并列出并可切换，无需管理员权限；切换在后台进行，读回确认后才算成功，显示器没接受则保持原模式；「分辨率」页每组先列 3 种，点「显示其余 N 种」展开，顶部新增当前模式卡片（#23，感谢 @fimars）

## 1.13.0

- 修复：macOS 选用包含显示器的「多输出设备」作为声音输出时，键盘音量键和静音键无法调节外接显示器；现在会识别组合里正在使用的 HDMI / DisplayPort 显示器（#20，感谢 @Svision）
- 新增「音量步长」：在「画面」页快捷键卡片里设置每次按键调节的音量（1–10，默认 5），键盘音量键和音量快捷键都适用；打开「同步」时，即使当前显示器不能调音量，也会调节能调音量的显示器，并显示它的数值

## 1.12.1

- 升级到 MyGo 0.7.4：macOS 上常驻菜单栏时更省电，空闲唤醒从每秒约 135 次降到 13 次；界面只重绘变化的部分
- 修复：多显示器时，菜单栏面板在你点击的那块屏幕的图标下方打开（macOS 26）
- 修复：自动更新下载偶尔失败（400 Bad Request）
- Go 工具链升级到 1.27.3，包含 `crypto/x509` 安全修复

## 1.12.0

- 支持多台显示器：面板顶部切换要管理的显示器，每台各自记住软件调光、色温与局域网遥控；打开「同步」后亮度、色温、场景、音量、静音和切换输入源（含快捷键）同时作用于所有显示器，自动切换与跟随内屏亮度始终作用于所有显示器；局域网上的多台澎湃 OS 显示器都会被发现，可在「⋯ → 局域网遥控」里为每台显示器指定（#14，感谢 @Svision）
- 新增自定义场景：点「场景」卡片右上角的「+」把当前亮度和色温保存为场景，在「画面 → 我的场景」中重命名或删除，自动切换也能选用；支持 DDC/CI 的显示器会同时记住硬件背光和软件调光，组合亮度压到背光最低以下的画面也能原样恢复（#13，感谢 @lipf1024）
- 修复：软件调光恢复到默认时不再重置其他显示器的 Gamma；Apple Silicon 上按 EDID 为每台显示器找到自己的 DDC/CI 通道，不再总是用第一台外接显示器的

## 1.11.1

- 修复 Windows 笔记本外接显示器时只识别内屏：内屏为主显示器时也会优先管理外接显示器，没有外接屏时才退回内屏，与 macOS 一致（#12，感谢 @LuckyEnough-Z）

## 1.11.0

- 支持 Intel Mac 的 DDC/CI：没有 Apple Silicon 显示协处理器的 Mac（含黑苹果）改走显卡帧缓冲的 I2C 总线，亮度、对比度、音量和输入源切换都能用了，不再提示「显示器未响应」；Apple Silicon 的通道不变（#10，感谢 @pandavid）

## 1.10.0

- 快捷键支持长按：短按调一档，按住约 0.4 秒后连续调节，松手即停，与 macOS 自带亮度键一致；亮度、音量加减都适用
- 新增调节提示：用快捷键或键盘亮度、音量键调节时，菜单栏图标下方弹出小窗显示当前亮度 / 音量数值，1.5 秒后自动消失；「画面」页快捷键卡片可关闭「按键调节时在顶部显示数值」

## 1.9.0

- 新增一键静音：「概览」音量卡片左侧的喇叭按钮静音 / 恢复原音量；「画面」页可为「静音 / 取消静音」录制快捷键（如 F10）；开启「接管键盘亮度、音量键」时，声音走显示器的情况下键盘静音键（F10）也直接静音显示器
- 快捷键列表改为「亮度 −、亮度 +、音量 −、音量 +」的顺序，与键盘上 F1/F2、F11/F12 左减右加一致
- 修复：面板打开时再次点击菜单栏图标会先关闭又立即重新打开，现在点击即关闭

## 1.8.0

- 新增切换输入源的快捷键：「画面」页的快捷键列表里，显示器的每个输入源各有一行，默认未设置，录制后按下即切换到该输入源

## 1.7.0

- 快捷键可以录制单独的 F1–F12，不再必须带 ⌃、⌥ 或 ⌘（Mac 键盘需按住 fn，或在系统设置中把 F1、F2 等键用作标准功能键）
- 新增高级选项「接管键盘亮度、音量键」（macOS）：不按 fn 直接用键盘上的亮度键调外接显示器，声音输出到显示器（HDMI / DP）时音量键调它的音量；需要辅助功能权限，权限失效时面板会提示重新授权
- 支持英文界面：跟随系统语言，也可以在「⋯ → 语言」中切换简体中文 / English；非中文系统默认显示英文
- 升级到 MyGo 0.5.5

## 1.6.0

- 新增「关于 MonitorBar」：在「⋯」菜单中查看当前版本号，并可打开项目主页

## 1.5.0

- 新增 320Hz 竞技模式切换：澎湃 OS 双模显示器（如 G Pro 27U）可在「分辨率」页一键切换 4K 160Hz 与 1080p 320Hz，不用操作显示器菜单（#8）
- 新增组合亮度：支持 DDC/CI 的显示器只用一个亮度滑块，50% 以上调硬件背光，50% 以下背光保持最低、继续用软件调光压暗（#9）
- 新增亮度、音量快捷键：默认 ⌃⌥↑/↓ 调亮度、⌃⌥⇧↑/↓ 调音量（Windows 为 Ctrl+Alt），可在「画面」页重新录制或清除（#9）
- 所有分页与「概览」等高，切换分页不再改变面板高度，内容较长的分页在内部滚动（#9）
- 「画面」页去掉单独的软件调光滑块，统一由「概览」的亮度控制

## 1.4.1

- 修复：改过名、名字里不再有「显示器」的澎湃 OS 显示器不会被局域网发现，输入源和音量不显示；现在名字不匹配时按有没有 DP / USB-C 输入来判断，电视仍然不会被连上（#5）
- 修复：部分 REDMI 显示器固件把 DP 输入报成「DVI」，现在显示为 DP（#6）

## 1.4.0

- 新增跟随 MacBook 内屏亮度：内屏开启自动亮度时，支持 DDC/CI 的外接显示器背光随之平滑调节，可设定亮度范围（#3）
- 修复 Redmi 27 NU：USB-C 输入源被显示为「DP 2」；读回的当前输入源不在列表中时，保留面板里选中的输入源高亮（#2）
- 顶部显示当前模式的刷新率，而不是所有模式里最高的（#2）
- `--probe` 列出输入源名称与编号

## 1.3.0

- 新增版本更新：自动检查新版本，在面板底部提示，一键下载、校验签名并重启到新版本；「⋯」菜单可手动检查更新

## 1.2.1

- 修复：显示器关机时可能误连到同一网络里的小米电视，现在只连接显示器
- 修复：Windows 上托盘图标在溢出区时，切换分页屏幕中间会闪一下

## 1.2.0

- 新增自动切换：按设定时间在白天、夜晚场景之间切换

## 1.1.0

- 新增 DDC/CI：支持的显示器可调硬件背光、切换输入源、调音量与对比度等
- 显示器不支持的功能不再出现在界面上

## 1.0.0

- 首个版本：通过澎湃 OS 局域网接口切换输入源、调音量，软件调光与色温，分辨率与刷新率，屏幕时间
