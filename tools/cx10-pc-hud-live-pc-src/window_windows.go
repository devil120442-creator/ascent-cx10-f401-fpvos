//go:build windows

package main

// Native Win32 window (pure Go syscalls, no cgo): StretchDIBits of
// the composited BGRA frame, letterboxed. A timer message pulls the
// newest frame so the message loop never blocks on decode.

import (
	"fmt"
	"os/exec"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassExW  = user32.NewProc("RegisterClassExW")
	pCreateWindowExW   = user32.NewProc("CreateWindowExW")
	pDefWindowProcW    = user32.NewProc("DefWindowProcW")
	pGetMessageW       = user32.NewProc("GetMessageW")
	pTranslateMessage  = user32.NewProc("TranslateMessage")
	pDispatchMessageW  = user32.NewProc("DispatchMessageW")
	pPostQuitMessage   = user32.NewProc("PostQuitMessage")
	pShowWindow        = user32.NewProc("ShowWindow")
	pUpdateWindow      = user32.NewProc("UpdateWindow")
	pGetClientRect     = user32.NewProc("GetClientRect")
	pLoadCursorW       = user32.NewProc("LoadCursorW")
	pSetTimer          = user32.NewProc("SetTimer")
	pBeginPaint        = user32.NewProc("BeginPaint")
	pEndPaint          = user32.NewProc("EndPaint")
	pInvalidateRect    = user32.NewProc("InvalidateRect")
	pGetWindowLongW    = user32.NewProc("GetWindowLongW")
	pSetWindowLongW    = user32.NewProc("SetWindowLongW")
	pSetWindowPos      = user32.NewProc("SetWindowPos")
	pGetSystemMetrics  = user32.NewProc("GetSystemMetrics")
	pStretchDIBits     = gdi32.NewProc("StretchDIBits")
	pSetStretchBltMode = gdi32.NewProc("SetStretchBltMode")
	pGetModuleHandleW  = kernel32.NewProc("GetModuleHandleW")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsPopup            = 0x80000000
	wsVisible          = 0x10000000

	wmDestroy = 0x0002
	wmPaint   = 0x000F
	wmClose   = 0x0010
	wmKeyDown = 0x0100
	wmTimer   = 0x0113

	vkEscape = 0x1B
	swShow   = 5

	smCxScreen = 0
	smCyScreen = 1

	swpNoZOrder     = 0x0004
	swpFrameChanged = 0x0020
)

type wndClassEx struct {
	cbSize        uint32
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
	hIconSm       uintptr
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
}

type rect struct{ left, top, right, bottom int32 }

type paintStruct struct {
	hdc         uintptr
	erase       int32
	rcPaint     rect
	restore     int32
	incUpdate   int32
	rgbReserved [32]byte
}

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

type winState struct {
	app        *app
	hwnd       uintptr
	frame      *videoFrame
	frameAt    time.Time
	lastPaint  time.Time
	fullscreen bool
	savedStyle uintptr
	savedRect  rect
}

var win *winState

