package cli

import (
	"fmt"
	"io"
)

// writeHelp 输出 gowork 的帮助。选项部分手写而不是交给 pflag.FlagUsages：
// 它会把布尔项写成 [=true|false]、用 Go 类型当占位符，也描述不了
// 短选项别名、组合写法、索引短选项和子命令（init / complete / prepare / config）。
// 左列保持纯 ASCII，才能用 len 对齐；中文说明放在右列，不参与列宽计算。
// showSubcommands 为 false 时显示 work 的用法。
func writeHelp(w io.Writer, showSubcommands bool) {
	if showSubcommands {
		fmt.Fprint(w, "用法: gowork [选项]\n      gowork [选项] <子命令> [参数]\n")
	} else {
		fmt.Fprint(w, "用法: work [选项] [项目]\n")
	}
	if !showSubcommands {
		fmt.Fprint(w, "\n进入工作区内的项目并显示仪表盘。项目可写完整名称、唯一前缀或仓库地址。\n")
	}
	fmt.Fprint(w, "\n选项:\n")
	writeHelpRows(w, [][2]string{
		{"-p, --project <PROJECT>", "要跳转的项目：完整名称、唯一前缀或仓库地址"},
		{"-1..-9, --recent <N>", "按最近修改排序的第 N 个项目"},
		{"-i, --indent <N>", "左侧缩进空格数（默认 3，最小 3）"},
		{"-w, --workspace <DIR>", "本次使用的工作区"},
		{"-n, --no-color", "禁用 ANSI 颜色"},
		{"-h, --help", "显示帮助并退出"},
	})
	if showSubcommands {
		fmt.Fprint(w, "\n子命令:\n")
		writeHelpRows(w, [][2]string{
			{"init <SHELL>", "输出 shell 集成代码：powershell、zsh、sh、fish"},
			{"complete <KIND>", "输出补全候选：projects（供 shell 补全使用）"},
			{"prepare", "检查节假日缓存，快过期时提前更新"},
			{"config <ACTION>", "查看或修改配置。gowork config help 以查看详细介绍"},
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
