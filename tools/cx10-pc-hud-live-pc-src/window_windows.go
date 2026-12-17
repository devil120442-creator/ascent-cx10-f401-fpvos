//go:build windows

package main

// v14 VLC-style presentation: the player (VLC/mpv/ffplay)
// renders video in its own window (HW decode, GPU present).
// This file owns only the HUD: a transparent, click-through
// layered window tracked over the player window's video rect,
// redrawn at HUD rate (10 Hz) with UpdateLayeredWindow -- no
// video pixels ever pass through Go/GDI (v13's BGRA pipe +
// GDI downscale saturated the N3450 and stall/reconnect-
// looped).
//
// Before the player window appears (connecting / no data) the
// same layered window shows a dark placeholder with HUD +
// status, so the user always sees why there is no picture yet;
// it is a normal focusable window then, and becomes
// click-through + owned by the player window once video is up.
// Keys are captured with a low-level keyboard hook only while
// the player (or placeholder) window is foreground:
// H/B/A/R/Q/Esc/space are ours (space swallowed so the player
// does not pause), F/M pass through (fullscreen/mute). Closing
// the player window quits (session loop), like VLC.

import (
	"fmt"
	"os/exec"
	"reflect"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassExW    = user32.NewProc("RegisterClassExW")
	pCreateWindowExW     = user32.NewProc("CreateWindowExW")
	pDefWindowProcW      = user32.NewProc("DefWindowProcW")
	pGetMessageW         = user32.NewProc("GetMessageW")
	pTranslateMessage    = user32.NewProc("TranslateMessage")
	pDispatchMessageW    = user32.NewProc("DispatchMessageW")
	pPostQuitMessage     = user32.NewProc("PostQuitMessage")
	pShowWindow          = user32.NewProc("ShowWindow")
	pGetClientRect       = user32.NewProc("GetClientRect")
	pGetWindowRect       = user32.NewProc("GetWindowRect")
	pClientToScreen      = user32.NewProc("ClientToScreen")
	pLoadCursorW         = user32.NewProc("LoadCursorW")
	pSetTimer            = user32.NewProc("SetTimer")
	pEnumWindows         = user32.NewProc("EnumWindows")
	pEnumChildWindows    = user32.NewProc("EnumChildWindows")
	pGetWindowThreadId   = user32.NewProc("GetWindowThreadProcessId")
	pIsWindow            = user32.NewProc("IsWindow")
	pIsIconic            = user32.NewProc("IsIconic")
	pIsWindowVisible     = user32.NewProc("IsWindowVisible")
	pGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	pGetWindowLongPtrW   = user32.NewProc("GetWindowLongPtrW")
	pSetWindowLongPtrW   = user32.NewProc("SetWindowLongPtrW")
	pSetWindowPos        = user32.NewProc("SetWindowPos")
	pGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	pUpdateLayeredWindow = user32.NewProc("UpdateLayeredWindow")
	pSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	pCallNextHookEx      = user32.NewProc("CallNextHookEx")
	pUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	pSetProcessDPIAware  = user32.NewProc("SetProcessDPIAware")
	pGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
	pBeep                = kernel32.NewProc("Beep")
	pGetDC               = user32.NewProc("GetDC")
	pReleaseDC           = user32.NewProc("ReleaseDC")
	pGetDeviceCaps       = gdi32.NewProc("GetDeviceCaps")
	pCreateCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection    = gdi32.NewProc("CreateDIBSection")
	pSelectObject        = gdi32.NewProc("SelectObject")
	pDeleteObject        = gdi32.NewProc("DeleteObject")
	pDeleteDC            = gdi32.NewProc("DeleteDC")
)

