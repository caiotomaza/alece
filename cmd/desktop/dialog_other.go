//go:build !windows

package main

import "fmt"

func showInfoDialog(title, message string) {
	fmt.Printf("%s: %s\n", title, message)
}
