//go:build ignore

// 在仓库外生成正式移动构建配置；窗口程序只通过公开 GUI/UI 接口运行。
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"

	"github.com/golang-gui/goui/internal/nativegen"
)

func main() {
	const component = "tests/window/gui/content_box"
	cwd, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	root := os.Getenv("GOUI_GENERATE_DIR")
	if !filepath.IsAbs(root) {
		log.Fatal("set GOUI_GENERATE_DIR to an absolute output directory")
	}
	out := filepath.Join(root, component)
	mainPath, err := filepath.Rel(out, cwd)
	if err != nil {
		log.Fatal(err)
	}
	icon, err := filepath.Rel(out, filepath.Join(cwd, "../../../../doc/logo/goui-mark.svg"))
	if err != nil {
		log.Fatal(err)
	}
	nativegen.Main(component, map[string]string{"goui.toml": fmt.Sprintf(`id = "org.golanggui.ContentBox"
name = "GOUI Content Box"
executable = "content-box"
main = %s
version = "0.0.1"
build = 1
icon = %s
[android]
debuggable = true
min_sdk = 29
target_sdk = 35
[ios]
minimum_version = "15.0"
`, strconv.Quote(filepath.ToSlash(mainPath)), strconv.Quote(filepath.ToSlash(icon)))})
}
