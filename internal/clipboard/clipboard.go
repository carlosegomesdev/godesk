package clipboard

// Provider reads and writes UTF-8 text from the local OS clipboard.
type Provider interface {
	ReadText() (string, error)
	WriteText(text string) error
}
