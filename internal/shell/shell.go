// Package shell 生成各 shell 的集成代码：只负责把目标目录切过去。
package shell

import (
	"fmt"
	"io"
	"strings"
)

// template 返回 shell 名称对应的集成代码。bash / POSIX sh 共用 initSH；
// zsh 另有自动补全支持（initZsh）。
func template(shell string) (string, bool) {
	switch strings.ToLower(shell) {
	case "powershell", "pwsh":
		return initPowerShell, true
	case "zsh":
		return initZsh, true
	case "sh", "bash", "posix":
		return initSH, true
	case "fish":
		return initFish, true
	}
	return "", false
}

// Init 把 shell 集成代码写到 out。用法是 `gowork init <shell>`，
// 由用户在 shell 配置里 eval / source 这段输出。
func Init(args []string, out io.Writer) error {
	if len(args) != 1 {
		return fmt.Errorf("用法: gowork init <shell>\n支持: powershell、zsh（含补全）、sh（bash / POSIX，zsh 也可用）、fish")
	}
	s, ok := template(args[0])
	if !ok {
		return fmt.Errorf("不支持的 shell：%s\n支持: powershell、zsh（含补全）、sh（bash / POSIX，zsh 也可用）、fish", args[0])
	}
	fmt.Fprint(out, s)
	return nil
}

// shWorkFunc 是 bash / zsh / POSIX sh 共用的 work 函数体，不含头部注释。
// initSH 与 initZsh 各自加上自己的头部，保证 `init sh` 的输出保持原样。
const shWorkFunc = `work() {
    local bin cwd_file rc
    bin=${GOWORK_BIN:-gowork}

    if ! command -v "$bin" >/dev/null 2>&1; then
        printf 'work: 未找到 %s，请先构建并放进 PATH，或用 GOWORK_BIN 指定\n' "$bin" >&2
        return 127
    fi

    cwd_file=$(command mktemp) || {
        printf 'work: 无法创建临时文件\n' >&2
        return 1
    }

    command "$bin" --cwd-file="$cwd_file" --__i-am-a-shell-function "$@"
    rc=$?

    if [ "$rc" -eq 0 ] && [ -s "$cwd_file" ]; then
        # 反斜杠让命令名不被别名替换（POSIX 行为），否则用户若 alias 过 cd 就会跑偏。
        \cd -- "$(command cat "$cwd_file")" || rc=$?
    fi

    command rm -f "$cwd_file"
    return "$rc"
}
`

const initSH = "# 由 gowork init sh 生成；bash / zsh / POSIX sh 通用。\n" + shWorkFunc

