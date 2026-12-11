package input

import "godesk/internal/protocol"

// Injector simulates mouse and keyboard events on the local host OS.
type Injector interface {
	HandleMouse(ev *protocol.MouseEvent) error
	HandleKey(ev *protocol.KeyEvent) error
}
