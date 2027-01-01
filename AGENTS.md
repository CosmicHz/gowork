# AGENTS.md

给在本仓库工作的 agent 的项目导览：实现机制、设计取舍、以及踩过的坑。
偏事实，不重复 README 里面向用户的用法说明。

## 项目形态

- 跨 Windows / macOS / Linux（含 WSL）的项目跳板 + 环境仪表盘。
- 全部逻辑在一个 Go 二进制里（`gowork.exe` / `gowork`），无外部运行时依赖；`go.mod` 要求 Go 1.26.5。
- 五个依赖：`golang.org/x/term`（终端宽度判断）、`golang.org/x/sys`（Windows 控制台、磁盘空间）、
  `github.com/spf13/pflag`（命令行解析）、`github.com/0magnet/lolcat-go`（彩虹主色）与
  `github.com/BurntSushi/toml`（读取 `config.toml`）。
- 代码按领域分包：`cmd/gowork` 只把 `os.Args` 转给 `internal/cli`，其余都在 `internal/` 下（`cli`、`config`、`console`、`project`、`render`、`holiday`、`clone`、`shell`、`platform`）。
- shell 侧只有一层壳：`gowork init <shell>` 打印函数代码（zsh 还带补全），用户在配置里 `eval` / `source`。
  仓库里不存放启动器脚本；`bin/` 是构建产物目录，已被 gitignore。

为什么必须有 shell 侧：子进程改不了父进程的工作目录。gowork 把目标目录写进
`--cwd-file` 指向的临时文件，shell 函数读出来再 `cd` / `Set-Location`。
二进制单独运行时不会切目录；裸参数只用于子命令，项目通过选项指定。

## 术语表

用户可见文案（错误、提示、帮助、README 与 docs/）里同一概念只用一个名字，改文案时对照这里：

- **主工作区**：`config.toml` 的 `workspace` / `GOWORK_WORKSPACE` 指定的根目录。错误信息不要写成「工作区」。
- **附加工作区**：`registry.toml` 的 `[workspaces]` 登记。
- **独立项目**：`registry.toml` 的 `[projects]` 登记，没有共同的根目录。
- **来源**：以上三类的统称；`-s/--scope` 限定来源。帮助与文案用「来源」，不用「范围」
  （仅指 `-s` 的概念；与来源无关的「范围」——如序号的取值范围——是普通汉语，不受此限）。
- **最近项目序号**：`-1`…`-9` 与 `--recent N` 按最近修改排序取第 N 个；与仪表盘「最近活跃」列表同一排序。
  用户可见文案用完整复合「最近项目序号」或短形式「序号」，不用「索引」「编号」——编号会暗示稳定分配的 ID
  （工号、编号 001），而这组序号随目录修改动态变化，语义相反。「索引短选项」只作为内部实现用语
  （指 pflag 注册的 `-1`…`-9` 开关），`complete indexes` 是内部接口名，不改。
  「序号」不能裸用：短形式只在 `-N` 或具体数字就在同一句时使用（如「序号 -1 不接受取值」）；
  概念独立出现时用「最近项目序号」——复合词要自带排序依据，「最近项目序号」优于「项目序号」。
- **裸参数**：不带 `-` 前缀、按出现位置解释的参数（传统 CLI 文档叫「位置参数」）。「位置参数」只在描述
  PowerShell 的 positional parameter 行为时使用（见 shell 模板与坑 8 的上下文）。
- 文案里避免行话直译（「幂等」「getopt 风格」「布尔选项」）与自造词（「覆盖期」「可信源」不加解释）；
  能用行为本身解释的不要发明名词。

## 一次运行的完整链路

1. shell 函数执行 `gowork --cwd-file=<临时文件> --__i-am-a-shell-function <用户参数>`；
   PowerShell 只翻译
   `-Project` / `-IndentSize` / `-Workspace`，其余参数原样透传。
2. `cmd/gowork/main.go`：只调用 `cli.Main(os.Args)`。
3. `cli.Main`：`console.New()`（绑定 stdout/stderr 并开启 VT）→ `runSubcommand` 找
   `init` / `complete` / `prepare` / `config` / `workspace` / `project` 并直接返回 → `config.Load()` →
   `parseWith`（内部先 `checkIndexArgs`，再 `pflag.Parse`）。
4. `cli.Run`：读取主工作区与 `registry.toml` 登记 → `project.Scan` 汇总主区、附加区和独立项目 →
   `render.New(opts, con)`；若参数像仓库地址则按主区或 `--scope` 指定的工作区调用
   `clone.Project(..., con)` 并重扫项目，否则 `Catalog.Resolve`。
5. `render.Renderer.Render`：清屏、窗口标题、logo、仪表盘、格言，最后是提示。
6. 成功才把目标目录写入 `--cwd-file`；退出码 0 时 shell 函数读取并切目录。
7. 失败统一走 `console.Fail`：错误写 stderr，参数错误退出 2，业务错误退出 1；
   **不切换目录**。

注意：生成的函数把 `--cwd-file` 与 `--__i-am-a-shell-function` 放在用户参数之前。
`runSubcommand` 看到标记就直接放弃所有子命令，所以 `work init` / `work complete` /
`work prepare` / `work config` 是**项目名**。
直接运行时选项可以写在子命令前面（如 `gowork -n init sh`），但子命令前后都不能指定项目：
`--project` / `--recent` / `-N` 会直接报错，不会静默丢掉。子命令必须是第一个裸参数，
所以 `gowork my-app init` 报 `my-app` 是未知子命令，`gowork --project init` 里的 init 只是项目名。

## 目录结构

```text
cmd/gowork/            入口，只把 os.Args 交给 internal/cli
internal/
  cli/                 参数解析、索引短选项校验（checkIndexArgs）、编排（Main / Run）、init / complete / prepare / config / workspace / project 子命令
  config/              主配置、registry.toml 登记、工作区解析、缓存目录；平台相关的提示文案
  console/             控制台唯一出口：stdout/stderr、ANSI 颜色与调色板、清屏、窗口标题、失败退出
  fileutil/            用户文件的原子替换写入（WriteFileAtomic；Windows 上目标被占用时短暂重试）
  project/             List、Scan、Catalog.Resolve、IndexPattern、prefixMatches、GitInfo
  render/              仪表盘布局、row / rule / printRecent、宽度计算与截断
  holiday/             接口请求、事件整理与挑选、缓存、节日图标、节气查表、本地预测、"节日"行文案
  clone/               地址识别、仓库名推断与校验、git clone 直连控制台
  shell/               Init（switch）、sh / fish / powershell / zsh 模板（zsh 含补全）
  platform/            ColorEnabled、EnableVT、DiskUsage、TryLockFile（跨平台）
docs/                   用户文档：手动安装与源码构建、项目匹配与边界情况、节假日、shell 集成
install.sh / install.ps1   构建并投放二进制，打印 PATH 与 init 提示；不改用户环境
install_test.sh            安装脚本的配置命令识别、替换与去重测试
.github/workflows/     ci.yml（三平台测试 + shell 预检）、release.yml（v* 标签发布）
```

`internal/platform` 里的平台相关文件：

| 文件 | 内容 |
| --- | --- |
| `console_windows.go` | `EnableVT`（VT + UTF-8 代码页） |
| `console_posix.go` | `EnableVT` 空实现 |
| `disk_windows.go` | `DiskUsage`（`GetDiskFreeSpaceEx` + 盘符） |
| `disk_posix.go` | `DiskUsage`（`statfs` 的 `Bavail` / `Blocks` + 挂载点） |
| `mount_linux.go` | 从 `/proc/self/mounts` 取最长挂载点 |
| `mount_darwin.go` | 用 `Statfs_t.Mntonname` 作为挂载点 |
| `mount_other.go` | 未适配 POSIX 平台的空挂载点 |
| `lock_unix.go` | `TryLockFile`（`flock`，非阻塞） |
| `lock_windows.go` | `TryLockFile`（`LockFileEx`，非阻塞） |
| `lock_other.go` | 未适配平台的空实现，不做跨进程互斥 |

## 行为细节

### 控制台输出