// initZsh 在 sh 函数体之后追加补全：项目名由 `gowork complete projects` 动态提供，
// 选项与取值按 gowork 的参数表描述。只注册 work，不碰 gowork 可执行文件本身。
//
// compdef 由 compinit 定义；用户没加载 compinit 时静默跳过，避免在启动时打印错误。
// 裸 -1…-9 不是 _arguments 认得的选项，所以先自己拦下来，给出 -1..-9 的候选。
const initZsh = "# 由 gowork init zsh 生成；包含 work 函数与补全。\n" + shWorkFunc + `
# ---- zsh 补全 ----
_gowork() {
    emulate -L zsh

    local -a filter candidates labels
    local i name context state state_descr line
    local -A opt_args
    # 只把范围传给补全命令，不把项目名、仓库地址等参数转发给它。
    for (( i = 2; i < CURRENT; i++ )); do
        case $words[i] in
            --) return 1 ;;
            -s|--scope|-w|--workspace)
                if (( i + 1 < CURRENT )); then
                    filter+=("$words[i]" "$words[i+1]")
                fi
                (( i++ )) ;;
            --scope=*|--workspace=*|-s?*|-w?*) filter+=("$words[i]") ;;
            -p|--project|-i|--indent|-c|--cwd-file|--recent) (( i++ )) ;;
        esac
    done

    # 裸 -1…-9 不能交给 _arguments；别名不应占用额外的序号。
    if [[ $words[CURRENT] == -[0-9]* ]]; then
        for i in "${(@f)$(command "${GOWORK_BIN:-gowork}" complete indexes "${filter[@]}" 2>/dev/null)}"; do
            [[ $i == [1-9] ]] && compadd -U -- "-$i"
        done
        return
    fi

    _arguments -s -S \
        '(-p --project)'{-p,--project}'[跳转到指定项目]:项目:->projects' \
        '--recent[按最近修改排序的第 N 个]:N:->recent' \
        '(-i --indent)'{-i,--indent}'[左侧缩进空格数，最小 3]:N:->indent' \
        '(-s --scope -w --workspace)'{-w,--workspace}'[本次只使用指定目录]:目录:_files -/' \
        '(-s --scope -w --workspace)'{-s,--scope}'[限定工作区或独立项目]:来源:->scopes' \
        '(-n --no-color)'{-n,--no-color}'[禁用 ANSI 颜色]' \
        '(-h --help)'{-h,--help}'[输出帮助]' \
        '--version[输出版本]' \
        '(-c --cwd-file)'{-c,--cwd-file}'[成功后把目标目录写入文件]:文件:_files' \
        '*:项目:->projects'

    case $state in
    projects)
        for name in "${(@f)$(command "${GOWORK_BIN:-gowork}" complete projects "${filter[@]}" 2>/dev/null)}"; do
            [[ -n $name ]] && candidates+=("$name")
        done
        (( $#candidates )) && compadd -a candidates
        ;;
    scopes)
        # 展示中文名称，插入的仍是可直接使用的范围参数。
        for name in "${(@f)$(command "${GOWORK_BIN:-gowork}" complete scopes 2>/dev/null)}"; do
            [[ -n $name ]] || continue
            candidates+=("$name")
            case $name in
                main) labels+=("主工作区") ;;
                standalone) labels+=("独立项目") ;;
                *) labels+=("$name") ;;
            esac
        done
        (( $#candidates )) && compadd -d labels -a candidates
        ;;
    recent)
        for i in "${(@f)$(command "${GOWORK_BIN:-gowork}" complete indexes "${filter[@]}" 2>/dev/null)}"; do
            [[ -n $i ]] && compadd -- "$i"
        done
        ;;
    indent)
        compadd -- 3 4 5 6 7 8 9 10
        ;;
    esac
}

if (( $+functions[compdef] )); then
    compdef _gowork work
fi
`

const initFish = `# 由 gowork init fish 生成。
function work --description 'gowork：跳转项目并渲染仪表盘'
    set -l bin gowork
    if set -q GOWORK_BIN
        set bin $GOWORK_BIN
    end

    if not command -sq $bin
        echo "work: 未找到 $bin，请先构建并放进 PATH，或用 GOWORK_BIN 指定" >&2
        return 127
    end

    set -l cwd_file (command mktemp)
    if test -z "$cwd_file"
        echo 'work: 无法创建临时文件' >&2
        return 1
    end

    command $bin --cwd-file=$cwd_file --__i-am-a-shell-function $argv
    set -l rc $status

    if test $rc -eq 0; and test -s $cwd_file
        cd (command cat $cwd_file)
        or set rc $status
    end

    command rm -f $cwd_file
    return $rc
end
`

