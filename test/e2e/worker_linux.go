//go:build e2e && linux

package e2e

import "syscall"

// workerSysProcAttr makes the kernel kill the worker if the test binary dies (e.g. on a
// `go test -timeout` panic, which skips deferred teardown).
func workerSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}
