//go:build !android && !ios

// 本验收程序仅适用于 Android/iOS。桌面入口供全仓编译使用，运行时明确报错并
// 以非零状态退出，不执行移动端验收。移动端构建与操作步骤见 README.md。
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "此验收程序仅支持 Android/iOS；请按 README.md 在移动端构建和运行。")
	os.Exit(1)
}
