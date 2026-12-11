//go:build !windows && !darwin && !linux

package clipboard

import "sync"

type memoryClipboard struct {
	mu   sync.Mutex
	text string
}

func New() Provider {
	return &memoryClipboard{}
}

func (m *memoryClipboard) ReadText() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.text, nil
}

func (m *memoryClipboard) WriteText(text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.text = text
	return nil
}
