//go:build windows

package main

// Native Win32 GUI (pure Go syscalls, no cgo): drag & drop, file/folder
// pickers, batch list, encoder choice, progress bar, cancel, log pane.
// Console batch mode remains available with -cli.

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")

	pRegisterClassExW    = user32.NewProc("RegisterClassExW")
	pCreateWindowExW     = user32.NewProc("CreateWindowExW")
	pDefWindowProcW      = user32.NewProc("DefWindowProcW")
	pGetMessageW         = user32.NewProc("GetMessageW")
	pTranslateMessage    = user32.NewProc("TranslateMessage")
	pDispatchMessageW    = user32.NewProc("DispatchMessageW")
	pPostQuitMessage     = user32.NewProc("PostQuitMessage")
	pPostMessageW        = user32.NewProc("PostMessageW")
	pSendMessageW        = user32.NewProc("SendMessageW")
	pSetWindowTextW      = user32.NewProc("SetWindowTextW")
	pEnableWindow        = user32.NewProc("EnableWindow")
	pShowWindow          = user32.NewProc("ShowWindow")
	pUpdateWindow        = user32.NewProc("UpdateWindow")
	pMoveWindow          = user32.NewProc("MoveWindow")
	pGetClientRect       = user32.NewProc("GetClientRect")
	pLoadCursorW         = user32.NewProc("LoadCursorW")
	pLoadIconW           = user32.NewProc("LoadIconW")
	pSetProcessDPIAware  = user32.NewProc("SetProcessDPIAware")
	pDragAcceptFiles     = shell32.NewProc("DragAcceptFiles")
	pDragQueryFileW      = shell32.NewProc("DragQueryFileW")
	pDragFinish          = shell32.NewProc("DragFinish")
	pSHBrowseForFolderW  = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")
	pGetOpenFileNameW    = comdlg32.NewProc("GetOpenFileNameW")
	pInitCommonControls  = comctl32.NewProc("InitCommonControlsEx")
	pCoInitialize        = ole32.NewProc("CoInitialize")
	pCoTaskMemFree       = ole32.NewProc("CoTaskMemFree")
	pGetStockObject      = gdi32.NewProc("GetStockObject")
	pGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
)

const (
	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsBorder       = 0x00800000
	wsVScroll      = 0x00200000
	wsHScroll      = 0x00100000
	wsOverlapped   = 0x00000000
	wsCaption      = 0x00C00000
	wsSysMenu      = 0x00080000
	wsThickFrame   = 0x00040000
	wsMinimizeBox  = 0x00020000
	wsMaximizeBox  = 0x00010000
	wsExAcceptFile = 0x00000010

	wmDestroy   = 0x0002
	wmSize      = 0x0005
	wmClose     = 0x0010
	wmCommand   = 0x0111
	wmSetFont   = 0x0030
	wmDropFiles = 0x0233
	wmAppLog    = 0x8001
	wmAppProg   = 0x8002
	wmAppDone   = 0x8003
	wmAppAdd    = 0x8004

	idList      = 101
	idAddFiles  = 102
	idAddFolder = 103
	idRemove    = 104
	idClear     = 105
	idStart     = 106
	idCancel    = 107
	idOverwrite = 108
	idCodec     = 109
	idProgress  = 110
	idStatus    = 111
	idLog       = 112
	idHint      = 113
	idCodecLbl  = 114
	idBFOSD     = 115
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

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
}

type rect struct{ left, top, right, bottom int32 }

type openFileName struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

type browseInfo struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

type gui struct {
	hwnd      uintptr
	controls  map[int]uintptr
	files     []string
	working   atomic.Bool
	cancel    atomic.Bool
	curIdx    atomic.Int32
	total     atomic.Int32
	logCh     chan string
	pendingMu sync.Mutex
	pending   [][]string
	scanning  atomic.Int32
}

var g *gui

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func send(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	r, _, _ := pSendMessageW.Call(hwnd, uintptr(msg), w, l)
	return r
}

func setText(hwnd uintptr, s string) {
	pSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(u16(s))))
}

