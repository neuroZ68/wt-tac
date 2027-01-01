//go:build !darwin

package server

func darwinFirewallCommand() string { return "" }
