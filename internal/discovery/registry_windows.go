//go:build windows

package discovery

import (
	"strings"
	"syscall"
	"unsafe"
)

// readRegValue reads a REG_SZ or REG_EXPAND_SZ value directly via Windows Registry
// syscalls so GUI subsystem builds (-H=windowsgui) never spawn reg.exe / conhost.exe.
func readRegValue(key, valueName string) string {
	rootStr, subKey, ok := strings.Cut(key, `\`)
	if !ok || subKey == "" {
		return ""
	}
	var root syscall.Handle
	switch strings.ToUpper(rootStr) {
	case "HKCU", "HKEY_CURRENT_USER":
		root = syscall.HKEY_CURRENT_USER
	case "HKLM", "HKEY_LOCAL_MACHINE":
		root = syscall.HKEY_LOCAL_MACHINE
	default:
		return ""
	}

	subPtr, err := syscall.UTF16PtrFromString(subKey)
	if err != nil {
		return ""
	}
	namePtr, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return ""
	}

	var handle syscall.Handle
	if err := syscall.RegOpenKeyEx(root, subPtr, 0, syscall.KEY_READ, &handle); err != nil {
		return ""
	}
	defer syscall.RegCloseKey(handle)

	var valType uint32
	var size uint32
	if err := syscall.RegQueryValueEx(handle, namePtr, nil, &valType, nil, &size); err != nil || size == 0 {
		return ""
	}
	if valType != syscall.REG_SZ && valType != syscall.REG_EXPAND_SZ {
		return ""
	}

	buf := make([]uint16, (size+1)/2+1)
	bufBytes := uint32(len(buf) * 2)
	if err := syscall.RegQueryValueEx(handle, namePtr, nil, &valType, (*byte)(unsafe.Pointer(&buf[0])), &bufBytes); err != nil {
		return ""
	}
	return strings.Trim(strings.TrimSpace(syscall.UTF16ToString(buf)), `"`)
}
