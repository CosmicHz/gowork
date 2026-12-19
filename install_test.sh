#!/bin/sh
# install.sh 的单元测试：只 source `# ---- 主流程 ----` 之前的函数，不执行安装。
set -eu

here=$(CDPATH= cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d) || { echo "FAIL: 无法创建临时目录" >&2; exit 1; }
cleanup_tests() { rm -rf "$tmp"; }
trap cleanup_tests EXIT INT TERM

fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }

marker='# ---- 主流程 ----'
grep -Fq "$marker" "$here/install.sh" || fail "install.sh 缺少 $marker"
awk -v marker="$marker" 'index($0, marker) == 1 { exit } { print }' "$here/install.sh" >"$tmp/lib.sh"
grep -Fq 'while [ "$#" -gt 0 ]; do' "$tmp/lib.sh" && fail "测试提取到了主流程"
. "$tmp/lib.sh"

bin_dir=/test/bin

SHELL=/bin/zsh
[ "$(hook_kind_for_shell)" = zsh ] || fail "zsh 期望类型"
SHELL=/usr/bin/fish
[ "$(hook_kind_for_shell)" = fish ] || fail "fish 期望类型"
SHELL=/bin/bash
[ "$(hook_kind_for_shell)" = sh ] || fail "bash 期望类型"
SHELL=/bin/dash
[ "$(hook_kind_for_shell)" = sh ] || fail "dash 期望类型"

[ "$(path_line_for_kind zsh)" = "export PATH='/test/bin':\"\$PATH\"" ] || fail "zsh PATH 行"
[ "$(path_line_for_kind sh)" = "export PATH='/test/bin':\"\$PATH\"" ] || fail "sh PATH 行"
[ "$(path_line_for_kind fish)" = 'fish_add_path --path --move -- "/test/bin"' ] || fail "fish PATH 行"
[ "$(hook_line_for_kind zsh)" = 'eval "$(gowork init zsh)"' ] || fail "zsh hook 行"
[ "$(hook_line_for_kind sh)" = 'eval "$(gowork init sh)"' ] || fail "sh hook 行"
[ "$(hook_line_for_kind fish)" = 'gowork init fish | source' ] || fail "fish hook 行"
[ "$(prepare_line_for_kind zsh)" = '( command gowork prepare >/dev/null 2>&1 & )' ] || fail "zsh prepare 行"
[ "$(prepare_line_for_kind sh)" = '( command gowork prepare >/dev/null 2>&1 & )' ] || fail "sh prepare 行"
[ "$(prepare_line_for_kind fish)" = 'command gowork prepare >/dev/null 2>&1 &' ] || fail "fish prepare 行"

# mkblock FILE KIND [WITH_PATH=1]
mkblock() {
    mk_path=""
    if [ "${3:-1}" -eq 1 ]; then
        mk_path=$(path_line_for_kind "$2")
    fi
    mk_hook=$(hook_line_for_kind "$2")
    mk_prepare=$(prepare_line_for_kind "$2")
    {
        printf 'outside gowork init sh\n'
        printf '%s\n' "$marker_begin"
        if [ -n "$mk_path" ]; then printf '%s\n' "$mk_path"; fi
        printf '%s\n' "$mk_hook"
        printf '%s\n' "$mk_prepare"
        printf '%s\n' "$marker_end"
    } >"$1"
}

mkblock "$tmp/kind-zsh" zsh
[ "$(block_hook_kind "$tmp/kind-zsh")" = zsh ] || fail "检测 zsh"
mkblock "$tmp/kind-fish" fish
[ "$(block_hook_kind "$tmp/kind-fish")" = fish ] || fail "检测 fish"
mkblock "$tmp/kind-sh" sh
[ "$(block_hook_kind "$tmp/kind-sh")" = sh ] || fail "检测 sh"

printf 'eval "$(gowork init sh)"\n' >"$tmp/outside"
[ -z "$(block_hook_kind "$tmp/outside")" ] || fail "配置命令外不该命中"

