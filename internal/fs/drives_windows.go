//go:build windows

package fs

import (
	"fmt"
	"syscall"

	"godesk/internal/protocol"
)

var (
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procGetLogicalDrives = kernel32.NewProc("GetLogicalDrives")
)

func listDrives() []*protocol.FileEntry {
	mask, _, _ := procGetLogicalDrives.Call()
	var entries []*protocol.FileEntry
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) != 0 {
			entries = append(entries, &protocol.FileEntry{
				EntryType: protocol.FileTypeDirDrive,
				Name:      fmt.Sprintf("%c:", 'A'+i),
			})
		}
	}
	return entries
}

func isHiddenFile(name string, fullPath string) bool {
	p, err := syscall.UTF16PtrFromString(fullPath)
	if err != nil {
		return false
	}
	attrs, err := syscall.GetFileAttributes(p)
	if err != nil {
		return false
	}
	const fileAttributeHidden = 0x2
	return (attrs & fileAttributeHidden) != 0
}
