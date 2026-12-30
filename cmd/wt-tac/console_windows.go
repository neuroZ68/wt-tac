//go:build windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

func hideCmdWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}

var (
	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	procAttachConsole = kernel32.NewProc("AttachConsole")
)

const attachParentProcess = ^uintptr(0) // (DWORD)-1

// attachParentConsoleIfCLI attaches a -H=windowsgui binary back to the caller's terminal
// for interactive CLI subcommands (scan, analyze, setup-mcp, etc.) when stdout isn't piped.
// Leaving `serve` and `mcp` detached keeps double-click launches completely console-free and
// keeps STDIO MCP JSON-RPC pipes strictly clean.
func attachParentConsoleIfCLI(cmd string) {
	switch cmd {
	case "scan", "analyze", "setup-mcp", "sync-assets", "sync-aircraft", "version", "update":
	default:
		return
	}
	if fi, err := os.Stdout.Stat(); err == nil && (fi.Mode()&os.ModeCharDevice) != 0 {
		return
	}
	if procAttachConsole.Find() != nil {
		return
	}
	ret, _, _ := procAttachConsole.Call(attachParentProcess)
	if ret == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = f
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stderr = f
	}
}
