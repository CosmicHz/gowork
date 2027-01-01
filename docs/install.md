# 手动安装与源码构建

一键安装覆盖大多数场景，见 [README](../README.md#安装)。本文覆盖剩下的方式：
手动安装、校验下载、从源码构建，以及安装脚本交互行为的细节。

## 手动安装（下载 release）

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

## 从源码构建（两种方式）

需要 Go 1.26.5 或更新。

### 方式一：手动构建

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

### 方式二：用安装脚本构建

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

## 安装脚本的行为细节

一键安装脚本除了下载与安装，还会按情况与用户交互：

- 已写入配置命令里的 shell 集成与当前 shell 不匹配（例如 zsh 里还是 `init sh`）时，
  脚本会询问是否换成匹配当前 shell 的形式（默认换；没有可交互终端时也按默认处理）。
- 配置文件里已有多个 gowork 配置命令时，默认只处理最后一个；此时脚本会先问是否去重
  （默认不去重，只删前面的，不动最后一个），再问是否把最后一个换成匹配当前 shell 的形式。两步独立。
- 配置命令包裹在 `# >>> gowork installer >>>` 与 `# <<< gowork installer <<<` 标记里；
  首尾标记不成对时，脚本保留原文件并提示检查。
- 自动配置失败只警告并打印手动步骤，不影响二进制安装。
- 预编译产物只覆盖 linux / darwin / windows 的 amd64 / arm64；其他平台请用源码构建。
