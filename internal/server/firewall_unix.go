//go:build !windows && !darwin

package server

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// CheckFirewallStatus inspects ufw or firewalld on Linux without requiring root.
func CheckFirewallStatus(port int) (status string, canAuto bool) {
	_, hasPkexec := exec.LookPath("pkexec")
	portStr := strconv.Itoa(port)

	if _, err := exec.LookPath("ufw"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "ufw", "status").CombinedOutput()
		if err == nil {
			txt := strings.ToLower(string(out))
			if strings.Contains(txt, "inactive") {
				return "allowed", hasPkexec == nil
			}
			if strings.Contains(txt, portStr+"/tcp") || strings.Contains(txt, portStr+" ") {
				return "allowed", hasPkexec == nil
			}
			return "not_configured", hasPkexec == nil
		}
	}

	if _, err := exec.LookPath("firewall-cmd"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "firewall-cmd", "--state").CombinedOutput()
		if err != nil || !strings.Contains(strings.ToLower(string(out)), "running") {
			return "allowed", hasPkexec == nil
		}
		qCmd := exec.CommandContext(ctx, "firewall-cmd", "--query-port="+portStr+"/tcp")
		if qCmd.Run() == nil {
			return "allowed", hasPkexec == nil
		}
		return "not_configured", hasPkexec == nil
	}

	return "unknown", hasPkexec == nil
}

// EnableLANFirewall uses PolicyKit (pkexec) to open the WT-TAC TCP port on ufw or firewalld.
func EnableLANFirewall(port int) (string, error) {
	if _, err := exec.LookPath("pkexec"); err != nil {
		return "unknown", fmt.Errorf("pkexec not found; please run the manual terminal command shown below")
	}
	portStr := strconv.Itoa(port)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	switch {
	case hasBin("ufw"):
		cmd = exec.CommandContext(ctx, "pkexec", "ufw", "allow", portStr+"/tcp")
	case hasBin("firewall-cmd"):
		cmd = exec.CommandContext(ctx, "pkexec", "sh", "-c",
			fmt.Sprintf("firewall-cmd --add-port=%s/tcp --permanent && firewall-cmd --reload", portStr))
	default:
		return "unknown", fmt.Errorf("no supported firewall manager (ufw or firewalld) detected")
	}

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "not_configured", fmt.Errorf("firewall update cancelled or failed: %s", msg)
	}
	st, _ := CheckFirewallStatus(port)
	if st == "unknown" {
		st = "allowed"
	}
	return st, nil
}

func hasBin(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
