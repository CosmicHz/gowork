package config

import (
	"fmt"
	"strings"
)

// renderTemplate 生成带注释的完整配置：首次创建配置文件时写出。
// 注释只在这里维护；之后的 set / unset 会按固定结构整份重写，不再保留注释。
func renderTemplate(c Config) []byte {
	var b strings.Builder
	b.WriteString("# gowork 配置。建议用 gowork config 修改，不要手工编辑：\n")
	b.WriteString("# 每次改写都会按固定结构重新生成，手写的注释与排版不会保留。\n\n")

	fmt.Fprintf(&b, "# 主工作区根目录；环境变量优先，临时指定目录时不使用此设置。\nworkspace = %s\n\n", formatValue(c.Workspace))
	fmt.Fprintf(&b, "# 仪表盘左侧缩进，最小 %d。\nindent = %s\n\n", MinIndent, formatValue(c.Indent))
	fmt.Fprintf(&b, "# 是否禁用 ANSI 颜色。\nno_color = %s\n\n", formatValue(c.NoColor))
	fmt.Fprintf(&b, "# 是否清屏（仅真实终端）。\nclear_screen = %s\n\n", formatValue(c.ClearScreen))
	fmt.Fprintf(&b, "# 底部格言的候选数组；留空使用内置格言。\nquotes = %s\n\n", formatValue(c.Quotes))

	b.WriteString("[match]\n")
	fmt.Fprintf(&b, "# 项目重名时，选择优先当前来源、优先主工作区或不自动选择。\n")
	fmt.Fprintf(&b, "# 对应设置：on_duplicate = \"current\"、on_duplicate = \"main\"、on_duplicate = \"error\"。\non_duplicate = %s\n\n", formatValue(c.OnDuplicate))

	b.WriteString("[disk]\n")
	fmt.Fprintf(&b, "# 是否显示「可用空间」行。\nshow = %s\n", formatValue(c.ShowDisk))
	fmt.Fprintf(&b, "# 可用空间低于该值（GB）时标红；0 表示不标红。\nwarn_gb = %s\n\n", formatValue(c.DiskWarnGB))

	b.WriteString("[git]\n")
	fmt.Fprintf(&b, "# 是否显示「Git」行。\nshow = %s\n\n", formatValue(c.ShowGit))

	b.WriteString("[holiday]\n")
	fmt.Fprintf(&b, "# 是否显示「节日」和「假期」行。\nshow = %s\n\n", formatValue(c.ShowHoliday))

	b.WriteString("[recent]\n")
	fmt.Fprintf(&b, "# 是否显示「最近活跃」。\nshow = %s\n", formatValue(c.ShowRecent))
	fmt.Fprintf(&b, "# 列出的项目数，最小 1。\nlimit = %s\n", formatValue(c.RecentLimit))
	fmt.Fprintf(&b, "# 项目名截断宽度（显示列），最小 %d。\nname_width = %s\n\n", MinRecentNameWidth, formatValue(c.RecentNameWidth))

	b.WriteString("[rainbow]\n")
	fmt.Fprintf(&b, "# 主色换成彩虹的概率，0–1；0 表示不启用。\nchance = %s\n", formatValue(c.RainbowChance))
	fmt.Fprintf(&b, "# 彩虹每列的相位推进（rad），越大变色越快。\nfreq = %s\n", formatValue(c.RainbowFreq))
	fmt.Fprintf(&b, "# 彩虹相位的横向扩散，必须大于 0。\nspread = %s\n", formatValue(c.RainbowSpread))
	fmt.Fprintf(&b, "# 相邻输出行之间错开的相位。\nphase_step = %s\n", formatValue(c.RainbowPhaseStep))

	return []byte(b.String())
}
