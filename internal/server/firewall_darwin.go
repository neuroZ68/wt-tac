package server

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/wttac/wt-tac/internal/macapp"
)

const socketFilterFW = "/usr/libexec/ApplicationFirewall/socketfilterfw"

func firewallTool(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, socketFilterFW, args...).CombinedOutput()
	return string(out), err
}

// firewallAppAllowed reads `socketfilterfw --listapps`. (--getappblocked says "permitted" even for
// apps the firewall has never seen.)
func firewallAppAllowed(listing, app string) bool {
	lines := strings.Split(listing, "\n")
	for i, line := range lines {
		_, path, ok := strings.Cut(line, " : ")
		if ok && strings.TrimSpace(path) == app {
			return i+1 < len(lines) && strings.Contains(lines[i+1], "Allow incoming")
		}
	}
	return false
}

// firewallBlocksAll reads `socketfilterfw --getblockall`, whose wording differs between states.
func firewallBlocksAll(out string) bool {
	low := strings.ToLower(out)
	return strings.Contains(low, "block all non-essential") || strings.Contains(low, "blocking all non-essential") ||
		strings.Contains(low, "set to enabled")
}

// CheckFirewallStatus reports whether the macOS application firewall lets WT-TAC accept connections.
// The firewall works per app, so the port doesn't matter.
func CheckFirewallStatus(port int) (status string, canAuto bool) {
	state, err := firewallTool("--getglobalstate")
	if err != nil {
		return "unknown", true
	}
	if strings.Contains(state, "State = 0") {
		return "allowed", true
	}
	if blockAll, err := firewallTool("--getblockall"); err == nil && firewallBlocksAll(blockAll) {
		return "not_configured", false
	}
	apps, err := firewallTool("--listapps")
	if err != nil {
		return "unknown", true
	}
	// macOS lists an app by its bundle or by the binary inside it.
	if firewallAppAllowed(apps, firewallApp()) || firewallAppAllowed(apps, macapp.Executable()) {
		return "allowed", true
	}
	return "not_configured", true
}

func firewallApp() string {
	if app := macapp.BundlePath(); app != "" {
		return app
	}
	return macapp.Executable()
}

// EnableLANFirewall allows WT-TAC through the firewall. macOS asks for an administrator password.
func EnableLANFirewall(port int) (string, error) {
	st, canAuto := CheckFirewallStatus(port)
	if st == "allowed" {
		return st, nil
	}
	if !canAuto {
		return st, fmt.Errorf("the macOS firewall is set to block all incoming connections; change that in System Settings > Network > Firewall")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript",
		"-e", "on run argv",
		"-e", "set tool to quoted form of item 1 of argv",
		"-e", "set app_ to quoted form of item 2 of argv",
		"-e", `do shell script tool & " --add " & app_ & " && " & tool & " --unblockapp " & app_ with prompt "WT-TAC wants to let your phone or iPad connect." with administrator privileges`,
		"-e", "end run",
		socketFilterFW, firewallApp()).CombinedOutput()
	if err != nil {
		return "not_configured", fmt.Errorf("firewall update cancelled or failed: %s", strings.TrimSpace(string(out)))
	}
	st, _ = CheckFirewallStatus(port)
	if st != "allowed" {
		return st, fmt.Errorf("macOS did not apply the firewall change; allow WT-TAC in System Settings > Network > Firewall")
	}
	return st, nil
}

func darwinFirewallCommand() string {
	app := "'" + strings.ReplaceAll(firewallApp(), "'", `'\''`) + "'"
	return fmt.Sprintf("sudo %s --add %s && sudo %s --unblockapp %s", socketFilterFW, app, socketFilterFW, app)
}
