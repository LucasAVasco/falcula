//go:build linux || darwin || freebsd || netbsd || openbsd

package modtui

import (
	"os"
	"syscall"
)

// reRaiseInterrupt re-delivers SIGINT to the current process after the terminal has been restored
func reRaiseInterrupt() {
	_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
}
