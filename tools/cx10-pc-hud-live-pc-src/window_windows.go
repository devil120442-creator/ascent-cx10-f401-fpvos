//go:build windows

package main

// Native Win32 window (pure Go syscalls, no cgo): the composited
// BGRA frame is copied into a top-down DIB section and StretchBlt
// letterboxed to the client area. A timer message pulls the newest
// frame so the message loop never blocks on decode.
//
// v4 fixes the all-white window the user photographed on v3 (and
// v1/v2 "no picture" was the same window): the class had a NULL
// background brush and paint relied solely on StretchDIBits of a
// top-down DIB, so when that blit produced nothing the client area
// stayed the default white with no status text and no log trace --
// indistinguishable from "no stream". Now the background is a
// black stock brush, WM_ERASEBKGND is claimed, the frame goes
// through a DIB section + StretchBlt (the standard GDI video path)
// with StretchDIBits only as a logged fallback, the no-frame state
// draws the status line with plain GDI text over the placeholder,
// and the first paint / first blit result (with GetLastError) goes
// to the log so a blank window can never again be silent.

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

	pRegisterClassExW   = user32.NewProc("RegisterClassExW")
	pCreateWindowExW    = user32.NewProc("CreateWindowExW")
	pDefWindowProcW     = user32.NewProc("DefWindowProcW")
	pGetMessageW        = user32.NewProc("GetMessageW")
	pTranslateMessage   = user32.NewProc("TranslateMessage")
	pDispatchMessageW   = user32.NewProc("DispatchMessageW")
	pPostQuitMessage    = user32.NewProc("PostQuitMessage")
	pShowWindow         = user32.NewProc("ShowWindow")
	pUpdateWindow       = user32.NewProc("UpdateWindow")
	pGetClientRect      = user32.NewProc("GetClientRect")
	pLoadCursorW        = user32.NewProc("LoadCursorW")
	pSetTimer           = user32.NewProc("SetTimer")
	pBeginPaint         = user32.NewProc("BeginPaint")
	pEndPaint           = user32.NewProc("EndPaint")
	pInvalidateRect     = user32.NewProc("InvalidateRect")
	pGetWindowLongW     = user32.NewProc("GetWindowLongW")
	pSetWindowLongW     = user32.NewProc("SetWindowLongW")
	pSetWindowPos       = user32.NewProc("SetWindowPos")
	pGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	pStretchDIBits      = gdi32.NewProc("StretchDIBits")
	pSetStretchBltMode  = gdi32.NewProc("SetStretchBltMode")
	pFillRect           = user32.NewProc("FillRect")
	pGetStockObject     = gdi32.NewProc("GetStockObject")
	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pStretchBlt         = gdi32.NewProc("StretchBlt")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pDeleteDC           = gdi32.NewProc("DeleteDC")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
	pSetTextColor       = gdi32.NewProc("SetTextColor")
	pTextOutW           = gdi32.NewProc("TextOutW")
	pSetProcessDPIAware = user32.NewProc("SetProcessDPIAware")
	pGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	pBeep               = kernel32.NewProc("Beep")
	pGetDC              = user32.NewProc("GetDC")
	pReleaseDC          = user32.NewProc("ReleaseDC")
	pGetDeviceCaps      = gdi32.NewProc("GetDeviceCaps")
	pCreateFontW        = gdi32.NewProc("CreateFontW")
	pDrawTextW          = user32.NewProc("DrawTextW")
	pSetBkColor         = gdi32.NewProc("SetBkColor")
	pSelectObject2      = gdi32.NewProc("SelectObject")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsPopup            = 0x80000000
	wsVisible          = 0x10000000

	wmDestroy    = 0x0002
	wmPaint      = 0x000F
	wmEraseBkgnd = 0x0014
	wmClose      = 0x0010
	wmKeyDown    = 0x0100
	wmTimer      = 0x0113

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

	// DIB section the frame is copied into for StretchBlt;
	// recreated when the frame size changes (R key).
	memDC   uintptr
	dib     uintptr
	oldBmp  uintptr
	dibBits unsafe.Pointer
	dibW    int
	dibH    int

	paints         int
	blitLogged     bool
	blitFailLogged bool
	statusFont     uintptr // cached; creating it every paint cost UI time (Dot v13)
}

var win *winState

