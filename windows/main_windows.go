// Micbogle for Windows: receives a phone's microphone and plays it into
// VB-CABLE, which other programs see as a microphone.
package main

import (
	"embed"
	"net"
	"os"
	"runtime"
	"strconv"
	"syscall"
	"unsafe"
)

//go:embed driver
var driverFiles embed.FS

const (
	driverPack = "driver/VBCABLE_Driver_Pack46.zip"
	cableSite  = "https://www.vb-cable.com"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")

	pGetModuleHandle   = kernel32.NewProc("GetModuleHandleW")
	pIsWow64Process2   = kernel32.NewProc("IsWow64Process2")
	pRegisterClassEx   = user32.NewProc("RegisterClassExW")
	pCreateWindowEx    = user32.NewProc("CreateWindowExW")
	pDefWindowProc     = user32.NewProc("DefWindowProcW")
	pGetMessage        = user32.NewProc("GetMessageW")
	pIsDialogMessage   = user32.NewProc("IsDialogMessageW")
	pTranslateMessage  = user32.NewProc("TranslateMessage")
	pDispatchMessage   = user32.NewProc("DispatchMessageW")
	pPostMessage       = user32.NewProc("PostMessageW")
	pPostQuitMessage   = user32.NewProc("PostQuitMessage")
	pSendMessage       = user32.NewProc("SendMessageW")
	pSetWindowText     = user32.NewProc("SetWindowTextW")
	pShowWindow        = user32.NewProc("ShowWindow")
	pMoveWindow        = user32.NewProc("MoveWindow")
	pAdjustWindowRect  = user32.NewProc("AdjustWindowRect")
	pSetTimer          = user32.NewProc("SetTimer")
	pMessageBox        = user32.NewProc("MessageBoxW")
	pLoadIcon          = user32.NewProc("LoadIconW")
	pLoadCursor        = user32.NewProc("LoadCursorW")
	pGetDC             = user32.NewProc("GetDC")
	pReleaseDC         = user32.NewProc("ReleaseDC")
	pGetDeviceCaps     = gdi32.NewProc("GetDeviceCaps")
	pCreateFont        = gdi32.NewProc("CreateFontW")
	pGetStockObject    = gdi32.NewProc("GetStockObject")
	pShellExecute      = shell32.NewProc("ShellExecuteW")
	pInitCommonControl = comctl32.NewProc("InitCommonControlsEx")
)

const (
	wmDestroy        = 0x0002
	wmSetFont        = 0x0030
	wmNotify         = 0x004E
	wmCommand        = 0x0111
	wmTimer          = 0x0113
	wmCtlColorStatic = 0x0138
	wmRefresh        = 0x8001 // WM_APP + 1: the phone came or went

	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsTabStop      = 0x00010000
	wsOverlapped   = 0x00CA0000 // caption, close and minimise, but no resizing
	ssCenter       = 0x00000001
	ssNoPrefix     = 0x00000080
	cwUseDefault   = 0x80000000
	nmClick        = -2
	nmReturn       = -4
	lmGetIdealSize = 0x0400 + 0x301
	whiteBrush     = 0

	windowWidth, windowHeight = 400, 212
)

type wndClassEx struct {
	size, style            uint32
	wndProc                uintptr
	clsExtra, wndExtra     int32
	instance, icon, cursor uintptr
	background             uintptr
	menuName, className    *uint16
	iconSm                 uintptr
}

type message struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
}

type notifyHeader struct {
	from uintptr
	id   uintptr
	code int32
}

type rect struct{ left, top, right, bottom int32 }

type app struct {
	server                       *server
	window                       uintptr
	status, detail, button, link uintptr
	dpi                          int32
	installing                   bool // the VB-CABLE setup has been started
	shown                        [2]string
}

var ui app

func main() {
	runtime.LockOSThread()

	listener, err := net.Listen("tcp4", ":"+strconv.Itoa(port))
	if err != nil {
		fail("Micbogle can't start. Is it already open?\n\n" + err.Error())
	}
	ui.server = &server{
		openOutput: openPlayer,
		onChange:   func() { pPostMessage.Call(ui.window, wmRefresh, 0, 0) },
	}
	createWindow()
	ui.refresh()
	pShowWindow.Call(ui.window, 1)

	go ui.server.serve(listener)
	// Without this the address can still be typed in on the phone.
	if conn, err := net.ListenPacket("udp4", ":"+strconv.Itoa(port)); err == nil {
		name, _ := os.Hostname()
		go answerDiscovery(conn, name)
	}

	var m message
	for {
		if r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		if r, _, _ := pIsDialogMessage.Call(ui.window, uintptr(unsafe.Pointer(&m))); r != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func text(s string) uintptr { return uintptr(unsafe.Pointer(utf16(s))) }

func fail(why string) {
	pMessageBox.Call(ui.window, text(why), text("Micbogle"), 0x10)
	os.Exit(1)
}

func (a *app) scale(v int32) int32 { return v * a.dpi / 96 }

func createWindow() {
	icc := [2]uint32{8, 0x8000} // ICC_LINK_CLASS
	pInitCommonControl.Call(uintptr(unsafe.Pointer(&icc)))

	dc, _, _ := pGetDC.Call(0)
	dpi, _, _ := pGetDeviceCaps.Call(dc, 88) // LOGPIXELSX
	pReleaseDC.Call(0, dc)
	ui.dpi = int32(dpi)

	instance, _, _ := pGetModuleHandle.Call(0)
	icon, _, _ := pLoadIcon.Call(instance, 1)
	cursor, _, _ := pLoadCursor.Call(0, 32512)
	white, _, _ := pGetStockObject.Call(whiteBrush)
	class := wndClassEx{
		wndProc: syscall.NewCallback(windowProc), instance: instance,
		icon: icon, cursor: cursor, background: white, className: utf16("Micbogle"),
	}
	class.size = uint32(unsafe.Sizeof(class))
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&class)))

	r := rect{0, 0, ui.scale(windowWidth), ui.scale(windowHeight)}
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&r)), wsOverlapped, 0)
	ui.window, _, _ = pCreateWindowEx.Call(0, text("Micbogle"), text("Micbogle"), wsOverlapped,
		cwUseDefault, cwUseDefault, uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0, 0, instance, 0)
	if ui.window == 0 {
		fail("Micbogle can't open its window.")
	}

	large, normal := font(20, 600), font(15, 400)
	ui.status = control("STATIC", "", ssCenter|ssNoPrefix|wsVisible, 16, 24, windowWidth-32, 32, large)
	ui.detail = control("STATIC", "", ssCenter|ssNoPrefix|wsVisible, 16, 64, windowWidth-32, 44, normal)
	ui.button = control("BUTTON", "Install microphone device", wsTabStop, 90, 116, 220, 36, normal)
	// VB-Audio lets us include VB-CABLE if we say whose it is and that it is donationware.
	ui.link = control("SysLink", `Uses <a href="`+cableSite+`">VB-CABLE</a> by VB-Audio, which is donationware`,
		wsTabStop|wsVisible, 16, 176, windowWidth-32, 22, font(13, 400))
	ui.centerLink()

	pSetTimer.Call(ui.window, 1, 2000, 0)
}