{
    printf 'export PATH="/x:$PATH"\n'
    printf '%s\n' "$marker_begin"
    printf 'export PATH="/x:$PATH"\n'
    printf '%s\n' "$marker_end"
} >"$tmp/no-hook"
[ -z "$(block_hook_kind "$tmp/no-hook")" ] || fail "没有 hook 应输出空"

{
    printf '%s\r\n' "$marker_begin"
    printf '%s\r\n' 'eval "$(gowork init sh)"'
    printf '%s\r\n' "$marker_end"
} >"$tmp/crlf"
[ "$(block_hook_kind "$tmp/crlf")" = sh ] || fail "CRLF 块检测"
[ "$(block_count "$tmp/kind-sh")" = 1 ] || fail "block_count 单块"
[ "$(block_count "$tmp/outside")" = 0 ] || fail "block_count 无块"
block_has_path "$tmp/kind-sh" || fail "应有 PATH 行"
block_has_hook "$tmp/kind-sh" || fail "应有 hook 行"
block_has_prepare "$tmp/kind-sh" || fail "应有 prepare 行"
block_has_path "$tmp/no-hook" || fail "no-hook 应有 PATH 行"
block_has_hook "$tmp/no-hook" && fail "no-hook 不该有 hook 行"

# 缺少 prepare 的旧块在重写时补上，且重复重写不重复添加。
{
    printf '%s\n' "$marker_begin" "$(path_line_for_kind sh)" "$(hook_line_for_kind sh)" "$marker_end"
} >"$tmp/no-prepare"
block_has_prepare "$tmp/no-prepare" && fail "no-prepare 不该有 prepare 行"
rewrite_last_block "$tmp/no-prepare" sh || fail "补 prepare 失败"
block_has_prepare "$tmp/no-prepare" || fail "重写应补上 prepare 行"
[ "$(grep -Fxc "$(prepare_line_for_kind sh)" "$tmp/no-prepare")" = 1 ] || fail "prepare 行应只有一条"
before=$(cat "$tmp/no-prepare")
rewrite_last_block "$tmp/no-prepare" sh || fail "重复重写失败"
[ "$(cat "$tmp/no-prepare")" = "$before" ] || fail "重复重写不应重复添加 prepare"

# 替换：sh 块 → zsh
mkblock "$tmp/rewrite" sh
rewrite_last_block "$tmp/rewrite" zsh || fail "sh → zsh 替换失败"
[ "$(block_hook_kind "$tmp/rewrite")" = zsh ] || fail "替换后 hook 类型"
grep -Fq "export PATH='/test/bin':\"\$PATH\"" "$tmp/rewrite" || fail "替换后 PATH 行"
grep -Fq 'eval "$(gowork init zsh)"' "$tmp/rewrite" || fail "替换后 zsh hook"
grep -Fq 'outside gowork init sh' "$tmp/rewrite" || fail "配置命令外被改动"

# 替换：sh 块 → fish（PATH 行也要换）
mkblock "$tmp/to-fish" sh
rewrite_last_block "$tmp/to-fish" fish || fail "sh → fish 替换失败"
[ "$(block_hook_kind "$tmp/to-fish")" = fish ] || fail "fish hook 类型"
grep -Fq 'fish_add_path --path --move -- "/test/bin"' "$tmp/to-fish" || fail "fish PATH 行"
grep -Fq 'gowork init fish | source' "$tmp/to-fish" || fail "fish hook 行"
grep -Fq 'export PATH=' "$tmp/to-fish" && fail "旧 PATH 行残留"

# 改写时 prepare 行统一换成目标 shell 的写法，避免 fish 与 POSIX 混用
mkblock "$tmp/prep-sh" fish
rewrite_last_block "$tmp/prep-sh" sh || fail "fish → sh prepare 替换失败"
[ "$(grep -Fxc "$(prepare_line_for_kind sh)" "$tmp/prep-sh")" = 1 ] || fail "prepare 未换成 sh 写法"
[ "$(grep -Fxc "$(prepare_line_for_kind fish)" "$tmp/prep-sh")" = 0 ] || fail "旧 fish prepare 行残留"

