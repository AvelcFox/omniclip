package clipboard

// Clipboard is the cross-platform clipboard interface.
type Clipboard interface {
	GetText() (string, error)
	SetText(text string) error
	StartListener(onChange func(text string)) error
	StopListener()
	TrimMemory()
}
