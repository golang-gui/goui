//go:build !windows && (!linux || android)

package main

import "fmt"

func main() {
	fmt.Println("Not applicable: this probe verifies Windows key/WM_CHAR or X11 key/XIM dispatch.")
}