# 没有 PATH 行的块不应被凭空添加
mkblock "$tmp/only-hook" sh 0
rewrite_last_block "$tmp/only-hook" zsh || fail "only-hook 替换失败"
grep -Fq 'export PATH=' "$tmp/only-hook" && fail "不该新增 PATH 行"

# CRLF 块也能替换
{
    printf '%s\r\n' "$marker_begin"
    printf '%s\r\n' 'eval "$(gowork init sh)"'
    printf '%s\r\n' "$marker_end"
} >"$tmp/crlf-rewrite"
rewrite_last_block "$tmp/crlf-rewrite" zsh || fail "CRLF 替换失败"
[ "$(block_hook_kind "$tmp/crlf-rewrite")" = zsh ] || fail "CRLF 替换后 hook"

# 多个配置命令：默认只改最后一个
mkblock "$tmp/dup-a" sh
mkblock "$tmp/dup-b" fish
cat "$tmp/dup-a" "$tmp/dup-b" >"$tmp/dup"
[ "$(block_count "$tmp/dup")" = 2 ] || fail "重复配置命令计数"
rewrite_last_block "$tmp/dup" zsh || fail "只改最后一个失败"
[ "$(block_count "$tmp/dup")" = 2 ] || fail "只改最后一个不该去重"
[ "$(block_hook_kind "$tmp/dup")" = zsh ] || fail "最后一个应为 zsh"
[ "$(grep -Fc 'eval "$(gowork init sh)"' "$tmp/dup")" = 1 ] || fail "前一个应保持 sh"
[ "$(grep -Fc 'eval "$(gowork init zsh)"' "$tmp/dup")" = 1 ] || fail "最后一个应为 zsh hook"
[ "$(grep -Fc 'outside gowork init sh' "$tmp/dup")" = 2 ] || fail "命令外内容被改动"

# 去重只删前面的，最后一个内容不动
cat "$tmp/dup-a" "$tmp/dup-b" >"$tmp/dedupe"
dedupe_blocks "$tmp/dedupe" || fail "去重失败"
[ "$(block_count "$tmp/dedupe")" = 1 ] || fail "去重后数量"
[ "$(block_hook_kind "$tmp/dedupe")" = fish ] || fail "去重不该改最后一个的 hook"
grep -Fq 'fish_add_path --path --move -- "/test/bin"' "$tmp/dedupe" || fail "去重后 PATH"
grep -Fq 'gowork init fish | source' "$tmp/dedupe" || fail "去重后 fish hook"
grep -Fq 'eval "$(gowork init zsh)"' "$tmp/dedupe" && fail "去重不该改成 zsh"
[ "$(grep -Fc 'outside gowork init sh' "$tmp/dedupe")" = 2 ] || fail "去重丢了命令外内容"

# 拆开的配置命令（一个只有 PATH、一个只有 hook）：只改最后一个
{
    printf '%s\n' "$marker_begin"
    printf '%s\n' "$(path_line_for_kind sh)"
    printf '%s\n' "$marker_end"
    printf '%s\n' "$marker_begin"
    printf '%s\n' "$(hook_line_for_kind sh)"
    printf '%s\n' "$marker_end"
} >"$tmp/split"
rewrite_last_block "$tmp/split" zsh || fail "拆开的配置命令更新失败"
[ "$(block_count "$tmp/split")" = 2 ] || fail "拆开的配置命令不该去重"
[ "$(block_hook_kind "$tmp/split")" = zsh ] || fail "拆开的配置命令更新后 hook"
grep -Fq "export PATH='/test/bin':\"\$PATH\"" "$tmp/split" || fail "前面的 PATH 行被改动"

# 最后一个没有 hook：只给它补上，前面的配置命令不动
{
    printf '%s\n' "$marker_begin"
    printf '%s\n' "$(hook_line_for_kind sh)"
    printf '%s\n' "$marker_end"
    printf '%s\n' "$marker_begin"
    printf '%s\n' "$(path_line_for_kind sh)"
    printf '%s\n' "$marker_end"
} >"$tmp/last-no-hook"
rewrite_last_block "$tmp/last-no-hook" zsh || fail "最后一个缺 hook 时替换失败"
[ "$(block_count "$tmp/last-no-hook")" = 2 ] || fail "补 hook 时不该去重"
[ "$(block_hook_kind "$tmp/last-no-hook")" = zsh ] || fail "最后一个应补上 zsh hook"
[ "$(grep -Fc 'eval "$(gowork init sh)"' "$tmp/last-no-hook")" = 1 ] || fail "前面的配置命令被改动"

