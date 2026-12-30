//go:build !windows

package main

import "os/exec"

func attachParentConsoleIfCLI(cmd string) {}

func hideCmdWindow(cmd *exec.Cmd) {}
