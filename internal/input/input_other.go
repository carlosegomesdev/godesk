//go:build !windows && !darwin && !linux

package input

import "godesk/internal/protocol"

type NoopInjector struct{}

func NewInjector() Injector {
	return &NoopInjector{}
}

func (n *NoopInjector) HandleMouse(ev *protocol.MouseEvent) error { return nil }
func (n *NoopInjector) HandleKey(ev *protocol.KeyEvent) error     { return nil }
