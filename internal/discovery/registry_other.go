//go:build !windows

package discovery

func readRegValue(key, valueName string) string {
	return ""
}
