package main

// Win32-Grundlagen für die Windows-Version: DLL-Funktionen, Konstanten und
// Strukturen. Bewusst nur über das Paket syscall der Standardbibliothek – kein
// cgo, keine fremden Module. Dadurch lässt sich die .exe auch unter Linux bauen
// (GOOS=windows).
//
// Regel für Aufrufe: Zeiger immer direkt in der Argumentliste von Call() in
// uintptr umwandeln (uintptr(unsafe.Pointer(&x))), sonst kann der GC sie verschieben.

import (
	"strings"
	"syscall"
	"unsafe"
)

var (
	modUser32   = syscall.NewLazyDLL("user32.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")
	modShell32  = syscall.NewLazyDLL("shell32.dll")
	modGdi32    = syscall.NewLazyDLL("gdi32.dll")
	modAdvapi32 = syscall.NewLazyDLL("advapi32.dll")
	// comctl32 bewusst ohne Pfad: Nur so lädt Windows laut Manifest Version 6
	// (moderne Optik der Bedienelemente) statt der alten Version 5.
	modComctl32 = syscall.NewLazyDLL("comctl32.dll")
	modOle32    = syscall.NewLazyDLL("ole32.dll")

	procAdjustWindowRectExForDpi      = modUser32.NewProc("AdjustWindowRectExForDpi")
	procAllowSetForegroundWindow      = modUser32.NewProc("AllowSetForegroundWindow")
	procAppendMenuW                   = modUser32.NewProc("AppendMenuW")
	procBeginPaint                    = modUser32.NewProc("BeginPaint")
	procChangeWindowMessageFilterEx   = modUser32.NewProc("ChangeWindowMessageFilterEx")
	procInvalidateRect                = modUser32.NewProc("InvalidateRect")
	procCloseClipboard                = modUser32.NewProc("CloseClipboard")
	procCreateIconFromResourceEx      = modUser32.NewProc("CreateIconFromResourceEx")
	procCreatePopupMenu               = modUser32.NewProc("CreatePopupMenu")
	procCreateWindowExW               = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW                = modUser32.NewProc("DefWindowProcW")
	procDestroyIcon                   = modUser32.NewProc("DestroyIcon")
	procDestroyMenu                   = modUser32.NewProc("DestroyMenu")
	procDispatchMessageW              = modUser32.NewProc("DispatchMessageW")
	procDrawIconEx                    = modUser32.NewProc("DrawIconEx")
	procDrawTextW                     = modUser32.NewProc("DrawTextW")
	procEmptyClipboard                = modUser32.NewProc("EmptyClipboard")
	procEndPaint                      = modUser32.NewProc("EndPaint")
	procGetClipboardData              = modUser32.NewProc("GetClipboardData")
	procGetCursorPos                  = modUser32.NewProc("GetCursorPos")
	procGetDC                         = modUser32.NewProc("GetDC")
	procGetDpiForSystem               = modUser32.NewProc("GetDpiForSystem")
	procGetDpiForWindow               = modUser32.NewProc("GetDpiForWindow")
	procGetForegroundWindow           = modUser32.NewProc("GetForegroundWindow")
	procGetMessageW                   = modUser32.NewProc("GetMessageW")
	procGetMonitorInfoW               = modUser32.NewProc("GetMonitorInfoW")
	procGetSysColor                   = modUser32.NewProc("GetSysColor")
	procGetSysColorBrush              = modUser32.NewProc("GetSysColorBrush")
	procGetSystemMetrics              = modUser32.NewProc("GetSystemMetrics")
	procGetSystemMetricsForDpi        = modUser32.NewProc("GetSystemMetricsForDpi")
	procGetWindowRect                 = modUser32.NewProc("GetWindowRect")
	procGetWindowThreadProcessId      = modUser32.NewProc("GetWindowThreadProcessId")
	procIsDialogMessageW              = modUser32.NewProc("IsDialogMessageW")
	procIsWindowVisible               = modUser32.NewProc("IsWindowVisible")
	procLoadCursorW                   = modUser32.NewProc("LoadCursorW")
	procMessageBoxW                   = modUser32.NewProc("MessageBoxW")
	procMonitorFromPoint              = modUser32.NewProc("MonitorFromPoint")
	procMonitorFromWindow             = modUser32.NewProc("MonitorFromWindow")
	procOpenClipboard                 = modUser32.NewProc("OpenClipboard")
	procPostMessageW                  = modUser32.NewProc("PostMessageW")
	procPostQuitMessage               = modUser32.NewProc("PostQuitMessage")
	procRegisterClassExW              = modUser32.NewProc("RegisterClassExW")
	procRegisterHotKey                = modUser32.NewProc("RegisterHotKey")
	procRegisterWindowMessageW        = modUser32.NewProc("RegisterWindowMessageW")
	procReleaseDC                     = modUser32.NewProc("ReleaseDC")
	procSendInput                     = modUser32.NewProc("SendInput")
	procSendMessageW                  = modUser32.NewProc("SendMessageW")
	procSetFocus                      = modUser32.NewProc("SetFocus")
	procSetForegroundWindow           = modUser32.NewProc("SetForegroundWindow")
	procSetProcessDpiAwarenessContext = modUser32.NewProc("SetProcessDpiAwarenessContext")
	procSetWindowPos                  = modUser32.NewProc("SetWindowPos")
	procSetWindowTextW                = modUser32.NewProc("SetWindowTextW")
	procShowWindow                    = modUser32.NewProc("ShowWindow")
	procTrackPopupMenu                = modUser32.NewProc("TrackPopupMenu")
	procTranslateMessage              = modUser32.NewProc("TranslateMessage")
	procUnregisterHotKey              = modUser32.NewProc("UnregisterHotKey")

	procAttachConsole            = modKernel32.NewProc("AttachConsole")
	procGetCurrentThreadId       = modKernel32.NewProc("GetCurrentThreadId")
	procGetModuleHandleW         = modKernel32.NewProc("GetModuleHandleW")
	procGlobalLock               = modKernel32.NewProc("GlobalLock")
	procGlobalSize               = modKernel32.NewProc("GlobalSize")
	procGlobalUnlock             = modKernel32.NewProc("GlobalUnlock")
	procSetDefaultDllDirectories = modKernel32.NewProc("SetDefaultDllDirectories")
	procSetStdHandle             = modKernel32.NewProc("SetStdHandle")

	procShellExecuteW    = modShell32.NewProc("ShellExecuteW")
	procShellNotifyIconW = modShell32.NewProc("Shell_NotifyIconW")

	procCreateFontW      = modGdi32.NewProc("CreateFontW")
	procCreateSolidBrush = modGdi32.NewProc("CreateSolidBrush")
	procDeleteObject     = modGdi32.NewProc("DeleteObject")
	procSelectObject     = modGdi32.NewProc("SelectObject")
	procSetBkColor       = modGdi32.NewProc("SetBkColor")
	procSetBkMode        = modGdi32.NewProc("SetBkMode")
	procSetTextColor     = modGdi32.NewProc("SetTextColor")

	procRegCreateKeyExW = modAdvapi32.NewProc("RegCreateKeyExW")
	procRegDeleteValueW = modAdvapi32.NewProc("RegDeleteValueW")
	procRegSetValueExW  = modAdvapi32.NewProc("RegSetValueExW")

	procInitCommonControlsEx = modComctl32.NewProc("InitCommonControlsEx")

	procCoInitializeEx = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize = modOle32.NewProc("CoUninitialize")
)

