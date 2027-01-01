# gowork

> 你的工作需要一场开机仪式。

gowork 是一个**会迎接你**的 cd。它帮助你简单、快速、炫酷地进入你的项目，并在它们之间跳转。

```text
PS C:\Projects\gowork> work awe
   ██╗    ██╗ ██████╗ ██████╗ ██╗  ██╗
   ██║    ██║██╔═══██╗██╔══██╗██║ ██╔╝
   ██║ █╗ ██║██║   ██║██████╔╝█████╔╝
   ██║███╗██║██║   ██║██╔══██╗██╔═██╗
   ╚███╔███╔╝╚██████╔╝██║  ██║██║  ██╗  on awesome-project
    ╚══╝╚══╝  ╚═════╝ ╚═╝  ╚═╝╚═╝  ╚═╝
   ───────────────────────────────────────────────────────
   下午好，效率正高 🚀

      时间        2026-10-17  星期六  16:17:18
      位置        C:\Projects\awesome-project
      项目        67 个项目
      可用空间    114.0 GB / 514.0 GB  (C:)
      Git         chore/important-feature  ·  5 项未提交
      假期        元旦🎉  还有 76 天  (放假 3 天)

     最近活跃
    1  gowork                              10-11 21:59
    2  openclaw                            10-11 21:57
    3  deepseek-harness                    10-11 21:55
    4  lolcat                              10-11 21:17

   ───────────────────────────────────────────────────────
     代码是写给人看的，顺便让机器运行。
```

支持 Windows、macOS 与 Linux（含 WSL）。Windows 用 PowerShell 7；
shell 集成覆盖 PowerShell、bash / POSIX sh、fish，以及 zsh（有自动补全支持）。

从源码构建需要 Go 1.26.5 或更新。

## 功能

