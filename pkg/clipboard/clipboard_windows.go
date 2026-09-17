//go:build windows
// +build windows

package clipboard

import (
	"errors"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	psapi    = syscall.NewLazyDLL("psapi.dll")

	procOpenClipboard                  = user32.NewProc("OpenClipboard")
	procCloseClipboard                 = user32.NewProc("CloseClipboard")
	procEmptyClipboard                 = user32.NewProc("EmptyClipboard")
	procGetClipboardData               = user32.NewProc("GetClipboardData")
	procSetClipboardData               = user32.NewProc("SetClipboardData")
	procAddClipboardFormatListener     = user32.NewProc("AddClipboardFormatListener")
	procRemoveClipboardFormatListener  = user32.NewProc("RemoveClipboardFormatListener")
	procCreateWindowExW                = user32.NewProc("CreateWindowExW")
	procDestroyWindow                  = user32.NewProc("DestroyWindow")
	procDefWindowProcW                 = user32.NewProc("DefWindowProcW")
	procRegisterClassW                 = user32.NewProc("RegisterClassW")
	procGetMessageW                    = user32.NewProc("GetMessageW")
	procTranslateMessage               = user32.NewProc("TranslateMessage")
	procDispatchMessageW               = user32.NewProc("DispatchMessageW")
	procPostMessageW                   = user32.NewProc("PostMessageW")

	procGlobalAlloc                    = kernel32.NewProc("GlobalAlloc")
	procGlobalLock                     = kernel32.NewProc("GlobalLock")
	procGlobalUnlock                   = kernel32.NewProc("GlobalUnlock")
	procGetCurrentProcess              = kernel32.NewProc("GetCurrentProcess")
	procSetProcessWorkingSetSize       = kernel32.NewProc("SetProcessWorkingSetSize")
)

const (
	cfUnicodeText      = 13
	gmemMoveable       = 0x0002
	wmClipboardUpdate  = 0x031D
	wmQuit             = 0x0012
)

type windowsClipboard struct {
	mu           sync.Mutex
	hwnd         uintptr
	running      bool
	lastSetText  string
	suppressNext bool
	onChange     func(text string)
}

// New creates a new Windows Clipboard implementation.
func New() Clipboard {
	return &windowsClipboard{}
}

// TrimMemory commands the Windows kernel to drop inactive memory pages (WorkingSet) down to ~1-2 MB.
func (w *windowsClipboard) TrimMemory() {
	hProc, _, _ := procGetCurrentProcess.Call()
	procSetProcessWorkingSetSize.Call(hProc, ^uintptr(0), ^uintptr(0))
}

// GetText retrieves Unicode text from Windows clipboard.
func (w *windowsClipboard) GetText() (string, error) {
	for i := 0; i < 5; i++ {
		ret, _, _ := procOpenClipboard.Call(0)
		if ret != 0 {
			defer procCloseClipboard.Call()

			hData, _, _ := procGetClipboardData.Call(uintptr(cfUnicodeText))
			if hData == 0 {
				return "", errors.New("no unicode text in clipboard")
			}

			pData, _, _ := procGlobalLock.Call(hData)
			if pData == 0 {
				return "", errors.New("failed to lock global memory")
			}
			defer procGlobalUnlock.Call(hData)

			return syscall.UTF16ToString((*[1 << 20]uint16)(unsafe.Pointer(pData))[:]), nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return "", errors.New("failed to open clipboard")
}

// SetText sets text in Windows clipboard, which automatically feeds Windows 10/11 Win+V history.
func (w *windowsClipboard) SetText(text string) error {
	w.mu.Lock()
	w.lastSetText = text
	w.suppressNext = true
	w.mu.Unlock()

	utf16Data, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	byteLen := uintptr(len(utf16Data) * 2)

	for i := 0; i < 5; i++ {
		ret, _, _ := procOpenClipboard.Call(0)
		if ret != 0 {
			defer procCloseClipboard.Call()

			procEmptyClipboard.Call()

			hMem, _, _ := procGlobalAlloc.Call(uintptr(gmemMoveable), byteLen)
			if hMem == 0 {
				return errors.New("failed to allocate memory for clipboard")
			}

			pMem, _, _ := procGlobalLock.Call(hMem)
			if pMem == 0 {
				return errors.New("failed to lock memory")
			}

			// Copy UTF-16 bytes into memory
			src := (*[1 << 20]byte)(unsafe.Pointer(&utf16Data[0]))[:byteLen:byteLen]
			dst := (*[1 << 20]byte)(unsafe.Pointer(pMem))[:byteLen:byteLen]
			copy(dst, src)

			procGlobalUnlock.Call(hMem)
			procSetClipboardData.Call(uintptr(cfUnicodeText), hMem)

			// Trim memory after clipboard operation
			go func() {
				time.Sleep(3 * time.Second)
				w.TrimMemory()
			}()

			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return errors.New("failed to open clipboard for writing")
}

// StartListener begins event-driven listening for clipboard updates via Win32 message loop.
func (w *windowsClipboard) StartListener(onChange func(text string)) error {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return nil
	}
	w.running = true
	w.onChange = onChange
	w.mu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		className, _ := syscall.UTF16PtrFromString("OmniClipListener")
		wndProc := syscall.NewCallback(func(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
			if msg == wmClipboardUpdate {
				text, err := w.GetText()
				if err == nil && text != "" {
					w.mu.Lock()
					isSuppressed := w.suppressNext && text == w.lastSetText
					if isSuppressed {
						w.suppressNext = false
					}
					cb := w.onChange
					w.mu.Unlock()

					if !isSuppressed && cb != nil {
						cb(text)
					}
				}
				return 0
			}
			ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
			return ret
		})

		type wndClass struct {
			style         uint32
			lpfnWndProc   uintptr
			cbClsExtra    int32
			cbWndExtra    int32
			hInstance     uintptr
			hIcon         uintptr
			hCursor       uintptr
			hbrBackground uintptr
			lpszMenuName  *uint16
			lpszClassName *uint16
		}

		cls := wndClass{
			lpfnWndProc:   wndProc,
			lpszClassName: className,
		}
		procRegisterClassW.Call(uintptr(unsafe.Pointer(&cls)))

		// HWND_MESSAGE = -3 creates an invisible message-only window
		hwnd, _, _ := procCreateWindowExW.Call(
			0, uintptr(unsafe.Pointer(className)), 0, 0, 0, 0, 0, 0,
			^uintptr(2), 0, 0, 0,
		)
		w.hwnd = hwnd

		procAddClipboardFormatListener.Call(w.hwnd)

		type msgStruct struct {
			hwnd    uintptr
			message uint32
			wParam  uintptr
			lParam  uintptr
			time    uint32
			pt      struct{ x, y int32 }
		}

		var m msgStruct
		for {
			w.mu.Lock()
			running := w.running
			w.mu.Unlock()
			if !running {
				break
			}

			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(ret) <= 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}

		procRemoveClipboardFormatListener.Call(w.hwnd)
		procDestroyWindow.Call(w.hwnd)
	}()

	return nil
}

// StopListener closes the message loop and unhooks the listener.
func (w *windowsClipboard) StopListener() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.running = false
	if w.hwnd != 0 {
		procPostMessageW.Call(w.hwnd, uintptr(wmQuit), 0, 0)
	}
}