// Nachrichten und Konstanten (Namen wie im Windows SDK, ohne Präfix-Unterstriche).
const (
	wmDestroy         = 0x0002
	wmSize            = 0x0005
	wmSetFocus        = 0x0007
	wmPaint           = 0x000F
	wmClose           = 0x0010
	wmQueryEndSession = 0x0011
	wmEndSession      = 0x0016
	wmSetFont         = 0x0030
	wmSetIcon         = 0x0080
	wmNotify          = 0x004E
	wmSettingChange   = 0x001A
	wmContextMenu     = 0x007B
	wmCommand         = 0x0111
	wmHScroll         = 0x0114
	wmCtlColorStatic  = 0x0138
	wmCtlColorBtn     = 0x0135
	wmLButtonUp       = 0x0202
	wmHotkey          = 0x0312
	wmDpiChanged      = 0x02E0
	wmApp             = 0x8000
	wmNull            = 0x0000

	dmGetDefID   = 0x0400
	dcHasDefID   = 0x534B
	idOK         = 1
	idCancel     = 2
	bnClicked    = 0
	cbnSelChange = 1

	wsOverlapped  = 0x00000000
	wsPopup       = 0x80000000
	wsChild       = 0x40000000
	wsVisible     = 0x10000000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsMinimizeBox = 0x00020000
	wsTabStop     = 0x00010000
	wsGroup       = 0x00020000
	wsVScroll     = 0x00200000

	wsExControlParent = 0x00010000
	wsExDlgModalFrame = 0x00000001
	wsExToolWindow    = 0x00000080

	bsPushButton    = 0x0
	bsDefPushButton = 0x1
	bsAutoCheckbox  = 0x3

	ssLeft        = 0x0
	ssCenter      = 0x1
	ssRight       = 0x2
	ssIcon        = 0x3
	ssEtchedHorz  = 0x10
	ssNoPrefix    = 0x80
	ssCenterImage = 0x200

	cbsDropDownList = 0x3

	esMultiline   = 0x0004
	esAutoVScroll = 0x0040
	esReadOnly    = 0x0800
	wsBorder      = 0x00800000

	bmGetCheck = 0x00F0
	bmSetCheck = 0x00F1

	cbAddString = 0x0143
	cbGetCurSel = 0x0147
	cbSetCurSel = 0x014E

	stmSetIcon = 0x0170

	tbmGetPos      = 0x0400
	tbmSetPos      = 0x0405
	tbmSetRangeMin = 0x0407
	tbmSetRangeMax = 0x0408
	tbmSetPageSize = 0x0415
	tbmSetLineSize = 0x0417
	tbsNoTicks     = 0x0010

	swHide           = 0
	swShowNormal     = 1
	swShow           = 5
	swpNoSize        = 0x0001
	swpNoMove        = 0x0002
	swpNoZOrder      = 0x0004
	swpNoActivate    = 0x0010
	smCxSmIcon       = 49
	smCxIcon         = 11
	smRemoteSession  = 0x1000
	colorWindow      = 5
	colorWindowText  = 8
	colorGrayText    = 17
	colorBtnFace     = 15
	transparentBk    = 1
	idcArrow         = 32512
	cwUseDefault     = 0x80000000
	monitorPrimary   = 1 // MONITOR_DEFAULTTOPRIMARY
	monitorNearest   = 2 // MONITOR_DEFAULTTONEAREST
	dtCalcRect       = 0x400
	dtWordBreak      = 0x10
	dtSingleLine     = 0x20
	dtNoPrefix       = 0x800
	diNormal         = 0x3
	fwNormal         = 400
	fwSemiBold       = 600
	defaultCharset   = 1
	clearTypeQuality = 5

	mfString    = 0x0
	mfGrayed    = 0x1
	mfDisabled  = 0x2
	mfSeparator = 0x800
	mfDefault   = 0x1000 // MFS_DEFAULT: fett

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100
	tpmNoNotify    = 0x0080
	tpmBottomAlign = 0x0020

	mbOK          = 0x0
	mbIconError   = 0x10
	mbIconInfo    = 0x40
	mbSetFg       = 0x10000
	mbTopmost     = 0x40000
	mbTaskModal   = 0x2000
	mbSystemModal = 0x1000

	cfUnicodeText = 13

	modAlt      = 0x1
	modControl  = 0x2
	modShift    = 0x4
	modWin      = 0x8
	modNoRepeat = 0x4000

	errorAccessDenied            = 5
	errorHotkeyAlreadyRegistered = 1409

	nmClick  = ^uint32(1) // NM_CLICK  = -2
	nmReturn = ^uint32(3) // NM_RETURN = -4
)

