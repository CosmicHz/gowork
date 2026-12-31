#!/bin/sh
# gowork 安装脚本：下载最新 release 的二进制，装进用户目录，
# 并把 PATH 与 work 集成写进当前 shell 的配置（可用 --no-modify 跳过）。
# 默认优先正式版；取不到时自动回退到最新发布版本。
#
# 用法：
#   curl -fsSL https://raw.githubusercontent.com/CosmicHz/gowork/main/install.sh | sh
#   ./install.sh --bin-dir ~/.local/bin
#   ./install.sh --no-modify
#   ./install.sh --from-source
#
# 默认只支持 linux / darwin 的 amd64 / arm64；其他平台用 --from-source。
# 重复执行会覆盖升级，已配置过的 PATH / shell 集成不会重复追加。

set -eu

repo="CosmicHz/gowork"
repo_url="https://github.com/$repo.git"
latest_api="https://api.github.com/repos/$repo/releases/latest"
releases_api="https://api.github.com/repos/$repo/releases"
bin_dir="${GOWORK_BIN_DIR:-$HOME/.local/bin}"
from_source=0
no_modify=0
pre_release=0
tmp_dir=""

marker_begin="# >>> gowork installer >>>"
marker_end="# <<< gowork installer <<<"

usage() {
    cat <<'EOF'
用法: install.sh [选项]

选项:
  --bin-dir <路径>  安装目录，默认 ~/.local/bin，也可用 GOWORK_BIN_DIR 指定
  --from-source     从源码构建（需要 Go；在仓库内用当前代码，否则浅克隆）
  --pre-release     直接安装最新的预发布版本（默认优先正式版，找不到时回退）
  --no-modify       只装二进制，不改 PATH，也不写 shell 配置
  -h, --help        显示这段帮助
EOF
}

die() {
    printf 'install: %s\n' "$1" >&2
    exit 1
}

need() {
    command -v "$1" >/dev/null 2>&1 || die "需要 $1，但没有找到"
}

has() {
    command -v "$1" >/dev/null 2>&1
}

cleanup() {
    if [ -n "$tmp_dir" ]; then
        rm -rf "$tmp_dir"
    fi
}

fetch() {
    if has curl; then
        curl -fsSL "$1"
    elif has wget; then
        wget -qO- "$1"
    else
        die '需要 curl 或 wget 下载 release'
    fi
}

download() {
    if has curl; then
        curl -fsSL -o "$2" "$1"
    else
        wget -qO "$2" "$1"
    fi
}

# release_tag 从 release 响应里取第一个 tag_name；取不到时输出空。
release_tag() {
    printf '%s\n' "$1" | grep -m1 '"tag_name"' | cut -d'"' -f4
}

# 当前 shell 的配置文件；识别不了就返回 1。
detect_rc() {
    case "${SHELL##*/}" in
    zsh) printf '%s\n' "${ZDOTDIR:-$HOME}/.zshrc" ;;
    bash)
        if [ "$(uname -s 2>/dev/null || true)" = Darwin ]; then
            printf '%s\n' "$HOME/.bash_profile"
        else
            printf '%s\n' "$HOME/.bashrc"
        fi
        ;;
    fish) printf '%s\n' "${XDG_CONFIG_HOME:-$HOME/.config}/fish/config.fish" ;;
    sh | dash) printf '%s\n' "$HOME/.profile" ;;
    *) return 1 ;;
    esac
}

dir_in_path() {
    case ":$PATH:" in
    *":$bin_dir:"*) return 0 ;;
    *) return 1 ;;
    esac
}

print_manual() {
    if ! manual_path=$(path_line_for_kind "$(hook_kind_for_shell)"); then
        printf '安装目录包含冒号或换行；请选择可写入 PATH 的安装目录。\n'
        return
    fi
    printf '手动步骤（写入你的 shell 配置）：\n'
    printf '  %s\n' "$manual_path" "$(hook_line_for_kind "$(hook_kind_for_shell)")" \
        "$(prepare_line_for_kind "$(hook_kind_for_shell)")"
    printf '然后重开终端。\n'
}