所有控制台通信都走 `internal/console`：仪表盘、帮助、`init` / `complete` 的输出、错误
与 `git clone` 的终端接管都必须经 `Console`，不要在别处直接写 `os.Stdout` / `os.Stderr`。
`Console` 持有两个流与各自的 tty 判定、颜色开关、宽度与主色。`NoColor` / `Width` /
`Transform` 是可直接赋值的配置字段（`Transform` 传 `nil` 即关闭加工），其余运行时状态
（tty 判定、行号、彩虹相位）保持私有，由方法维护。每次运行只有一个实例
（`cli.Main` 构造后传给 render、clone 与子命令），`write` 是行号的唯一更新点：
按写出的换行数维护 `line`，`Line()` 返回下一条输出所在的行号（1 起），
`ClearScreen` 会把它归零（输出被重定向时也一样）。**只允许存在一个 `Console` 实例**：
除 `cli.Main` 外，非测试源码不得调用 `console.New` / `console.NewWith`，也不得直接写
`console.Console{}`；`internal/cli/single_console_test.go` 会扫描源码拦住这类写法。
transform 是通用钩子，
样式、转义、过滤或记录都可以放在这里；内置实现目前只做整段着色，分工按“整段是否同色”
划分：`error` → 红（按 stderr 的 tty）、`banner` / `greeting` / `recent` / `clone` → 主色、
`project` → 白、`rule` → 暗灰、`quote` → 绿、`warning` → 黄；纯空白行跳过。
抽中彩虹时，`quote` 与仪表盘的行内容会跟随主色；行标签始终暗灰（`LabelPaint`），
内容走 `ValuePaint`，调用方不需要判断当前是不是彩虹模式。低磁盘的红色警告是语义色，
不参与彩虹。
`SourceRaw` 用于两类文本：强制不能改动的 `init` / `complete` 输出，以及调用方已经用
`Paint` 自行上色的混色行（明细行、最近活跃条目、克隆地址 / 目标行）。`write` 见到它就
直接写出、不调用 transform。自行上色应尽量避免：能拆成整段同色的部分都交给 transform，
只有同一行里确实需要多种颜色时才用 `Paint` + `SourceRaw`。
`SourceDefault` 用于没有语义归属、但也不需要强制纯文本的输出（目前只有结构空行），
transform 照常执行；它不替代任何已有语义来源，也应尽量少用。`help` 当前不做处理。
主色有一定的概率换成彩虹：需要主色效果时用 `AccentPaint`（抽中彩虹就交给 `lolcat-go`
逐字符上色，否则整段单色），`Paint` 只按调用方传入的颜色上色、不认主色；
`SetAccent` 显式指定颜色会关掉彩虹模式。概率与推进速度来自 `config.toml` 的 `[rainbow]`
（`chance` / `freq` / `spread` / `phase_step`，默认 0.05 / 0.2 / 1.0 / 2.0），由 `cli.Main`
在解析完配置后用 `SetRainbow` 覆盖（`console.RainbowOptions`，默认值引用 `config.DefaultRainbow*`）。
横向速度按 `freq` / `spread` 控制（约 31 个字符一轮），
`phase_step` 让相邻两段纵向错开相位，避免所有行
共用同一条横向渐变。`rainbowOS` 是整次运行共用的起始偏移（相当于 lolcat 的 seed），
纵向相位取当前行号；因此同一行的所有彩色片段颜色一致，换行后才会变化。
**彩色文本必须一次一行**：一次调用写多行时，`lol.String` 内部每行只把偏移 +1
（相当于 0.2 rad），不会走 `rainbow_phase_step`；需要多行就拆成多次调用。
**必须用 `AccentPaint` 表达主色，不要写 `Paint(con.Accent(), ...)`**：后者拿不到彩虹，
也绕开了主色语义；render 里的行优先用 `rowAccent`。
`Transform` 可直接整体替换内置实现，传 `nil` 即关闭加工。
`Source` 按语义分得比模块更细，`Print` / `Println` / `Writer` 每次调用都显式带上来源，
因此可以在同一段里临时换标签：`default`、`banner`、`project`、`greeting`、`recent`、
`quote`、`rule`、`warning`、`clone`、`help`、`raw`、`error`。清屏与窗口标题等控制
序列直接写出，不经过 transform。`Attach` 把 git 子进程直接接到控制台。
终端配置支持热更新：`NoColor` / `Width` / `Transform` 直接赋值，`SetRainbow` 重新抽取彩虹，
`Refresh` 重新探测 tty 与宽度（`Render` 每次输出前都会调用一次），
所以窗口大小变化后不需要重建 Console。`platform.ColorEnabled` 仍是唯一的颜色判定。
测试用 `console.NewWith` 注入 `bytes.Buffer`，不要依赖真实终端。

### 工作区与配置

工作区解析优先级：`--workspace`（临时单目录模式） > `GOWORK_WORKSPACE` > `config.toml` 的 `workspace`；不使用 `--workspace` 时还会加载 `registry.toml` 的附加工作区和独立项目。
配置在 `os.UserConfigDir()/gowork`（Windows `%APPDATA%\gowork`、macOS
`~/Library/Application Support/gowork`、Linux/WSL `~/.config/gowork`）；
缓存（`holiday-cache.json`）在 `os.UserCacheDir()/gowork`（Windows `%LOCALAPPDATA%\gowork`、
macOS `~/Library/Caches/gowork`、Linux/WSL `~/.cache/gowork`）。
没有主工作区时，命名项目仍可从登记来源进入；空项目名和默认克隆仍要求主工作区。
`config set workspace` 在写入时将非空相对路径按设置时的当前目录固化为绝对路径；不改空值。
`registry.toml` 同目录保存 `[workspaces]` 和 `[projects]` 的登记名到绝对路径映射，批量修改失败不部分写入，`config unset --all` 不碰它。

`config.toml` 分两层：顶层 `workspace` / `indent` / `no_color` / `clear_screen` / `quotes`，
其余按仪表盘的行分表——`[match]`（`on_duplicate`）、`[disk]`（`show` / `warn_gb`）、
`[git].show`、`[holiday].show`、`[recent]`（`show` / `limit` / `name_width`）、
`[rainbow]`（`chance` / `freq` / `spread` / `phase_step`）。文件结构由 `fileConfig` 描述，标量与表一律用指针：`nil` 表示没写、保持默认值，
显式 `0/false` 也能覆盖默认值；`fileConfig.apply` 把文件值摊平成运行期的 `Config`，
所以命令行与渲染只看到扁平字段。`Config.Validate()` 拦越界值
（缩进 ≥3、`recent.limit` ≥1、名称宽度 ≥5、磁盘阈值 ≥0、彩虹概率 0–1、
彩虹频率与行距 ≥0、彩虹扩散 >0、格言非空），错误信息带实际值并使用 TOML 写法。
未知键静默忽略；TOML 语法错误与越界值会报错，不静默使用部分配置。
`cli.parseWith` 以配置为默认，`--indent` / `--no-color` 覆盖。

`gowork config` 是普通配置的写入口（`internal/config/edit.go` + `template.go` +
`internal/cli/config.go`）：`list`（默认）/ `get` / `set` / `unset` / `unset --all` /
`path` / `help`。登记使用 `gowork workspace` / `gowork project` 管理，两个命令都支持
`add`、`list`、`path`、批量 `remove` 和 `remove --all`；`path` 只精确查询登记名，移除不删真实目录。
键名直接复用 TOML 写法（`indent`、`disk.warn_gb` 等），类型由 keySpecs
决定，`quotes` 只收 TOML 数组字面量。
写入统一走 `map` 整份重写，不保留注释：`set` / `unset` 读原文件（`readMap` 不校验，
所以能修正已有的非法值）→ 改 map → 编码 → 用**同一份字节**解码并按 `Config.Validate`
校验 → 原子写入。校验对象与实际写出的内容一致，不会出现「校验通过但写出的文件读不回来」；
文件里其它非法项仍会拦住写入（`set` 只能修正在改的那一项）。
首次创建文件时改用 `template.go` 的 `renderTemplate` 输出**带注释的完整默认配置**
（值仍然先经过同一套编码 / 校验）；之后任何 `set` / `unset` 都会重写成无注释的紧凑形式，
所以 README 明确要求用户不要手改配置。
`unset --all` 删除整个配置文件且不解析内容（写坏时也能恢复），默认要求二次确认：
先检查 `os.Stdin` 是终端，再从 stdin 读一行，只有 `y` / `yes`（大小写与首尾空白无关）才算
同意，空输入、EOF 与其它内容都按拒绝处理；非终端环境直接报错（退出 1），避免脚本误删。
显式加 `-f` / `--force` 或 `-y` / `--yes` 时跳过终端检查与确认，直接删除。
参数由 `unsetConfig` 手写解析，开关可写在 `--all` 前后；跳过开关只对 `--all` 有效。
`Config.Validate` 拒绝 NaN / ±Inf，否则比较全部落空，还会写出读不回来的 TOML。
写盘走 `fileutil.WriteFileAtomic`（临时文件 + 替换）；整份文件被删空（所有键都 `unset`）时删除文件。
写盘失败包 `ErrWrite`，CLI 据此退出 1，其余错误退出 2。
`config` 的取值可能长得像索引（如负数），所以 `runSubcommand` 不对它做子命令后的
选项解析，避免误报「不能指定项目」。

### 项目扫描与匹配

- `project.List` 保留单工作区兼容行为；`project.Scan` 扫描主工作区、附加工作区和独立项目。
  工作区只读一级目录，跳过 `.` 开头的隐藏项，文件跳过，符号链接与 junction 指向目录时算项目；
  独立项目只登记路径本身，不扫描子目录。
- `Project` 携带 `Name`、真实 `Path`、`Scope` 和 `Mod`。`Catalog.Projects` 按实际目录去重后用于分配序号，
  `Candidates` 保留可搜索别名。同一目录的多个别名只占一个 `-N`，不同目录的同名项目保留。
