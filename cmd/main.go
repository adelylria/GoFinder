package main

import (
	"github.com/adelylria/GoFinder/core/singleinstance"
	"github.com/adelylria/GoFinder/core/ui"
)

func main() {
	if !singleinstance.EnsureFirstInstance() {
		return
	}
	defer singleinstance.Release()

	ui.RunLauncher()
}