func enable(hwnd uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	pEnableWindow.Call(hwnd, v)
}

func (ui *gui) log(s string) {
	// Never block the caller: if the UI thread is busy, drop the line
	// instead of deadlocking (the UI thread itself calls log()).
	select {
	case ui.logCh <- s:
	default:
	}
	pPostMessageW.Call(ui.hwnd, wmAppLog, 0, 0)
}

// addPaths scans in a goroutine: collect() walks folders recursively and
// must never run on the UI thread, or the window freezes (Not Responding)
// until the walk finishes. Results are applied via wmAppAdd.
func (ui *gui) addPaths(paths []string) {
	ui.scanning.Add(1)
	ui.log(uiScanning)
	go func() {
		found := collect(paths)
		ui.pendingMu.Lock()
		ui.pending = append(ui.pending, found)
		ui.pendingMu.Unlock()
		ui.scanning.Add(-1)
		pPostMessageW.Call(ui.hwnd, wmAppAdd, 0, 0)
	}()
}

func (ui *gui) applyPending() {
	ui.pendingMu.Lock()
	lists := ui.pending
	ui.pending = nil
	ui.pendingMu.Unlock()
	for _, found := range lists {
		ui.applyFound(found)
	}
}

func (ui *gui) applyFound(found []string) {
	existing := map[string]bool{}
	for _, f := range ui.files {
		existing[f] = true
	}
	added := 0
	for _, f := range found {
		if existing[f] {
			continue
		}
		existing[f] = true
		ui.files = append(ui.files, f)
		send(ui.controls[idList], 0x0180 /*LB_ADDSTRING*/, 0, uintptr(unsafe.Pointer(u16(f))))
		added++
	}
	if added == 0 {
		ui.log(uiNoneAdded)
	} else {
		ui.log(fmt.Sprintf(uiAdded, added, len(ui.files)))
	}
}

func (ui *gui) setWorking(on bool) {
	for _, id := range []int{idAddFiles, idAddFolder, idRemove, idClear, idStart, idOverwrite, idBFOSD, idCodec} {
		enable(ui.controls[id], !on)
	}
	enable(ui.controls[idCancel], on)
}

func (ui *gui) start() {
	if ui.working.Load() {
		return
	}
	if ui.scanning.Load() > 0 {
		ui.log(uiWaitScan)
		return
	}
	if len(ui.files) == 0 {
		ui.log(uiNoFiles)
		return
	}
	// Read options from controls.
	*flagOverwrite = send(ui.controls[idOverwrite], 0x00F0 /*BM_GETCHECK*/, 0, 0) == 1
	*flagBFOSD = send(ui.controls[idBFOSD], 0x00F0 /*BM_GETCHECK*/, 0, 0) == 1
	sel := int(send(ui.controls[idCodec], 0x0147 /*CB_GETCURSEL*/, 0, 0))
	codecs := []string{"libx265", "libx264", "hevc_nvenc"}
	if sel >= 0 && sel < len(codecs) {
		*flagCodec = codecs[sel]
	}
	files := append([]string(nil), ui.files...)
	ui.cancel.Store(false)
	ui.working.Store(true)
	ui.setWorking(true)
	send(ui.controls[idProgress], 0x0402 /*PBM_SETPOS*/, 0, 0)
	go ui.batch(files)
}