# hook_kind_for_shell 返回当前 shell 期望的 init 类型：zsh / fish / sh。
hook_kind_for_shell() {
    case "${SHELL##*/}" in
    zsh) printf 'zsh\n' ;;
    fish) printf 'fish\n' ;;
    *) printf 'sh\n' ;;
    esac
}

# path_line_for_kind 返回该 init 类型对应的 PATH 配置行。
path_line_for_kind() {
    case "$bin_dir" in
        *:* | *'
'*) return 1 ;;
    esac
    if [ "$1" = fish ]; then
        quoted_dir=$(printf '%s\n' "$bin_dir" | sed 's/[\"$\\]/\\&/g') || return 1
        # 直接调整本会话的 PATH，包括已在其中的旧安装目录；不写 fish 通用变量。
        printf 'fish_add_path --path --move -- "%s"' "$quoted_dir"
    else
        # POSIX 单引号也能阻止交互 shell 展开 !；只把现有 PATH 放在双引号中。
        quoted_dir=$(printf '%s\n' "$bin_dir" | sed "s/'/'\\\\''/g") || return 1
        printf "export PATH='%s':\"\$PATH\"" "$quoted_dir"
    fi
}

# hook_line_for_kind 返回该 init 类型对应的集成行。
hook_line_for_kind() {
    case "$1" in
    fish) printf '%s' 'gowork init fish | source' ;;
    zsh) printf '%s' 'eval "$(gowork init zsh)"' ;;
    *) printf '%s' 'eval "$(gowork init sh)"' ;;
    esac
}

# prepare_line_for_kind 返回后台预热节假日缓存的行：输出与失败都丢弃。
# POSIX 侧放进子 shell 再后台运行，避免交互式 shell 打印作业号。
prepare_line_for_kind() {
    case "$1" in
    fish) printf '%s' 'command gowork prepare >/dev/null 2>&1 &' ;;
    *) printf '%s' '( command gowork prepare >/dev/null 2>&1 & )' ;;
    esac
}