# setup_env 端到端：只在没有终端时跑，避免阻塞。
if ( : </dev/tty ) 2>/dev/null; then
    echo "SKIP: 有可用终端，跳过 setup_env 非交互用例"
else
    confirm_action "test" || fail "无终端应默认同意"
    confirm_action_no "test" && fail "无终端去重应默认拒绝"

    home="$tmp/home"
    mkdir -p "$home"

    mkblock "$home/.zshrc" sh
    HOME="$home" ZDOTDIR="$home" SHELL=/bin/zsh setup_env >/dev/null
    [ "$(block_hook_kind "$home/.zshrc")" = zsh ] || fail "setup_env zsh 未升级"

    mkblock "$tmp/multi-a" sh
    mkblock "$tmp/multi-b" fish
    cat "$tmp/multi-a" "$tmp/multi-b" >"$home/.zshrc"
    HOME="$home" ZDOTDIR="$home" SHELL=/bin/zsh setup_env >/dev/null
    [ "$(block_count "$home/.zshrc")" = 2 ] || fail "setup_env 默认不该去重"
    [ "$(block_hook_kind "$home/.zshrc")" = zsh ] || fail "setup_env 应只改最后一个"
    [ "$(grep -Fc 'eval "$(gowork init sh)"' "$home/.zshrc")" = 1 ] || fail "setup_env 改了前面的配置命令"

    mkblock "$home/.zshrc" zsh
    before=$(cat "$home/.zshrc")
    HOME="$home" ZDOTDIR="$home" SHELL=/bin/zsh setup_env >/dev/null
    [ "$(cat "$home/.zshrc")" = "$before" ] || fail "匹配时不该改动"

    fish_cfg="$home/.config/fish/config.fish"
    mkdir -p "$home/.config/fish"
    mkblock "$fish_cfg" sh
    HOME="$home" XDG_CONFIG_HOME="$home/.config" SHELL=/usr/bin/fish setup_env >/dev/null
    [ "$(block_hook_kind "$fish_cfg")" = fish ] || fail "setup_env fish 未升级"
    grep -Fq 'fish_add_path --path --move -- "/test/bin"' "$fish_cfg" || fail "setup_env fish PATH"

    case "$(uname -s)" in
    Darwin) bashrc="$home/.bash_profile" ;;
    *) bashrc="$home/.bashrc" ;;
    esac
    mkblock "$bashrc" sh
    before=$(cat "$bashrc")
    HOME="$home" SHELL=/bin/bash setup_env >/dev/null
    [ "$(cat "$bashrc")" = "$before" ] || fail "bash 匹配时不该改动"
fi