// initPowerShell 的输出必须保持纯 ASCII：PowerShell 用控制台代码页解码原生命令的
// stdout（中文 Windows 上常见 GBK/936），UTF-8 中文会吞掉换行或引号，导致
// Invoke-Expression 报假的语法错误。所以这份模板的注释与提示语一律用英文。
//
// 不用 param 块：那样会把 `--indent 5` 的 `--indent` 绑到第一个位置参数，
// 原生参数就无法透传。没有 param 块时所有实参都在 $args，脚本里只翻译
// Windows 写法的 -Project / -IndentSize / -Workspace（含 PowerShell 的无歧义缩写），
// 其余原样交给 gowork。
const initPowerShell = `# Generated by gowork init powershell.
function global:work {
    # Translate Windows-style options to native gowork options. PowerShell
    # parameter abbreviations such as -Proj / -Ind / -Work are accepted.
    # Everything else (--no-color, -n, -1, project names, ...) is passed through.
    function Resolve-GoworkName {
        param([string]$Name)

        # Single lowercase letters are native short options (-p / -i / -w / ...).
        if ($null -eq $Name -or $Name.Length -eq 0) { return $null }
        if ($Name.Length -eq 1 -and $Name -cmatch '^[picnwh]$') { return $null }

        $found = $null
        foreach ($candidate in @('Project', 'IndentSize', 'Workspace')) {
            if ($candidate.StartsWith($Name, [System.StringComparison]::OrdinalIgnoreCase)) {
                if ($null -ne $found) { return $null }
                $found = $candidate
            }
        }
        return $found
    }

    function ConvertTo-GoworkArgs {
        param([string[]]$InputArgs)

        $items = @($InputArgs)
        $out = @()
        for ($i = 0; $i -lt $items.Count; $i++) {
            $arg = [string]$items[$i]

            # A quoted '--' reaches the function as a string. Do not translate
            # project names passed after it, even if they look like options.
            if ($arg -ceq '--') {
                for (; $i -lt $items.Count; $i++) { $out += [string]$items[$i] }
                break
            }

            if ($arg.StartsWith('-')) {
                $dashCount = 1
                if ($arg.StartsWith('--')) { $dashCount = 2 }

                $body = $arg.Substring($dashCount)
                $eq = $body.IndexOf('=')
                if ($eq -ge 0) {
                    $name = $body.Substring(0, $eq)
                    $suffix = $body.Substring($eq)
                }
                else {
                    $name = $body
                    $suffix = ''
                }

                $windowsName = Resolve-GoworkName $name
                if ($null -ne $windowsName) {
                    $nativeName = $windowsName.ToLowerInvariant()
                    if ($windowsName -eq 'IndentSize') { $nativeName = 'indent' }

                    if ($eq -ge 0) {
                        $out += "--$nativeName$suffix"
                        continue
                    }

                    $out += "--$nativeName"
                    if ($i + 1 -lt $items.Count) {
                        $i++
                        $out += [string]$items[$i]
                    }
                    continue
                }
            }

            $out += $arg
        }
        return $out
    }

    $exe = if ($env:GOWORK_BIN) { $env:GOWORK_BIN } else { 'gowork' }
    $found = if ($env:GOWORK_BIN) {
        Microsoft.PowerShell.Management\Test-Path -LiteralPath $exe -PathType Leaf
    }
    else {
        Microsoft.PowerShell.Core\Get-Command $exe -ErrorAction SilentlyContinue
    }
    if (-not $found) {
        Microsoft.PowerShell.Utility\Write-Error "gowork not found: $exe. Build it into PATH or set GOWORK_BIN."
        $global:LASTEXITCODE = 127
        return
    }

    $cwdFile = [System.IO.Path]::GetTempFileName()
    try {
        $exeArgs = @("--cwd-file=$cwdFile", "--__i-am-a-shell-function") + @(ConvertTo-GoworkArgs $args)

        # Start-Process joins arguments as-is. In a quoted argv element,
        # double backslashes before a literal quote or the closing quote.
        $argumentLine = ($exeArgs | Microsoft.PowerShell.Core\ForEach-Object {
            $escaped = $_ -creplace '(\\*)"', '$1$1\"' -creplace '(\\+)\z', '$1$1'
            '"' + $escaped + '"'
        }) -join ' '

        # Start-Process lets gowork.exe own the console directly, bypassing the
        # PowerShell output pipeline; otherwise $PSStyle.OutputRendering strips ANSI.
        $proc = Microsoft.PowerShell.Management\Start-Process -FilePath $exe -ArgumentList $argumentLine -NoNewWindow -Wait -PassThru
        $global:LASTEXITCODE = $proc.ExitCode

        if ($proc.ExitCode -eq 0) {
            # The Go binary writes UTF-8 without a BOM. Windows PowerShell 5.1
            # otherwise reads it using the system ANSI code page.
            $target = Microsoft.PowerShell.Management\Get-Content -LiteralPath $cwdFile -Encoding UTF8 -Raw -ErrorAction SilentlyContinue
            if ($target) {
                Microsoft.PowerShell.Management\Set-Location -LiteralPath $target
            }
        }
    }
    finally {
        Microsoft.PowerShell.Management\Remove-Item -LiteralPath $cwdFile -Force -ErrorAction SilentlyContinue
    }
}
`