const (
	wsPopup   = 0x80000000
	wsVisible = 0x10000000

	wsExLayered     = 0x00080000
	wsExTransparent = 0x00000020
	wsExToolWindow  = 0x00000080
	wsExNoActivate  = 0x08000000
	wsExTopmost     = 0x00000008

	wmDestroy = 0x0002
	wmClose   = 0x0010
	wmKeyDown = 0x0100
	wmTimer   = 0x0113

	vkEscape = 0x1B
	swShow   = 5
	swHide   = 0

	smCxScreen = 0
	smCyScreen = 1

	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010
	swpShowWindow = 0x0040
	swpHideWindow = 0x0080

	gwlExStyle    = -20
	gwlHwndParent = -8

	whKeyboardLL  = 13
	wmKeyDownMsg  = 0x0100
	wmSysKeyDown  = 0x0104
	ulwAlpha      = 0x00000002
	acSrcOver     = 0x00
	acSrcAlpha    = 0x01
	hwndTopmost   = ^uintptr(0) // -1
	hwndNoTopmost = ^uintptr(1) // -2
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
type winPoint struct{ x, y int32 }
type size struct{ cx, cy int32 }

type blendFunc struct {
	blendOp             byte
	blendFlags          byte
	sourceConstantAlpha byte
	alphaFormat         byte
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

type kbdLLHookStruct struct {
	vkCode      uint32
	scanCode    uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

type winState struct {
	app  *app
	hwnd uintptr // overlay layered window
	hook uintptr

	playerHwnd uintptr
	ownerSet   bool
	clickThru  bool
	visible    bool
	lastRect   rect
	lastGen    int64
	lastPlace  bool // placeholder (no player) last poll
	resizeStep int

	memDC   uintptr
	dib     uintptr
	oldBmp  uintptr
	dibBits unsafe.Pointer
	dibW    int
	dibH    int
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
	className, _ := syscall.UTF16PtrFromString("Cx10PcHudOverlay")
	title, _ := syscall.UTF16PtrFromString(msgTitle + " HUD")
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
	// Placeholder rect: centred, fits the screen.
	sw, _, _ := pGetSystemMetrics.Call(smCxScreen)
	sh, _, _ := pGetSystemMetrics.Call(smCyScreen)
	cw, ch := placeholderSize(int(sw), int(sh))
	x, y := (int(sw)-cw)/2, (int(sh)-ch)/2
	hwnd, _, err := pCreateWindowExW.Call(
		wsExLayered|wsExToolWindow,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup|wsVisible,
		uintptr(x), uintptr(y), uintptr(cw), uintptr(ch),
		0, 0, hInst, 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW: %v", err)
	}
	win.hwnd = hwnd
	win.visible = true
	win.lastRect = rect{int32(x), int32(y), int32(x + cw), int32(y + ch)}
	win.lastPlace = true
	a.setOverlaySize(cw, ch)
	pShowWindow.Call(hwnd, swShow)
	// Low-level keyboard hook for H/B/A/M/R/Q while the player
	// video window (owned by player) has focus.
	hook, _, herr := pSetWindowsHookExW.Call(whKeyboardLL,
		syscall.NewCallback(keyboardHook), hInst, 0)
	if hook == 0 {
		logf("keyboard hook failed: %v (keys may not work while video focused)", herr)
	} else {
		win.hook = hook
		defer pUnhookWindowsHookEx.Call(hook)
	}
	pSetTimer.Call(hwnd, 1, 50, 0) // 20 Hz player tracking / overlay
	pollOverlay()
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

func placeholderSize(sw, sh int) (int, int) {
	cw, ch := 1280, 720
	if sw > 0 && cw > sw-32 {
		cw = sw - 32
		ch = cw * 9 / 16
	}
	if sh > 0 && ch > sh-96 {
		ch = sh - 96
		cw = ch * 16 / 9
	}
	if cw < 320 {
		cw, ch = 320, 180
	}
	return cw, ch
}

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmTimer:
		pollOverlay()
		return 0
	case wmKeyDown:
		// Placeholder focus path (hook covers player focus).
		if handleKey(uint32(wParam)) {
			return 0
		}
	case wmClose, wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

// keyboardHook handles our keys only while the player video window
// or the placeholder overlay is foreground; everything else
// passes through untouched. F passes through (player fullscreen).
func keyboardHook(code int32, wParam, lParam uintptr) uintptr {
	if code >= 0 && (wParam == wmKeyDownMsg || wParam == wmSysKeyDown) {
		fg, _, _ := pGetForegroundWindow.Call()
		if fg != 0 && (fg == win.playerHwnd || fg == win.hwnd) {
			kb := (*kbdLLHookStruct)(reflect.ValueOf(lParam).UnsafePointer())
			if kb.vkCode != 'F' && handleKey(kb.vkCode) { // M returns false: player mute
				return 1 // swallow (incl. space: no player pause)
			}
		}
	}
	r, _, _ := pCallNextHookEx.Call(win.hook, uintptr(code), wParam, lParam)
	return r
}

// handleKey runs one key; true = consumed.
func handleKey(vk uint32) bool {
	a := win.app
	a.mu.Lock()
	if a.alarmUI {
		switch vk {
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
			return true
		default:
			a.mu.Unlock()
			return true // swallow while panel open
		}
		a.dirty = true
		a.mu.Unlock()
		return true
	}
	switch vk {
	case vkEscape, 'Q':
		a.mu.Unlock()
		pPostQuitMessage.Call(0)
	case 'A':
		a.alarmUI = true
		a.dirty = true
		a.mu.Unlock()
	case 'H':
		a.hudOn = !a.hudOn
		a.dirty = true
		a.mu.Unlock()
	case 'B':
		a.bfMode = (a.bfMode + 1) % 3
		a.dirty = true
		a.mu.Unlock()
	case 'M':
		// Player owns audio: mirror flag, let M reach it.
		a.muted = !a.muted
		a.dirty = true
		a.mu.Unlock()
		return false
	case 'R':
		a.mu.Unlock()
		cycleWindowSize()
	case 0x20: // space: swallow, player would pause
		a.mu.Unlock()
	default:
		a.mu.Unlock()
		return false
	}
	return true
}

// cycleWindowSize (R) cycles the player window: fit-screen ->
// 1280x720 -> native source size (capped to screen) -> fit.
// Decode resolution never changes (user rule).
func cycleWindowSize() {
	if win.playerHwnd == 0 {
		return
	}
	sw, _, _ := pGetSystemMetrics.Call(smCxScreen)
	sh, _, _ := pGetSystemMetrics.Call(smCyScreen)
	srcW, srcH := win.app.resolution()
	var cw, ch int
	win.resizeStep = (win.resizeStep + 1) % 3
	switch win.resizeStep {
	case 1:
		cw, ch = 1280, 720
	case 2:
		cw, ch = srcW, srcH
	default:
		cw, ch = placeholderSize(int(sw), int(sh))
	}
	if cw > int(sw)-16 {
		cw = int(sw) - 16
		ch = cw * 9 / 16
	}
	if ch > int(sh)-64 {
		ch = int(sh) - 64
		cw = ch * 16 / 9
	}
	// Window size = client + frame; approximate frame 16x39
	// (player letterboxes the remainder, overlay re-aspects).
	x := (int(sw) - cw) / 2
	y := (int(sh) - ch) / 2
	pSetWindowPos.Call(win.playerHwnd, 0, uintptr(x), uintptr(y),
		uintptr(cw+16), uintptr(ch+39), swpNoZOrder|swpNoActivate)
	logf("R: player window -> %dx%d client approx", cw, ch)
}

// findPlayerWindow returns the largest visible top-level
// window owned by the player pid (VLC/mpv/ffplay main window),
// 0 if none yet.
func findPlayerWindow(pid int64) uintptr {
	if pid <= 0 {
		return 0
	}
	var best uintptr
	var bestArea int64
	cb := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var wpid uint32
		pGetWindowThreadId.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
		if int64(wpid) != pid {
			return 1
		}
		if v, _, _ := pIsWindowVisible.Call(hwnd); v == 0 {
			return 1
		}
		var rc rect
		pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		area := int64(rc.right-rc.left) * int64(rc.bottom-rc.top)
		if area > bestArea {
			bestArea = area
			best = hwnd
		}
		return 1
	})
	pEnumWindows.Call(cb, 0)
	return best
}

// videoRect returns the screen rect the HUD should cover: the
// player's largest child window when it looks like the embedded
// video area (VLC Qt menu/toolbar/status bars sit outside it),
// else the letterboxed client rect (mpv/ffplay, fullscreen).
func videoRect(main uintptr, srcW, srcH int) (rect, bool) {
	var cr rect
	if r, _, _ := pGetClientRect.Call(main, uintptr(unsafe.Pointer(&cr))); r == 0 {
		return rect{}, false
	}
	cw, ch := int(cr.right-cr.left), int(cr.bottom-cr.top)
	if cw < 160 || ch < 90 {
		return rect{}, false
	}
	var best rect
	var bestArea int64
	cb := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		if v, _, _ := pIsWindowVisible.Call(hwnd); v == 0 {
			return 1
		}
		var rc rect
		pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		w, h := int(rc.right-rc.left), int(rc.bottom-rc.top)
		area := int64(w) * int64(h)
		if w >= cw*3/5 && h >= ch*3/5 && w <= cw+2 && h <= ch+2 &&
			area > bestArea {
			bestArea = area
			best = rc
		}
		return 1
	})
	pEnumChildWindows.Call(main, cb, 0)
	if bestArea > 0 {
		return best, true
	}
	pt := winPoint{cr.left, cr.top}
	pClientToScreen.Call(main, uintptr(unsafe.Pointer(&pt)))
	dx, dy, dw, dh := letterboxRect(cw, ch, srcW, srcH)
	if dw < 160 || dh < 90 {
		return rect{}, false
	}
	return rect{pt.x + int32(dx), pt.y + int32(dy),
		pt.x + int32(dx+dw), pt.y + int32(dy+dh)}, true
}

