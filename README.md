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
- **按名字或前缀匹配**：先找完整名，再按不区分大小写的前缀查找。不同来源有同名项目时按[重名策略](#多工作区与重名)处理；前缀命中不同来源的多个项目且名称不同时，请用 `-s` 限定范围。

> [!NOTE]
> 这个匹配策略无疑是基础的。后续会添加更多和更人性化的模糊匹配策略。

- **按最近修改排序跳转**：通过 `-1`…`-9` 与 `--recent N` 选项进入第 N 个最近修改的项目，越界时提示有效范围。
- **识别仓库地址**：参数[看起来像](#什么样的参数会被认为是仓库地址)仓库地址时，先 `git clone` 到主工作区或 `-s` 指定的附加工作区再进入；目录已存在则直接进入。
- **管理多个来源**：默认会搜索主工作区、附加工作区和独立项目；`-s/--scope` 可临时限定来源。

主工作区路径、缩进、颜色、显示哪些行、最近活跃数量、格言等配置都可以写进 `config.toml`（[所有配置项](#配置项)）；附加工作区和独立项目登记在同目录的 `registry.toml`。

### 仪表盘

每次运行 `work` 都会先清屏（`clear_screen`，默认开），再从上到下打印：

1. **logo 与项目名**：进入具体项目时，logo 倒数第二行末尾补 `on <项目名>`（亮白色），
   窗口标题同时设为 `WORK | <项目名>`；回工作区根目录时不加。
   放不下时（缩进 + logo 35 列 + 2 空格 + 后缀 > 终端宽度）改为另起一行。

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
   | 项目 | 当前范围内的项目数（同一目录只计一次） | — |
   | 可用空间 | 目标所在卷的可用 / 总量；括号内为盘符或挂载点（根挂载点写作「根分区」）。可用空间过低时显示为红色 | 整行不显示 |
   | Git | 当前分支（空则显示 `detached`）· 改动数量（`git status --porcelain=v2 --branch` 中除 `#` 开头元信息外的行数） | 非仓库或无 git → 整行不显示 |
   | 节日 | 最近的不放假节日（如教师节、冬至）；比下一个放假日更近时才显示 | 没有时不显示 |
   | 假期 | 下一个放假日，括号内为放假天数 | 没有时不显示；两者都没有时显示 `数据获取失败⚠️` |

   ```text
         时间        2026-10-17  星期六  16:17:18
         位置        C:\Projects\awesome-project
         项目        67 个项目
         可用空间    114.0 GB / 514.0 GB  (C:)
         Git         chore/important-feature  ·  5 项未提交
         节日        冬至节📅  还有 17 天
         假期        元旦🎉  还有 27 天  (放假 3 天)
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

6. **提示区**：前缀命中多个目录、索引与目录同名、选项名与目录同名等情况发生时，会在格言之后显示警告。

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

重复执行会覆盖升级，已配置过的 PATH 与 shell 集成不会重复追加。

如果已有配置命令里的 shell 集成命令与当前 shell 不匹配（例如 zsh 里还是 `init sh`），
脚本会询问是否换成匹配当前 shell 的形式（默认换，没有可交互终端时也按默认处理）。
如果配置文件中包含多个 gowork 配置命令，默认只处理最后一个，此时脚本会先问是否去重，
再问是否把最后一个换成匹配当前 shell 的形式。

配置命令包裹在 `# >>> gowork installer >>>` 标记里，如：

```bash
# >>> gowork installer >>>
export PATH='/home/you/.local/bin':"$PATH" # 目录已在 PATH 里时无此行
eval "$(gowork init zsh)"
( command gowork prepare >/dev/null 2>&1 & ) # 后台预热节假日缓存
# <<< gowork installer <<<
```

想撤销时删掉整块即可；首尾注释标记不成对时，脚本保留原文件并提示检查。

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

预编译产物覆盖 Windows / macOS / Linux 的 amd64 与 arm64；其他平台或想从源码构建，
见[从源码构建](#从源码构建两种方式)。

### 手动安装（下载 release）

在 [Releases](https://github.com/CosmicHz/gowork/releases) 页下载对应系统的产物：

- macOS / Linux：`gowork_<版本>_<darwin|linux>_<amd64|arm64>.tar.gz`
- Windows：`gowork_<版本>_windows_<amd64|arm64>.zip`

同页的 `checksums.txt` 可以校验下载（可选），把 `0.1.0` 换成实际版本：

Windows：

```powershell
$ver = '0.1.0'
Get-FileHash ".\gowork_${ver}_windows_amd64.zip" -Algorithm SHA256
```

macOS：

```sh
ver="0.1.0"
shasum -a 256 "gowork_${ver}_darwin_arm64.tar.gz"   # Intel 用 darwin_amd64
```

Linux：

```sh
ver="0.1.0"
sha256sum "gowork_${ver}_linux_amd64.tar.gz"
```

把输出的哈希与 `checksums.txt` 里对应文件的 sha256 比对即可。

解压后把二进制放到用户目录：

Windows：

```powershell
$ver = '0.1.0'
Expand-Archive ".\gowork_${ver}_windows_amd64.zip" -DestinationPath .
New-Item -ItemType Directory -Force -Path "$env:LOCALAPPDATA\gowork\bin" | Out-Null
Copy-Item ".\gowork_${ver}_windows_amd64\gowork.exe" "$env:LOCALAPPDATA\gowork\bin\gowork.exe"
```

macOS：

```sh
ver="0.1.0"
tar -xzf "gowork_${ver}_darwin_arm64.tar.gz"   # Intel 用 darwin_amd64
mkdir -p ~/.local/bin
cp "gowork_${ver}_darwin_arm64/gowork" ~/.local/bin/gowork
chmod +x ~/.local/bin/gowork
```

Linux：

```sh
ver="0.1.0"
tar -xzf "gowork_${ver}_linux_amd64.tar.gz"
mkdir -p ~/.local/bin
cp "gowork_${ver}_linux_amd64/gowork" ~/.local/bin/gowork
chmod +x ~/.local/bin/gowork
```

然后手动把目录加入 PATH、写入 shell 集成（下面以 PowerShell、zsh 与 bash 为例）：

```powershell
[Environment]::SetEnvironmentVariable('Path',
  [Environment]::GetEnvironmentVariable('Path','User') + ';' + "$env:LOCALAPPDATA\gowork\bin", 'User')

# 在 $PROFILE 末尾加：
Invoke-Expression (& { (gowork init powershell | Out-String) })
```

```sh
# zsh
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc
echo 'eval "$(gowork init zsh)"' >> ~/.zshrc
```

```sh
# bash / POSIX sh（macOS 的 bash 用 ~/.bash_profile）
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.bashrc
echo 'eval "$(gowork init sh)"' >> ~/.bashrc
```

fish 用户改用 `fish_add_path ~/.local/bin` 和 `gowork init fish | source`。

### 从源码构建（两种方式）

需要 Go 1.26.5 或更新。

#### 方式一：手动构建

Windows：

```powershell
git clone https://github.com/CosmicHz/gowork.git
cd gowork
New-Item -ItemType Directory -Force -Path bin | Out-Null
go build -o bin\gowork.exe .\cmd\gowork

# 把 bin 目录加入用户 PATH
[Environment]::SetEnvironmentVariable('Path',
  [Environment]::GetEnvironmentVariable('Path','User') + ';' + (Join-Path $PWD 'bin'), 'User')

# 在 $PROFILE 末尾加：
Invoke-Expression (& { (gowork init powershell | Out-String) })
```

macOS / Linux（以 zsh 为例）：

```sh
git clone https://github.com/CosmicHz/gowork.git
cd gowork
mkdir -p ~/.local/bin
go build -o ~/.local/bin/gowork ./cmd/gowork

echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc
echo 'eval "$(gowork init zsh)"' >> ~/.zshrc
```

#### 方式二：用安装脚本构建

`-FromSource` / `--from-source` 不会下载 release：在仓库内用当前代码构建，否则浅克隆仓库；
仍然会自动配置 PATH 与 shell 集成（`-NoModify` / `--no-modify` 可跳过）。

```powershell
irm https://raw.githubusercontent.com/CosmicHz/gowork/main/install.ps1 -OutFile install.ps1
.\install.ps1 -FromSource
Remove-Item .\install.ps1
```

```sh
curl -fsSL https://raw.githubusercontent.com/CosmicHz/gowork/main/install.sh -o install.sh
sh install.sh --from-source
rm install.sh
```

`gowork init <shell>` 输出的函数会在 PATH 上找 `gowork`；不想放进 PATH 时，把
`GOWORK_BIN` 设成可执行文件的绝对路径即可。可填入的 shell 名称有 `powershell`、
`zsh`、`sh`（bash / POSIX，zsh 也可用）与 `fish`。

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

没有主工作区时，仍可按名称或编号进入已登记的项目，也可用 `work -s oss` 进入附加工作区。裸 `work`、显式选择主工作区（`work -s main`）以及未指定落点的克隆都需要主工作区。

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
| `[match].on_duplicate` | `current` | 跨来源同名项目的策略：`current` 优先当前所在区，`main` 优先主工作区，`error` 要求手动消歧。详见[多工作区与重名](#多工作区与重名) |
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
| `work my-a` | 前缀匹配，唯一命中就跳过去 （[详细说明](#项目名匹配)） |
| `work my` | 同一来源命中多个不同项目名时取最短名称；跨来源命中不同目录时列出候选，请用 `-s` 限定 |
| `work -1` | 进入当前范围内最近修改的项目 |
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
| `gowork complete <kind>` | 输出项目、来源或编号候选，供 zsh 补全使用（如 `gowork complete projects`） |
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

Windows 的 `work` 同时接受上表列出的 PowerShell 风格和 getopt 风格选项；macOS / Linux 不支持 PowerShell 风格选项。

带参数的长选项同时接受 `--opt value` 和 `--opt=value`；布尔选项写 `--opt` 或
`--opt=<true|false>`，不要写 `--opt <true|false>` 这样的选项。长选项必须用双横线；
单横线只表示短选项（`-n`、`-p foo`、`-pfoo`、`-ni5`）。

短选项可以组合：`-ni 5` 或 `-ni5` 等价于 `--no-color --indent=5`。带值选项后面的剩余字符会整体作为它的值（如 `-p-1` 等价于 `--project=-1`）。

`--` 之后的参数不再按选项、索引或仓库地址解析。例如 `work -- --no-color`
会去找名为 `--no-color` 的项目，不会关闭颜色；项目名只能写一个，多写会报错。

> [!IMPORTANT]
> 在 PowerShell 中， `--` 无效。
> 例如进入名为 `-1` 的目录可以写 `work ./-1` ，不能写 `work -- -1` 。
> 但是改为 `'--'` 即可工作，如 `work '--' -1` 。
> 未来的版本可能修复这个问题。

### 多工作区与重名

默认搜索所有可用来源。工作区项目用目录名，独立项目用登记名。附加工作区不可用时跳过并提示；显式指定不可用的工作区时直接报错。

例如主工作区和 `company` 都有 `api`，在 `company` 的子目录中运行 `work api`，默认进入 `company` 的 `api`。默认的「优先当前来源」按调用前所在目录判断，嵌套来源取最深的根。也可以用 `gowork config set match.on_duplicate main` 改为「优先主工作区」，或用 `gowork config set match.on_duplicate error` 禁止自动选择。优先区没有唯一匹配时，列出路径和限定来源的写法，不切目录。`work -s company api` 不受重名策略影响。

`-1` / `--recent N` 的编号默认按所有来源的实际目录修改时间统一排序；同一目录的别名只占一个编号。登记了附加工作区或独立项目时，全局的「最近活跃」会标注来源，限定范围时编号只对该范围有效。

### 显式相对路径

`work ./gowork` 只查调用时所在目录下的 `gowork`。路径不存在或不是目录时直接报错，不回退到其他来源，也不做前缀匹配。即使没有配置主工作区也能使用。

`.`、`..`、`../` 和 Windows 下的 `.\`、`..\` 同样按路径处理。`-s` 或 `-w` 可以限定仪表盘的项目列表，但不改变相对路径的起点。

### 项目名匹配

假设工作区为 `C:\Projects`，含 `my-app`、`my-service` 等项目。
执行 `work <名称>` 时，程序按顺序尝试：

1. **完整名**：先在本次范围内查找完整项目名；不同目录同名时按[重名策略](#多工作区与重名)处理。
   如 `work my-app` 会跳转到 `C:\Projects\my-app`。
2. **前缀匹配**（大小写不敏感）：取所有以该名称开头的项目；如果命中的多个别名都指向同一目录，直接进入。
   - 命中 1 个 → 跳转到它。
     如 `work my-a` 会跳转到 `C:\Projects\my-app`。
   - 跨来源命中不同名称 → 列出候选和限定来源的写法，不跳转。
   - 同一来源命中多个不同名称 → 跳转到**名字最短**的那个；长度并列时取字典序靠前的名称。
     与此同时在仪表盘下方列出全部匹配到的目录名。
     如 `work my` 会跳转到 `C:\Projects\my-app`，并在仪表盘末尾显示

     ```text
       ⚠ 前缀 'my' 匹配到多个项目，跳转到最短匹配：
           my-app
           my-service
     ```

   - 命中 0 个 → 报错，如 `目录不存在：C:\Projects\my-project`。

3. 解析失败则**不清屏、不切换目录**，退出码 1。

工作区里以 `.` 开头的目录会被跳过；指向目录的符号链接算项目。

### 索引写法

`-1` 是当前范围内**最近修改**的项目，`-2` 次之，按目录修改时间倒序。短选项只提供 `-1`…`-9`，
第 10 个及以后的请写 `--recent N`（或 `--recent=N`），例如 `work --recent 12`。
越界时报错并提示有效范围。

### 索引写法与目录同名

工作区里若有目录叫 `-1`，或有目录以 `-1` 开头（如 `-1-app`），`work -1` 仍按索引解析，不会按名字匹配或进入这些目录。
按项目名进入时请写 `work -- -1` 或 `work -- -1-app`，对于 PowerShell 用户，需把 `--` 改为 `'--'`。

如果的确出现这种情况，仪表盘下方会给出提示。

### 选项名与目录同名

工作区里若有目录叫 `-n`、`-p`、`--no-color` 等，而本次命令又确实把这些写法解析成了选项，
仪表盘下方会提示当前按选项处理，并给出消歧写法：

```text
     ⚠ "-n" 同时是工作区里的目录名与命令行选项；当前按选项解析
        要进入该目录请写 '--' -n
```

提示只给按项目名进入的参数写法，不会补全 `-w` 或 `-s`；如果本次命令已经带了这些选项，保留即可。
`--cwd-file` 是内部选项，由 shell 自动注入，`-h` / `--help` 与 `--version` 会直接退出，所以这几类不参与提示。`--` 之后的参数也不参与（因为不被解析为选项）。

### 什么样的参数会被认为是仓库地址？

判定范围与 git 自己一致：

- **带协议**：`http` `https` `ssh` `git` `ftp` `ftps`，git 的 ssh 别名
  `git+ssh://`、`ssh+git://`，以及 `file://`。
- **scp 形式**：`[user@]host:path`，用户名可省略，如 `github.com:owner/repo.git`。
  项目名含冒号时，写 `work '--' name:tag` （PowerShell 用户用 `work '--' name:tag`）；`work ./name:tag` 只查当前目录。

**不认**裸写域名，如 `github.com/owner/repo`。git 自己也把它当本地路径。
同理，单字母主机（`C:\x`、`C:/x`）按盘符处理，不会被当成地址。
这两类都会当作项目名去匹配，匹配不到就报「目录不存在」。

识别为地址后，按下面的规则落到本地：

- 本地目录名取路径的最后一段，去掉末尾的 `.git`。HTTP 地址不计查询串和片段；`file://` 和 SSH 地址按 Git 路径取名，例如 `file:///srv/repo.git#旧版` 对应目录 `repo.git#旧版`。
- scp 写法支持方括号里的 IPv6 主机，例如 `work 'git@[::1]:team/app.git'` 会克隆到 `app`。
- 名称非法（空、`.`、`..`，或含路径分隔符与通配符）时报 `无法从地址推断仓库名`，
  **不会**跑到工作区外面去写。
- **目录已存在则静默直接进入**，不重复克隆——所以重复执行是幂等的。
- 需要克隆时：先清屏，打印地址与目标，然后 git 直连控制台（进度条、SSH 与凭据提示都正常）。
  成功后重新扫描本次范围，新仓库按目录修改时间参与「最近活跃」排序。
  失败时报 `克隆失败：<地址>`，退出码 1。gowork 自己的提示和错误不显示 URL 的登录信息、
  查询串或片段；git 仍收到原始地址，git 的输出直接显示在终端。

### 节假日

- 数据来源按顺序尝试：

  1. [uapis.cn 万年历接口](https://uapis.cn/docs/api-reference/get-misc-holiday-calendar)：按天查询，
     一次请求拿到当天与前后一段时间的法定假日和公历 / 农历节日。
  2. [holiday-cn](https://github.com/NateScarlet/holiday-cn) 的年度 JSON（jsdelivr 镜像）
  3. 本地规则：按星期预测元旦、端午、春节、清明的放假区间和调休；
     另按固定日期或农历推算劳动节、国庆节、中秋节的日期，但暂时视作不放假。
     官方数据已经给出某个节日的放假安排时以官方为准，否则用预测补齐；
     网络来源全部不可用时，才只用本地规则。预测不等于官方安排。

- 优先显示下一个**放假日**：今天放假就直接显示今天，否则显示最近的法定放假日。
  放假天数按整段假期计算，所以假期中途看到的也是完整天数。接口标为节气的条目不参与展示，调休上班也不算放假。
- 法定放假安排还没公布时：元旦、端午、春节、清明用本地预测补齐放假与调休；
  劳动节、国庆节、中秋节只推算日期、按节日（而不是假期）显示，暂不显示放假天数；
  其它节日仍只显示最近的公历或农历节日，不显示放假天数。
- 文案分档：`就是今天！` / `就在明天！` / `还有 N 天，倒计时开始！`（N ≤ 3）/ `还有 N 天`；
  统计到放假天数时追加 `(放假 N 天)`。
- 仪表盘把两类分开显示：`节日` 是最近的不放假节日，`假期` 是下一个放假日；
  只有节日比假期更近时才同时出现两行。
- 两个网络来源都失败时，先复用过期缓存，再只用本地规则；
  本地规则也挑不出未来节日时才显示 `数据获取失败⚠️`。
- 普通运行时节假日网络最多等约 1 秒，超时先复用过期缓存，没有就退到本地规则；
  需要完整抓取时运行 `gowork prepare`，它使用正常的网络超时。
- 缓存文件在用户缓存目录：Windows `%LOCALAPPDATA%\gowork\holiday-cache.json`、
  macOS `~/Library/Caches/gowork/holiday-cache.json`、Linux `~/.cache/gowork/holiday-cache.json`。
  缓存里是整理后的节日列表（日期、名称、类型），同时记录来源与抓取时间。
  uapis.cn 的缓存只要还有未来的节日就直接复用；holiday-cn 与本地规则的缓存分别保留
  24 小时与 1 小时，过期后会重新尝试主接口。联网全部失败时会先复用过期但仍能用的缓存，
  再退到本地规则。
- 想提前检查缓存可以运行 `gowork prepare`：缓存剩余覆盖期还够（最晚一条距今超过 7 天）
  时直接复用，否则按上面的顺序请求网络；本地规则生成的缓存不算可用。
  抓取或写盘失败时报错并退出 1。它适合放进 shell 初始化里后台运行，
  这样 `work` 通常直接命中缓存，不必等网络。
- 同一时刻只会有一个进程请求接口，其余直接使用缓存或本地规则；抓取失败后 5 分钟内也不会重复尝试。

#### 本地节假日文件

想补充 uapis.cn 与 holiday-cn 没收录的节日，可以在配置目录放两个 TOML 文件：

- `holidays.toml`：可信源，始终读取，只补网络缺口。
- `holidays-fallback.toml`：后备源，只在两个网络来源都失败时读取。

```toml
[[holiday]]
date = "2026-09-10"
name = "教师节"
type = "festival"   # festival=不放假，rest=放假

[[holiday]]
date = "2026-10-01"
name = "国庆节"
type = "rest"
days = 3            # 可选，默认 1，按连续日期展开
```

规则：

- `festival` 是不放假的节日，`rest` 是放假日；`days` 只对 `rest` 生效，最大 60。
- 可信文件不会覆盖官方放假安排：官方已有同一次节日的放假日时跳过；
  官方只有节日、没有放假时，用可信文件补上放假信息。
- 可信文件里已有的节日，不再使用内置的元旦/端午/春节预测；没有时才用预测补齐。
- 后备文件只在 uapis.cn 与 holiday-cn 都失败时使用，并优先于内置的本地预测规则。
- 文件缺失或格式错误会被忽略，不影响网络数据。

配置目录与 `config.toml` 相同：Windows `%APPDATA%\gowork`、macOS
`~/Library/Application Support/gowork`、Linux/WSL `~/.config/gowork`。

### 退出码与失败行为

| 码 | 含义 |
| --- | --- |
| 0 | 成功（并写入目标目录，shell 函数据此 `Set-Location` / `cd`） |
| 1 | 业务错误：目录不存在、索引越界、克隆失败、未配置工作区、推断不出仓库名、配置文件损坏、`gowork prepare` 抓取失败 |
| 2 | 参数错误，例如未知子命令、`--indent` 小于 3、`init` 指定了不支持的 shell |

失败时统一**不切换目录**，错误写到 stderr（终端下为红字）。解析阶段的失败不清屏（保留现场），
克隆失败时屏幕已清（因为要显示克隆过程）。

### 对可执行文件使用目标选择器

进入项目应当使用 `work` 命令，而不是 `gowork`。直接写项目名（如 `gowork my-app`）会被当作子命令而报错。改用其它目标选择器，如 `gowork --project=my-app`、`gowork -1` 或 `gowork --recent 1`，程序仍会像 `work` 命令一样解析项目名并展示仪表盘。与使用 `work` 命令不同，**这样做不会进行任何实际的目录切换。**

```powershell
.\bin\gowork.exe --workspace C:\Projects --project my-app --no-color
```

```sh
./bin/gowork --workspace ~/Projects --project my-app --no-color
```

`--no-color` 只关闭颜色；清屏和窗口标题由「stdout 是否是真实终端」决定，与它无关。
`--cwd-file <路径>` 把目标目录写进文件。（shell 函数就是靠它回传的）

`gowork init <shell>` 把 shell 集成代码打印到 stdout，可以直接查看，也可以像安装步骤那样
接进 shell 配置：

```sh
./bin/gowork init sh
```

## 目录结构

```text
gowork/
├── cmd/gowork/          入口，只把 os.Args 交给 internal/cli
├── internal/
│   ├── cli/             参数解析、编排与退出码
│   ├── config/          工作区解析、配置文件与缓存目录
│   ├── console/         控制台唯一出口：输出、ANSI 颜色与调色板、清屏、窗口标题、失败退出
│   ├── fileutil/        用户文件的原子替换写入
│   ├── project/         扫描工作区、最近项目索引、前缀匹配、git 状态
│   ├── render/          仪表盘渲染、宽度对齐、克隆提示
│   ├── holiday/         节假日查询、缓存与「节日 / 假期」行文案
│   ├── clone/           仓库地址识别、仓库名推断、git clone
│   ├── shell/           gowork init 的 shell 集成模板（sh / fish / powershell / zsh）
│   └── platform/        颜色开关、VT、磁盘空间与文件锁
├── install.sh           下载或构建二进制并安装，配置 PATH 与 shell 集成
├── install.ps1          Windows 安装脚本，同上
└── .github/workflows/   CI 与发布
```

平台相关的只有 `platform` 里的 `EnableVT`、`DiskUsage` 与 `TryLockFile`，用构建标签隔开；
其余包与平台无关，可在任意平台 `go test`。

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

## 为什么需要 shell 集成

gowork 作为子进程改不了父 shell 的工作目录，所以需要一个 shell 函数帮助其做到这一点。
gowork 会把目标目录写进 `--cwd-file` 指定的临时文件，由 shell 侧读取后切换目录。
这一层无法省略，但不含任何业务逻辑，删掉它工具本身依然能独立运行（只是不会切目录）。

集成代码由 `gowork init <shell>` 生成，不需要在仓库里维护启动器文件：

- `powershell`：函数用 `Start-Process -NoNewWindow` 让 `gowork.exe` 直接接管当前控制台。
  这样绕开了 PowerShell 的输出管线，ANSI 颜色不会被 `$PSStyle.OutputRendering` 抹掉；
  输出直接落在主机上、不进管道，所以 `$x = work` 捕获不到仪表盘。
  路径末尾的反斜杠（如 `work -Workspace 'C:\'`）会原样传给二进制。
  生成的代码保持纯 ASCII：pwsh 会按控制台代码页解码 `gowork init powershell` 的管道输出，
  中文在 GBK 环境下会被解坏并吞掉换行。
- `sh` 与 `fish`：gowork 是直接调用的（不接管道、不做命令替换），这样一来它的 stdout 才是真终端，因此清屏、窗口标题和颜色才会生效。
- `zsh`：在 sh 函数体之后追加补全脚本。`_gowork` 使用 `gowork complete projects`、
  `gowork complete scopes` 和 `gowork complete indexes` 获取项目名、来源名和编号。
  内置来源显示中文名称，选中后插入命令实际使用的参数。
  项目和编号候选会按已指定的 `-s` 或 `-w` 过滤。`-w` 补目录，`-i` 补缩进值，
  `--recent` 补编号，短索引只提供 `-1`…`-9`。补全依赖 zsh 的 `compinit`，
  没加载时静默跳过。oh-my-zsh / prezto 等框架通常已经加载它；手动配置的 zsh 需要在
  `eval "$(gowork init zsh)"` 之前有一句 `autoload -Uz compinit && compinit`。

## 已知限制

- **字符宽度**：`internal/render` 的 `runeWidth` 是 UAX #11 East Asian Width 的近似。零宽字符交给标准库的真实 Unicode 类别判断，宽字符区段手工列举，歧义宽度一律按 1 列——它本就取决于终端配置。只服务行标签补白与「最近活跃」名字列两处对齐。
- **节假日预测**：新一年的放假安排公布前，元旦、端午、春节、清明会用本地预测补齐放假与调休；劳动节、国庆节、中秋节只推算日期、按节日显示，暂时视作不放假，不推测放假天数与调休。
- **农历表的局限性**：目前仅覆盖 2025–2100 年。由于地球自转周期变化，部分日期可能不准确。2053 年农历九月的偏差尤为突出。（这个项目最好能存活到那个时候……）
- **节气表的局限性**：目前仅覆盖到 2100 年。同样由于地球自转周期变化，部分日期可能不准确。

## 许可证

[MIT](LICENSE)。可自由使用、修改与分发，保留版权与许可声明即可。
