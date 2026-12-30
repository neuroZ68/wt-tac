//go:build windows

package server

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const createNoWindow = 0x08000000

func firewallRuleName(port int) string {
	return fmt.Sprintf("WT-TAC LAN (TCP %d)", port)
}

// CheckFirewallStatus inspects Windows Defender Firewall for our Private-LAN rule without requiring elevation.
func CheckFirewallStatus(port int) (status string, canAuto bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()

	cmd := exec.CommandContext(ctx, "netsh", "advfirewall", "firewall", "show", "rule", "name="+firewallRuleName(port))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	text := strings.ToLower(out.String())
	if err == nil && strings.Contains(text, "enabled:") && strings.Contains(text, "yes") && strings.Contains(text, "allow") {
		return "allowed", true
	}
	return "not_configured", true
}

// EnableLANFirewall triggers a single standard Windows UAC prompt to open the WT-TAC TCP port on Private LAN networks.
func EnableLANFirewall(port int) (string, error) {
	if st, _ := CheckFirewallStatus(port); st == "allowed" {
		return st, nil
	}

	ruleName := firewallRuleName(port)
	inner := fmt.Sprintf(
		`if (-not (Get-NetFirewallRule -DisplayName '%s' -ErrorAction SilentlyContinue)) { New-NetFirewallRule -DisplayName '%s' -Direction Inbound -Protocol TCP -LocalPort %d -Profile Private -Action Allow | Out-Null }`,
		ruleName, ruleName, port,
	)
	psCmd := fmt.Sprintf(
		`Start-Process -FilePath 'powershell.exe' -Verb RunAs -Wait -WindowStyle Hidden -ArgumentList '-NoProfile','-ExecutionPolicy','Bypass','-Command',"%s"`,
		strings.ReplaceAll(inner, `"`, `\"`),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", psCmd)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "not_configured", fmt.Errorf("firewall elevation cancelled or failed: %s", msg)
	}

	st, _ := CheckFirewallStatus(port)
	if st != "allowed" {
		return st, fmt.Errorf("firewall rule was not detected after elevation (check if UAC prompt was declined)")
	}
	return st, nil
}
