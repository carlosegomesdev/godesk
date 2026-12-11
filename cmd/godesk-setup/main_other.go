//go:build !windows

package main

import "fmt"

func main() {
	fmt.Println("godesk-setup is a Windows-only installer.")
}