func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func runWindow(a *app) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	win = &winState{app: a}
	hInst, _, _ := pGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("Cx10PcHudLive")
	title, _ := syscall.UTF16PtrFromString(msgTitle)
	cursor, _, _ := pLoadCursorW.Call(0, 32512) // IDC_ARROW
	wc := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInst,
		hCursor:       cursor,
		lpszClassName: className,
	}
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassExW: %v", err)
	}
	// Client area fits the screen: a 1920x1080 frame on the
	// 1366x768 laptop panel must not open a window larger than the
	// display (paint letterboxes/downscales either way).
	rw, rh := a.resolution()
	sw, _, _ := pGetSystemMetrics.Call(smCxScreen)
	sh, _, _ := pGetSystemMetrics.Call(smCyScreen)
	cw, ch := rw, rh
	if cw > int(sw)-32 {
		cw = int(sw) - 32
		ch = cw * 9 / 16
	}
	if ch > int(sh)-96 {
		ch = int(sh) - 96
		cw = ch * 16 / 9
	}
	hwnd, _, err := pCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsOverlappedWindow|wsVisible,
		0x80000000, 0x80000000, uintptr(cw+16), uintptr(ch+39),
		0, 0, hInst, 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW: %v", err)
	}
	win.hwnd = hwnd
	pShowWindow.Call(hwnd, swShow)
	pUpdateWindow.Call(hwnd)
	pSetTimer.Call(hwnd, 1, 16, 0) // ~60 Hz frame pull

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	a.close()
	return nil
}

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmTimer:
		// Pull newest frame; repaint only when one arrived.
		got := false
		for {
			select {
			case f := <-win.app.frameCh:
				if win.frame != nil {
					// Safe to recycle: paint runs on this same
					// UI thread, so the old frame is not in use.
					win.app.recycle(win.frame.pix)
				}
				win.frame = f
				win.frameAt = time.Now()
				got = true
			default:
				goto pulled
			}
		}
	pulled:
		stale := win.frame == nil || time.Since(win.frameAt) > 2*time.Second
		if got || (stale && time.Since(win.lastPaint) > 500*time.Millisecond) {
			win.lastPaint = time.Now()
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		paint(hdc, hwnd)
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmKeyDown:
		a := win.app
		switch wParam {
		case vkEscape, 'Q':
			pPostQuitMessage.Call(0)
		case 'H':
			a.mu.Lock()
			a.hudOn = !a.hudOn
			a.dirty = true
			a.mu.Unlock()
		case 'B':
			a.mu.Lock()
			a.bfMode = (a.bfMode + 1) % 3
			a.dirty = true
			a.mu.Unlock()
		case 'R':
			a.toggleResolution()
		case 'M':
			a.mu.Lock()
			a.muted = !a.muted
			a.dirty = true
			a.mu.Unlock()
		case 'F':
			toggleFullscreen(hwnd)
		}
		return 0
	case wmClose:
		pPostQuitMessage.Call(0)
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

func paint(hdc, hwnd uintptr) {
	var rc rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	cw, ch := int(rc.right-rc.left), int(rc.bottom-rc.top)
	if cw <= 0 || ch <= 0 {
		return
	}
	fw, fh := win.app.resolution()
	var pix []byte
	if win.frame != nil && time.Since(win.frameAt) <= 2*time.Second {
		fw, fh, pix = win.frame.w, win.frame.h, win.frame.pix
	}
	// Letterbox 16:9.
	dw, dh := cw, cw*fh/fw
	if dh > ch {
		dh = ch
		dw = ch * fw / fh
	}
	dx, dy := (cw-dw)/2, (ch-dh)/2
	if pix == nil {
		pix = make([]byte, fw*fh*4)
		// Dark grey placeholder until the first frame.
		for i := 0; i < len(pix); i += 4 {
			pix[i], pix[i+1], pix[i+2], pix[i+3] = 32, 32, 32, 255
		}
		win.app.mu.Lock()
		overlay := win.app.overlay
		match := win.app.overlayW == fw && win.app.overlayH == fh
		win.app.mu.Unlock()
		if match {
			compositeBGRA(pix, overlay)
		}
	}
	bi := bitmapInfoHeader{
		size:     uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		width:    int32(fw),
		height:   int32(-fh), // top-down
		planes:   1,
		bitCount: 32,
	}
	pSetStretchBltMode.Call(hdc, 3) // COLORONCOLOR
	pStretchDIBits.Call(hdc,
		uintptr(dx), uintptr(dy), uintptr(dw), uintptr(dh),
		0, 0, uintptr(fw), uintptr(fh),
		uintptr(unsafe.Pointer(&pix[0])),
		uintptr(unsafe.Pointer(&bi)),
		0,          // DIB_RGB_COLORS
		0x00CC0020) // SRCCOPY
}

func toggleFullscreen(hwnd uintptr) {
	gwlStyle := uintptr(^uintptr(15)) // GWL_STYLE = -16
	if !win.fullscreen {
		style, _, _ := pGetWindowLongW.Call(hwnd, gwlStyle)
		win.savedStyle = style
		var rc rect
		// GetWindowRect via client rect is not enough; store client
		// size and restore approximately.
		pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		win.savedRect = rc
		pSetWindowLongW.Call(hwnd, gwlStyle, wsPopup|wsVisible)
		sw, _, _ := pGetSystemMetrics.Call(smCxScreen)
		sh, _, _ := pGetSystemMetrics.Call(smCyScreen)
		pSetWindowPos.Call(hwnd, 0, 0, 0, sw, sh, swpNoZOrder|swpFrameChanged)
		win.fullscreen = true
	} else {
		pSetWindowLongW.Call(hwnd, gwlStyle, win.savedStyle)
		pSetWindowPos.Call(hwnd, 0, 100, 60,
			uintptr(win.savedRect.right+16), uintptr(win.savedRect.bottom+39),
			swpNoZOrder|swpFrameChanged)
		win.fullscreen = false
	}
}
