//go:build !windows

package fs

import (
	"strings"

	"godesk/internal/protocol"
)

func listDrives() []*protocol.FileEntry {
	return nil
}

func isHiddenFile(name string, _ string) bool {
	return strings.HasPrefix(name, ".")
}