# Test reinstall with a changed absolute path. Override only tty decisions so this
# runs with or without a controlling terminal and never edits the real rc.
(
    confirm_action_no() { [ "$dedupe" = yes ]; }
    confirm_action() { fail "same hook should not prompt"; }
    detect_rc() { printf '%s\n' "$test_rc"; }
    for kind in sh zsh fish; do
        SHELL="/bin/$kind"
        test_rc="$tmp/reinstall-$kind"
        old_dir='/old/install bin'
        new_dir='/new/install bin'
        bin_dir=$old_dir
        mkblock "$tmp/old-block" "$kind"
        for dedupe in no yes; do
            bin_dir=$old_dir
            cat "$tmp/old-block" "$tmp/old-block" >"$test_rc"
            printf '%s\n' '# user PATH and hook stay unchanged' "# $old_dir" >>"$test_rc"
            bin_dir=$new_dir
            setup_env >/dev/null
            [ "$restart_needed" = 1 ] || fail "$kind: changed PATH should ask for restart"
            grep -Fq "$(path_line_for_kind "$kind")" "$test_rc" || fail "$kind: new PATH missing"
            [ "$(block_hook_kind "$test_rc")" = "$kind" ] || fail "$kind: hook changed"
            grep -Fxq "# $old_dir" "$test_rc" || fail "$kind: user config changed"
            case $dedupe in
                no) [ "$(block_count "$test_rc")" = 2 ] || fail "$kind: removed a block without consent" ;;
                yes) [ "$(block_count "$test_rc")" = 1 ] || fail "$kind: did not dedupe" ;;
            esac
            bin_dir=$old_dir
            hits=$(grep -Fxc "$(path_line_for_kind "$kind")" "$test_rc" || :)
            case $dedupe in
                no) [ "$hits" = 1 ] || fail "$kind: should preserve only the first old PATH" ;;
                yes) [ "$hits" = 0 ] || fail "$kind: old PATH remains" ;;
            esac
            bin_dir=$new_dir
            before=$(cat "$test_rc")
            setup_env >/dev/null
            [ "$restart_needed" = 0 ] || fail "$kind: repeated reinstall changed PATH"
            [ "$(cat "$test_rc")" = "$before" ] || fail "$kind: repeated reinstall was not idempotent"
        done
    done
    SHELL=/bin/sh
    test_rc="$tmp/reinstall-hook-only"
    bin_dir='/new/install bin'
    mkblock "$test_rc" sh 0
    setup_env >/dev/null
    grep -Fq "export PATH='/new/install bin':\"\$PATH\"" "$test_rc" || fail 'hook-only block did not add now-required PATH'
)

# Load generated rc files in the actual shell. The fake's init output is empty;
# logging its argv and origin proves the hook did not pick another installation.
make_fake() {
    mkdir -p "$1"
    printf '#!/bin/sh\nprintf "%%s:%%s\\n" "%s" "$*" >>"$GOWORK_TEST_CALLS"\n' "$2" >"$1/gowork"
    chmod +x "$1/gowork"
}

load_rc() {
    case "$1" in
    fish) "${FISH_FOR_TEST:-fish}" --no-config -c 'source "$argv[1]"; command -s gowork' "$test_rc" ;;
    zsh) zsh -f -c '. "$1"; command -v gowork' zsh "$test_rc" ;;
    *) "$1" -c '. "$1"; command -v gowork' "$1" "$test_rc" ;;
    esac
}

rc_regressions_failed=0
(
    SHELL=/bin/sh
    detect_rc() { printf '%s\n' "$test_rc"; }
    test_rc="$tmp/false-positive.rc"
    bin_dir="$tmp/target"
    make_fake "$bin_dir" target
    make_fake "$bin_dir-extra" wrong
    {
        printf '%s\n' "# $marker_begin" "$marker_begin-not-a-marker"
        printf '%s\n' '# eval "$(gowork init sh)"' 'msg="gowork init sh"'
        printf '# export PATH="%s:$PATH"\n' "$bin_dir"
        printf 'export PATH="%s-extra:$PATH" # %s\n' "$bin_dir" "$bin_dir"
        printf '%s\n' "$marker_end-not-a-marker"
    } >"$test_rc"
    cp "$test_rc" "$tmp/false-positive.before"
    export GOWORK_TEST_CALLS="$tmp/false-positive.calls"
    : >"$GOWORK_TEST_CALLS"
    setup_env >/dev/null
    [ "$(load_rc sh)" = "$bin_dir/gowork" ] || fail 'comment/substrings hid the installed PATH or hook'
    [ "$(grep -v ':prepare$' "$GOWORK_TEST_CALLS")" = 'target:init sh' ] || fail 'new hook did not call target'
    awk -v stop="$marker_begin" '$0 == stop { exit } { print }' "$test_rc" >"$tmp/false-positive.after"
    printf '\n' >>"$tmp/false-positive.before"
    cmp -s "$tmp/false-positive.before" "$tmp/false-positive.after" || fail 'user rc was modified'
) || rc_regressions_failed=1