type point struct{ X, Y int32 }

type rect struct{ Left, Top, Right, Bottom int32 }

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type paintStruct struct {
	Hdc        uintptr
	Erase      int32
	Paint      rect
	Restore    int32
	IncUpdate  int32
	RGBReserve [32]byte
}

type monitorInfo struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

type nmhdr struct {
	HwndFrom uintptr
	IDFrom   uintptr
	Code     uint32
}

type initCommonControlsEx struct {
	Size uint32
	ICC  uint32
}

// w16 macht aus einem Go-String einen UTF-16-Zeiger für Win32 (NUL-Zeichen
// würden den String abschneiden und fliegen deshalb raus).
func w16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}

// fromW16 liest einen NUL-terminierten UTF-16-String mit höchstens max Zeichen.
func fromW16(p *uint16, max int) string {
	if p == nil {
		return ""
	}
	s := unsafe.Slice(p, max)
	for i, c := range s {
		if c == 0 {
			return syscall.UTF16ToString(s[:i])
		}
	}
	return syscall.UTF16ToString(s)
}

// copyW16 schreibt s in ein festes UTF-16-Feld (gekürzt, immer NUL-terminiert).
func copyW16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(strings.ReplaceAll(s, "\x00", ""))
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	n := copy(dst, u)
	for i := n; i < len(dst); i++ {
		dst[i] = 0
	}
}

func loword(x uintptr) uint16 { return uint16(x & 0xFFFF) }
func hiword(x uintptr) uint16 { return uint16((x >> 16) & 0xFFFF) }

func rgb(r, g, b byte) uintptr { return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16 }

// scale rechnet Abstände von 96 dpi auf die tatsächliche Auflösung um.
func scale(v int, dpi uint32) int32 { return int32((v*int(dpi) + 48) / 96) }

func sendMsg(hwnd uintptr, m uint32, wp, lp uintptr) uintptr {
	r, _, _ := procSendMessageW.Call(hwnd, uintptr(m), wp, lp)
	return r
}

func init() {
	// DLLs nur aus System32 nachladen (Schutz vor untergeschobenen DLLs im
	// Programmordner oder Arbeitsverzeichnis). LOAD_LIBRARY_SEARCH_SYSTEM32 = 0x800
	procSetDefaultDllDirectories.Call(0x800)
}
