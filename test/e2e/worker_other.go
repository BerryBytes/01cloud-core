//go:build e2e && !linux

package e2e

import "syscall"

func workerSysProcAttr() *syscall.SysProcAttr { return nil }
