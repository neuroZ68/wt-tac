package server

import "testing"

func TestFirewallAppAllowed(t *testing.T) {
	const listing = `Total number of apps = 2 
1 : /Applications/WT-TAC.app 
             (Allow incoming connections)
2 : /Applications/Other.app 
             (Block incoming connections)
`
	for app, want := range map[string]bool{
		"/Applications/WT-TAC.app": true,
		"/Applications/Other.app":  false,
		"/Applications/New.app":    false,
	} {
		if got := firewallAppAllowed(listing, app); got != want {
			t.Errorf("firewallAppAllowed(%q) = %v, want %v", app, got, want)
		}
	}
}

func TestFirewallBlocksAll(t *testing.T) {
	for out, want := range map[string]bool{
		"Firewall has block all state set to disabled.":                            false,
		"Firewall is set to block all non-essential incoming connections":          true,
		"Firewall is blocking all non-essential incoming connections. (State = 2)": true,
	} {
		if got := firewallBlocksAll(out); got != want {
			t.Errorf("firewallBlocksAll(%q) = %v, want %v", out, got, want)
		}
	}
}