- 默认全局按 `ModTime` 倒序；`-N` / `--recent N` 直接取去重后的候选，限定 `--scope` 时只扫描指定范围。
- `Catalog.Resolve`：完整名 → 前缀（大小写不敏感）→ 唯一命中跳转；同区多前缀命中取名字最短，
  跨来源同名按「优先当前来源 / 优先主工作区 / 不自动选择」处理（`match.on_duplicate` 的配置值分别为
  `"current"`、`"main"`、`"error"`）。无法消歧时返回来源、路径和限定写法（如 `-s company api`），不拼完整 `work` 命令。
- `-N` 同名歧义：索引优先，逐项提示来源、路径和按项目名进入的写法；单来源（包括 `-w` 临时工作区）不带 `-s`，多来源或显式范围才带 `-s`。`./`、`../` 等显式相对路径只按调用目录解析，不回退到项目名；`--` 后不按索引或仓库地址解释。
- 空项目名默认回主工作区根目录；限定工作区时回该工作区根目录，独立项目没有共同的根目录。
  主工作区不可用时，命名的附加或独立项目仍可进入。
- `ScopeLabel` 只用于展示，将两个内置范围显示为「主工作区」和「独立项目」。命令示例和补全插入值保持原参数（如 `work -s main`、`work -s standalone editor`）。
- `project.GitInfo`：`.git` 存在（文件或目录都算，兼容 worktree）且 PATH 有 git，才显示分支与
  未提交条目数。`LookPath` 只做一次，之后用绝对路径调用；分支与变更由同一条
  `git status --porcelain=v2 --branch` 给出（`# branch.head` 是分支名，分离头指针时显示
  `detached`，其余 `#` 开头的是元信息，不计入变更数）。

### 命令行参数

- `-1`…`-9` 是不带值的开关：`registerFlags` 用 `BoolVarP` 建九个隐藏选项，解析结果记在
  `Options.index`（下标即序号）。pflag 对 bool 选项自动设 `NoOptDefVal="true"`，所以 `-1`
  不会去抢下一个参数。`-1=5` 这类赋值写法由 `checkIndexArgs` 拒绝。
- `-10` 及以上不再有短选项，改用 `--recent N`。`checkIndexArgs` 在解析前拦下
  `-10`、`-12`、`--12`、`-0`：pflag 会把 `-12` 拆成两个开关，把 `-11` / `-22` 这类
  重复数字静默当成第 1 / 2 个，`-10` 则会报难懂的 `unknown shorthand`。
  提示按“可能是笔误”给出正确写法；选项的值（`-p -12`、`-ni -12`）不参与判断。
- `--recent N` 与 `-N`（1–9）等价；`Project` 仍用 `-N` 字符串表示索引，交给
  `Catalog.Resolve` 处理，因此同名/同前缀提示不受影响。
  `--project`、`--recent`、`-N` 互斥；`--scope` 与 `--workspace` 互斥；`work` 的裸项目名也与这些选择器互斥。
  直接运行 `gowork` 时，未被分发的裸参数由 `parseWith` 报为未知子命令（退出 2）；`-h` 优先。
- pflag 默认 interspersed：`work my-app -n` 与 `work -n my-app` 等价，不需要额外的
  重排；未知选项会在原位置报错，而不是被吞掉。
- 短选项：`-p` / `-i` / `-w` / `-s` / `-c` / `-n` / `-h` 与 `-1`…`-9`。布尔项可组合
  （`-ni 5`、`-n1`），带值项吃掉组合剩余字符或下一个参数。单横线只表示短选项：
  `-no-color`、`-project` 这类单横线长选项
  不再支持；长选项必须写双横线。
- 帮助由 `internal/cli/help.go` 手写：GNU 两列排版（左列 ASCII + `<PROJECT>` 占位符），
  不走 `flag.PrintDefaults` / `pflag.FlagUsages`；`-h` / `--help` 置位 `Options.Help`，
  `Main` 把帮助写 stdout 并以 0 退出，所以 `gowork -h | less` 可用。`help` 注册成普通
  bool 选项，避免 `ErrHelp` 经 `fs.Output()` 把 Usage 写到 stderr。`cwd-file` 是内部选项，不列在帮助里。
  `gowork -h` 列出子命令，`work -h` 则列出裸项目名。`InvokeByShell` 通过 `--` 之前的
  `--__i-am-a-shell-function` 标记区分两种调用。
- `--version` 与 `--help` 完全同构，只是打印版本而非帮助：`Options.Version` 置位后
  `parseWith` 提前返回（忽略冲突参数），`Main` 在 `o.Help` 之后加一段对称的 `o.Version`
  分支打印版本，`runSubcommand` 里也在 `leading.Help` 之后加了对称的 `leading.Version`。
  因此二者优先级与位置规则一致：`-h --version` / `--version -h` 都显示帮助（`o.Help` 分支在前），
  子命令之后的 `-h` / `--version` 同属该子命令参数、不被当选项。版本号来自
  `cli.Version`（默认 `dev`），release 构建通过
  `-ldflags "-X gowork/internal/cli.Version=<tag>"` 注入。
- `work` 只接受一个裸项目名，`--` 之后的裸参数也按项目名处理；多写会列出多写的部分。
  直接运行 `gowork` 时，`--` 之后的裸参数仍报未知子命令，不会进入项目。
  项目名是否来自 `--` 用 `fs.ArgsLenAtDash() == 0` 判断（值为 0 说明终止符后面
  紧跟着项目名；`--workspace --` 里的 `--` 是值，pflag 不会记 dash）。
  `Catalog.Resolve` 的 `allowIndex` 为 false 时仍做完整名/前缀匹配，但不把 `-N` 当索引，
  所以 `work -- -1` 按项目名查找。PowerShell 会丢掉未加引号的 `--`，请写 `work '--' -1`。`work ./-1` 只查当前目录。
- `cli.optionCollisionWarnings` 汇总选项名与工作区目录同名的歧义
  （如 `-n`、`-p`、`--no-color`）。只对 `fs.Visit` 实际解析到的选项
  提示；项目名之后的选项也会算，`--` 之后的不算。`optionToken` /
  `optionConsumesNext` 直接读 pflag 的 `Lookup` / `ShorthandLookup` 与 `NoOptDefVal`。
  `cwd-file` / shell 标记（shell 自动注入）与 `help`、`version` 不提示。
  提示按用户实际拼写的选项名比较目录名，只给参数写法（如 `'--' -n`），
  不生成完整 `work` 命令；多个来源同名时只提示一次。这样用户原有的 `-w` / `-s` 会保留，
  不会在 `-w` 下生成与 `-w` 互斥的 `-s main`。
  `complete` 是只给补全用的内部旁路，不参与同名提示。

### 仓库地址与克隆

- `clone.IsURL` 与 git 的识别范围对齐：`http/https/ssh/git/ftp/ftps`、`git+ssh://`、
  `ssh+git://`、`file://`，以及 `[user@]host:path` 的 scp 形式；单字母主机
  （`C:\x`、`C:/x`）按盘符处理，不算地址；裸域名不算地址。
- `clone.repoName` 保留原始路径里的 Unicode 和百分号拼写，去掉结尾 `/` 与 `.git`。HTTP(S) 和 FTP(S) 忽略查询串与片段；`file://`、`git://` 和 SSH 系地址按 Git 路径取名。scp 的分隔冒号在主机之后，方括号内的 IPv6 冒号属于主机。
- `clone.validRepoName` 拒绝空、`.`、`..`、`/\:*?"<>|` 与控制字符，避免写出工作区。
- 目标目录已存在则直接进入（幂等），不提示、不重复克隆。
- 需要克隆时先清屏，打印地址与目标（`Renderer.CloneNotice`），再 `git clone --` 直连
  stdin/stdout/stderr，让进度条、SSH 与凭据提示正常工作；失败报 `克隆失败：<地址>`，退出码 1。
  `clone.DisplayURL` 给 gowork 自建提示与项目冲突错误脱敏（包括 URL userinfo、query、fragment
  与 scp 登录名）；git 则收到原值，其原始输出不受 gowork 过滤。

### 仪表盘

- `render.New(o, con)`：宽度、主色与颜色能力都来自 `console.Console`（tty && 未传
  `--no-color` && `NO_COLOR` 为空）；accent 在构造 Console 时从青/绿/黄/紫随机选，
  另有一定概率改用彩虹渐变（见「控制台输出」）。
  renderer 不缓存宽度，每次 `Render` 先 `con.Refresh()` 再按当前宽度排版。
  默认渲染配置由 `render.DefaultOptions()` 提供，数值默认直接引用 `config.Default*` /
  `config.Min*`，不要再在 render 里复制一份。调用方从 `DefaultOptions()` 起步再覆盖字段；
  `Options` 的 `Show*` / `ClearScreen` 是正向 bool，零值表示关闭，不能拿 `Options{}` 当默认。
- `Render` 先清屏，提示放在仪表盘最下方（格言之后）：每组首行带 ⚠、明细缩进、
  组间空一行。这样既不会被清屏清掉，前缀歧义与同名冲突同时出现时也不会混在一起。
  清屏、窗口标题仅在 tty 下执行。
- 进入具体项目时，logo 倒数第二行末尾补 `on <项目名>`；放不下就另起一行；
  回工作区根目录不加。
