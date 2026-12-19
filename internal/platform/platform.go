// Package platform 提供与操作系统平台相关的原语：颜色开关判定、VT 开启、
// 磁盘空间与文件锁；平台相关部分在 console_*.go、disk_*.go、mount_*.go 与
// lock_*.go 里，用构建标签选择。控制台的读写与终端状态由 internal/console 负责。
package platform

import "os"

// DiskSpace 是路径所在卷的空间信息。
type DiskSpace struct {
	FreeGB  float64 // 当前用户可用空间
	TotalGB float64 // 卷总空间
	Volume  string  // 盘符或挂载点；取不到时为空
}

// ColorEnabled 是全局唯一的颜色开关：目标流必须是真实终端，且没有被命令行或
// NO_COLOR（按约定非空即禁用）关掉。是否终端按流各自判断——stdout 是终端时仪表盘
// 带色，stderr 被重定向时错误信息仍是纯文本。
func ColorEnabled(isTTY, noColor bool) bool {
	return isTTY && !noColor && os.Getenv("NO_COLOR") == ""
}
