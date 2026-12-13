# UniPac 迁移指南：MyGo 1.0 + 抛弃 Onevra（Kero 风格自建组件库）

本文档规划 UniPac 从 **MyGo `v0.10.0` + Onevra (`v0.2026.19`)** 迁移至 **MyGo `v1.0.0-beta.12` + 自建 Kero 风格 UI 组件库 (`views/kit`)** 的完整方案，作为后续分阶段编码实现的设计基准与验收依据。

---

## 1. 背景与迁移目标

1. **升级 MyGo 1.0 (`v1.0.0-beta.12`)**
   - MyGo 1.0 将原生 `ui` 引擎从每帧重建的**立即模式（Immediate Mode）**彻底重写为**保留式、基于信号（Retained + Signals）**的细粒度响应式引擎，窗口空闲零开销，渲染与内存占用显著改善；Linux 后端升级至 GTK 4.14 + Vulkan。
2. **彻底移除 Onevra (`github.com/oneo-me/onevra/source`)**
   - Onevra 尚未跟进 MyGo 1.0 的破坏性变更。迁移后不再依赖任何第三方 MyGo 组件库，减少上游阻塞。
3. **深度参考 `egoist/kero` 视觉与布局风格**
   - 主窗口与设置窗口均采用 Kero 标志性的 **Wash 渐变画布（叠加窗口 Vibrancy）+ 侧边栏直铺背景 + 右侧浮动圆角卡片（`card`）** 视觉结构。
   - 引入 Kero 的渐变背景预设（Wash），每套预设通过 OKLCH 派生自身协调配色与强调色，**替代现有的独立 Accent 强调色设置**。
   - 核心交互控件（按钮、输入域、弹出菜单、弹窗、设置表面等）深度仿照 Kero 视觉与交互细节，但**必须完全基于 MyGo 1.0 的信号与 `style` 属性 API 重写**，不得照搬 Kero（基于 MyGo 0.9）的即时模式轮询写法，同时剔除 Kero 中与终端/daemon/Ghostty 相关的冗余代码。
4. **保持 UniPac 现有架构与产品功能**
   - 保留现有全部页面（Packages、Outdated、Search、Tasks）、独立 Settings 窗口、包详情弹窗、任务控制台 Dock 以及 `views` → `App` → `backend` 的依赖边界。
   - **移除 `HoldToConfirm`（长按确认）**：破坏性操作（卸载、批量卸载、清空任务历史）保留确认弹窗，改为常规 Danger 按钮点击确认，并清理相关配置项与 UI 设置。
   - **图标集**：保留 Lucide 视觉风格，但彻底脱离 `onevra/source/icons/lucide`，改为项目内嵌轻量 SVG 常量表（仅包含 UniPac 实际使用的约 20 个图标）。

---

## 2. MyGo 1.0 核心 Breaking Changes 与适配规范