// pollOverlay tracks the player window and redraws the layered
// HUD when its rect or the rendered overlay generation changes.
func pollOverlay() {
	a := win.app
	sdl := findPlayerWindow(a.playerPid.Load())
	if sdl != win.playerHwnd {
		win.playerHwnd = sdl
		if sdl != 0 {
			a.playerSeen.Store(true)
			logf("player video window found (hwnd=%#x)", sdl)
			// Own the overlay to the player window: stays above
			// it, hides with it, other apps can cover both.
			pSetWindowLongPtrW.Call(win.hwnd, uintptr(^uintptr(7)), sdl)
			win.ownerSet = true
		} else if win.ownerSet {
			pSetWindowLongPtrW.Call(win.hwnd, uintptr(^uintptr(7)), 0)
			win.ownerSet = false
		}
		win.lastGen = -1 // force redraw at new rect/mode
	}
	placeholder := sdl == 0
	var rc rect
	hidden := false
	if placeholder {
		sw, _, _ := pGetSystemMetrics.Call(smCxScreen)
		sh, _, _ := pGetSystemMetrics.Call(smCyScreen)
		cw, ch := placeholderSize(int(sw), int(sh))
		x, y := (int(sw)-cw)/2, (int(sh)-ch)/2
		rc = rect{int32(x), int32(y), int32(x + cw), int32(y + ch)}
	} else {
		if iconic, _, _ := pIsIconic.Call(sdl); iconic != 0 {
			hidden = true
		}
		if vis, _, _ := pIsWindowVisible.Call(sdl); vis == 0 {
			hidden = true
		}
		srcW, srcH := a.resolution()
		vr, ok := videoRect(sdl, srcW, srcH)
		if !ok {
			hidden = true
		}
		rc = vr
	}
	// Click-through only over video; placeholder is focusable.
	if want := !placeholder; want != win.clickThru {
		win.clickThru = want
		ex, _, _ := pGetWindowLongPtrW.Call(win.hwnd, uintptr(^uintptr(19)))
		if want {
			ex |= wsExTransparent | wsExNoActivate
		} else {
			ex &^= wsExTransparent | wsExNoActivate
		}
		pSetWindowLongPtrW.Call(win.hwnd, uintptr(^uintptr(19)), ex)
	}
	if hidden {
		if win.visible {
			win.visible = false
			pShowWindow.Call(win.hwnd, swHide)
		}
		return
	}
	w, h := int(rc.right-rc.left), int(rc.bottom-rc.top)
	if w < 160 || h < 90 {
		return
	}
	a.setOverlaySize(w, h)
	a.mu.Lock()
	gen := a.overlayGen
	rgba := a.overlayRGBA
	ow, oh := a.overlayW, a.overlayH
	a.mu.Unlock()
	rectChanged := rc != win.lastRect || placeholder != win.lastPlace
	if !rectChanged && gen == win.lastGen && win.visible {
		return
	}
	win.lastRect, win.lastPlace, win.lastGen = rc, placeholder, gen
	if !win.visible {
		win.visible = true
		pShowWindow.Call(win.hwnd, swShow)
	}
	drawLayered(rc, rgba, ow, oh, placeholder)
}

