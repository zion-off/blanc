package session

import (
	"errors"
	"os"
	"syscall"
)

type Prober interface {
	ProcessAlive(pid int) bool
	IsSocket(path string) bool
}

type OSProber struct{}

func (OSProber) ProcessAlive(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = process.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

func (OSProber) IsSocket(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode()&os.ModeSocket != 0
}