- 行：时间（中文星期、24h）、位置（切换前的目标）、项目数、可用空间（`可用 / 总量`
  加卷标识，如 `114.0 GB / 514.0 GB  (C:)`；根挂载点写作 `(根分区)`；可用低于
  `[disk].warn_gb`（默认 10 GB）变红，取不到整行不显示）、Git（非仓库整行不显示）、
  节日、最近活跃（默认前 `[recent].limit` 个，名字按显示宽度截到
  `[recent].name_width` 列，后接 `MM-dd HH:mm`）。
- `rule` 宽度 = `min(终端宽度, 100) - 2*缩进`，只封顶，不设下限。
- 问候语按小时分段；底部从格言表（默认内置，可由 `quotes` 覆盖）随机取一条。
- `runeWidth` 是 East Asian Width 的近似：控制字符与组合字符 0 列，CJK/全角/emoji 2 列，
  其余 1 列；宽窄不确定的字符按 1 列。已知 `⚠️`（U+26A0 + U+FE0F）会少算一列，
  只影响行尾内容与含 emoji 的项目名截断。

### 节假日

- 数据源按顺序尝试：新鲜缓存 → 主接口 → `holiday-cn` → 过期缓存 → 本地规则。
  `loadEvents` 负责整条链，并在展示前合并可信文件与本地预测：
  - `mergeForDisplay(official, trusted, predicted)`：可信条目只补网络缺口；
    官方已有同次节日的 `rest` 时跳过可信 `rest`，官方已有任何记录时跳过可信 `festival`；
    预测只在官方没有 `rest`、可信也没有同次节日记录时加入。
  - `mergeFallback(file, builtin)`：后备文件覆盖内置规则的同次节日。
- 同次节日的判断在 `coveredBy`：按节日名（支持「国庆节、中秋节」这类合称）
  与 40 天窗口匹配。命中的条目整体跳过，避免两份数据日期不一致时多出天数。
- 本地文件（`local.go`）：
  - `holidays.toml` 是可信源，始终读取，只补网络缺口；不写入官方缓存。
    网络完全不可用时，合并结果随 `sourceLocal` 的 1 小时短缓存落盘。
  - `holidays-fallback.toml` 是后备源，只在两个网络来源都失败时读取。
  - 条目字段 `date` / `name` / `type` / `days`；`type` 只接受 `festival` 与 `rest`，
    `festival` 固定单日，`rest` 用 `days` 展开连续日期（缺省 1，最大 60）。
  - 文件缺失、TOML 损坏或单条非法时忽略，不影响网络数据。
- 节气查表（`solarterm.go` + `solarterm_table.go`）：
  - `solarterm_table.go` 是生成文件，由 `solarterm_gen.go`（`//go:build ignore`，
    不参与构建）从 icyndate 仓库的 `fixtures/solar-terms-1900-2100.json` 生成，
    覆盖 1900–2100。改动数据时重跑生成器，不要手改：
    `go run solarterm_gen.go -out solarterm_table.go`。
  - 生成器默认从在线地址取数据（`defaultSource`，走 fastly.jsdelivr.net 镜像 GitHub 内容，
    与 holiday-cn 后备源同一镜像，受限网络下比 raw.githubusercontent.com 更稳），
    不依赖本地路径。需要离线或验证时可 `-src <本地文件或任意URL>` 覆盖。
  - 表只存**东八区的公历日**，每项一个字节，形状为 `[201][24]uint8`（一年一行）；
    月由节气下标推出（下标 i 恒在 i/2+1 月，顺序见 `solarTermNames`）。
    数据源里的 `instant` 精确到秒，但判断节气日只需日期，生成时直接取字符串日期部分，不做时区换算。
  - 查表只需一次减法：`solarTermDays[year-1900][index]` 即当天，不需要乘法或按长度反推年数。
  - 查表 API：`solarTermDate(year, index)` / `solarTermsInYear(year)` / `qingmingDate(year)`，
    越界（1900–2100 之外、下标越界）返回 `ok=false`。
  - 目前只把**清明**接进预测（`qingmingDate` → 单日拼接规则，产出 `rest`/`work`），因为它是
    唯一影响法定放假的节气；其余节气仅可查，不参与展示与放假推算。
  - 坑：节气「日期」按北京时间定义。曾想按机器时区构造日期，但 2026 立春在 UTC 是 2 月 3 日，
    会让非东八区机器的日期漂一天；因此表里存的就是北京时间日期，`solarTermDate` 直接按
    「该年该月第几天」构造，不随时区变化。
- 主接口：`https://uapis.cn/api/v1/misc/holiday-calendar`，按天查询今天。
- 主接口请求参数：`date=<今天>`、`holiday_type=all`、`include_nearby=true`、`nearby_limit=30`。
  **不传 `exclude_past`**：它按服务端真实“今天”过滤，与传入的 `date` 无关。
- 主接口响应里当天明细在 `days[0]`（`legal_holiday_name` / `legal_holiday_type` /
  `solar_festival` / `lunar_festival`），之后的事件在 `nearby.next`，之前的在
  `nearby.previous`；`holidays` 在日视图下通常为空，不使用。
- 后备一：`https://fastly.jsdelivr.net/gh/NateScarlet/holiday-cn@master/<年份>.json`。
  每年一个文件，只含法定节假日；只收 `isOffDay: true` 的日期作为 `rest`，
  调休上班日（`false`）忽略。年份按国务院文件标题计算，12 月的日期可能落在下一年，
  所以并发抓取**当前年与下一年**，只要有一个年份成功就算成功（次年文件在排期公布前通常不存在）。
- 后备二：本地规则（`predict.go` 的 `predictedEvents`；农历换算在 `lunar.go`）：
  - 元旦、端午、清明按节日日期的星期预测：周一 / 周五 / 周六 / 周日与周末连休 3 天不调休；
    周二借用前一个周日、节前周六补班；周三只放当天；周四借用后一个周六、节后周日补班。
  - 春节按年初一的星期预测（`springFestivalArrangement`）：周一 9 天（除夕起）、
    周二 9 天（除夕前一天起）、周三至周五 8 天（除夕起）、周六 9 天（除夕起）、
    周日 8 天（除夕起）；补班日按规则取节前周六 / 周日与节后周六 / 周日。
    规则用 2025–2027 的官方安排校准。
  - 端午日期来自 `lunarYearInfo`（2025–2100 的农历年表），超出范围时跳过；
    端午与清明复用单日节日的周末拼接规则（`singleDayHolidayArrangement`）。
  - 春节日期来自 `lunarYearInfo`，超出范围时跳过。
  - 清明日期来自节气表（`solarterm.go` 的 `qingmingDate`），超出表范围（1900–2100）时跳过；
    放假与调休和元旦、端午一样按单日拼接规则预测。
  - 劳动节（5/1）、国庆节（10/1）按固定公历月日，中秋节（八月十五）按 `lunarYearInfo`
    推算（`lunarMonthDay`）；这三者**暂时只产出 `festival` 事件、视作不放假**，
    不预测放假与调休。中秋超出农历年表范围时跳过。
  - 预测会同时产出 `rest`、`work` 与 `festival` 事件；`eventMaps` 忽略 `work` 与 `festival`
    的放假含义，`restRun` 仍然只数 `rest`，所以 `work` 只影响缓存内容与测试，
    `festival` 只影响「节日」行的选择。
- `collectEvents` 只收 `legal_rest`、`solar_festival`、`lunar_festival`；
  忽略 `legal_workday_adjust`（调休上班）与 `solar_term`（节气）。去重后按日期、类型排序。
  注意：网络返回的 `solar_term` 不展示，但清明仍会由内置节气表补成 `rest` 预测（见上）。
- 挑选：`Next` 保持“放假日优先”的旧行为；仪表盘改用 `Summary`，分别取最近的
  `festival` 与最近的 `rest`，由 render 决定显示一行还是「节日 / 假期」两行。
- 放假天数用 `restRun` 算**整段**长度：从选中日期向前找到假期开头再向后数，
  所以假期第 3 天看到的也是完整天数。这也是一直要缓存 `nearby.previous` 的原因。
- 缓存：`holiday-cache.json`，结构 `{version: 6, source, fetched_at, events: [{date, name, type}]}`。
  存的是整理后的事件列表，不是接口原文；读取时用同一套挑选逻辑重新算。
- 缓存新鲜度按来源区分（`freshCache`）：`primary` 沿用旧行为，只要还有未来事件就一直复用；
  `holiday-cn` 保留 24 小时，`local` 保留 1 小时。过期后重新尝试主接口。
  联网全部失败时，`staleCachedEvents` 会先复用过期但仍能挑出未来节日的缓存并刷新
  `fetched_at`，避免每次启动都等超时；没有可用缓存才走本地规则。
- 读取拆成 `loadCache`（保留具体错误）、`freshCachedEvents` 与 `staleCachedEvents`；
  `cachedHoliday` 只保留给测试。`usableCache` 只接受非本地来源且未过新鲜期的缓存，
  再要求最晚事件距今超过 7 天。`writeCache(source, events, now)` 返回错误：
  `Next` 忽略，`Prepare` 上报。