func (ui *gui) batch(files []string) {
	defer func() {
		ui.working.Store(false)
		pPostMessageW.Call(ui.hwnd, wmAppDone, 0, 0)
	}()
	ui.total.Store(int32(len(files)))
	ffmpeg, ffprobe, err := findFFmpeg()
	if err != nil {
		ui.log(fmt.Sprintf(msgFFmpegFail, err))
		return
	}
	r, err := newRenderer()
	if err != nil {
		ui.log(err.Error())
		return
	}
	done, skipped, failed := 0, 0, 0
	for i, file := range files {
		if ui.cancel.Load() {
			ui.log(uiCancelled)
			break
		}
		ui.curIdx.Store(int32(i + 1))
		out := strings.TrimSuffix(file, filepath.Ext(file)) + "_hud.mp4"
		if _, err := os.Stat(out); err == nil && !*flagOverwrite {
			ui.log(fmt.Sprintf(msgSkipExists, i+1, len(files), filepath.Base(file)))
			skipped++
			continue
		}
		if err := compose(ffmpeg, ffprobe, r, file, out, i+1, len(files)); err != nil {
			if ui.cancel.Load() {
				ui.log(uiCancelled)
				break
			}
			ui.log(fmt.Sprintf(msgFailOne, err))
			failed++
			continue
		}
		ui.log(fmt.Sprintf(msgDoneOne, out))
		done++
	}
	ui.log(fmt.Sprintf(msgSummary, done, skipped, failed))
}

func (ui *gui) pickFiles() {
	buf := make([]uint16, 65536)
	filter := append(syscall.StringToUTF16(uiOpenFilter), syscall.StringToUTF16("*.mp4")...)
	filter = append(filter, 0)
	ofn := openFileName{
		lStructSize:  uint32(unsafe.Sizeof(openFileName{})),
		hwndOwner:    ui.hwnd,
		lpstrFilter:  &filter[0],
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     uint32(len(buf)),
		flags:        0x00000200 | 0x00080000 | 0x00001000 | 0x00000004 | 0x00000008,
	}
	r, _, _ := pGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return
	}
	var parts []string
	start := 0
	for i, c := range buf {
		if c != 0 {
			continue
		}
		if i == start {
			break
		}
		parts = append(parts, syscall.UTF16ToString(buf[start:i]))
		start = i + 1
	}
	if len(parts) == 1 {
		ui.addPaths(parts)
		return
	}
	var paths []string
	for _, name := range parts[1:] {
		paths = append(paths, filepath.Join(parts[0], name))
	}
	ui.addPaths(paths)
}

func (ui *gui) pickFolder() {
	pCoInitialize.Call(0)
	display := make([]uint16, 260)
	bi := browseInfo{
		hwndOwner:      ui.hwnd,
		pszDisplayName: &display[0],
		lpszTitle:      u16(uiPickFolder),
		ulFlags:        0x00000001 | 0x00000040,
	}
	pidl, _, _ := pSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return
	}
	defer pCoTaskMemFree.Call(pidl)
	path := make([]uint16, 1024)
	r, _, _ := pSHGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&path[0])))
	if r != 0 {
		ui.addPaths([]string{syscall.UTF16ToString(path)})
	}
}

func (ui *gui) removeSelected() {
	list := ui.controls[idList]
	count := int(send(list, 0x0190 /*LB_GETSELCOUNT*/, 0, 0))
	if count <= 0 {
		return
	}
	idx := make([]int32, count)
	send(list, 0x0191 /*LB_GETSELITEMS*/, uintptr(count), uintptr(unsafe.Pointer(&idx[0])))
	remove := map[int]bool{}
	for _, i := range idx {
		remove[int(i)] = true
	}
	var kept []string
	for i, f := range ui.files {
		if !remove[i] {
			kept = append(kept, f)
		}
	}
	ui.files = kept
	send(list, 0x0184 /*LB_RESETCONTENT*/, 0, 0)
	for _, f := range ui.files {
		send(list, 0x0180, 0, uintptr(unsafe.Pointer(u16(f))))
	}
}

func (ui *gui) layout() {
	var rc rect
	pGetClientRect.Call(ui.hwnd, uintptr(unsafe.Pointer(&rc)))
	w, h := int(rc.right), int(rc.bottom)
	move := func(id, x, y, cw, ch int) {
		pMoveWindow.Call(ui.controls[id], uintptr(x), uintptr(y), uintptr(cw), uintptr(ch), 1)
	}
	move(idHint, 12, 10, w-24, 36)
	move(idList, 12, 50, w-24, h-330)
	y := h - 272
	move(idAddFiles, 12, y, 130, 30)
	move(idAddFolder, 150, y, 140, 30)
	move(idRemove, 298, y, 130, 30)
	move(idClear, 436, y, 90, 30)
	move(idCodecLbl, w-270, y+6, 60, 20)
	move(idCodec, w-208, y, 196, 30)
	y += 38
	move(idOverwrite, 12, y+4, 260, 22)
	move(idBFOSD, 280, y+4, 340, 22)
	move(idStart, w-292, y, 140, 32)
	move(idCancel, w-144, y, 132, 32)
	y += 40
	move(idProgress, 12, y, w-24, 20)
	y += 26
	move(idStatus, 12, y, w-24, 20)
	y += 24
	move(idLog, 12, y, w-24, h-y-12)
}

func wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	ui := g
	switch msg {
	case wmSize:
		if ui != nil && ui.hwnd == hwnd {
			ui.layout()
		}
		return 0
	case wmDropFiles:
		count, _, _ := pDragQueryFileW.Call(wParam, 0xFFFFFFFF, 0, 0)
		var paths []string
		for i := uintptr(0); i < count; i++ {
			buf := make([]uint16, 1024)
			pDragQueryFileW.Call(wParam, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			paths = append(paths, syscall.UTF16ToString(buf))
		}
		pDragFinish.Call(wParam)
		if !ui.working.Load() {
			ui.addPaths(paths)
		}
		return 0
	case wmCommand:
		switch int(wParam & 0xFFFF) {
		case idAddFiles:
			ui.pickFiles()
		case idAddFolder:
			ui.pickFolder()
		case idRemove:
			ui.removeSelected()
		case idClear:
			ui.files = nil
			send(ui.controls[idList], 0x0184, 0, 0)
		case idStart:
			ui.start()
		case idCancel:
			ui.cancel.Store(true)
			cancelCurrent()
		}
		return 0
	case wmAppLog:
		for {
			select {
			case s := <-ui.logCh:
				edit := ui.controls[idLog]
				send(edit, 0x00B1 /*EM_SETSEL*/, ^uintptr(0), ^uintptr(0))
				send(edit, 0x00C2 /*EM_REPLACESEL*/, 0, uintptr(unsafe.Pointer(u16(s+"\r\n"))))
				setText(ui.controls[idStatus], s)
			default:
				return 0
			}
		}
	case wmAppAdd:
		ui.applyPending()
		return 0
	case wmAppProg:
		send(ui.controls[idProgress], 0x0402, wParam, 0)
		setText(ui.controls[idStatus], fmt.Sprintf(uiWorking, ui.curIdx.Load(), ui.total.Load(), int(lParam)))
		return 0
	case wmAppDone:
		ui.setWorking(false)
		send(ui.controls[idProgress], 0x0402, 0, 0)
		return 0
	case wmClose:
		if ui.working.Load() {
			ui.cancel.Store(true)
			cancelCurrent()
			ui.log(uiCancelled)
			return 0
		}
		r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func runUI(args []string) int {
	// Win32 windows belong to the OS thread that created them; the
	// message loop must run on that same thread. Without locking, the
	// Go scheduler may migrate this goroutine and GetMessageW blocks
	// on the wrong thread queue forever (window shows Not Responding).
	runtime.LockOSThread()
	pSetProcessDPIAware.Call()
	icc := struct {
		size uint32
		icc  uint32
	}{8, 0x20}
	pInitCommonControls.Call(uintptr(unsafe.Pointer(&icc)))
	hInst, _, _ := pGetModuleHandleW.Call(0)
	cursor, _, _ := pLoadCursorW.Call(0, 32512) // IDC_ARROW
	icon, _, _ := pLoadIconW.Call(0, 32512)     // IDI_APPLICATION
	className := u16("Cx10HudComposeWnd")
	wc := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		style:         0x0003, // CS_HREDRAW|CS_VREDRAW
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInst,
		hIcon:         icon,
		hCursor:       cursor,
		hbrBackground: 16, // COLOR_BTNFACE+1
		lpszClassName: className,
		hIconSm:       icon,
	}
	if r, _, _ := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return run(args)
	}
	g = &gui{controls: map[int]uintptr{}, logCh: make(chan string, 1024)}
	ui := g
	hwnd, _, _ := pCreateWindowExW.Call(
		wsExAcceptFile, uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(u16(msgTitle))),
		wsOverlapped|wsCaption|wsSysMenu|wsThickFrame|wsMinimizeBox|wsMaximizeBox,
		0x80000000, 0x80000000, 900, 680, 0, 0, hInst, 0)
	if hwnd == 0 {
		return run(args)
	}
	ui.hwnd = hwnd
	font, _, _ := pGetStockObject.Call(17) // DEFAULT_GUI_FONT
	mk := func(class, text string, style uintptr, id int) {
		h, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(u16(class))),
			uintptr(unsafe.Pointer(u16(text))), wsChild|wsVisible|style,
			0, 0, 10, 10, hwnd, uintptr(id), hInst, 0)
		ui.controls[id] = h
		send(h, wmSetFont, font, 1)
	}
	mk("STATIC", uiHint, 0, idHint)
	mk("LISTBOX", "", wsBorder|wsVScroll|wsHScroll|0x0800|0x0100, idList)
	mk("BUTTON", uiAddFiles, 0, idAddFiles)
	mk("BUTTON", uiAddFolder, 0, idAddFolder)
	mk("BUTTON", uiRemove, 0, idRemove)
	mk("BUTTON", uiClear, 0, idClear)
	mk("STATIC", uiCodec, 0, idCodecLbl)
	mk("COMBOBOX", "", 0x0003|0x0100, idCodec) // CBS_DROPDOWNLIST|CBS_HASSTRINGS
	for _, c := range []string{"libx265 (HEVC)", "libx264 (H.264)", "hevc_nvenc (NVIDIA)"} {
		send(ui.controls[idCodec], 0x0143 /*CB_ADDSTRING*/, 0, uintptr(unsafe.Pointer(u16(c))))
	}
	sel := 0
	switch *flagCodec {
	case "libx264":
		sel = 1
	case "hevc_nvenc":
		sel = 2
	}
	send(ui.controls[idCodec], 0x014E /*CB_SETCURSEL*/, uintptr(sel), 0)
	mk("BUTTON", uiOverwrite, 0x0003, idOverwrite) // BS_AUTOCHECKBOX
	if *flagOverwrite {
		send(ui.controls[idOverwrite], 0x00F1 /*BM_SETCHECK*/, 1, 0)
	}
	mk("BUTTON", uiBFOSD, 0x0003, idBFOSD) // BS_AUTOCHECKBOX, unchecked = goggles default
	if *flagBFOSD {
		send(ui.controls[idBFOSD], 0x00F1 /*BM_SETCHECK*/, 1, 0)
	}
	mk("BUTTON", uiStart, 0x0001, idStart) // BS_DEFPUSHBUTTON
	mk("BUTTON", uiCancel, 0, idCancel)
	enable(ui.controls[idCancel], false)
	mk("msctls_progress32", "", 0, idProgress)
	send(ui.controls[idProgress], 0x0406 /*PBM_SETRANGE32*/, 0, 100)
	mk("STATIC", uiReady, 0, idStatus)
	mk("EDIT", "", wsBorder|wsVScroll|0x0004|0x0800|0x0040, idLog) // ES_MULTILINE|READONLY|AUTOVSCROLL
	pDragAcceptFiles.Call(hwnd, 1)
	ui.layout()
	pShowWindow.Call(hwnd, 5) // SW_SHOW
	pUpdateWindow.Call(hwnd)

	uiLog = ui.log
	uiProgress = func(pct int) {
		total := int(ui.total.Load())
		overall := pct
		if total > 0 {
			overall = int((float64(ui.curIdx.Load()-1) + float64(pct)/100) / float64(total) * 100)
		}
		pPostMessageW.Call(ui.hwnd, wmAppProg, uintptr(overall), uintptr(pct))
	}
	// Preload: dropped-on-exe args, else scan cwd/exe folder like before.
	ui.addPaths(args)

	var m winMsg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return 0
}
