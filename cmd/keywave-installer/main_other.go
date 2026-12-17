//go:build !windows

package main

import "fmt"

func main() {
	fmt.Println("keywave-installer is for Windows only. Build with: make build-windows-installer")
}