> [!NOTE]
> 已经对 gowork 有所了解？[直接安装](#安装)

如果你常常将多个仓库平铺在一个“工作区”文件夹内，并且仍然常常使用繁琐的 `cd` 命令在这些仓库文件夹间跳转，又或是希望让自己进入仓库的那一刻多点仪式感，**gowork**可以帮到你。

gowork 把“开工”变成一条命令。它可以让你快捷跳转到工作区或项目目录，并拥有一个漂亮的仪表盘（如前所示）。

安装后你会得到一个 `work` 命令。你可以指定一个**主工作区**，再添加附加工作区，或将任意目录登记为**独立项目**。工作区的一级子目录会被自动发现；即使某个目录已被自动发现，也可以给它登记一个别名。

```sh
work                # 回到主工作区根目录
work my-app         # 进入名为 my-app 的项目
work my             # 只记得开头也能自动匹配
work -1             # 进入最近修改的第 1 个项目；-2…-9 同理
work --recent 12    # 第 12 个（-1…-9 之外的写法）
work -s oss oss-app    # 进入附加工作区 oss 中的 oss-app 项目
work https://github.com/user/repo.git   # 克隆到主工作区，然后进入
```

运行时它会做这些事：

- **切到目标目录**：最基本的功能。
- **显示一屏仪表盘**：当前时间与问候、切换后的位置、项目总数、磁盘可用空间、Git 分支与未提交数量、下一个假期还剩几天、最近活跃的几个项目，以及一条随机格言。（[详细介绍](#仪表盘)）
- **按名字或前缀匹配**：先找完整名，再按不区分大小写的前缀查找。不同来源有同名项目时按[重名策略](docs/matching.md#多工作区与重名)处理；前缀命中不同来源的多个项目且名称不同时，请用 `-s` 限定来源。

> [!NOTE]
> 这个匹配策略无疑是基础的。后续会添加更多和更人性化的模糊匹配策略。

- **按最近修改排序跳转**：`work -1` 进入最近修改的项目，`-2` 进入第 2 近的，`-3`…`-9` 或 `--recent N` （N 可填任意正整数）依次类推（下文的「`-N` 序号」都指这套写法），越界时提示有效范围。
- **识别仓库地址**：参数[看起来像](docs/matching.md#什么样的参数会被认为是仓库地址)仓库地址时，先 `git clone` 到主工作区或 `-s` 指定的附加工作区再进入；目录已存在则直接进入。
- **管理多个来源**：默认会搜索主工作区、附加工作区和独立项目；`-s/--scope` 可临时限定来源。

主工作区路径、缩进、颜色、显示哪些行、最近活跃数量、格言等配置都可以写进 `config.toml`（[所有配置项](#配置项)）；附加工作区和独立项目登记在同目录的 `registry.toml`。

### 仪表盘

每次运行 `work` 都会先清屏（`clear_screen`，默认开），再从上到下打印：

1. **logo 与项目名**：进入具体项目时，logo 倒数第二行末尾补 `on <项目名>`（亮白色），否则只有logo。
   放不下时（缩进 + logo 35 列 + 2 空格 + 后缀 > 终端宽度）另起一行。
   窗口标题同时设为 `WORK | <项目名>`。

   ```text
      ██╗    ██╗ ██████╗ ██████╗ ██╗  ██╗
      ██║    ██║██╔═══██╗██╔══██╗██║ ██╔╝
      ██║ █╗ ██║██║   ██║██████╔╝█████╔╝
      ██║███╗██║██║   ██║██╔══██╗██╔═██╗
      ╚███╔███╔╝╚██████╔╝██║  ██║██║  ██╗  on awesome-project
       ╚══╝╚══╝  ╚═════╝ ╚═╝  ╚═╝╚═╝  ╚═╝
   ```

2. **问候语**：按小时分段——0-6 点「夜深了，注意休息 🌙」、6-12 点「早上好，新的一天 ☀️」、
   12-14 点「中午好，别忘了吃饭 🍜」、14-18 点「下午好，效率正高 🚀」、
   18-24 点「晚上好，收个尾吧 🌆」。
3. **信息**：

   | 行 | 含义 | 取不到时 |
   | --- | --- | --- |
   | 时间 | 本地时间、中文星期、24 小时制 | — |
   | 位置 | 切换后的目录（渲染发生在切换之前，所以显示的正是目标） | — |
   | 来源 | 目标所属的工作区或独立项目集合 | 未登记其他来源且未指定 `-s` 时不显示 |
   | 项目 | 本次搜索到的项目数（同一目录只计一次） | — |
   | 可用空间 | 目标所在卷的可用 / 总量；括号内为盘符或挂载点（根挂载点写作「根分区」）。可用空间过低时显示为红色 | 整行不显示 |
   | Git | 当前分支与未提交条目数；不在任何分支上时显示 `detached` | 非仓库或无 git → 整行不显示 |
   | 节日 | 最近的不放假节日（如教师节、圣诞节）；比下一个放假日更近时才显示 | 没有时不显示；数据不可用或两类都挑不出时，本行显示 `数据获取失败⚠️` |
   | 假期 | 下一个放假日（今天放假就直接显示今天），括号内为放假天数 | 没有时不显示 |

   ```text
         时间        2026-10-17  星期六  16:17:18
         位置        C:\Projects\awesome-project
         项目        67 个项目
         可用空间    114.0 GB / 514.0 GB  (C:)
         Git         chore/important-feature  ·  5 项未提交

         节日        圣诞节🎄  还有 69 天
         假期        元旦🎉  还有 76 天  (放假 3 天)

   ```

4. **最近活跃**：倒序显示修改时间较近的几个项目名（或别名），后接 `MM-dd HH:mm`。如果名字太长会被截断。
   没有项目时整段不显示。

   ```text
        最近活跃
       1  project_that_has_a_very_long_nam... 11-10 11:57
       2  openclaw                            10-11 21:57
       3  deepseek-harness                    10-11 21:55
       4  lolcat                              10-11 21:17
   ```

5. **格言**：底部随机一条；内置一组，可用 `quotes` 覆盖。

   ```text
        代码是写给人看的，顺便让机器运行。
   ```

6. **提示区**：前缀命中多个目录、`-N` 序号与目录同名、选项名与目录同名等情况发生时，会在格言之后显示警告。示例与规则见 [docs/matching.md](docs/matching.md)。

   ```text
        ⚠ 前缀 'open' 匹配到多个项目，跳转到最短匹配：
        opencode
        openclaw
   ```

输出被重定向时不清屏，也不设置窗口标题。

## 安装

### 一键安装

Windows（PowerShell 7）：

```powershell
irm https://raw.githubusercontent.com/CosmicHz/gowork/main/install.ps1 | iex
```

macOS / Linux：

```sh
curl -fsSL https://raw.githubusercontent.com/CosmicHz/gowork/main/install.sh | sh
```

脚本会：

1. 下载**最新正式 release** 的预编译二进制（没有正式版时自动改用最新发布版本），并用 release 里的 `checksums.txt` 校验 sha256；
2. 装进用户目录；
3. 把该目录加入用户 PATH（若未曾加入），并把 `work` 集成与后台缓存预热命令写进当前 shell 的配置。

Windows 上脚本还会把 `work` 命令直接加载到当前 PowerShell 会话。macOS / Linux 的脚本运行在子 shell 里，改不了父 shell，但脚本会给出手动加载 `work` 的命令，粘贴到当前终端即可立即使用 `work`。

重复执行会覆盖升级，已配置过的 PATH 与 shell 集成不会重复追加。配置命令包裹在
`# >>> gowork installer >>>` 标记里，想撤销时删掉整块即可。
脚本与既有配置的交互细节（换成匹配当前 shell 的集成、多配置块去重）见
[docs/install.md](docs/install.md#安装脚本的行为细节)。

#### 带参数运行

需要指定安装目录、安装预发布版本、只装二进制或从源码构建时，先把脚本下载下来再执行：

Windows：

```powershell
irm https://raw.githubusercontent.com/CosmicHz/gowork/main/install.ps1 -OutFile install.ps1
.\install.ps1 -PreRelease
Remove-Item .\install.ps1
```

macOS / Linux：

```sh
curl -fsSL https://raw.githubusercontent.com/CosmicHz/gowork/main/install.sh -o install.sh
sh install.sh --pre-release
rm install.sh
```

| 目的 | Windows | macOS / Linux |
| --- | --- | --- |
| 安装到指定目录 | `-BinDir <路径>` | `--bin-dir <路径>` |
| 安装最新预发布版本 | `-PreRelease` | `--pre-release` |
| 只装二进制，不改环境 | `-NoModify` | `--no-modify` |
| 从源码构建 | `-FromSource` | `--from-source` |

不指定 `-BinDir` / `--bin-dir` 时，默认安装到 `%LOCALAPPDATA%\gowork\bin`（Windows）与
`~/.local/bin`（macOS / Linux）。自动修改的位置：

| 环境 | 修改 |
| --- | --- |
| zsh | `~/.zshrc` |
| bash | `~/.bashrc`（macOS 为 `~/.bash_profile`） |
| fish | `${XDG_CONFIG_HOME:-~/.config}/fish/config.fish` |
| sh / dash | `~/.profile` |
| Windows | 用户 PATH + `$PROFILE` |

预编译产物覆盖 Windows / macOS / Linux 的 amd64 与 arm64；其他平台，或想手动安装、校验下载，
见 [docs/install.md](docs/install.md)。

## 配置

### 工作区

主工作区优先使用环境变量 `GOWORK_WORKSPACE`，未设置时读取 `config.toml` 的 `workspace`。

| 优先级 | 方式 |
| --- | --- |
| 1 | 环境变量 `GOWORK_WORKSPACE` |
| 2 | 配置文件：Windows `%APPDATA%\gowork\config.toml`、macOS `~/Library/Application Support/gowork/config.toml`、Linux/WSL `~/.config/gowork/config.toml` |

`GOWORK_WORKSPACE` 只覆盖主工作区，不影响其他登记。

若本次只想使用一个临时目录作为**唯一的**工作区，使用 `work --workspace <路径>`（PowerShell 也可写 `work -Workspace <路径>`），这时不会加载任何登记的项目或工作区。

附加工作区和独立项目保存在与 `config.toml` 同目录的 `registry.toml`，不受 `config unset --all` 影响。其结构类似：

```toml
[workspaces]
oss = 'D:/OpenSource'

[projects]
editor = 'D:/Tools/editor'
```

没有主工作区时，仍可按名称或 `-N` 序号（`-1`…`-9` / `--recent N`，取第 N 近修改的项目）进入已登记的项目，也可用 `work -s <工作区名>` 进入附加工作区。直接 `work`、显式选择主工作区（`work -s main`）以及未指定落点的克隆都需要主工作区。

```powershell
# 环境变量（用户级，持久）
[Environment]::SetEnvironmentVariable('GOWORK_WORKSPACE', 'C:\Projects', 'User')

# 或者配置文件
$dir = "$env:APPDATA\gowork"
New-Item -ItemType Directory -Force -Path $dir | Out-Null
"workspace = 'C:\Projects'" | Set-Content "$dir\config.toml" -Encoding utf8
```

```sh
# 环境变量（写进 ~/.zshrc 或 ~/.bashrc 才持久）
export GOWORK_WORKSPACE="$HOME/Projects"

# 或者配置文件
mkdir -p ~/.config/gowork
printf "workspace = '%s/Projects'\n" "$HOME" > ~/.config/gowork/config.toml
```

### 配置项

`config.toml` 的顶层是全局设置，`[match]` 管理项目匹配，其余表控制仪表盘显示。附加工作区和独立项目保存在 `registry.toml`。

| 键 | 默认 | 说明 |
| --- | --- | --- |
| `workspace` | 无 | 主工作区根目录；可由 `GOWORK_WORKSPACE` 覆盖。`gowork config set workspace` 会把非空相对路径按设置时的当前目录存为绝对路径；临时 `-w` 的相对路径仍按当次运行的当前目录解释 |
| `indent` | `3` | 左侧缩进空格数，最小 3；`--indent` 优先 |
| `[match].on_duplicate` | `current` | 跨来源同名项目的策略：`current` 优先当前所在区，`main` 优先主工作区，`error` 要求手动消歧。详见 [docs/matching.md](docs/matching.md#多工作区与重名) |
| `no_color` | `false` | 禁用颜色；`--no-color` 优先 |
| `clear_screen` | `true` | 是否清屏（仅真实终端） |
| `quotes` | 内置格言 | 底部格言的候选数组，随机取一条 |
| `[disk].show` | `true` | 是否显示「可用空间」行 |
| `[disk].warn_gb` | `10` | 可用空间低于该值时标红；`0` 表示不标红 |
| `[git].show` | `true` | 是否显示「Git」行 |
| `[holiday].show` | `true` | 是否显示「节日 / 假期」行 |
| `[recent].show` | `true` | 是否显示「最近活跃」 |
| `[recent].limit` | `4` | 「最近活跃」列出的项目数，最小 1 |
| `[recent].name_width` | `35` | 「最近活跃」项目名截断宽度（显示列），最小 5 |
| `[rainbow].chance` | `0.05` | 主色换成彩虹[^1]的概率（0–1）；`0` 表示不启用 |
| `[rainbow].freq` | `0.2` | 彩虹每列的相位推进（rad），越大变色越快 |
| `[rainbow].spread` | `1.0` | 彩虹相位的横向扩散，必须大于 0 |
| `[rainbow].phase_step` | `2.0` | 彩虹效果在相邻输出行之间错开的相位 |

[^1]: 主色有小概率换成彩虹渐变色，`[rainbow]` 的四项控制概率与推进速度；不想要时把 `[rainbow].chance` 设为 `0`。

```toml
workspace = 'C:\Projects'
indent = 4
quotes = ["保持简单。", "先跑起来，再变好。"]

[disk]
warn_gb = 20

[git]
show = false

[recent]
limit = 6

[rainbow]
chance = 0
```

没写的项保持默认值；拼错的键会被忽略，值域非法则直接报错。

### 用子命令修改

不想手写 TOML 时，可以用 `gowork config`（经 `work` 调用时 `config` 会被当成项目名，
需要直接运行 `gowork`）：

```sh
gowork config                          # 列出所有配置项与当前有效值
gowork config get indent               # 查看一项
gowork config set indent 4             # 修改一项
gowork config set quotes '["保持简单。", "先跑起来。"]'
gowork config unset indent             # 删除这一项，恢复默认值
gowork config unset --all              # 删除全部配置（会再次确认）
gowork config unset --all -y           # 跳过确认，直接删除
gowork config path                     # 配置文件位置
```

首次创建配置文件时会生成带注释的完整模板；之后 `set` / `unset` 会按固定结构整份重写，
注释不会保留。`unset --all` 会删除整个配置文件（不可撤销），默认在终端里要求确认；
`-f` / `--force` 与 `-y` / `--yes` 可以跳过确认。配置被删空时文件也会自动删除。

### 登记工作区与独立项目

除了主工作区，可以添加附加工作区，用于项目在不同目录下的场景，例如 `gowork workspace add ~/Company --as company` 会将 `~/Company` 添加为工作区并取名为 company。工作区文件夹内的一级子目录会被自动发现为项目。

如果需要手动添加一些项目，而不将其父文件夹设为工作区，可以登记独立项目，例如 `gowork project add . --as editor` 会将当前目录添加为项目并取名为 editor。

两个命令都支持批量添加。`--as` 只命名紧挨着的前一个路径；不写时默认用末级目录名。相对路径会在登记时转换为绝对路径。同一类登记名不能重复（忽略大小写），登记附加工作区时不能使用 `--as main` 或 `--as standalone`。批量增删中任一项失败，整批都不生效。

```sh
gowork workspace add ~/OpenSource --as oss ~/Company --as company
gowork project add ~/Tools/editor --as editor ~/demo
gowork workspace list  # 列出所有工作区
gowork project list  # 列出所有独立项目和工作区内的项目
gowork project path editor  # 查看 editor 项目的绝对路径
gowork workspace remove company oss
gowork project remove --all -y  # 取消登记所有独立项目，跳过确认
```

`path` 用于查相应独立项目或附加工作区的**完整登记名**，即使目录已搬走或磁盘离线，也只输出原来的绝对路径。不能查主工作区或自动发现的项目。
`list` 列出来源、路径和失效项。
`remove` 和 `remove --all` 只取消登记，不实际删除目录，不影响另一类登记或主工作区。
要清空的类别有登记时，`remove --all` 默认需要终端确认，`-y` / `--yes` 或 `-f` / `--force` 可跳过。

## 用法

### 命令一览

| 命令 | 行为 |
| --- | --- |
| `work` | 回到主工作区根目录 |
| `work my-app` | 按项目名查找 `my-app` |
| `work ./gowork` | 进入当前目录下的 `gowork`，不按项目名搜索 |
| `work my-a` | 前缀匹配，唯一命中就跳过去 （[详细说明](docs/matching.md#项目名匹配)） |
| `work my` | 同一来源命中多个不同项目名时取最短名称；跨来源命中不同目录时列出候选，请用 `-s` 限定 |
| `work -1` | 进入最近修改的项目（用 `-s` 限定来源时，只在该来源内排序） |
| `work <仓库地址>` | 默认克隆到主工作区；可用 `-s` 指定附加工作区，独立项目不能作为克隆目标 |
| `work -IndentSize 5 my-app` | 左侧缩进改为 5（默认 3，最小 3） |
| `work -Workspace D:\code my-app` | 本次只使用这个目录，忽略登记的其他来源 |
| `work -s oss` | 进入 `oss` 工作区根目录；独立项目没有共同的根目录 |
| `work -s oss -1` | 进入 `oss` 内最近修改的项目 |
| `work -s standalone editor` | 只在独立项目中查找 `editor` |
| `work -s <名称> <项目>` | 只在指定的来源中查找；与 `-w` 互斥 |

### 子命令一览

子命令只在直接运行 `gowork` 时生效，经 `work` 调用时会被当作项目名。

| 子命令 | 作用 |
| --- | --- |
| `gowork init <shell>` | 输出 shell 集成代码（`powershell`、`zsh`、`sh`、`fish`） |
| `gowork complete <kind>` | 输出项目、来源或 `-N` 序号候选，供 zsh 补全使用（如 `gowork complete projects`） |
| `gowork workspace <action>` | 添加、列出、查询或移除附加工作区，详见 `gowork workspace help` |
| `gowork project <action>` | 添加、列出、查询或移除独立项目，详见 `gowork project help` |
| `gowork prepare` | 检查节假日缓存，快过期时提前抓取 |
| `gowork config <action>` | 查看或修改配置；`gowork config help` 有完整用法 |

### 选项一览

#### 项目选择器

| 写法 | Windows PowerShell | 说明 | 范例 |
| --- | --- | --- | --- |
| `work <项目名>` | 不变 | 完整项目名、唯一前缀或仓库地址 | `work my-project` |
| `work -p <目标>` / `work --project <目标>` | `-Project <目标>`（`-Proj` / `-P`） | `<目标>` 可填项目名（即上一行所说的）或 `-N` 形式，表示最近修改的第 N 个 | `work --project my-pro` / `work --project -1` |
| `work -1` … `work -9` / `work --recent <N>` | 不变 | 最近修改的第 N 个（1 起）；`work -N` 的写法中，`N` 只能取 1~9 | `work -1` / `work --recent 10` |

`--project -<N>` （或 `--project=-<N>`）等价于 `--recent <N>`；N 在 1–9 时也等价于 `-N`。

项目选择器之间是互斥的，同时传入多个（即便彼此等价）会报错。

#### 其余选项

| 短选项 | 长选项 | 取值 | Windows PowerShell | 说明 |
| --- | --- | --- | --- | --- |
| `-i` | `--indent` | `<N>` | `-IndentSize`（`-Ind` / `-I`） | 左侧缩进空格数，最小 3 |
| `-w` | `--workspace` | `<目录>` | `-Workspace`（`-Work` / `-W`） | 本次只使用指定目录作为工作区，不加载登记 |
| `-s` | `--scope` | `<名称>` | 透传 | 限定到主工作区、附加工作区或独立项目，与 `-w` 互斥 |
| `-n` | `--no-color` | 无 | 透传 `--no-color` / `-n` | 禁用 ANSI 颜色 |
| `-h` | `--help` | 无 | 透传 `--help` / `-h` | 输出帮助 |
| | `--version` | 无 | 透传 `--version` | 输出版本 |
| `-c` | `--cwd-file` | `<文件>` | 透传 | 成功后写入目标目录；供 shell 集成内部使用 |

Windows 的 `work` 同时接受上表列出的 PowerShell 风格和 Unix 风格（`-p` / `--project`）选项；
macOS / Linux 不支持 PowerShell 风格选项。

带参数的长选项同时接受 `--opt value` 和 `--opt=value`；开关选项（不带值）写 `--opt` 或
`--opt=<true|false>`，不要写 `--opt <true|false>` 这样的选项。长选项必须用双横线，单横线只表示短选项（`-n`、`-p foo`、`-pfoo`、`-ni5`）。

短选项可以组合：`-ni 5` 或 `-ni5` 等价于 `--no-color --indent=5`。带值选项后面的剩余字符会整体作为它的值（如 `-p-1` 等价于 `--project=-1`）。

`--` 之后的参数不再按选项、`-N` 序号或仓库地址解析。例如 `work -- --no-color`
会去找名为 `--no-color` 的项目，不会关闭颜色；项目名只能写一个，多写会报错。

> [!IMPORTANT]
> 在 PowerShell 中， `--` 无效。
> 例如进入名为 `-1` 的目录可以写 `work ./-1` ，不能写 `work -- -1` 。
> 但是改为 `'--'` 即可工作，如 `work '--' -1` 。
> 未来的版本可能修复这个问题。

### 匹配与歧义

`work <名称>` 填入不同的内容时，有如下几种解析方式：

- **序号**：`work -N` 或 `work --recent N` 取最近修改的第 N 个项目。
- **显式路径**：`work ./some/path`、`work ../path`（Windows 另认 `.\`、`..\`）只查调用时所在目录下的文件系统，找不到直接报错，不会拿去匹配项目名。
- **仓库地址**：看起来像地址的参数（如 `work https://github.com/user/repo.git`）先克隆再进入。
- **项目名**：其余参数按名称查找——先找完整名，没有再按前缀匹配（大小写不敏感）。前缀唯一命中直接进入；同一来源命中多个不同名称时取最短的，并在仪表盘下方列出全部匹配；跨来源命中不同目录时列出候选，请用 `-s` 限定。不同来源有同名项目时按 `match.on_duplicate` 策略处理（默认优先你当前所在的来源）。

重名与跨来源歧义、序号与目录同名、选项名与目录同名、仓库地址的识别规则、退出码等边界情况，
见 [docs/matching.md](docs/matching.md)。

## 已知限制

- **节假日预测**：新一年的放假安排公布前，元旦、端午、春节、清明会用本地预测补齐放假与调休；劳动节、国庆节、中秋节只推算日期、按节日显示，暂时视作不放假，不推测放假天数与调休。（[详情](docs/holiday.md)）
- **农历表的局限性**：目前仅覆盖 2025–2100 年。由于地球自转周期变化，部分日期可能不准确。2053 年农历九月的偏差尤为突出。（这个项目最好能存活到那个时候……）
- **节气表的局限性**：目前仅覆盖到 2100 年。同样由于地球自转周期变化，部分日期可能不准确。

## 文档

- [手动安装与源码构建](docs/install.md)：手动安装、校验下载、源码构建、安装脚本的行为细节
- [项目匹配与边界情况](docs/matching.md)：匹配规则、重名与同名歧义、仓库地址识别、退出码
- [节假日](docs/holiday.md)：数据来源、缓存与 `prepare`、自定义节假日文件
- [shell 集成](docs/shell-integration.md)：为什么需要 shell 集成、各 shell 的实现细节

## 开发

```sh
gofmt -l .      # 应为空
go vet ./...    # 静态检查
go test ./...   # 单元测试

# 交叉编译
GOOS=windows GOARCH=amd64 go build -o bin/gowork.exe ./cmd/gowork
GOOS=darwin  GOARCH=arm64 go build -o bin/gowork-darwin-arm64 ./cmd/gowork
```

CI 在 Windows、macOS、Linux 三个平台各跑一遍 `gofmt`、`go vet` 与 `gotestsum`（摘要里会列出跳过数量，配置见 [.github/workflows/ci.yml](.github/workflows/ci.yml)）。测试会用 bash、zsh、dash、
fish 与 PowerShell 分别解析生成的集成代码，Windows 上还会额外用 PowerShell 5.1；
某个 shell 没装就跳过。CI 会在跑测试前逐个确认这些解释器都在，装失败直接报错，
避免静默失去覆盖。

代码结构、实现机制与开发约定见 [AGENTS.md](AGENTS.md)。

## 许可证

[MIT](LICENSE)。可自由使用、修改与分发，保留版权与许可声明即可。