# 只识别独立的已知命令，不执行或尝试解析任意用户 shell 脚本。
# 所有读取与写入共用同一套标记规则，不完整的块一律拒绝修改。
scan_rc() {
    GOWORK_RC_PATH="${3:-}" GOWORK_RC_OLD_PATH="${4:-}" GOWORK_RC_HOOK="${5:-}" \
        awk -v begin="$marker_begin" -v end="$marker_end" -v mode="$2" \
        -v last="${6:-0}" -v add_path="${7:-0}" -v hook_mode="${8:-replace}" \
        -v no_final_lf="${9:-0}" -v prepare="${10:-}" '
        function command_is(line, cmd, rest) {
            if (cmd == "" || index(line, cmd) != 1) return 0
            rest = substr(line, length(cmd) + 1)
            return rest == "" || rest ~ /^[[:blank:]]+(#.*)?$/
        }
        function hook_kind(line) {
            if (line ~ /^gowork[[:blank:]]+init[[:blank:]]+fish[[:blank:]]*\|[[:blank:]]*source([[:blank:]]+#.*)?[[:blank:]]*$/) return "fish"
            if (line ~ /^eval[[:blank:]]+"\$\(gowork[[:blank:]]+init[[:blank:]]+zsh\)"([[:blank:]]+#.*)?[[:blank:]]*$/) return "zsh"
            if (line ~ /^eval[[:blank:]]+"\$\(gowork[[:blank:]]+init[[:blank:]]+sh\)"([[:blank:]]+#.*)?[[:blank:]]*$/) return "sh"
            return ""
        }
        function is_path(line) {
            return (line ~ /^export[[:blank:]]+PATH=("([^"\\]|\\.)*:\$PATH"|\047[^\047]*(\047\\\047\047[^\047]*)*\047:"\$PATH")([[:blank:]]+#.*)?[[:blank:]]*$/ ||
                    line ~ /^fish_add_path[[:blank:]]+(--path --move --[[:blank:]]+)?"([^"\\]|\\.)*"([[:blank:]]+#.*)?[[:blank:]]*$/)
        }
        # 后台预热行有两种写法：POSIX 的子 shell 形式与 fish 的直接后台形式。
        function is_prepare(line) {
            return (line ~ /^\([[:blank:]]*command[[:blank:]]+gowork[[:blank:]]+prepare[[:blank:]]+>\/dev\/null[[:blank:]]+2>&1[[:blank:]]+&[[:blank:]]*\)([[:blank:]]+#.*)?$/ ||
                    line ~ /^command[[:blank:]]+gowork[[:blank:]]+prepare[[:blank:]]+>\/dev\/null[[:blank:]]+2>&1[[:blank:]]+&([[:blank:]]+#.*)?$/)
        }
        # 缓存最后一条输出，在 EOF 保留原文件有没有末尾换行。
        function emit(text) {
            if (have_output) print output
            output = text
            output_nr = NR
            have_output = 1
        }
        BEGIN {
            path = ENVIRON["GOWORK_RC_PATH"]
            old_path = ENVIRON["GOWORK_RC_OLD_PATH"]
            hook = ENVIRON["GOWORK_RC_HOOK"]
            writing = mode == "rewrite" || mode == "dedupe"
        }
        {
            line = $0
            cr = sub(/\r$/, "", line) ? "\r" : ""
            sub(/[[:blank:]]+$/, "", line)
            if (line == begin) {
                if (in_block) { bad = 1; exit 1 }
                in_block = 1
                block++
                last_kind = last_path = ""
                prepare_done = 0
                if (mode == "rewrite" || (mode == "dedupe" && block == last)) emit($0)
                next
            }
            if (line == end) {
                if (!in_block) { bad = 1; exit 1 }
                if (mode == "rewrite" && block == last) {
                    if (!path_done && add_path) emit(path cr)
                    if (!hook_done && hook_mode != "keep-hook") emit(hook cr)
                    if (!prepare_done && prepare != "") emit(prepare cr)
                }
                in_block = 0
                if (mode == "rewrite" || (mode == "dedupe" && block == last)) emit($0)
                next
            }
            sub(/^[[:blank:]]+/, "", line)
            kind = hook_kind(line)
            if (in_block && is_prepare(line)) {
                any_prepare = 1
                if (mode == "rewrite" && block == last) {
                    # 统一换成目标 shell 的写法，避免 fish 与 POSIX 混用。
                    if (!prepare_done && prepare != "") { emit(prepare cr); prepare_done = 1 }
                    next
                }
            }
            if (command_is(line, path) || command_is(line, old_path)) path_matches = 1
            if (!in_block && kind != "") outside_hook = 1
            if (in_block) {
                path_entry = is_path(line)
                if (path_entry) { last_path = line; any_path = 1 }
                if (kind != "") { last_kind = kind; any_hook = 1 }
                if (mode == "rewrite" && block == last) {
                    if (path_entry) {
                        if (!path_done) { emit(path cr); path_done = 1 }
                        next
                    }
                    if (kind != "") {
                        if (!path_done && add_path) { emit(path cr); path_done = 1 }
                        if (hook_mode != "keep-hook") {
                            if (!hook_done) { emit(hook cr); hook_done = 1 }
                            next
                        }
                    }
                }
            }
            if (writing && (mode == "rewrite" || !in_block || block == last)) emit($0)
        }
        END {
            if (bad || in_block || (writing && block != last)) exit 1
            if (mode == "count") print block + 0
            if (mode == "kind") print last_kind
            if (mode == "last-path") print last_path
            if (mode == "any-path" && !any_path) exit 1
            if (mode == "any-hook" && !any_hook) exit 1
            if (mode == "any-prepare" && !any_prepare) exit 1
            if (mode == "matches-path" && !path_matches) exit 1
            if (mode == "outside-hook" && !outside_hook) exit 1
            if (writing && have_output) printf "%s%s", output, (no_final_lf && output_nr == NR ? "" : "\n")
        }
    ' "$1"
}

block_hook_kind() { scan_rc "$1" kind; }
block_count() { scan_rc "$1" count; }
block_has_path() { scan_rc "$1" any-path; }
block_has_hook() { scan_rc "$1" any-hook; }
block_has_prepare() { scan_rc "$1" any-prepare; }
last_block_path() { scan_rc "$1" last-path; }

rc_has_path() {
    [ -f "$1" ] || return 1
    old_path_line=""
    if [ "$2" = fish ]; then
        old_path_line=${3#fish_add_path --path --move -- }
        old_path_line="fish_add_path $old_path_line"
    else
        old_quoted_dir=$(printf '%s\n' "$bin_dir" | sed 's/["$`\\]/\\&/g') || return 1
        old_path_line=$(printf 'export PATH="%s:$PATH"' "$old_quoted_dir")
    fi
    scan_rc "$1" matches-path "$3" "$old_path_line"
}

update_blocks() {
    update_rc=$1
    update_mode=$2
    update_count=$(block_count "$update_rc") || return 1
    [ "$update_count" -gt 0 ] || return 1
    # 在 POSIX awk 中无法区分末行有无换行，单独探测。
    last_byte=$(tail -c 1 "$update_rc" && printf '.') || return 1
    no_final_lf=0
    [ "$last_byte" = "
." ] || no_final_lf=1
    upgrade_tmp=$(mktemp) || return 1
    if ! scan_rc "$update_rc" "$update_mode" "${3:-}" "" "${4:-}" \
        "$update_count" "${5:-0}" "${6:-replace}" "$no_final_lf" "${7:-}" >"$upgrade_tmp"; then
        rm -f "$upgrade_tmp"
        return 1
    fi
    # 用 cat 覆盖，保留原文件的权限与 inode。
    if ! cat "$upgrade_tmp" >"$update_rc"; then
        rm -f "$upgrade_tmp"
        return 1
    fi
    rm -f "$upgrade_tmp"
}

# 第三个参数可要求补 PATH，第四个参数 keep-hook 保留用户选择的 hook。
rewrite_last_block() {
    rewrite_path=$(path_line_for_kind "$2") || return 1
    rewrite_prepare=$(prepare_line_for_kind "$2") || return 1
    update_blocks "$1" rewrite "$rewrite_path" "$(hook_line_for_kind "$2")" "${3:-0}" "${4:-replace}" "$rewrite_prepare"
}

# 去重删除前面的配置块，最后一个及块外内容原样保留。
dedupe_blocks() { update_blocks "$1" dedupe; }

# confirm_action 打印提示并询问，默认同意。
# curl | sh 时 stdin 是管道，所以从 /dev/tty 读；打不开终端就按默认处理。
confirm_action() {
    if ( : </dev/tty ) 2>/dev/null; then
        printf '%s [Y/n] ' "$1" >&2
        upgrade_answer=""
        read -r upgrade_answer </dev/tty 2>/dev/null || upgrade_answer=""
        case "$upgrade_answer" in
        "" | [Yy] | [Yy][Ee][Ss]) return 0 ;;
        *) return 1 ;;
        esac
    fi
    return 0
}

# confirm_action_no 与 confirm_action 相同，但默认不同意。
confirm_action_no() {
    if ( : </dev/tty ) 2>/dev/null; then
        printf '%s [y/N] ' "$1" >&2
        upgrade_answer=""
        read -r upgrade_answer </dev/tty 2>/dev/null || upgrade_answer=""
        case "$upgrade_answer" in
        [Yy] | [Yy][Ee][Ss]) return 0 ;;
        *) return 1 ;;
        esac
    fi
    return 1
}

# setup_env 把 PATH 与 work 集成写进当前 shell 的 rc；失败只警告，不影响安装。
# 改到需要重开终端才生效的内容时，把 restart_needed 置 1，供结尾统一提示。
setup_env() {
    restart_needed=0
    rc=$(detect_rc) || rc=""
    if [ -z "$rc" ]; then
        printf '\n未识别当前 shell，未修改 PATH 或 shell 配置。\n'
        print_manual
        return
    fi

    expected=$(hook_kind_for_shell)
    if ! path_line=$(path_line_for_kind "$expected"); then
        printf '\n未修改 PATH 或 shell 配置。\n'
        print_manual
        return
    fi
    hook_line=$(hook_line_for_kind "$expected")
    prepare_line=$(prepare_line_for_kind "$expected") || return 1
    count=0
    if [ -f "$rc" ] && ! count=$(block_count "$rc"); then
        printf '\n无法读取 %s 或 gowork 配置块标记不完整，未修改；请手动检查标记。\n' "$rc"
        print_manual
        return
    fi
    if [ "$count" -gt 0 ]; then
        current=$(block_hook_kind "$rc")
        if [ "$count" -gt 1 ]; then
            target_label='最后一个配置命令'
        else
            target_label='配置命令'
        fi

        if [ "$count" -gt 1 ]; then
            if [ -z "$current" ]; then
                printf '\n%s 里有多个配置命令，但最后一个没有 shell 集成命令，跳过去重。\n' "$rc"
            elif confirm_action_no "检测到 $rc 里有 $count 个 gowork 配置命令；是否去重，只保留最后一个？"; then
                if dedupe_blocks "$rc"; then
                    printf '\n已去掉 %s 里多余的 gowork 配置命令，只保留最后一个。\n' "$rc"
                else
                    printf '\n无法去重 %s，请手动只保留最后一个配置命令。\n' "$rc"
                fi
            else
                printf '\n保留 %s 里的 %s 个 gowork 配置命令。\n' "$rc" "$count"
            fi
        fi

        managed_path=$(last_block_path "$rc")
        add_path=0
        if [ -z "$managed_path" ] && ! dir_in_path && ! rc_has_path "$rc" "$expected" "$path_line"; then
            add_path=1
        fi
        need_prepare=0
        block_has_prepare "$rc" || need_prepare=1

        if [ -n "$current" ] && [ "$current" != "$expected" ]; then
            if confirm_action "检测到 $rc 里的${target_label}是 init $current，当前 shell 需要 init $expected；是否换掉？"; then
                if rewrite_last_block "$rc" "$expected" "$add_path"; then
                    restart_needed=1
                    printf '\n已把 %s 里的%s从 init %s 换成 init %s。\n' "$rc" "$target_label" "$current" "$expected"
                else
                    printf '\n无法更新 %s，请手动把%s改成 init %s 并检查 PATH。\n' "$rc" "$target_label" "$expected"
                fi
                return
            fi
            printf '\n保留 %s 里的%s（init %s）；要匹配当前 shell 请手动改成 init %s。\n' "$rc" "$target_label" "$current" "$expected"
        fi

        hook_update=keep-hook
        # 无 hook 时补上缺失的集成；已由块外或旧块加载时不重复添加。
        if [ -z "$current" ] && ! block_has_hook "$rc" && ! scan_rc "$rc" outside-hook; then
            hook_update=replace
        fi
        if [ "$hook_update" = replace ] || [ "$add_path" -eq 1 ] ||
            [ "$need_prepare" -eq 1 ] ||
            { [ -n "$managed_path" ] && [ "$managed_path" != "$path_line" ]; }; then
            if rewrite_last_block "$rc" "$expected" "$add_path" "$hook_update"; then
                restart_needed=1
                if [ "$hook_update" = replace ]; then
                    printf '\n已补齐 %s 里的 gowork 配置命令。\n' "$rc"
                elif [ "$add_path" -eq 1 ] ||
                    { [ -n "$managed_path" ] && [ "$managed_path" != "$path_line" ]; }; then
                    printf '\n已更新 %s 里的 gowork PATH。\n' "$rc"
                else
                    printf '\n已补上 %s 里的缓存预热命令。\n' "$rc"
                fi
            else
                printf '\n无法更新 %s，请手动检查 PATH 和 shell 集成。\n' "$rc"
            fi
            return
        fi

        if [ "$count" -gt 1 ]; then
            return
        fi

        printf '\n%s 里已有 gowork 配置命令，跳过 PATH 与集成配置。\n' "$rc"
        return
    fi

    need_path=0
    if ! dir_in_path && ! rc_has_path "$rc" "$expected" "$path_line"; then
        need_path=1
    fi

    need_hook=0
    if [ ! -f "$rc" ] || ! scan_rc "$rc" outside-hook; then
        need_hook=1
    fi

    if [ "$need_path" -eq 0 ] && [ "$need_hook" -eq 0 ]; then
        printf '\nPATH 与 work 集成已配置，无需修改。\n'
        return
    fi

    rc_dir=$(dirname "$rc")
    if ! mkdir -p "$rc_dir" 2>/dev/null; then
        printf '\n无法创建 %s，未修改 PATH 或 shell 配置。\n' "$rc_dir"
        print_manual
        return
    fi

    # 逐段拼接并保留换行；命令替换会吞掉行尾换行，所以这里用字面换行。
    block="
$marker_begin"
    if [ "$need_path" -eq 1 ]; then
        block="$block
$path_line"
    fi
    if [ "$need_hook" -eq 1 ]; then
        block="$block
$hook_line"
    fi
    block="$block
$prepare_line"
    block="$block
$marker_end"

    # 用单条 printf 追加：Bash 对 `{ ... } >>缺失目录` 会错误地返回 0，
    # 这里需要拿到真实的写入结果。
    if ! printf '%s\n' "$block" >>"$rc" 2>/dev/null; then
        printf '\n无法写入 %s，未修改 PATH 或 shell 配置。\n' "$rc"
        print_manual
        return
    fi

    printf '\n'
    restart_needed=1
    if [ "$need_path" -eq 1 ]; then
        printf '已把 %s 加入 PATH：%s\n' "$bin_dir" "$rc"
    fi
    if [ "$need_hook" -eq 1 ]; then
        printf '已把 work 集成写入：%s\n' "$rc"
    fi
}

install_from_source() {
    # go.mod 在 Windows 检出时可能是 CRLF，用前缀匹配，别让 \r 破坏判断。
    if [ -f go.mod ] && grep -q '^module gowork' go.mod; then
        src_dir=$(pwd)
        printf '使用当前目录的源码：%s\n' "$src_dir"
    else
        need git
        tmp_dir=$(mktemp -d) || die '无法创建临时目录'
        printf '克隆 %s\n' "$repo_url"
        git clone --depth 1 "$repo_url" "$tmp_dir/gowork" || die "克隆失败：$repo_url"
        src_dir="$tmp_dir/gowork"
    fi

    need go
    mkdir -p "$bin_dir" || die "无法创建安装目录：$bin_dir"
    # 从源码构建时用 commit hash 作版本号；取不到（如源码包无 .git）就退回默认 dev。
    version=$(cd "$src_dir" && git rev-parse --short HEAD 2>/dev/null || true)
    [ -n "$version" ] || version=dev
    printf '构建 %s/gowork（版本 %s）\n' "$bin_dir" "$version"
    (cd "$src_dir" && go build -trimpath -ldflags "-X gowork/internal/cli.Version=$version" -o "$bin_dir/gowork" ./cmd/gowork) || die '构建失败'
}

install_from_release() {
    os_name=$(uname -s 2>/dev/null || true)
    case "$os_name" in
    Linux) os_name=linux ;;
    Darwin) os_name=darwin ;;
    MINGW* | MSYS* | CYGWIN*) die 'Windows 请改用 install.ps1' ;;
    *) die "不支持的系统：${os_name:-unknown}（请用 --from-source 自行构建）" ;;
    esac

    machine=$(uname -m 2>/dev/null || true)
    case "$machine" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) die "不支持的架构：${machine:-unknown}（请用 --from-source 自行构建）" ;;
    esac

    # 默认用 /releases/latest 取正式版；取不到时回退到列表第一条（即使它是预发布）。
    # --pre-release 直接取列表第一条。未认证的列表接口不返回 draft，但包含预发布。
    if [ "$pre_release" -eq 1 ]; then
        payload=$(fetch "$releases_api") || die '无法访问 GitHub API，请检查网络或稍后重试'
        tag=$(release_tag "$payload")
        [ -n "$tag" ] || die '仓库还没有发布任何 release'
        printf '使用预发布版本 %s\n' "$tag"
    else
        payload=$(fetch "$latest_api") || payload=""
        tag=$(release_tag "$payload")
        if [ -z "$tag" ]; then
            payload=$(fetch "$releases_api") || die '无法访问 GitHub API，请检查网络或稍后重试'
            tag=$(release_tag "$payload")
            if [ -z "$tag" ]; then
                if printf '%s' "$payload" | grep -q '"tag_name"'; then
                    die 'GitHub API 返回的内容里没有可用的版本'
                fi
                die '仓库还没有发布任何 release'
            fi
            printf '未找到正式版本，改用最新发布版本 %s\n' "$tag"
        fi
    fi

    version=${tag#v}
    asset="gowork_${version}_${os_name}_${arch}.tar.gz"
    base="https://github.com/$repo/releases/download/$tag"

    tmp_dir=$(mktemp -d) || die '无法创建临时目录'
    archive="$tmp_dir/$asset"

    printf '下载 %s\n' "$base/$asset"
    download "$base/$asset" "$archive" || die "下载失败：$base/$asset"

    printf '校验 sha256\n'
    download "$base/checksums.txt" "$tmp_dir/checksums.txt" || die '下载 checksums.txt 失败'
    want=$(grep -F "$asset" "$tmp_dir/checksums.txt" | awk '{print $1}' | head -n1)
    [ -n "$want" ] || die "checksums.txt 中没有 $asset"

    if has sha256sum; then
        got=$(sha256sum "$archive" | awk '{print $1}')
    elif has shasum; then
        got=$(shasum -a 256 "$archive" | awk '{print $1}')
    else
        die '需要 sha256sum 或 shasum 校验下载'
    fi
    [ "$got" = "$want" ] || die "sha256 校验失败：$asset"

    mkdir -p "$tmp_dir/extract" || die '无法创建解压目录'
    tar -xzf "$archive" -C "$tmp_dir/extract" || die '解压失败'
    src="$tmp_dir/extract/${asset%.tar.gz}/gowork"
    [ -f "$src" ] || die '压缩包结构异常：没有找到 gowork'

    mkdir -p "$bin_dir" || die "无法创建安装目录：$bin_dir"
    printf '安装 %s/gowork\n' "$bin_dir"
    # 先写到同目录的临时文件再改名，避免中途失败留下半个二进制。
    cp "$src" "$bin_dir/.gowork.tmp.$$" || die '复制二进制失败'
    mv "$bin_dir/.gowork.tmp.$$" "$bin_dir/gowork" || die '替换二进制失败'
    chmod 755 "$bin_dir/gowork"
}

# ---- 主流程 ----
while [ "$#" -gt 0 ]; do
    case "$1" in
    --bin-dir)
        [ "$#" -ge 2 ] || die "--bin-dir 需要一个路径"
        bin_dir="$2"
        shift 2
        ;;
    --bin-dir=*) bin_dir="${1#*=}" && shift ;;
    --from-source) from_source=1 && shift ;;
    --pre-release) pre_release=1 && shift ;;
    --no-modify) no_modify=1 && shift ;;
    -h | --help) usage && exit 0 ;;
    *)
        printf 'install: 未知选项 %s\n\n' "$1" >&2
        usage >&2
        exit 2
        ;;
    esac
done

trap cleanup EXIT INT TERM

if [ "$from_source" -eq 1 ]; then
    install_from_source
else
    install_from_release
fi

printf '\n已安装：%s/gowork\n' "$bin_dir"

if [ "$no_modify" -eq 1 ]; then
    printf '\n未修改 PATH 或 shell 配置（--no-modify）。\n'
    print_manual
else
    setup_env
fi

if [ "${restart_needed:-0}" -eq 1 ]; then
    kind=$(hook_kind_for_shell)
    printf '\n重开终端后运行 work；也可以在当前终端直接执行：\n'
    printf '  %s\n' "$(path_line_for_kind "$kind")"
    printf '  %s\n' "$(hook_line_for_kind "$kind")"
    printf '\n工作区用 GOWORK_WORKSPACE 或配置文件指定。\n'
else
    printf '\n工作区用 GOWORK_WORKSPACE 或配置文件指定。\n'
fi