- `prepare` 是只读旁路：缓存剩余覆盖期够就只打印「缓存仍然可用」，快用完或缓存
  不可用时才按降级链请求网络并写盘；本地规则缓存不算可用，仍会尝试联网。
  两个网络来源都失败时退出 1，参数错误（带多余参数）退出 2。适合在 shell init 里
  后台运行，用完整网络超时预热缓存。
- 调用预算：普通 `work` 的网络总预算 `workFetchBudget`（1s），超时先复用过期缓存，
  没有可用缓存才走本地规则；`prepare` 用完整超时（主接口 5s、年份文件各 3s），
  缓存未命中时最多 3 次请求（主接口 + 两个年份文件，年份并发），缓存充足时不发请求。
- 抓取资格：`claimFetch` 用缓存目录下的 `holiday-fetch.stamp` 加非阻塞文件锁控制，
  锁住「判断缓存是否可用 → 抓取 → 写缓存」整段，同一时刻只有一个进程联网；
  抓取时间写入 stamp，**失败也计入 5 分钟冷却**。`work` 拿不到资格时不等待，
  直接走本地规则兜底；`prepare` 拿不到时返回 `ErrFetchBusy`，CLI 打印「跳过」并退出 0。
- 图标按名称关键字匹配（元旦🎉、春节🧧、清明🌿、劳动🔧、端午🐉、中秋🥮、国庆🇨🇳 等），
  未命中用 📅。
- 已知限制：新一年放假安排公布前，接口只有公历/农历节日，没有法定放假数据；
  此时元旦 / 端午 / 春节用本地预测补齐，其它节日只显示最近的公历/农历节日；
  预测也不代表官方安排。

### shell 集成

- 入口：`gowork init <shell>`；`shell` 大小写不敏感，`powershell` / `pwsh`、
  `zsh`、`sh` / `bash` / `posix`、`fish`。参数缺失或未知 shell 退出码 2。
  `zsh` 输出 sh 函数体 + 补全；`sh` 仍接受 zsh，但不含补全（保持向后兼容）。
- 这里的 hook 指配置命令里的 shell 集成行（`eval "$(gowork init sh|zsh)"` /
  `gowork init fish | source`），它负责定义 `work` 函数。
- 模板都在 `internal/shell/shell.go` 的 raw string 里：`shWorkFunc` 是三个类 Unix shell
  共用的函数体，`initSH` / `initZsh` 各自拼上头部与（zsh 的）补全；
  模板里外部命令统一加 `command` 前缀，
  PowerShell 的 cmdlet 用模块全名（`Microsoft.PowerShell.Management\...`），
  避免被用户别名或同名函数劫持。
- POSIX：`local` + `mktemp` + `command cat` + `\cd --`，返回二进制的退出码；
  找不到二进制返回 127，临时文件失败返回 1。
- fish：存在性用 `command -sq`，外部命令同样 `command` 前缀。
- zsh：在 `shWorkFunc` 后追加 `_gowork` 补全与 `compdef _gowork work`。候选项目名来自
  `gowork complete projects`（默认扫描全部来源，按去重后的修改时间倒序）；来源来自
  `gowork complete scopes`，序号来自 `gowork complete indexes`。范围候选的显示名与插入值分开，
  内置范围显示中文，插入原参数。
  补全用 `_arguments` 描述选项；裸 `-N` 在调用 `_arguments` 前单独拦下，否则会被当成
  未知选项，候选只给 `-1`…`-9`（与真实短选项一致）。`compdef` 由 `compinit` 定义，模板用 `(( $+functions[compdef] ))` 守卫，
  没加载 compinit 时静默跳过；不自动替用户跑 compinit。
  组合短选项（`-ni5`）、紧凑取值（`-pfoo`）与 `--` 之后的字面参数不做补全。
- PowerShell：`function global:work` **不用 `param` 块**——用了会把 `--indent 5` 的
  `--indent` 绑到第一个位置参数，原生参数无法透传；没有 param 块时所有实参都在 `$args`。
  脚本只把 Windows 写法 `-Project` / `-IndentSize` / `-Workspace`（含 `-Proj` / `-Ind` /
  `-Work` 等无歧义缩写）翻译成原生长选项，其余（`--no-color`、`-n`、`-1`、项目名）原样透传。
  小写单字母 `-p` / `-i` / `-w` 保留为原生短选项，不参与缩写翻译。
  保留 `param` 块的替代方案（含 `ValueFromRemainingArguments`）验证过不行：PowerShell 仍会把
  第一个原生 token（如 `--no-color`）绑给第一个位置参数。代价是失去参数元数据、补全与
  `Get-Help`，`[int]` 类型转换移到 gowork，`-Project -IndentSize` 会把后者当值，且 PowerShell
  会在进入函数前丢掉 `--`。这些属于取舍，不要为了“像原生函数”再改回 `param` 块。
  用 `Start-Process -NoNewWindow -Wait -PassThru` 让子进程直接接管控制台，
  绕开 PowerShell 输出管线，ANSI 颜色不会被 `$PSStyle.OutputRendering` 抹掉；
  `-Wait` 不能省：Windows PowerShell 5.1 下只用 `-PassThru` 时 `ExitCode` 恒为 `$null`，
  退出码会丢（不要改成 `WaitForExit()`）；
  参数逐个按 Windows argv 规则编码：引号前与结尾的反斜杠成对扩展；用 `Get-Content -Encoding UTF8 -Raw` 读取 `--cwd-file` 并 `Set-Location`，避免 Windows PowerShell 5.1 将无 BOM 的中文路径按系统代码页解码；
  找不到二进制时 `Write-Error` 并把 `$LASTEXITCODE` 设为 127。
  模板（含注释与提示语）必须保持纯 ASCII，原因见坑 1。
- 二进制查找：`GOWORK_BIN` 优先，否则 PATH 上的 `gowork`。
- 集成代码由二进制生成，升级 gowork 后无需重新配置 shell；但当前会话里的函数是启动时
  生成的，升级后要重新加载配置（或重开终端）才会用上新版本。

### 安装脚本

- 默认流程：从最新正式 release 下载对应平台产物（`gowork_<版本>_<系统>_<架构>.tar.gz` / `.zip`），
  用 `checksums.txt` 校验 sha256，解压后原子替换二进制；随后修改 PATH 与 shell 集成。
  `--from-source` / `-FromSource` 才走源码构建（当前目录是本仓库就直接构建，否则浅克隆，
  构建目标 `./cmd/gowork`）。源码构建时用 `git rev-parse --short HEAD` 取 commit hash
  作为版本号，经 `-ldflags "-X gowork/internal/cli.Version=<hash>"` 注入；取不到（无 .git）
  时退回默认 `dev`。
- 平台映射：`uname -s` 的 Linux / Darwin，`uname -m` 的 x86_64 / aarch64；Windows 读
  `PROCESSOR_ARCHITECTURE`（优先 `PROCESSOR_ARCHITEW6432`）。其他系统或架构报错并提示源码构建。
- release 选择：默认先查 `/releases/latest`（只返回正式版，draft 与预发布都被跳过）；
  取不到时回退到 `/releases` 列表第一条（未认证列表不含 draft，但包含预发布），并提示
  `未找到正式版本，改用最新发布版本 <tag>`。`--pre-release` / `-PreRelease` 直接走列表。
  两次请求都失败、列表为空、列表有数据但没有 `tag_name` 分别给出不同的错误。
  发布只上传版本化文件名，
  所以资产名靠 tag 拼出来；`release.yml` 按 tag 里的 `-` 自动设置 `prerelease`。
- 默认目录：`~/.local/bin`（macOS / Linux）、`%LOCALAPPDATA%\gowork\bin`（Windows）；
  `--bin-dir` / `-BinDir` 可改，shell 脚本还认 `GOWORK_BIN_DIR`。`--no-modify` / `-NoModify`
  只装二进制，跳过下面所有环境修改。
- PATH 与集成（POSIX）：按 `$SHELL` 选 rc——zsh `~/.zshrc`、bash `~/.bashrc`（macOS 为
  `~/.bash_profile`）、fish `${XDG_CONFIG_HOME:-~/.config}/fish/config.fish`、sh/dash `~/.profile`；
  写入的 hook 分别是 `init zsh` / `init sh` / `init fish`。zsh 用 `init zsh` 才有补全。
  每个配置块还写一行 `prepare_line_for_kind`（`( command gowork prepare >/dev/null 2>&1 & )`，
  fish 为不带子 shell 的 `command gowork prepare >/dev/null 2>&1 &`），在 shell 启动时后台预热
  节假日缓存；它不进 `gowork init` 的输出，由安装脚本负责写入与升级。
  识别不了就只打印手动步骤。写入的配置命令以 `# >>> gowork installer >>>` 标记；已有标记时
  不重复追加配置块；换安装目录会更新最后一个管理块的 PATH，即使 hook 无需升级；缺 prepare 行时补上。
  缺少管理 PATH 时，检查 `$PATH` 目录项和 rc 中独立的 PATH 命令；注释和相似目录名不算命中。
  写入前 `mkdir -p` 父目录。
  fish 用 `fish_add_path --path --move` 把安装目录移到最前。标记不成对时保留原文件，不参与改写或去重。
  配置命令里的 hook 与当前 shell 不匹配时（如 zsh 里还是 `init sh`），会询问是否换成匹配
  的形式（默认换，从 `/dev/tty` 读输入；打不开终端按默认换）。替换只发生在这些配置命令内，
  文件其它内容不动。
  有多个配置命令时，默认不去重，只改最后一个。先问是否去重
  （默认不去重，只删前面的，不动最后一个），再单独问是否把最后一个换成匹配当前 shell（默认换）；两步独立。
