package main

import (
	"slices"
	"testing"
)

func TestLANRelaunchArgs(t *testing.T) {
	got := lanRelaunchArgs([]string{"serve", "--port", "9000", "--host", "1.2.3.4", "--local-only", "--token=old", "-replay-dir=/x"}, "secret")
	want := []string{"serve", "--port", "9000", "-replay-dir=/x", "--token", "secret"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