func font(size int32, weight uintptr) uintptr {
	f, _, _ := pCreateFont.Call(uintptr(-ui.scale(size)), 0, 0, 0, weight,
		0, 0, 0, 1, 0, 0, 5, 0, text("Segoe UI"))
	return f
}

func control(class, label string, style uintptr, x, y, w, h int32, font uintptr) uintptr {
	c, _, _ := pCreateWindowEx.Call(0, text(class), text(label), style|wsChild,
		uintptr(ui.scale(x)), uintptr(ui.scale(y)), uintptr(ui.scale(w)), uintptr(ui.scale(h)),
		ui.window, 0, 0, 0)
	pSendMessage.Call(c, wmSetFont, font, 1)
	return c
}

func (a *app) centerLink() {
	var size struct{ w, h int32 }
	full := a.scale(windowWidth)
	pSendMessage.Call(a.link, lmGetIdealSize, uintptr(full), uintptr(unsafe.Pointer(&size)))
	if size.w > 0 && size.w < full {
		pMoveWindow.Call(a.link, uintptr((full-size.w)/2), uintptr(a.scale(176)), uintptr(size.w), uintptr(size.h), 1)
	}
}

func windowProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	case wmTimer, wmRefresh:
		ui.refresh()
		return 0
	case wmCommand:
		if lParam == ui.button && wParam>>16 == 0 {
			ui.installDevice()
		}
		return 0
	case wmNotify:
		n := *(**notifyHeader)(unsafe.Pointer(&lParam))
		if n.from == ui.link && (n.code == nmClick || n.code == nmReturn) {
			open(cableSite, "open")
		}
		return 0
	case wmCtlColorStatic:
		white, _, _ := pGetStockObject.Call(whiteBrush)
		return white
	}
	r, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func (a *app) refresh() {
	_, installed := findCable()
	phone := a.server.phone()

	var status, detail string
	switch {
	case !installed && a.installing:
		status = "Finish the VB-CABLE setup"
		detail = "Then restart Windows and open Micbogle again."
	case !installed:
		status = "One thing to install"
		detail = "Windows needs a virtual microphone device first."
	case phone != "":
		status = "Connected to " + phone
		detail = "In your apps, choose “CABLE Output” as the microphone."
	default:
		status = "Waiting for your phone"
		detail = "Open Micbogle on your phone and tap Connect.\nPC address: " + localAddress()
	}
	if now := [2]string{status, detail}; now != a.shown {
		a.shown = now
		pSetWindowText.Call(a.status, text(status))
		pSetWindowText.Call(a.detail, text(detail))
	}
	show := uintptr(5)
	if installed {
		show = 0
	}
	pShowWindow.Call(a.button, show)
}

// localAddress is this PC's address on the network it reaches the internet
// through. Nothing is sent: connecting a UDP socket only picks a route.
func localAddress() string {
	conn, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return "not connected to a network"
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}

// installDevice starts VB-Audio's own setup program, which asks for
// administrator rights and shows its own window.
func (a *app) installDevice() {
	pack, err := driverFiles.ReadFile(driverPack)
	if err != nil {
		open(cableSite, "open") // built without the driver
		return
	}
	dir, err := os.MkdirTemp("", "micbogle-vbcable-")
	if err == nil {
		var setup string
		if setup, err = unpackDriver(pack, dir, isARM64()); err == nil {
			if open(setup, "runas") {
				a.installing = true
				a.refresh()
			}
			return // or the user said no to the administrator prompt
		}
	}
	pMessageBox.Call(a.window, text("The VB-CABLE setup could not be started:\n"+err.Error()+
		"\n\nYou can also install it from "+cableSite), text("Micbogle"), 0x30)
}

func isARM64() bool {
	if pIsWow64Process2.Find() != nil {
		return false
	}
	var process, native uint16
	pIsWow64Process2.Call(^uintptr(0), uintptr(unsafe.Pointer(&process)), uintptr(unsafe.Pointer(&native)))
	return native == 0xAA64
}

func open(target, verb string) bool {
	r, _, _ := pShellExecute.Call(ui.window, text(verb), text(target), 0, 0, 1)
	return r > 32
}