- 升级配置命令：`hook_kind_for_shell` / `block_hook_kind`（最后一个配置命令的类型）/
  `block_count` / `block_has_path` / `block_has_hook` / `block_has_prepare` / `last_block_path` /
  `rc_has_path` / `confirm_action`（默认同意）/ `confirm_action_no`（默认拒绝）/ `rewrite_last_block` /
  `dedupe_blocks`。读取与改写共用 `scan_rc`（awk 精确匹配已知命令，拒绝不成对的标记），
  `update_blocks` 负责临时文件 + 覆盖写以保留权限与 inode。
  `rewrite_last_block` 只改最后一个配置命令；`dedupe_blocks` 保留最后一个并删除前面的重复项。
  `scan_rc` 用 `is_prepare` 识别两种 prepare 写法，改写时统一换成目标 shell 的形式。
  `curl | sh` 时 stdin 是管道，所以 prompt 必须读 `/dev/tty`，不能直接 `read` 标准输入。
  去重提示默认不去重；最后一个是否替换的提示默认换，两个问题独立。
- PATH 与集成（Windows）：用 `[Environment]::SetEnvironmentVariable('Path', ..., 'User')` 追加
  用户 PATH（不用 `setx`，避开长度截断），同时更新当前进程 `$env:Path`；`$PROFILE` 追加纯 ASCII
  配置命令，其中额外一行用 `[System.Diagnostics.Process]::Start` 后台跑 `gowork prepare` 预热缓存。
  profile 是 UTF-16 时不自动写，改为打印手动步骤，避免混合编码。
- 自动配置失败只警告并打印手动步骤，不影响二进制安装；重复执行是幂等的。
- 只有实际修改了 PATH 或配置命令时才提示「重开终端后运行 work」；没有改动就只打印工作区提示。
  PowerShell 脚本会在结尾用新二进制执行一次 `init powershell`，把 `work` 加载到当前会话
  （脚本常以 `irm | iex` 运行）；POSIX 脚本运行在子 shell 里，无法影响父 shell，只能提示重开。
- PowerShell 里用 `throw` 而不是 `exit`：脚本常以 `irm ... | iex` 形式跑在当前会话，
  `exit` 会把终端一起关掉。
- 下载路径需要网络与 GitHub API（未认证限流 60 次/小时）；源码构建需要本机 Go。

### CI 与发布

- `ci.yml`：push 到 `main` 与所有 PR 触发；三平台矩阵（ubuntu / macos / windows），
  `fail-fast: false`；跑 `gofmt -l`（有输出即失败）、`go vet`、gotestsum。
- 测试前安装并确认 shell：Linux 装 `fish zsh dash`，macOS 装 `fish`，Windows 用自带的
  PowerShell 5.1 / 7 与 Git Bash；逐个 `command -v` / `Get-Command`，缺失直接失败。
- 测试用 `go run gotest.tools/gotestsum@v1.13.0 --format=testname -- -count=1 ./...`：
  `go run` 不依赖 `GOPATH/bin` 在 PATH 上，版本固定；摘要会列出 skipped 数量。
- 非 Windows 平台额外跑 `sh ./install_test.sh`，覆盖 `install.sh` 的配置命令识别与替换。
- `release.yml`：push `v*` 标签触发；先在 ubuntu 跑 vet + 测试，再交叉编译
  linux/darwin/windows × amd64/arm64 六个产物（`./cmd/gowork`）；
  `-trimpath -ldflags "-s -w -X gowork/internal/cli.Version=<tag>"`（`<tag>` 去掉前导 `v`）；
  tar.gz（Windows 为 zip），命名 `gowork_<版本>_<系统>_<架构>`；
  汇总 `checksums.txt`，用 `softprops/action-gh-release` 发布并自动生成 release notes。
- `release.yml` 用 `contains(github.ref_name, '-')` 自动把 alpha / beta / rc 标成 prerelease；
  否则 `/releases/latest` 会把测试版当成正式版发给安装脚本。
- 发布不依赖 GoReleaser。

## 测试

```sh
gofmt -l .      # 应为空
go vet ./...
go test ./...
```

- **测试默认封锁网络**：所有带测试的包都在 `TestMain` 里调用 `testnet.Block`
  （`internal/testnet`），默认 Transport 在测试中会 panic——任何真实 HTTP 请求都会让用例
  失败，而不是悄悄联网。需要假响应时自定义 Transport，或用 `httptest.Server` 的
  `srv.Client()`；确实要访问真实网络时调用 `testnet.AllowReal(t)`，并且必须设置
  `GOWORK_TEST_NET=1`（否则该用例 skip），且不能与 `t.Parallel` 同用。
  `internal/testnet` 会扫描 `internal/` 与 `cmd/`，新增测试包若没接封锁会直接报错。
  只覆盖走默认 Transport 的请求，`git` 子进程与裸 socket 不在范围内。
- **在沙箱外跑测试**：沙箱内 `git` 子进程受限，`TestGitInfo` 等会假失败。
- `internal/cli/cli_test.go` 的 `TestParseRejectsDirectPositionals` 钉住直接调用时的裸参数限制；
  `TestParseDirectProjectSelection` 验证无参和显式选择器。`TestOptionsAfterProjectAreParsed` 钉住 `work` 项目名后的选项：
  项目名之后的 `-n` 必须生效。`TestParseRejectsProjectWithTargetFlag` 钉住
  项目名与 `--project` / `--recent` / `-N` 的冲突；
  `TestParseRejectsMultipleProjects` 钉住“只能指定一个项目”，且 `-h` 优先于该校验。
- `internal/shell/shell_test.go`：
  - 各 shell 名称、别名、大小写、错误参数；
  - `TestScriptSyntax` 把生成的代码交给 bash / zsh / dash / fish / pwsh / powershell
    解析，缺哪个就 skip；bash 系用 `-n`，PowerShell 用 `Parser::ParseFile`。
    其中 `{"zsh","zsh"}` 专门解析带补全的 zsh 模板。
  - `TestZshTemplateIncludesCompletion` / `TestShTemplateHasNoCompletion` 钉住
    「zsh 有补全、sh 没有」的分工。
  - `TestZshCompletionRegisters` 在真实 zsh 里先 `compinit` 再执行模板，确认
    `_comps[work] == _gowork`；没装 zsh 就 skip。
  - PowerShell 检查写临时文件（UTF-8 带 BOM），**不能走 stdin**（见坑 1）。
  - `TestCheckPowerShellDetectsError` 用坏脚本确认检查不是空转。
  - `TestPowerShellAcceptsNativeArgs` 在 Windows PowerShell 5.1 与 pwsh 中用 Go 测试二进制捕获真实
    argv，覆盖尾部反斜杠、空参数和内嵌引号（不是借用 cmd.exe 解析）。
- `internal/cli/complete_test.go`：`writeProjectNames` 的输出顺序（最近修改在前）、
  隐藏目录/文件跳过、工作区不存在时无输出；`completeSubcommand` 的用法错误与
  环境变量指定工作区后的成功路径；`TestRunSubcommand` 钉住子命令前的普通选项可用、
  项目选择器报错、shell 标记会让所有子命令失效，
  shell 注入内部参数后 `complete` / `init` / `prepare` 按项目名处理。
- `internal/cli/prepare_test.go`：`prepare` 带多余参数报错；缓存充足时走完
  `runSubcommand` 分发并输出「仍然可用」（缓存目录用环境变量指到临时目录）。
- `internal/fileutil/fileutil_test.go`：`WriteFileAtomic` 覆盖已有文件与新建文件，
  校验内容、权限（POSIX）与临时文件已清理；`replace_windows_test.go` 钉住
  Windows 读者占用时先重试、持续占用时失败。
- `internal/config/edit_test.go` + `internal/cli/config_test.go`：`set` 的类型解析、
  保留其它键与未知键、首次创建写出带注释模板、`set` 整份重写不保留手写注释、
  越界与未知键报错、修掉已有的非法值、`unset` 清空表并在文件删空时删文件、
  `unset --all` 删除文件 / 缺文件无操作 / 坏文件可恢复、`Entries` 显示默认值；
  CLI 侧钉住 set/get/list/path/unset 的输出、参数错误、`unset --all` 在非终端环境被拒
  与 `confirmed` 的判定，以及负数值不会被当成项目选择器。
  配置目录用 `APPDATA` / `XDG_CONFIG_HOME` / `HOME` 指到临时目录。
