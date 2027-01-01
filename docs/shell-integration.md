# shell 集成

## 为什么需要 shell 集成

gowork 作为子进程改不了父 shell 的工作目录，所以需要一个 shell 函数帮助其做到这一点。
gowork 会把目标目录写进 `--cwd-file` 指定的临时文件，由 shell 侧读取后切换目录。
这一层无法省略，但不含任何业务逻辑，删掉它工具本身依然能独立运行（只是不会切目录）。

集成代码由 `gowork init <shell>` 生成，不需要在仓库里维护启动器文件。
升级 gowork 后无需重新配置 shell；但当前会话里的函数是启动时生成的，
升级后要重新加载配置（或重开终端）才会用上新版本。

## 各 shell 的实现细节

- `powershell`：函数用 `Start-Process -NoNewWindow` 让 `gowork.exe` 直接接管当前控制台。
  这样绕开了 PowerShell 的输出管线，ANSI 颜色不会被 `$PSStyle.OutputRendering` 抹掉；
  输出直接落在主机上、不进管道，所以 `$x = work` 捕获不到仪表盘。
  路径末尾的反斜杠（如 `work -Workspace 'C:\'`）会原样传给二进制。
  生成的代码保持纯 ASCII：pwsh 会按控制台代码页解码 `gowork init powershell` 的管道输出，
  中文在 GBK 环境下会被解坏并吞掉换行。
- `sh` 与 `fish`：gowork 是直接调用的（不接管道、不做命令替换），这样一来它的 stdout 才是真终端，因此清屏、窗口标题和颜色才会生效。
- `zsh`：在 sh 函数体之后追加补全脚本。`_gowork` 使用 `gowork complete projects`、
  `gowork complete scopes` 和 `gowork complete indexes` 获取项目名、来源名和 `-N` 序号。
  内置来源显示中文名称，选中后插入命令实际使用的参数。
  项目和序号候选会按已指定的 `-s` 或 `-w` 过滤。`-w` 补目录，`-i` 补缩进值，
  `--recent` 补序号，短序号只提供 `-1`…`-9`。补全依赖 zsh 的 `compinit`，
  没加载时静默跳过。oh-my-zsh / prezto 等框架通常已经加载它；手动配置的 zsh 需要在
  `eval "$(gowork init zsh)"` 之前有一句 `autoload -Uz compinit && compinit`。