> 参考来源：[Introducing MyGo 1.0 beta](https://mygo.run/zh/blog/introducing-mygo-1-0-beta)、[MyGo 1.0 UI 迁移指南](https://github.com/egoist/mygo/blob/main/docs-zh/ui/migration.md)。

### 2.1 核心范式变更对照

| 维度 | MyGo 0.10（旧） | MyGo 1.0（新） |
| --- | --- | --- |
| 视图函数 | `func(c *ui.Context)` 每帧执行 | `func()` 仅在挂载时执行一次；通过 `c := ui.Current()` 获取窗口服务 |
| 元素构造 | `ui.Column(c)`、`ui.Text(c, s)` | `ui.Column()`、`ui.Text(s)`（隐式父栈） |
| 状态存储 | 结构体普通字段、`ui.Local` | `*ui.Signal[T]`（`ui.NewSignal` / `ui.NewSignalFunc`）、`*ui.Memo[T]`、`*ui.Set[K]` |
| 条件与循环 | 视图主体直接写 Go `if` / `for` | `ui.Show(cond, then, else...)`、`ui.For(items, key, row)`、`ui.Dynamic(fn)` / `ui.DynamicOn(key, fn)` |
| 样式系统 | 元素链式方法 `.Padding(16).Bold()` | `s "github.com/egoist/mygo/style"` 属性：`.Style(s.Padding(16), s.FontWeight(s.Bold))`，用 `s.Of(...)` 复用 |
| 交互态样式 | `if el.Hovered() { el.Background(...) }` | `s.Hover(...)`、`s.Pressed(...)`、`s.Focused(...)`、`s.FocusVisible(...)`、`s.Disabled(...)`、`s.Checked(...)` |
| 事件处理 | 轮询 `if btn.Clicked()` / `.Submitted()` | 回调 `.OnClick(fn)`、`.OnSubmit(fn)`、`.OnPointer(fn)`、`.OnKey(fn)`、`ui.Shortcut(mods, key, fn)` |
| 输入控件绑定 | 传指针 `ui.TextInput(c, &draft)` | 传信号 `ui.TextInput(draft)`、`ui.Checkbox(on, label)`、`ui.Switch(on, label)` |
| 元素引用与生命周期 | `ui.Handle` + `.Bind(&h)`、`OnUnmount` | `ui.Element` 伴随挂载周期存活，用 `.Ref(&el)`、`ui.Effect`、`ui.OnCleanup` |
| 后台更新 UI | 修改结构体字段 + `win.Invalidate()` | 在 goroutine 前保存 `c := ui.Current()`，用 `c.Post(func() { sig.Set(...) })` 或 `win.Update(...)` 更新信号（**注意：`win.Invalidate()` 仅重绘，不会重跑视图**） |
| 渐变填充 | `el.LinearGradient(grad)` | `el.Style(ui.GradientFill(ui.LinearGradient{...}))` |
| 虚拟化表格/列表 | `ui.Table(c, &state, cols, n, fn)` | `ui.Table(items, keyFn, cols, cellFn).Sort(orderSig).Select(selSig)` |
| 富文本 / ANSI | `ui.RichText(c, spans...)` | 声明式 `ui.RichText(func() { ui.Text(...) })`；数据驱动段用 `ui.Spans(spans)`，`ui.Span` 样式移入 `Style: s.Of(...)` |
| 更新器插件 | `github.com/egoist/mygo/plugins/updater/native` | 已合并并移除子包，直接 `mygo.Use(updater.Plugin)` |

### 2.2 必须规避的静默变更与陷阱

1. **在视图主体中直接调用 `sig.Get()`**：视图只运行一次，直接 `.Get()` 会导致不再响应后续变化（untracked read）。应将信号传给支持响应式的属性/控件（如 `ui.Textf("%d", sig)`、`ui.Text(sig)`、`s.Dynamic(func() s.Attr { ... })`），或包裹在 `ui.Show`/`ui.For`/`ui.Dynamic`/`ui.Effect` 中；有意只读一次用 `sig.Peek()`。
2. **禁止在处理器或绑定中创建元素**：在 `OnClick` 或 goroutine 中调用 `ui.Box()` 等会直接 panic，必须通过改信号驱动 `ui.Show`/`ui.For`/`ui.Dynamic`。
3. **切片/映射信号**：`ui.NewSignal` 要求 `comparable`；切片、map 或含它们的 struct 必须用 `ui.NewSignalFunc(init, equal)`（`equal` 可传 `nil` 表示每次 `Set` 通知）。
4. **元素专属方法必须在 `.Style(...)` 之前调用**：`ui.TextInput(sig).Placeholder(...).OnSubmit(...).Style(...)`、`ui.Image(src).Fit(...).Style(...)` 等，因为 `.Style(...)` 返回泛化的 `ui.Element`。
5. **自定义绘制 `Draw`**：
   - `Draw` 内**不追踪信号**，须用 `sig.Peek()` 读取，并在 `ui.Effect` 中调用 `el.Repaint()` 触发重绘。
   - `p.Stroke(r, c, radius, width)` 已改为 `p.Border(r, c, width, radius)`（**width 与 radius 参数顺序互换**）。
   - `p.After(d)` 改为 `p.RepaintAfter(d)`；连续动画用 `p.RepaintNext()`。
   - `ui.Matrix` 零值会压扁图形，变换须从 `ui.Identity` 或 `ui.Translation`/`ui.Rotation` 开始。
6. **同名但语义变更的符号**：
   - `ui.Effect` 现为响应式副作用（原着色器效果改为 `ui.ElementEffect`）。
   - `ui.Placement` 现为浮层定位 `{Side, Align, Offset}`（原时间线位置改为 `ui.TweenPlacement`）。
   - `ui.Transition` 现为元素样式动画（配合 `ui.Animate(&ui.Transition{...})` 与 `s.Enter(...)`/`s.Exit(...)`）。
   - `c.After(d)` 现为 `c.After(d, fn)`（返回取消函数）。
7. **测试验证**：`ui.NewTester(viewFunc, w, h)` 中 `w, h` 为 `float32`，指针坐标方法接收 `ui.Point{X, Y}`。所有 UI 测试结束时应统一断言：
   - `len(tt.Untracked()) == 0`
   - `len(tt.StaticEffects()) == 0`
   - `len(tt.OwnedWrites()) == 0`

---

## 3. 视觉体系与 Kero 风格自建组件库（`source/views/kit`）

### 3.1 渐变背景（Wash）与色彩系统

深度参考 `egoist/kero/theme.go`，在 `source/views/kit/theme.go` 中实现统一视觉主题：

- **5 套内置 Wash 预设**（浅色/深色成对，克制柔和，强调色 chroma 约 0.11–0.13）：
  - `amber`（默认：浅暖奶杏 → 陶土橙）、`mist`（冷雾蓝）、`sand`（暖米砂 → 铜棕）、`slate`（冷雾灰 → 靛蓝灰）、`paper`（素纸近白）
  - 全部以 UniPac 的橙为主打，浅色卡片纯白、深色卡片中性炭灰，不抢内容。
  - 旧版本保存的其它预设值（含已移除的粉紫、青绿预设）回退到默认 `amber`，窗口照常打开。
- **双层渐变画布（`Backdrop`）**：
  - 根容器应用 `base` 垂直/斜向 `ui.LinearGradient`（窗口开启 `Vibrancy` 时各 stop 叠加 `0.95` alpha，透出微弱桌面材质）。
  - 顶层主 `Row` 叠加右上角柔和 `glow` `ui.LinearGradient`。
- **OKLCH 协调派生色板（`Palette`）**：
  - 每套 Wash 携带 `tone{hue, tint, vivid, accent}`，按当前浅/深色自动派生 `Accent`、`AccentHover`、`AccentPressed`、`AccentText`、`Card`（主卡片底色）、`CardBorder`、`CardShadow`、`CardShadow2`、`Sidebar`、`RowHover`、`RowSelTop`/`RowSelBottom`（选中胶囊渐变）、`RowSelBorder`、`TableRaised`（任务表选中行的浮起底色）、`SheenTop`/`SheenBottom`（按钮/输入框的顶光与底影）、`RaiseInner`（顶部 1px 内高光）、`RaiseShadow`/`RaiseLift`（贴地影 + 浮起影）、`RowShadow`、`Control`、`ControlHover`、`Divider`、`Text`、`TextMuted`、`TextFaint`、`Success`、`Warning`、`Danger`、`Overlay`、`Popover` 等令牌。
  - 将派生的 `Accent`、`Selection`、`Focus` 等同步注入 MyGo `ui.Theme`（通过 `ui.Themed` 或窗口主题绑定），确保原生控件与自定义控件视觉完全统一。
- **配置变更**：
  - `config.Config` 将 `Accent string` 替换为 `Background string`（JSON 字段 `background`，空值默认 `"amber"`）。
  - 保留 `Theme`（`""` 跟随系统 / `"light"` / `"dark"`）。
  - 读取旧版 `unipac.json` 时自动忽略已废弃的 `accent` 与 `hold_to_confirm` 字段，保证平滑升级。

### 3.2 整体布局结构（主窗口 & 设置窗口）

参考 `egoist/kero/view.go` 与 `settings_view.go`，保持 UniPac 现有功能结构不变：

- **主窗口（`kit.SidebarShell`）**：
  - 无原生标题栏分割（`TitleBarHiddenInset` / 跨平台自绘窗口控制区）+ `Vibrancy`。
  - 整窗铺设 `Backdrop` 渐变画布。
  - **左侧边栏（默认宽 230 DIP，可拖拽调整 200–320 DIP，双击手柄复位；`Cmd+B` 或顶部行尾按钮收起/展开）**：
    - 直接铺在渐变背景上，无割裂底色。
    - 顶部预留 `60 DIP`（`topBar = 2 * barMid`）避让 macOS 红绿灯并支持拖拽窗口，行尾放收起按钮。
    - 导航项采用 Kero 风格圆角行（`rowH = 34`，悬停 `RowHover`，选中呈微浮起的陶瓷胶囊：`kit.Pill` 的上下渐变面（`RowSelTop` → `RowSelBottom`）、1px 内顶高光 `RaiseInner`、贴地影 `RaiseShadow` 与浮起影 `RaiseLift`）：Packages、Outdated（右侧角标计数）、Search、Tasks（右侧活跃任务数）。
    - 底部固定 App 分组：Settings 入口（点击或 `Cmd+,` 打开独立设置窗口）。
  - **右侧主内容区**：
    - 围绕 `cardGap = 8 DIP` 呼吸边距，包裹在圆角浮动卡片（`Radius(12)`、`Card` 底色、`CardBorder` 1px 细边 + 双层柔阴影 `CardShadow` / `CardShadow2`）中。
    - 卡片顶部 `44 DIP`（`headerH = 2*(barMid - cardGap)`）为可拖拽页头，与左侧红绿灯垂直中线严格对齐，承载页面标题、刷新/任务快捷按钮等。
    - 页面内容区通过 `ui.DynamicOn(pageSig, ...)` 切换，仅对进入页面应用 200ms 淡入上浮（`s.Enter(s.Opacity(0), s.Y(8))` + `ui.Animate(...)`）。
  - **Toast 浮层**：使用 `ui.ToastViewportBase` 固定在右下角，采用 Kero 卡片风格。
- **设置窗口（`kit.SettingsShell` + `kit.Settings`）**：
  - 独立窗口（默认 `760 × 600`，最小 `560 × 440`，`StateKey: "settings"`），同样铺设 `Backdrop` 渐变画布。
  - **左侧导航栏（宽 212 DIP）**：直接铺在渐变背景上，顶部 `Cmd+F` 可聚焦的 Kero 风格搜索框（实时过滤所有分类与设置项），下方分两组：
    - 应用设置：General、Notifications、Tasks、About。
    - 包管理器分组（标题栏右侧带紧凑型“重新检测”图标按钮）：按 `Data.Managers` 动态列出各管理器及彩色品牌 Logo。
  - **右侧设置卡片**：`8 DIP` 边距浮动圆角卡片，内含标题栏 + 滚动分组列表（`SettingsGroup` / `SettingsRow`，支持左右布局与堆叠布局 `Stacked`）。

### 3.3 Onevra → `views/kit` + MyGo 1.0 完整映射表

| 原 Onevra 符号 | 替代方案 | 实现方式与要点 |
| --- | --- | --- |
| `sidebar.Shell` | `kit.SidebarShell` | 参考 Kero `view.go`，封装渐变画布、侧边栏拖拽手柄、右侧浮动卡片、页头与 Toast |
| `plain.Shell` | `kit.WindowShell` | 独立窗口壳（供 Settings 窗口使用），支持渐变画布与 `StateKey` |
| `components.Sidebar` / `SidebarSection` / `SidebarItem*` | `kit.Sidebar` / `kit.SidebarSection` / `kit.SidebarItem` | Kero 风格直铺背景侧边栏、分组标题、选中白卡阴影胶囊、右侧角标插槽 |
| `components.Settings*` | `kit.Settings` / `SettingsCategory` / `SettingsGroup` / `SettingsRow` | 参考 Kero `settings_view.go`，内置跨分类关键词搜索、分组标题+分割线、行级控件/只读事实展示 |
| `components.Button` (Primary/Outline/Ghost/Link) | `kit.Button` / `kit.PrimaryButton` / `kit.DangerButton` / `kit.GhostButton` / `kit.LinkButton` | 基于 `ui.ButtonBase` + `s.Of` 样式包（Kero 浅色微阴影 / 深色顶部微高光质感） |
| `components.IconButton` (Plain/Compact) | `kit.IconButton` / `kit.IconButtonCompact` | 参考 Kero `iconButton`，基于 `ui.ButtonBase` + `s.Hover`/`s.Pressed` |
| `components.HoldToConfirm` / `HoldDanger` | **移除** | 破坏性确认改用常规 `kit.DangerButton` |
| `components.Text` | `ui.Text` / `ui.Textf` + `kit` 字号/色板样式包 | 直接使用 MyGo 1.0 原生响应式文本 |
| `components.TextBox` | `kit.TextField` | 参考 Kero `field` + `ui.TextInputBase`，圆角 7px、内描边、聚焦时 Accent 柔光环 |
| `components.Select` | `kit.Select[T]` | 参考 Kero `popup` + `ui.SelectBase`，胶囊触发器 + 右侧上下箭头圆盘 + 浮层菜单（带勾选标记与高亮） |
| `components.Checkbox` / `components.Switch` | `kit.Checkbox` / `kit.Switch` | 基于 MyGo 1.0 `ui.Checkbox` / `ui.Switch`，叠加 Kero 主题色样式 |
| `components.Badge` (Neutral/Success/Warning/Danger) | `kit.Badge` | 轻量圆角药丸标签（语义色半透明底 + 前景文字/可选图标） |
| `components.Skeleton` | `kit.Skeleton` | 基于 `ui.Box` + `ui.Loop` 透明度呼吸动画的占位条 |
| `components.TableVirtualized` | `kit.Table[T, K]` | 基于 MyGo 1.0 `ui.Table`（自带行虚拟化、列排序、列宽与焦点管理），注入 Kero 卡片内表头/行悬停/选中样式 |
| `components.List` | `kit.List[T, K]` | 基于 MyGo 1.0 `ui.List`（用于版本选择列表等） |
| `components.Dialog` / `parts.Dialog` | `kit.Dialog` / `kit.DialogFor` | 基于 MyGo 1.0 `ui.DialogBase`，遮罩层叠 `glass.Blur{Radius: 8}` + 半透明暗色，面板居中并带淡入缩放过渡（不再需要旧 `centerPanel` hack） |
| `components.Popover` | `kit.Popover` | 基于 MyGo 1.0 `ui.Popover`，面板应用 Kero 浮层圆角/阴影/边框 |
| `components.Tooltip` | `ui.Tooltip` / `kit.Tooltip` | 直接使用 MyGo 1.0 `ui.Tooltip`（或封装统一延迟/样式） |
| `components.Toast*` | `kit.ToastViewport` + `c.AddToast` | 基于 MyGo 1.0 `ui.ToastViewportBase`，右下角堆叠，支持 Info/Success/Error 类型图标与色彩 |
| `onevra/source/icons/lucide` | `source/views/uiassets/icons` | 内嵌 UniPac 实际使用的 ~20 个 Lucide SVG（含 `LICENSE` 声明），通过 `*ui.SVG` 缓存复用 |
| `onevra/source/theme` | `kit.Palette` / `kit.Theme` | Kero Wash 衍生调色板，完全取代 Onevra 主题 |

### 3.4 需内嵌的 Lucide 图标清单（约 20 个）

`Ban`, `Bell`, `Check`, `ChevronDown`, `ChevronUp`, `ChevronsUpDown`（Kero Select 触发器）, `CircleArrowUp`, `CircleFadingArrowUp`, `Clock`, `Copy`, `Download`, `GitBranch`, `Info`, `ListTodo`, `Loader`, `Package`, `RefreshCw`（如需）, `Search`, `Settings`, `Tag`, `Trash`, `X`。

---

## 4. UniPac 逐模块改造清单

| 模块 / 文件 | 改造要点 |
| --- | --- |
| `go.mod` / `go.sum` | `github.com/egoist/mygo` 升至 `v1.0.0-beta.12`；移除 `github.com/oneo-me/onevra/source` |
| `source/main.go` | 移除 `updaternative` 导入，改为 `mygo.Use(updater.Plugin)` |
| `source/backend/config/` | `Accent` → `Background`（默认 `"amber"`，校验合法 Wash 列表）；移除 `HoldToConfirm` 字段与读写方法；旧 JSON 兼容测试 |
| `source/app.go` | `About()` 移除 onevra 模块版本读取；`Accent`/`SetAccent` → `Background`/`SetBackground`；移除 `HoldToConfirm`/`SetHoldToConfirm` |
| `source/locales/` | 更新 `en.json` / `zh-CN.json`：添加背景预设标签文案、移除长按确认文案，重新生成 `catalog_gen.go` |
| `source/views/uiassets/` | 新增 `icons/` 子包内嵌 Lucide SVG；保留 `marks/` 管理器彩色品牌 Logo（适配 `ui.Image(func() ui.ImageSource { ... })`） |
| `source/views/kit/` | **新建**：实现 `theme.go`、`shell.go`、`controls.go`、`dialog.go`、`table.go`、`settings.go`、`toast.go` 及对应单元测试 |
| `source/views/inventory/` | 引入信号字段（或提供 `Signal` 访问器：`RowsSig`、`ManagersSig`、`RefreshingSig`、`BusySig` 等），保持 `inventory` 不反向依赖页面与 `kit` |
| `source/views/parts/` | 迁至 MyGo 1.0 + `kit`：`Cell`、`ManagerLabel`、`VersionMark`、`LoadingBar`（用 `p.RepaintNext()`）、`Placeholder`、`ActionSlot`、`PackagePage` 详情弹窗；删除旧 `dialog.go` 中的 Onevra `centerPanel` 适配 |
| `source/views/ansi/` | ANSI SGR 渲染迁至 `ui.Spans`（`ui.Span{Text, Style: s.Of(...)}`），移除旧 `RichText(c, spans...)` |
| `source/views/dock/` | Console Dock 迁至信号（展开态、高度信号）+ `.OnPointer` 顶部边缘拖拽调整高度 + 双击折叠 |
| `source/views/flight/` | 飞行动画图标迁至 `ui.NewAnimated` / `ui.Timeline` + `ui.Element.Bounds()` |
| `source/views/list/` | Installed / Outdated 页面迁至响应式信号（搜索词、管理器筛选、排序、多选 `*ui.Set`、详情弹窗信号）、`kit.Table`；移除 `HoldToConfirm` |
| `source/views/search/` | Search 页面及版本选择弹窗迁至信号、`kit.Table`、`kit.List`、`kit.Dialog` |
| `source/views/tasks/` | Tasks 页面迁至信号（任务列表、筛选、选中任务、输出行信号）、`kit.Table`、`dock`、`ansi` |
| `source/views/settings/` | 使用 `kit.Settings` 重写设置表面：General（Appearance + Kero Wash 渐变背景选择器 + Language + AutoScan + LogLevel + Proxy，移除 HoldToConfirm）、Notifications、Tasks、About、动态 Managers 分类 |
| `source/views/shell.go` & `settings_window.go` | 使用 `kit.SidebarShell` 与 `kit.WindowShell` 组装双窗口；后台任务结果通过 `c.Post` / `win.Update` 写入信号取代 `win.Invalidate()` |
| `source/views/internal/testui/` & `*_test.go` | 适配 MyGo 1.0 `ui.Tester`，在公共辅助中强制断言 `Untracked()`、`StaticEffects()`、`OwnedWrites()` 为空 |
| `AGENTS.md` & `.agents/ARCHITECTURE.md` | 迁移完成后更新架构说明与约束（移除 Onevra 规则，补充 MyGo 1.0 信号规则与 `views/kit` 规范） |

---

## 5. 分阶段实施计划与 `pi` Agent CLI 执行方案

为控制改动风险、确保每步都能通过编译与单测，建议拆分为 **6 个阶段**，每个阶段完成后运行完整验证再进入下一阶段。

### 阶段划分

- **Phase 0：依赖升级与后端/配置清理**
  - 升级 `go.mod` 至 `github.com/egoist/mygo@v1.0.0-beta.12`（暂保留旧视图或创建独立提交），修改 `main.go`（`updater.Plugin`）、`backend/config`（`Background` 替代 `Accent`，移除 `HoldToConfirm`）、`app.go` 与 `locales/`。
  - 验证：`backend/...` 与 `locales/...` 全部测试通过。
- **Phase 1：构建 `views/uiassets/icons` 与 `views/kit` 基础组件库**
  - 内嵌所需 Lucide SVG 图标。
  - 实现 `views/kit`：Kero Wash 调色板与双层渐变 `Backdrop`、`SidebarShell`、`WindowShell`、`Button`/`IconButton`/`TextField`/`Select`/`Checkbox`/`Switch`/`Badge`/`Skeleton`/`Dialog`/`Popover`/`ToastViewport`/`Table`/`List`/`Settings`。
  - 编写 `views/kit` 自身 `ui.Tester` 单元测试，验证无 `Untracked`/`StaticEffects`/`OwnedWrites`。
- **Phase 2：迁移共享层（`inventory`、`parts`、`ansi`、`dock`、`flight`、`testui`）**
  - 将 `inventory.Data` 接入信号同步机制。
  - 迁移 `parts`、`ansi`、`dock`、`flight`、`internal/testui` 及其测试，完全脱离 Onevra。
- **Phase 3：迁移业务页面（`list`、`search`、`tasks`）**
  - 逐页重构为 MyGo 1.0 信号视图 + `views/kit` 控件，移除 `HoldToConfirm`。
  - 迁移并跑通三页所有单元测试。
- **Phase 4：迁移 `settings` 与主/设置窗口壳（`shell.go`、`settings_window.go`）**
  - 使用 `kit.Settings` 与 `kit.SidebarShell` / `kit.WindowShell` 串通整套应用。
  - 删除 `go.mod` 中的 `github.com/oneo-me/onevra/source`，执行 `go mod tidy`。
- **Phase 5：全量验证、桌面实测与文档同步**
  - 运行全量检查（见下节）。
  - 在 macOS 桌面环境实测 `go tool mygo dev`：检查渐变背景（浅/深色及全部 Wash 预设）、侧边栏拖拽与胶囊选中态、浮动卡片圆角/阴影、表格滚动与排序、包详情弹窗模糊遮罩、设置窗口 `Cmd+F` 搜索、任务控制台 Dock 拖拽与 ANSI 着色。
  - 更新 `AGENTS.md` 与 `.agents/ARCHITECTURE.md`。

### `pi` Agent CLI 调用方式

开始编码实现时，按阶段调用本机 `pi` CLI，指定 `deepseek-free` 模型组与中等思考强度：

```sh
pi --model magpie/group/deepseek-free --thinking medium -p "<阶段任务指令，引用 @docs/MIGRATION.md>"
```

- 每次调用聚焦单个 Phase（或 Phase 内的 1–2 个子包），在 prompt 中明确要求：
  1. 严格遵循 `@docs/MIGRATION.md` 与 `@AGENTS.md`。
  2. 参考 MyGo 1.0 响应式/样式 API，严禁保留 0.x 轮询写法。
  3. 完成后执行该包测试与 `go tool mygo vet .`。

### 验收标准

每个阶段结束（以及最终收尾）必须全部通过：

```sh
gofmt -l .
CGO_ENABLED=0 go test ./...
CGO_ENABLED=1 go test -race ./...
go tool mygo vet .
```

且确认：
1. `go.mod` 与全仓库源码不再引用 `github.com/oneo-me/onevra`。
2. 所有 `ui.Tester` 测试断言 `tt.Untracked()`、`tt.StaticEffects()`、`tt.OwnedWrites()` 均为 0。
3. 视觉与交互在桌面端实测符合 Kero 渐变画布 + 浮动卡片风格且无布局溢出。

---

## 6. 迁移前后性能评测流程与基准

### 6.1 可复现评测流程

在仓库根目录依次执行以下命令，记录迁移前（`MyGo v0.10.0 + Onevra`）与迁移后（`MyGo 1.0 + views/kit`）的同口径指标：

```sh
# 1. 构建耗时与未裁剪二进制体积
/usr/bin/time -p bash -c 'CGO_ENABLED=0 go build -o /tmp/unipac-bench ./source'
ls -lh /tmp/unipac-bench

# 2. 裁剪后发布二进制体积
CGO_ENABLED=0 go build -ldflags="-s -w" -o /tmp/unipac-bench-stripped ./source
ls -lh /tmp/unipac-bench-stripped

# 3. UI 视图层全量无缓存测试耗时
/usr/bin/time -p bash -c 'CGO_ENABLED=0 go test -count=1 ./source/views/...'

# 4. 启动日志耗时 + 运行时 CPU / 物理内存采样（启动后分别在扫描期与空闲稳态采样）
/tmp/unipac-bench > /tmp/unipac-bench.log 2>&1 &
PID=$!
# 从日志首行 "logging initialized" 到 "updating package cache" 计算启动就绪耗时
ps -o pid,rss,%cpu,etime -p "$PID"
top -l 3 -s 2 -stats pid,cpu,mem,rsize -pid "$PID"
```

### 6.2 实测对比表

实测环境：macOS（本机），迁移前与迁移后均采集于 2026-12-13。

| 指标 | MyGo `v0.10.0` + Onevra（迁移前） | MyGo `v1.0.0-beta.12` + `views/kit`（迁移后） | 变化 |
| --- | --- | --- | --- |
| `CGO_ENABLED=0 go build ./source` 耗时 | `6.78s`（冷缓存，user `18.79s`） | `1.45s`（热缓存，user `1.07s`） | 增量构建大幅缩短 |
| 调试二进制体积（未裁剪） | `32 MB` | `39 MB` | `+7 MB` |
| 发布二进制体积（`-ldflags="-s -w"`） | `22 MB` | `26 MB` | `+4 MB` |
| `go test -count=1 ./source/views/...` 耗时 | `7.38s`（`views` `2.77s`、`parts` `1.58s`、`settings` `1.32s`、`list` `1.18s`） | `1.95s`（`views` `0.65s`、`parts` `0.31s`、`settings` `0.56s`、`list` `0.50s`，含新增 `kit`/`icons`） | **快 3.8×（−74%）** |
| 启动至窗口就绪（日志初始化 → 7 个管理器探测完成并开始缓存刷新） | `~1.50s`（`19.892` → `21.392`） | `~1.33s`（`14.412` → `15.739`） | **−11%** |
| 运行时 CPU（启动后约 10s 采样） | `10.3% – 13.9%` | **`0.0%`** | **几乎归零** |
| 运行时物理内存（`top` MEM / `ps` RSS） | `107 – 110 MB`（RSS `~137 – 141 MB`） | **`58 MB`**（RSS `~119.5 MB`） | **`top` MEM −46%** |