- `internal/holiday/cache_test.go`：`TestCachedHolidayMargin` 钉住 7 天边界，
  `TestCachedHolidayRejectsBrokenCache` 覆盖版本不符 / JSON 损坏 / 全部过期；
  `TestPrepareReusesUsableCache` 用会报错的 Transport 证明缓存充足时不联网，
  `TestPrepareRefreshesExpiringCache` 用替换 `http.DefaultTransport` 的桩验证刷新与
  写盘，`TestPrepareFetchError` 验证两个网络来源都失败时报错。
  `internal/holiday/fetchlock_test.go` 钉住抓取资格：首次可领取、冷却期内与锁被持有
  时返回 `ErrFetchBusy`、冷却结束可再次领取、时间戳损坏视为过期。
  降级链由 `TestNextFallsBackToHolidayCN` / `TestNextFallsBackToLocalRules` 覆盖；
  `TestNextUsesStaleCacheBeforeLocalRules` 钉住「过期缓存优先于本地规则」，
  `TestFreshCacheWindows` 钉住三种来源的新鲜期，
  `TestHolidayCNIgnoresWorkdays` / `TestHolidayCNToleratesMissingYear` /
  `TestHolidayCNBothYearsFail` 覆盖年度文件的解析与年份容错，
  `TestPredictedEvents` 钉住本地规则产出的放假与调休日期，`TestNextIgnoresOldLocalCache`
  验证新鲜或过期的旧本地缓存都不会恢复已移除的预测。
- `internal/holiday/predict_test.go`：`TestNewYearArrangement` 覆盖元旦的七种星期分支；
  `TestSpringFestivalArrangement` 用 2025–2027 官方安排与未来年份覆盖春节的七种分支；
  `TestMergePredictions` 钉住「官方已有放假时跳过同次预测、只有节日时用预测补齐」。
- `internal/holiday/lunar_test.go`：`TestChineseNewYear` 用 2025–2035 的已知春节日期
  校验农历年表；`TestDuanwuDate` / `TestMidAutumnDate` 用已知年份校验农历五月初五、
  八月十五的公历日期（含闰月影响）。
- `internal/holiday/local_test.go`：`TestReadLocalHolidays` 覆盖可信/后备文件的解析、
  非法条目、缺失与 TOML 损坏；`TestMergeForDisplay` 钉住可信文件只补网络缺口、
  可信节日优先于内置预测；`TestMergeFallback` 钉住后备文件覆盖内置规则；
  `TestSummary` 钉住「节日 / 假期」分别取最近事件。
- `internal/holiday/solarterm_test.go`：`TestSolarTermTableShape` 钉住表长 201×24；
  `TestSolarTermDates` 用 1900/2024–2027/2100 的已知日期校验查表（清明、立春、冬至、小寒）；
  `TestSolarTermOutOfRange` 钉住 1900–2100 之外与下标越界返回 `ok=false`；
  `TestSolarTermsInYear` 钉住整年 24 个节气数量、递增、月份归属；
  `TestQingmingDate` 与 `TestQingmingEnterDays`（断网时 3 月 30 日应把 4 月 4 日起的清明
  作为假期显示、`Days` 为 3）。`cache_test.go` 的 `TestPredictedEvents` 把清明的 `rest`
  区间与劳动节、国庆节、中秋节的 `festival` 一并对齐断言。
- `internal/render/render_test.go` 的 `TestPrintHolidaySummary` 钉住两行显示规则
  （节日早于假期才两行、只有假期时一行、失败占位）。
- `install_test.sh`（仓库根目录）：不执行安装，只 source `install.sh` 里
  `# ---- 主流程 ----` 之前的函数；覆盖 hook 类型识别、配置命令检测、只改最后一个与去重
  （含 CRLF），以及无终端时 `setup_env` 默认只改最后一个。有可用终端时跳过 `setup_env` 用例，避免阻塞。
- `internal/project/project_test.go`：
  - `TestListFollowsDirLink` 直接建目录符号链接；Windows 上失败时启用
    `SeCreateSymbolicLinkPrivilege` 重试，仍建不了就 skip，不退回目录联接。
  - `TestListFollowsJunction`（仅 Windows）固定用 `mklink /J`，
    保证符号链接用例因权限跳过时，「链接指向目录算项目」仍然有覆盖。
  - 两个用例在建链成功后都会再 `os.Stat` 一次，确认链接**能跟随**；跟随失败就 skip
    （原因见坑 19）。
- `internal/platform/platform_test.go` 的 `TestColorEnabled` 钉住颜色开关的三个条件。
- `internal/console/console_test.go`：`Paint` 的三种颜色开关、带来源标识的 `Transform`
  对 `Print` / `Println` / `Writer` 的统一加工、`TestRawSourceBypassesTransform` 钉住
  `SourceRaw` 连自定义 transform 都不调用、默认 transform 按来源给整段同色的输出上色，
  `TestLineTracksOutput` 钉住 `Line()` 随输出换行推进、清屏后归零，
  `TestRainbowAccent` 钉住彩虹主色的逐字符上色与同一行共用相位，
  `TestSetRainbow` 钉住配置里的概率能启用或关闭彩虹，
  `TestLabelPaint` / `TestValuePaint` 钉住行标签保持暗灰、行内容跟随主色，
  以及清屏 / 窗口标题只在 tty 下写出且绕过 transform。
  `internal/render/render_test.go` 的 `TestRenderTagsOutputSources` 钉住仪表盘各段
  （default / banner / project / rule / greeting / recent / quote / warning / clone）
  把真实来源交给 transform，自行上色的 `SourceRaw` 行不进入 transform。
- `internal/cli/cli_test.go` 覆盖索引短选项与 `checkIndexArgs`：`-1`…`-9` 可用、
  `-1=5` 报错、`-1 -2` 冲突、`-10`/`-12` 提示改用 `--recent`、`-p -12` 不被误判。
- `internal/cli/single_console_test.go`：扫描全部非测试源码，只允许 `cli.go` 构造
  `Console`（`console.New` / `console.NewWith` / `console.Console{}` 都算），
  并用合成源码确认扫描本身有效。
- 跳过项取决于环境：缺 zsh / dash / fish 会跳过对应的语法检查；Windows 上建不了
  符号链接时跳过该用例。CI 会确保解释器存在。

## 踩过的坑

1. **PowerShell 从 stdin 读脚本会按控制台代码页解码**。GBK 代码页下 UTF-8 中文注释被解坏，
   换行被吞、行号错位，`ParseInput` 会报假的 `Unexpected token '}'`。
   修法：写 UTF-8 带 BOM 的临时文件，用 `Parser::ParseFile`。与 PowerShell 5.1 / 7 无关。
   同一根因还有第二处：`gowork init powershell` 的输出经过管道（`| Out-String`）时，pwsh
   也按控制台代码页解码，中文会吞掉换行，把 `function global:work {` 并进注释，profile 里的
   `Invoke-Expression` 报 `Unexpected token '}'`。所以这份模板的注释与提示语必须保持纯 ASCII，
   `TestPowerShellTemplateIsASCII` 会拦；其余 shell 的模板不经过这层解码，不受影响。
2. **Windows 建符号链接需要特权**。普通用户默认没有 `SeCreateSymbolicLinkPrivilege`；
   管理员进程里该特权也常是 Disabled；开发者模式的免提权标志也可能不生效。
   测试先直接建，失败则启用 `SeCreateSymbolicLinkPrivilege` 重试，仍不行就 skip，
   不退回目录联接；另有一个固定用目录联接的 Windows 用例，保证「链接指向目录算项目」
   仍有覆盖。生产代码只用 `os.Stat`，两种链接都会跟随。
3. **节假日接口的 `exclude_past` 按服务端当天过滤**，与传入的 `date` 无关。我们永远查今天，
   所以不传它；调试时不要拿历史日期去验证这个参数。
4. **日视图的当天信息在 `days[0]`**，`holidays` 通常为空；之后的事件在 `nearby.next`，
   之前的事件在 `nearby.previous`。
5. **假期中途只向后数会少算天数**。必须用 `nearby.previous` 找假期开头，`restRun` 才给出
   整段长度；缓存也必须保留 previous。
6. **缓存要存整理后的数据**，不要原样存接口响应；缓存数据变化时递增
   `cacheVersion`，版本不匹配的缓存直接忽略。
7. **`-N` 不能靠 pflag 的 `-N` 解析**。`-1`…`-9` 必须注册成真正的短选项并设
   `NoOptDefVal`；`-10` 及以上和 `-12` 这种两位数是陷阱（会被拆成两个短选项），
   由 `cli.checkIndexArgs` 在解析前拦下，提示改用 `--recent N`。
   解析阶段的 `Catalog.Resolve` 仍按索引优先，因此来源里真有同名目录时只提示、
   不改变行为。按项目名查找用 `work '--' -1`，`work ./-1` 则只查当前目录。
8. **子命令只在直接运行时生效**（`init`、`complete`、`prepare`、`config`、`workspace`、`project`），且必须是第一个裸参数。
   shell 函数注入 `--__i-am-a-shell-function`，`runSubcommand` 看到标记就直接
   放弃所有子命令。子命令前可以写普通选项（如 `-n`），但 `--project` / `--recent` / `-N`
   无论写在子命令前后都会报错，而不是被丢掉；`work init` / `work complete` /
   `work prepare` / `work config` 里的名字是项目名。