func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func runWindow(a *app) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pSetProcessDPIAware.Call()
	win = &winState{app: a}
	hInst, _, _ := pGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("Cx10PcHudLive")
	title, _ := syscall.UTF16PtrFromString(msgTitle)
	cursor, _, _ := pLoadCursorW.Call(0, 32512) // IDC_ARROW
	blackBrush, _, _ := pGetStockObject.Call(4) // BLACK_BRUSH
	wc := wndClassEx{
		cbSize:      uint32(unsafe.Sizeof(wndClassEx{})),
		style:       0x0003, // CS_HREDRAW|CS_VREDRAW
		lpfnWndProc: syscall.NewCallback(wndProc),
		hInstance:   hInst,
		hCursor:     cursor,
		// Never the default white: even before the first paint
		// (or if a blit fails) the window must read as a video
		// surface, not a blank white page.
		hbrBackground: blackBrush,
		lpszClassName: className,
	}
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassExW: %v", err)
	}
	// Client area fits the screen: a 1920x1080 frame on the
	// 1366x768 laptop panel must not open a window larger than the
	// display (paint letterboxes/downscales either way).
	rw, rh := a.displaySize()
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
				win.app.presented.Add(1)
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
	case wmEraseBkgnd:
		return 1 // paint fills black itself; no white flash
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		paint(hdc, hwnd)
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmKeyDown:
		a := win.app
		if a.alarmUI {
			// Alarm settings panel captures navigation keys;
			// A/Esc closes it instead of quitting.
			a.mu.Lock()
			switch wParam {
			case 'A', vkEscape:
				a.alarmUI = false
			case 0x26: // VK_UP
				a.alarmSel = (a.alarmSel + len(a.alarms.items) - 1) % len(a.alarms.items)
			case 0x28: // VK_DOWN
				a.alarmSel = (a.alarmSel + 1) % len(a.alarms.items)
			case 0x25: // VK_LEFT
				a.alarms.items[a.alarmSel].adjust(-1)
				a.alarms.save()
			case 0x27: // VK_RIGHT
				a.alarms.items[a.alarmSel].adjust(1)
				a.alarms.save()
			case 0x20: // VK_SPACE
				it := a.alarms.items[a.alarmSel]
				it.enabled = !it.enabled
				a.alarms.save()
			case 'S':
				a.alarms.sound = !a.alarms.sound
				a.alarms.save()
			case 'Q':
				a.mu.Unlock()
				pPostQuitMessage.Call(0)
				return 0
			}
			a.dirty = true
			a.mu.Unlock()
			return 0
		}
		switch wParam {
		case vkEscape, 'Q':
			pPostQuitMessage.Call(0)
		case 'A':
			a.mu.Lock()
			a.alarmUI = true
			a.dirty = true
			a.mu.Unlock()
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
			a.cycleResolution()
		case 'T':
			a.toggleFps()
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

// ensureDIB (re)creates the top-down DIB section at fw x fh.
func ensureDIB(hdc uintptr, fw, fh int) bool {
	if win.dib != 0 && win.dibW == fw && win.dibH == fh {
		return true
	}
	if win.memDC == 0 {
		memDC, _, err := pCreateCompatibleDC.Call(hdc)
		if memDC == 0 {
			logf("paint: CreateCompatibleDC failed: %v", err)
			return false
		}
		win.memDC = memDC
	}
	if win.dib != 0 {
		pSelectObject.Call(win.memDC, win.oldBmp)
		pDeleteObject.Call(win.dib)
		win.dib, win.dibBits = 0, nil
	}
	bi := bitmapInfoHeader{
		size:     uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		width:    int32(fw),
		height:   int32(-fh), // top-down, matches BGRA frame order
		planes:   1,
		bitCount: 32,
	}
	var bits unsafe.Pointer
	dib, _, err := pCreateDIBSection.Call(hdc,
		uintptr(unsafe.Pointer(&bi)), 0, // DIB_RGB_COLORS
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 || bits == nil {
		logf("paint: CreateDIBSection %dx%d failed: %v", fw, fh, err)
		return false
	}
	old, _, _ := pSelectObject.Call(win.memDC, dib)
	win.dib, win.oldBmp, win.dibBits = dib, old, bits
	win.dibW, win.dibH = fw, fh
	return true
}

func paint(hdc, hwnd uintptr) {
	var rc rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	cw, ch := int(rc.right-rc.left), int(rc.bottom-rc.top)
	win.paints++
	if cw <= 0 || ch <= 0 {
		if win.paints == 1 {
			logf("paint: empty client rect %dx%d", cw, ch)
		}
		return
	}
	fw, fh := win.app.displaySize()
	var pix []byte
	fresh := win.frame != nil && time.Since(win.frameAt) <= 2*time.Second
	if fresh {
		fw, fh, pix = win.frame.w, win.frame.h, win.frame.pix
		// v13: composite the HUD here, only on the frame
		// actually shown and only once (alpha would stack
		// on repaint). Under the lock: sparse buffers
		// rotate in refreshOverlay (Dot v7/v9 race).
		if !win.frame.composited {
			win.app.mu.Lock()
			if win.app.overlay != nil && win.app.overlayW == fw && win.app.overlayH == fh {
				compositeBGRA(pix, win.app.overlay)
			}
			win.app.mu.Unlock()
			win.frame.composited = true
		}
	}
	dx, dy, dw, dh := letterboxRect(cw, ch, fw, fh)
	// Fill only the letterbox bars black, never the area the
	// frame is about to cover: v4-v9 blacked the whole client
	// area before every StretchBlt, and on the N3450 the slow
	// GDI downscale left that black visible between frames --
	// the v9 "picture flickers". Bars-only keeps the
	// never-white guarantee where no frame pixels land.
	blackBrush, _, _ := pGetStockObject.Call(4) // BLACK_BRUSH
	fillBar := func(x0, y0, x1, y1 int) {
		if x1 <= x0 || y1 <= y0 {
			return
		}
		bar := rect{int32(x0), int32(y0), int32(x1), int32(y1)}
		pFillRect.Call(hdc, uintptr(unsafe.Pointer(&bar)), blackBrush)
	}
	fillBar(0, 0, cw, dy)
	fillBar(0, dy+dh, cw, ch)
	fillBar(0, dy, dx, dy+dh)
	fillBar(dx+dw, dy, cw, dy+dh)
	if pix == nil {
		pix = make([]byte, fw*fh*4)
		// Dark grey placeholder until the first frame.
		for i := 0; i < len(pix); i += 4 {
			pix[i], pix[i+1], pix[i+2], pix[i+3] = 32, 32, 32, 255
		}
		// Under the lock, same sparse-race fix as videoReader.
		win.app.mu.Lock()
		if win.app.overlayW == fw && win.app.overlayH == fh {
			compositeBGRA(pix, win.app.overlay)
		}
		win.app.mu.Unlock()
	}
	pSetStretchBltMode.Call(hdc, 3) // COLORONCOLOR
	// v11: StretchDIBits straight from the frame buffer --
	// no full-frame copy into a DIB section first. Success
	// is the number of scan lines copied; 0 and GDI_ERROR
	// (-1) are failures (Dot v4 review: r != 0 alone let
	// GDI_ERROR pass as success).
	blitOK := false
	var blitErr error
	if len(pix) >= fw*fh*4 {
		bi := bitmapInfoHeader{
			size:     uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			width:    int32(fw),
			height:   int32(-fh),
			planes:   1,
			bitCount: 32,
		}
		r, _, err := pStretchDIBits.Call(hdc,
			uintptr(dx), uintptr(dy), uintptr(dw), uintptr(dh),
			0, 0, uintptr(fw), uintptr(fh),
			uintptr(unsafe.Pointer(&pix[0])),
			uintptr(unsafe.Pointer(&bi)),
			0,          // DIB_RGB_COLORS
			0x00CC0020) // SRCCOPY
		blitOK, blitErr = int32(r) > 0, err
		if !blitOK && !win.blitFailLogged {
			win.blitFailLogged = true
			logf("paint: StretchDIBits failed r=%d err=%v client=%dx%d frame=%dx%d fresh=%v; DIB fallback",
				int32(r), err, cw, ch, fw, fh, fresh)
		}
	}
	if !blitOK && ensureDIB(hdc, fw, fh) && len(pix) >= fw*fh*4 {
		// Logged fallback: DIB section + StretchBlt (the
		// v4-v10 primary path). If this also fails the log
		// carries both results instead of a silent box.
		copy(unsafe.Slice((*byte)(win.dibBits), fw*fh*4), pix)
		r, _, err := pStretchBlt.Call(hdc,
			uintptr(dx), uintptr(dy), uintptr(dw), uintptr(dh),
			win.memDC, 0, 0, uintptr(fw), uintptr(fh),
			0x00CC0020) // SRCCOPY
		blitOK = r != 0
		if !blitOK {
			logf("paint: StretchBlt fallback also failed (%v); StretchDIBits err=%v client=%dx%d frame=%dx%d fresh=%v",
				err, blitErr, cw, ch, fw, fh, fresh)
		}
	}
	if win.paints == 1 || (blitOK && !win.blitLogged) {
		win.blitLogged = blitOK
		logf("paint #%d: client=%dx%d frame=%dx%d fresh=%v blitOK=%v",
			win.paints, cw, ch, fw, fh, fresh, blitOK)
	}
	drawStatusStrip(hdc, cw, ch)
	if !fresh {
		// Plain GDI text over the placeholder: readable even if
		// every DIB path fails, so the window always says why
		// there is no picture yet.
		pSetBkMode.Call(hdc, 1)             // TRANSPARENT
		pSetTextColor.Call(hdc, 0x00FFFFFF) // white
		for i, line := range []string{msgTitle, win.app.statusLine()} {
			u16, err := syscall.UTF16FromString(line)
			if err != nil || len(u16) == 0 {
				continue
			}
			pTextOutW.Call(hdc, 16, uintptr(16+i*24),
				uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1))
		}
	}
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

// beepAlarm sounds the low-value alarm (kernel32 Beep blocks
// for its duration; callers run it in a goroutine).
func beepAlarm() {
	pBeep.Call(880, 250)
}

// screenSize reports the primary monitor size (log/display
// only since v9 native decode; the window letterboxes).
func screenSize() (int, int) {
	pSetProcessDPIAware.Call()
	sw, _, _ := pGetSystemMetrics.Call(smCxScreen)
	sh, _, _ := pGetSystemMetrics.Call(smCyScreen)
	return int(sw), int(sh)
}

// drawStatusStrip draws the status line with GDI at window
// resolution (v13). It used to be baked into the native-size
// HUD overlay and nearest-neighbour downscaled with the
// picture (COLORONCOLOR), which made the small bottom text
// blurry. A solid dark strip + ClearType font at the actual
// window size stays crisp at any decode resolution.
func drawStatusStrip(hdc uintptr, cw, ch int) {
	const stripH = 26
	if cw <= 0 || ch <= stripH {
		return
	}
	blackBrush, _, _ := pGetStockObject.Call(4) // BLACK_BRUSH
	bar := rect{0, int32(ch - stripH), int32(cw), int32(ch)}
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&bar)), blackBrush)
	if win.statusFont == 0 {
		face, _ := syscall.UTF16PtrFromString("Microsoft JhengHei UI")
		win.statusFont, _, _ = pCreateFontW.Call(
			uintptr(^uintptr(16)), // -17 px height
			0, 0, 0,
			600, // FW_SEMIBOLD
			0, 0, 0,
			1, // DEFAULT_CHARSET
			0, 0,
			5, // CLEARTYPE_QUALITY
			0, 0,
			uintptr(unsafe.Pointer(face)))
	}
	if win.statusFont != 0 {
		old, _, _ := pSelectObject2.Call(hdc, win.statusFont)
		defer pSelectObject2.Call(hdc, old)
	}
	pSetBkMode.Call(hdc, 1) // TRANSPARENT
	pSetTextColor.Call(hdc, 0x00FFFFFF)
	line := win.app.statusLine()
	u16, err := syscall.UTF16FromString(line)
	if err != nil || len(u16) == 0 {
		return
	}
	rc := rect{8, int32(ch - stripH + 3), int32(cw - 8), int32(ch)}
	// DT_LEFT|DT_VCENTER|DT_SINGLELINE|DT_END_ELLIPSIS
	pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1), uintptr(unsafe.Pointer(&rc)),
		0x0001|0x0004|0x0020|0x8000)
}

// screenRefreshHz reports the primary panel refresh rate
// (v13 conversion cap); 60 when unknown/implausible.
func screenRefreshHz() int {
	hdc, _, _ := pGetDC.Call(0)
	if hdc == 0 {
		return 60
	}
	defer pReleaseDC.Call(0, hdc)
	hz, _, _ := pGetDeviceCaps.Call(hdc, 116) // VREFRESH
	if hz < 24 || hz > 240 {
		return 60
	}
	return int(hz)
}