(
    SHELL=/bin/sh
    detect_rc() { printf '%s\n' "$test_rc"; }
    test_rc="$tmp/managed-comments.rc"
    bin_dir="$tmp/managed-target"
    make_fake "$bin_dir" managed
    export GOWORK_TEST_CALLS="$tmp/managed-comments.calls"
    {
        printf '%s\n' "$marker_begin" '# eval "$(gowork init sh)"'
        printf '# export PATH="%s:$PATH"\n' "$bin_dir"
        printf '%s\n' 'msg="gowork init fish"' "$marker_end"
    } >"$test_rc"
    setup_env >/dev/null
    [ "$(load_rc sh)" = "$bin_dir/gowork" ] || fail 'comment in managed block hid needed PATH'
    [ "$(grep -v ':prepare$' "$GOWORK_TEST_CALLS")" = 'managed:init sh' ] || fail 'comment or string in managed block hid needed hook'
    grep -Fxq '# eval "$(gowork init sh)"' "$test_rc" || fail 'managed comment was rewritten'
    grep -Fxq 'msg="gowork init fish"' "$test_rc" || fail 'managed user assignment was rewritten'
) || rc_regressions_failed=1

(
    detect_rc() { printf '%s\n' "$test_rc"; }
    for shell in sh bash zsh fish; do
        if ! command -v "$shell" >/dev/null 2>&1 && { [ "$shell" != fish ] || [ -z "${FISH_FOR_TEST:-}" ]; }; then
            printf 'SKIP: %s 不可用，跳过实际加载 rc\n' "$shell"
            continue
        fi
        SHELL=/bin/$shell
        test_rc="$tmp/literal-$shell.rc"
        export HOME="$tmp/literal-home-$shell"
        mkdir -p "$HOME"
        export XDG_CONFIG_HOME="$HOME/config"
        export GOWORK_TEST_CALLS="$tmp/literal-$shell.calls"
        export GOWORK_TEST_SIDE_EFFECT="$tmp/expanded-$shell"
        bin_dir="$tmp/"'literal !not_a_history_event $HOME $(touch "$GOWORK_TEST_SIDE_EFFECT") `touch "$GOWORK_TEST_SIDE_EFFECT"` "quote" '\''apostrophe \\ back\slash'
        make_fake "$bin_dir" literal
        for phase in append rewrite repeat manual; do
            : >"$GOWORK_TEST_CALLS"
            case "$phase" in
            append) setup_env >/dev/null ;;
            rewrite)
                changed_dir="$bin_dir changed"
                make_fake "$changed_dir" literal
                bin_dir=$changed_dir
                setup_env >/dev/null
                ;;
            repeat)
                cp "$test_rc" "$tmp/literal.before"
                setup_env >/dev/null
                [ "$restart_needed" -eq 0 ] && cmp -s "$test_rc" "$tmp/literal.before" || fail "$shell: repeat changed literal-path config"
                ;;
            manual) print_manual | awk '/^  / { print }' >"$test_rc" ;;
            esac
            [ "$(load_rc "$shell")" = "$bin_dir/gowork" ] || fail "$shell/$phase: rc does not preserve the literal directory"
            [ ! -f "$GOWORK_TEST_SIDE_EFFECT" ] || fail "$shell/$phase: rc expanded shell syntax in the directory"
            [ "$(grep -v ':prepare$' "$GOWORK_TEST_CALLS")" = "literal:init $(hook_kind_for_shell)" ] || fail "$shell/$phase: hook did not call the literal path"
        done
    done
) || rc_regressions_failed=1