9. **PowerShell 输出管线会吞 ANSI**。必须用 `Start-Process -NoNewWindow` 让子进程直接写主机；
   也因此 `$x = work` 捕获不到仪表盘（这是预期行为）。`-Wait` 不能省：Windows PowerShell 5.1
   下只用 `-PassThru`（或改调 `WaitForExit()`）时 `ExitCode` 恒为 `$null`，退出码会丢；
   代价是它也会等后代进程，将来若让 gowork 起后台子进程需重新评估。
10. **沙箱内跑测试会假失败**。凡是起 `git` 子进程或依赖临时目录权限的用例，都要在沙箱外执行。
11. **`go test` 不汇总 skip**。本地缺 shell 时会静默跳过；CI 用前置检查 + gotestsum 解决。
12. **`install.ps1` 不能用 `exit`**。`irm | iex` 在当前会话执行，`exit` 会关终端；用 `throw`。
13. **行尾规则按文件类型区分**：`.go` / `.sh` 必须 LF，`.ps1` 必须 CRLF；
    `.gitattributes` 只保留这些必要规则。
14. **Bash 的 `{ ... } >>缺失目录` 会返回 0**。追加 rc 时不能靠分组重定向判断失败，否则会
    误报成功且什么都没写；改用单条 `printf` 追加，并在前面 `mkdir -p` 父目录。
15. **Windows 检出的 `go.mod` 是 CRLF**。`grep -qx 'module gowork' go.mod` 匹配不到，
    会让源码模式误判为「不在仓库」而去克隆；改用前缀匹配，并由 `.gitattributes` 强制
    `go.mod` / `go.sum` 为 LF。
16. **EXIT trap 的最后一条命令决定退出码**。`[ -n "$tmp_dir" ] && rm -rf ...` 在变量为空时
    返回 1，会把成功退出的脚本变成失败；trap 里用 `if`，不要用 `&&`。
17. **zsh 补全里的 `-1`…`-9` 必须先拦下**。`_arguments` 会把 `-1` 当未知选项，
   所以模板在调用 `_arguments` 前用 `[[ $words[CURRENT] == -[0-9]* ]]` 单独给
   `-1..-9`。另外 `compdef` 只有加载 `compinit` 后才存在：不要自动替用户跑 compinit，
   也不要在未加载时打印错误，否则会污染 shell 启动。补全候选来自
   `gowork complete projects`，失败时靠 `2>/dev/null` 静默。
18. **`exec.Command` 对不带路径的文件名会再做一次 `LookPath`**。本机 PATH 有 47 项时
   一次 `LookPath` 约 0.28 s；旧版 `GitInfo` 先显式查一次、再让两次 `exec.Command`
   各查一次，光路径解析就花了近 1 s。现在只 `LookPath` 一次并传绝对路径，分支与变更
   也合并成一条 `git status --porcelain=v2 --branch`。新增子进程调用时同样要先拿到
   绝对路径，不要反复用裸命令名。
19. **链接创建成功不等于能跟随**。Trae 的命令执行沙箱会在写入侧改写路径：`mklink` 报成功，
   但 `fsutil reparsepoint query` 的 Substitute Name 指向沙箱内部的 overlay 目录，
   该目录并不存在。于是 `GetFileAttributesEx` 能取到 `DIRECTORY|REPARSE_POINT`，
   `CreateFile` 跟随却报「找不到路径」，`project.List` 因 `os.Stat` 失败把条目丢掉，
   链接用例表现为「创建成功、List 为空」。这不是 Go 或 List 的问题——cmd / PowerShell
   同样跟不进去。测试应在建链后再 `os.Stat` 一次，失败就 skip；要真正跑通，
   在 IDE 外的普通终端执行。杀软开着时还会在前面一步就报 `Access is denied`。

## 改动时的连带点

- 改用户可见文案：对照「术语表」，同一概念只用一个名字。文档按内容分流——安装细则与源码构建 →
  `docs/install.md`，匹配规则与边界情况 → `docs/matching.md`，节假日细节 → `docs/holiday.md`，
  shell 集成 → `docs/shell-integration.md`；README 只保留入门与核心参考（功能、安装、配置、用法表）。
- 加 shell：`internal/shell/shell.go` 的 switch、模板、`shell_test.go` 用例、CI 安装与预检、README 的平台说明。
  同步 `install.sh` 的 `hook_kind_for_shell` / `path_line_for_kind` / `hook_line_for_kind` /
  `prepare_line_for_kind` 与 `install_test.sh` 的用例。
  若 shell 自带补全（如 zsh），同步 `complete` 子命令的候选类型与 `TestScriptSyntax` 的解析用例。
  PowerShell 系模板的输出必须纯 ASCII（`TestPowerShellTemplateIsASCII` 会拦），原因见坑 1。
- 加平台相关函数：放 `internal/platform` 的 `*_windows.go` / `*_posix.go` / `*_other.go`，用构建标签隔开；
  其余逻辑必须能在任意平台 `go test`。
- 改节假日接口或字段：同步 `primaryEvents` / `collectEvents` / `holidayCNEvents` /
  `predictedEvents`、缓存结构并递增版本、相关测试、docs/holiday.md。新增来源要同时定义缓存新鲜期。
  改本地预测规则时同步 `predict.go` 与 `predict_test.go`；
  改农历年表或换算时同步 `lunar.go` 与 `lunar_test.go`；农历年表只覆盖 2025–2100。
  改节气数据时重跑 `solarterm_gen.go` 生成 `solarterm_table.go`（不要手改生成文件），
  并同步 `solarterm.go` / `solarterm_test.go`；节气表只覆盖 1900–2100。
  改本地文件时同步 `local.go` 与 `local_test.go`；改展示规则时同步
  `render.go` 的 `printHolidaySummary`、`render_test.go` 与 README 的仪表盘说明。
- 加命令行选项：在 `internal/cli/registerFlags` 里用 pflag 的 `XxxVarP` 注册（带值选项
  不要设 `NoOptDefVal`）；短选项直接写在 shorthand 参数里；在 `internal/cli/help.go`
  的表格里补说明。索引短选项与同名提示会自动从注册信息读取取值规则。
- 加配置项：同时改 `Config`、`fileConfig`（TOML 分层与指针字段）、`Validate`
  与 README 的配置表；默认值只放在 `DefaultConfig`。
- 改渲染：`internal/render/render_test.go` 覆盖文案与宽度；注意清屏顺序和 tty 门控。
  默认值统一走 `render.DefaultOptions()` + `config.Default*` / `config.Min*`，不要在 render 里复制常量。
- 改入口或新增子命令：`cmd/gowork/main.go` 只做转发，逻辑落在 `internal/cli`；
  `runSubcommand` 用 `findSubcommand` 定位第一个裸参数（跳过选项及其取值），再从
  `subcommandHandlers` 查找处理函数。子命令前的普通选项会被解析，项目选择器会报错。shell 函数会注入
  `--__i-am-a-shell-function`；`runSubcommand` 看到标记就忽略所有子命令，
  所以 `work <名字>` 永远到不了子命令——这是刻意的：
  加子命令默认不需要改 shell 模板。只有当子命令必须能通过 `work` 调用时，才要改所有
  shell 模板（sh / zsh / fish / powershell），并补对应 shell 测试。
  新增只读旁路时优先复用 `config.Load` + `project.List`。
  子命令的参数错误统一退出 2；需要业务退出码时（如 `prepare` 抓取失败退出 1）用
  `exitCodeError` 包装，`Main` 用 `errors.As` 取码。
- 改 release 产物命名或打包结构：同步 `install.sh` / `install.ps1` 的资产名拼接、解压路径，
  以及 `checksums.txt` 的校验逻辑。
- 改安装脚本的 PATH / shell 配置行为：同步 README 的「自动修改的位置」、docs/install.md、本节说明与配置命令格式。

## 已知限制

- 字符宽度是近似值，emoji + 变体选择符可能差一列（只影响对齐与截断）。
- 法定排期公布前，只对元旦、端午、清明和春节预测放假安排。
- 安装脚本默认下载最新 release，只覆盖 linux / darwin / windows 的 amd64 / arm64；
  其他平台或需要最新源码时用 `--from-source` / `-FromSource`，此时需要本机 Go。
- 一键脚本只自动配置当前 shell（`$SHELL` 对应的 rc / PowerShell 的 `$PROFILE`）；
  其他 shell 需要手动加同样的两行；`--no-modify` / `-NoModify` 可以完全不改环境。
- Windows 上的 fish 不在 CI 覆盖范围（Linux / macOS 覆盖）。
- **PowerShell 参数对应（待补）**：目前 PowerShell 只翻译 `-Project` / `-IndentSize` /
  `-Workspace`（含无歧义缩写），其余原生参数（`--recent`、`--no-color`、短选项等）靠透传，
  已经可用。目标是再给所有原生参数提供 pwsh 风格别名（如 `-Recent` / `-NoColor`），
  并与原生参数一一对应；实现时同步模板、测试与 README。
