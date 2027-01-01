//go:build linux

// run_unix.go
package logic

import (
	"os/exec"

	"github.com/adelylria/GoFinder/logic/ubuntu"
	"github.com/adelylria/GoFinder/models"
)

func RunApplication(app models.Application) error {
	args := ubuntu.ParseExec(app.Exec)
	if len(args) == 0 {
		return nil
	}
	cmd := exec.Command(args[0], args[1:]...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // recoge el proceso cuando termina
	return nil
}

func IsCancelled(err error) bool {
	return false
}
