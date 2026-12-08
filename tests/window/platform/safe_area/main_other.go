//go:build !android && !ios

//go:generate go run generate.go

package main

import "fmt"

func main() { fmt.Println("此程序需要 Android 或 iOS 系统宿主。") }
