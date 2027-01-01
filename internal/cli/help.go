package cli

import (
	"fmt"
	"io"
)

// writeHelp 输出 gowork 的帮助。选项部分手写而不是交给 pflag.FlagUsages：
// 它会把布尔项写成 [=true|false]、用 Go 类型当占位符，也描述不了
// 短选项别名、组合写法、索引短选项和子命令。
// 左列保持纯 ASCII，才能用 len 对齐；中文说明放在右列，不参与列宽计算。
// showSubcommands 为 false 时显示 work 的用法。
func writeHelp(w io.Writer, showSubcommands bool) {
	if showSubcommands {
		fmt.Fprint(w, "用法: gowork [选项]\n      gowork [选项] <子命令> [参数]\n")
	} else {
		fmt.Fprint(w, "用法: work [选项] [项目]\n")
	}
	if !showSubcommands {
		fmt.Fprint(w, "\n进入项目并显示仪表盘。可指定完整项目名或前缀、相对路径（如 ./gowork）或仓库地址。\n")
		fmt.Fprint(w, "默认查找所有工作区和独立项目。无参数回主工作区，仓库默认克隆到主工作区。\n")
	}
	fmt.Fprint(w, "\n选项:\n")
	writeHelpRows(w, [][2]string{
		{"-p, --project <PROJECT>", "要跳转的项目：完整名称、唯一前缀、显式相对路径或仓库地址"},
		{"-1..-9, --recent <N>", "按最近修改排序的第 N 个项目"},
		{"-i, --indent <N>", "左侧缩进空格数（默认 3，最小 3）"},
		{"-w, --workspace <DIR>", "本次只使用指定目录作为工作区，不加载登记"},
		{"-s, --scope <NAME>", "只查指定来源：主工作区、附加工作区或独立项目（与 -w 互斥）"},
		{"-n, --no-color", "禁用 ANSI 颜色"},
		{"-h, --help", "显示帮助并退出"},
		{"--version", "显示版本并退出"},
	})
	fmt.Fprint(w, "\n来源示例：进入主工作区用 work -s main；查独立项目用 work -s standalone <项目>。\n")
	if showSubcommands {
		fmt.Fprint(w, "\n子命令:\n")
		writeHelpRows(w, [][2]string{
			{"init <SHELL>", "输出 shell 集成代码：powershell、zsh、sh、fish"},
			{"complete <KIND>", "内部子命令。输出项目、来源或最近项目序号的自动补全候选，例如 gowork complete projects"},
			{"prepare", "检查节假日缓存，快过期时提前更新"},
			{"config <ACTION>", "查看或修改配置，详见 gowork config help"},
			{"workspace <ACTION>", "管理附加工作区，详见 gowork workspace help"},
			{"project <ACTION>", "管理独立项目，详见 gowork project help"},
		})
	}
	fmt.Fprint(w, "\n只允许用一种方式指定一个项目。\n")
	if showSubcommands {
		fmt.Fprint(w, "通过 shell 函数调用时 init / complete 等子命令被当作项目名，直接运行 gowork init / complete 才会生效。\n")
	}
}

// writeHelpRows 按 ASCII 左列宽度对齐输出两列表格。
func writeHelpRows(w io.Writer, rows [][2]string) {
	width := 0
	for _, row := range rows {
		if len(row[0]) > width {
			width = len(row[0])
		}
	}
	width += 2
	for _, row := range rows {
		fmt.Fprintf(w, "  %-*s%s\n", width, row[0], row[1])
	}
}
