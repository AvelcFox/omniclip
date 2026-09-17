//go:build !windows
// +build !windows

package clipboard

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type linuxClipboard struct {
	mu           sync.Mutex
	running      bool
	isWayland    bool
	lastSetText  string
	suppressNext bool
	onChange     func(text string)
}

// New creates a new Linux Clipboard implementation.
func New() Clipboard {
	isWayland := os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("XDG_SESSION_TYPE") == "wayland"
	return &linuxClipboard{isWayland: isWayland}
}

func (l *linuxClipboard) TrimMemory() {
	// On Linux, the OS automatically reclaims inactive RSS pages.
}

func (l *linuxClipboard) GetText() (string, error) {
	var cmd *exec.Cmd
	if l.isWayland {
		cmd = exec.Command("wl-paste", "--no-newline")
	} else {
		cmd = exec.Command("xclip", "-selection", "clipboard", "-o")
	}

	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func (l *linuxClipboard) SetText(text string) error {
	l.mu.Lock()
	l.lastSetText = text
	l.suppressNext = true
	l.mu.Unlock()

	var cmd *exec.Cmd
	if l.isWayland {
		cmd = exec.Command("wl-copy")
	} else {
		cmd = exec.Command("xclip", "-selection", "clipboard", "-i")
	}

	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func (l *linuxClipboard) StartListener(onChange func(text string)) error {
	l.mu.Lock()
	l.running = true
	l.onChange = onChange
	l.mu.Unlock()

	go func() {
		lastText, _ := l.GetText()
		for {
			l.mu.Lock()
			running := l.running
			l.mu.Unlock()
			if !running {
				break
			}

			time.Sleep(500 * time.Millisecond)
			current, err := l.GetText()
			if err == nil && current != "" && current != lastText {
				lastText = current
				l.mu.Lock()
				isSuppressed := l.suppressNext && current == l.lastSetText
				if isSuppressed {
					l.suppressNext = false
				}
				cb := l.onChange
				l.mu.Unlock()

				if !isSuppressed && cb != nil {
					cb(current)
				}
			}
		}
	}()

	return nil
}

func (l *linuxClipboard) StopListener() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.running = false
}