// drawLayered copies the RGBA HUD (premultiplied to BGRA) into
// a DIB section and presents it with UpdateLayeredWindow.
// Placeholder mode first fills a dark translucent background so
// status/HUD are readable with no video behind.
func drawLayered(rc rect, rgba []byte, ow, oh int, placeholder bool) {
	w, h := int(rc.right-rc.left), int(rc.bottom-rc.top)
	if w <= 0 || h <= 0 || !ensureDIB(w, h) {
		return
	}
	dst := unsafe.Slice((*byte)(win.dibBits), w*h*4)
	for y := 0; y < h; y++ {
		sy := 0
		if oh > 0 {
			sy = y * oh / h
		}
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			var r, g, b, al int
			if placeholder {
				r, g, b, al = 10, 14, 20, 225
			}
			if ow > 0 && oh > 0 && len(rgba) >= ow*oh*4 {
				si := (sy*ow + x*ow/w) * 4
				sa := int(rgba[si+3])
				if sa > 0 {
					ia := 255 - sa
					r = (int(rgba[si])*sa + r*ia) / 255
					g = (int(rgba[si+1])*sa + g*ia) / 255
					b = (int(rgba[si+2])*sa + b*ia) / 255
					al = sa + al*ia/255
				}
			}
			// Premultiplied BGRA for AC_SRC_ALPHA.
			dst[i] = byte(b * al / 255)
			dst[i+1] = byte(g * al / 255)
			dst[i+2] = byte(r * al / 255)
			dst[i+3] = byte(al)
		}
	}
	screenDC, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screenDC)
	dstPt := winPoint{rc.left, rc.top}
	sz := size{int32(w), int32(h)}
	srcPt := winPoint{0, 0}
	blend := blendFunc{acSrcOver, 0, 255, acSrcAlpha}
	r, _, err := pUpdateLayeredWindow.Call(win.hwnd, screenDC,
		uintptr(unsafe.Pointer(&dstPt)), uintptr(unsafe.Pointer(&sz)),
		win.memDC, uintptr(unsafe.Pointer(&srcPt)), 0,
		uintptr(unsafe.Pointer(&blend)), ulwAlpha)
	if r == 0 {
		logf("UpdateLayeredWindow failed: %v rect=%+v", err, rc)
	}
}