if command -v fish >/dev/null 2>&1 || [ -n "${FISH_FOR_TEST:-}" ]; then
    (
        SHELL=/bin/fish
        detect_rc() { printf '%s\n' "$test_rc"; }
        test_rc="$tmp/fish-reorder.rc"
        export HOME="$tmp/fish-reorder-home" XDG_CONFIG_HOME="$tmp/fish-reorder-config"
        mkdir -p "$HOME" "$XDG_CONFIG_HOME"
        export GOWORK_TEST_CALLS="$tmp/fish-reorder.calls"
        make_fake "$tmp/fish-A" A
        make_fake "$tmp/fish-B" B
        # B wins before the rc loads; A and B simulate previously selected dirs.
        PATH="$tmp/fish-B:$tmp/fish-A:$PATH"
        export PATH
        for label in A B A; do
            bin_dir="$tmp/fish-$label"
            if [ ! -f "$test_rc" ]; then
                mkblock "$tmp/initial-fish" fish
                # Remove only mkblock's synthetic non-shell user line.
                awk -v begin="$marker_begin" '$0 == begin { in_rc = 1 } in_rc { print }' "$tmp/initial-fish" >"$test_rc"
            fi
            setup_env >/dev/null
            : >"$GOWORK_TEST_CALLS"
            [ "$(load_rc fish)" = "$bin_dir/gowork" ] || fail "fish A→B→A: $label did not move ahead of previous installs"
            [ "$(grep -v ':prepare$' "$GOWORK_TEST_CALLS")" = "$label:init fish" ] || fail "fish A→B→A: hook used wrong binary at $label"
        done
    ) || rc_regressions_failed=1
else
    printf 'SKIP: fish 不可用，跳过去往旧目录的 PATH 顺序测试\n'
fi

(
    SHELL=/bin/zsh
    detect_rc() { printf '%s\n' "$test_rc"; }
    confirm_action() { fail 'must not request hook replacement for malformed rc'; }
    confirm_action_no() { fail 'must not request deduplication for malformed rc'; }
    bin_dir="$tmp/new-truncated-target"
    test_rc="$tmp/damaged.rc"
    for damage in tail nested orphan; do
        {
            mkblock "$tmp/complete" sh
            cat "$tmp/complete"
            printf 'user_between=keep\n'
            case "$damage" in
                tail) printf '%s\n' "$marker_begin" '# truncated';;
                nested) printf '%s\n' "$marker_begin" '# truncated' "$marker_begin" 'eval "$(gowork init sh)"' "$marker_end" ;;
                orphan) printf '%s\n' "$marker_end" ;;
            esac
            printf 'user_tail=keep\n'
        } >"$test_rc"
        cp "$test_rc" "$tmp/damaged.before"
        (setup_env; [ "$restart_needed" -eq 0 ]) >"$tmp/damaged.out" || fail "$damage: setup reported success or prompted"
        grep -Fq '手动' "$tmp/damaged.out" || fail "$damage: missing manual recovery hint"
        cmp -s "$test_rc" "$tmp/damaged.before" || fail "$damage: setup changed malformed rc"
        rewrite_last_block "$test_rc" zsh 1 && fail "$damage: rewrite falsely succeeded"
        cmp -s "$test_rc" "$tmp/damaged.before" || fail "$damage: rewrite changed malformed rc"
        dedupe_blocks "$test_rc" && fail "$damage: dedupe accepted malformed rc"
        cmp -s "$test_rc" "$tmp/damaged.before" || fail "$damage: dedupe changed malformed rc"
    done
) || rc_regressions_failed=1
# Legacy forms still upgrade; even an unterminated user line stays byte-identical.
(
    bin_dir=/selected/bin
    test_rc="$tmp/legacy.rc"
    {
        printf '%s\r\n' "$marker_begin" 'fish_add_path "/old/bin"' 'gowork init fish | source' "$marker_end"
        printf '%s\r\n' '# between the blocks'
        printf '%s\r\n' "$marker_begin" 'export PATH="/old/bin:$PATH"' 'eval "$(gowork init sh)"' "$marker_end"
        printf '%s' '# user tail without newline'
    } >"$test_rc"
    rewrite_last_block "$test_rc" zsh || fail 'could not update legacy PATH'
    dedupe_blocks "$test_rc" || fail 'could not dedupe legacy PATH'
    {
        printf '%s\r\n' '# between the blocks' "$marker_begin" "export PATH='/selected/bin':\"\$PATH\"" 'eval "$(gowork init zsh)"' '( command gowork prepare >/dev/null 2>&1 & )' "$marker_end"
        printf '%s' '# user tail without newline'
    } >"$tmp/legacy.expected"
    cmp -s "$tmp/legacy.expected" "$test_rc" || fail 'legacy upgrade or dedupe altered user bytes'
) || rc_regressions_failed=1

[ "$rc_regressions_failed" -eq 0 ] || exit 1

echo "PASS"
