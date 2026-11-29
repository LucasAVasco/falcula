//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd

package modtui

import "os"

// reRaiseInterrupt terminates the process after the terminal has been restored
func reRaiseInterrupt() {
	os.Exit(130)
}