// ensureDIB (re)creates the top-down DIB section at w x h.
func ensureDIB(w, h int) bool {
	if win.dib != 0 && win.dibW == w && win.dibH == h {
		return true
	}
	screenDC, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screenDC)
	if win.memDC == 0 {
		memDC, _, err := pCreateCompatibleDC.Call(screenDC)
		if memDC == 0 {
			logf("CreateCompatibleDC failed: %v", err)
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
		width:    int32(w),
		height:   int32(-h), // top-down
		planes:   1,
		bitCount: 32,
	}
	var bits unsafe.Pointer
	dib, _, err := pCreateDIBSection.Call(screenDC,
		uintptr(unsafe.Pointer(&bi)), 0,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 || bits == nil {
		logf("CreateDIBSection %dx%d failed: %v", w, h, err)
		return false
	}
	old, _, _ := pSelectObject.Call(win.memDC, dib)
	win.dib, win.oldBmp, win.dibBits = dib, old, bits
	win.dibW, win.dibH = w, h
	return true
}

// beepAlarm sounds the low-value alarm (kernel32 Beep blocks
// for its duration; callers run it in a goroutine).
func beepAlarm() {
	pBeep.Call(880, 250)
}

// screenSize reports the primary monitor size.
func screenSize() (int, int) {
	pSetProcessDPIAware.Call()
	sw, _, _ := pGetSystemMetrics.Call(smCxScreen)
	sh, _, _ := pGetSystemMetrics.Call(smCyScreen)
	return int(sw), int(sh)
}

// screenRefreshHz reports the primary panel refresh rate
// (log only in v14; player vsync bounds presentation).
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
