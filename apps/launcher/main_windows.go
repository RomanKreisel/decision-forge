// DecisionForge Desktop Launcher: a Windows-only GUI-subsystem companion
// binary that lives in the tray, owns project selection (recent projects,
// folder picker, project init), and starts hidden `dfcli.exe web` sessions so
// double-click and Start-menu launches show no console window. It is
// packaging-only: all server logic stays in dfcli.exe, which it spawns as a
// hidden child process.
//
// This file builds only on Windows; main_other.go provides the empty main for
// Linux/macOS so the whole repo keeps building and linting everywhere.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"github.com/romankreisel/decision-forge/pkg/webprotocol"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"gopkg.in/yaml.v3"
)

// ----------------------------------------------------------------------------
// Win32 plumbing via x/sys syscalls (no cgo, no UI framework).
// ----------------------------------------------------------------------------

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procMessageBoxW            = user32.NewProc("MessageBoxW")
	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procFindWindowW            = user32.NewProc("FindWindowW")
	procIsWindow               = user32.NewProc("IsWindow")
	procSendMessageTimeoutW    = user32.NewProc("SendMessageTimeoutW")
	procLoadImageW             = user32.NewProc("LoadImageW")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32.NewProc("AppendMenuW")
	procDestroyMenu            = user32.NewProc("DestroyMenu")
	procTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	procGetSystemMetrics       = user32.NewProc("GetSystemMetrics")

	procShellNotifyIconW     = shell32.NewProc("Shell_NotifyIconW")
	procSHBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
	procShellExecuteW        = shell32.NewProc("ShellExecuteW")

	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmAppTray        = 0x8000 + 1 // tray icon callback
	wmAppChildEnd    = 0x8000 + 3 // posted by the child-wait goroutine
	wmAppOpenSession = 0x8000 + 4 // posted by the stdout scanner when a pending open can be fulfilled

	wmLButtonUp = 0x0202
	wmRButtonUp = 0x0205
	wmNull      = 0x0000
	wmDestroy   = 0x0002

	nimAdd     = 0x0000
	nimModify  = 0x0001
	nimDelete  = 0x0002
	nifMessage = 0x0001
	nifIcon    = 0x0002
	nifTip     = 0x0004
	nifInfo    = 0x0010

	// Notification callback codes delivered through wmAppTray.
	ninBalloonUserClick = 0x0405

	// dwInfoFlags for the startup balloon. RESPECT_QUIET_TIME keeps it out of
	// Focus Assist / quiet hours instead of overriding the user's setting.
	niifInfo             = 0x00000001
	niifRespectQuietTime = 0x00000080

	imageIcon = 1

	tpmReturnCmd   = 0x0100
	tpmRightButton = 0x0002
	tpmNoNotify    = 0x0080

	mfString    = 0x00000000
	mfChecked   = 0x00000008
	mfSeparator = 0x00000800

	mbYesNo       = 0x00000004
	mbIconError   = 0x00000010
	mbIconWarning = 0x00000030
	mbIconInfo    = 0x00000040
	mbDefButton2  = 0x00000100

	idYes = 6

	// SendMessageTimeoutW flags. ABORTIFHUNG keeps a liveness probe from
	// blocking behind a thread Windows already considers hung; BLOCK stops the
	// calling thread from servicing its own messages while it waits.
	smtBlock       = 0x0001
	smtAbortIfHung = 0x0002

	coinitApartmentThreaded = 0x2

	bifReturnOnlyFSDirs = 0x0001
	bifNewDialogStyle   = 0x0040

	// Menu command IDs. One slot per running session follows idFirstSession and
	// one per recent project follows idFirstRecent; the fixed commands sit
	// above both ranges.
	idFirstRecent      = 1000
	idFirstSession     = 2000
	idCloseAllSessions = 9000
	idOpenProject      = 9001
	idInitProject      = 9002
	idQuit             = 9003
	idToggleEdgeApp    = 9004

	swShownormal = 1
)

// System metric indices for the tray-sized small icon.
const (
	smCxSmallIcon = 49
	smCySmallIcon = 50
)

const (
	windowClassName = "DecisionForgeLauncherWindow"
	mutexName       = `Local\DecisionForge.Launcher`
	showMenuMsgName = "DecisionForge.Launcher.ShowMenu"
	maxRecents      = 10

	uiModeBrowser = "browser"
	uiModeEdgeApp = "edge-app"

	// The startup balloon is the first-instance launch's visible cue. Windows
	// hides new tray icons in the overflow area by default and offers no API
	// to pin them, so the launcher says it is running and that a click opens
	// the project menu.
	startupNotificationTitle = "DecisionForge is running"
	startupNotificationText  = "DecisionForge is running in the system tray. Click here to open a project. If the icon is hidden, look in the ^ overflow area."
)

// Timing for the wedged-UI recovery paths.
const (
	// uiProbeTimeout bounds how long a liveness probe waits for the message
	// loop to dispatch it. Generous: a probe can queue behind a menu or a
	// modal dialog that is legitimately open.
	uiProbeTimeout = 3 * time.Second

	// uiProbeInterval is how often the watchdog re-checks the message loop.
	uiProbeInterval = 5 * time.Second

	// uiStallWarnAfter is how long a stall must last before the watchdog tells
	// the user how to recover. Short stalls are normal (a folder picker, a
	// slow shell call) and must not produce a dialog.
	uiStallWarnAfter = 60 * time.Second

	// initTimeout bounds `dfcli init` so a stuck child can never freeze the
	// tray for longer than the watchdog tolerates.
	initTimeout = 45 * time.Second

	// launcherLogMaxBytes caps launcher.log; it is truncated at startup when a
	// previous stall dump grew it beyond this size.
	launcherLogMaxBytes = 1 << 20
)

type wndClassExW struct {
	Size      uint32
	Style     uint32
	WndProc   uintptr
	ClsExtra  int32
	WndExtra  int32
	Instance  windows.Handle
	Icon      windows.Handle
	Cursor    windows.Handle
	Brush     windows.Handle
	MenuName  *uint16
	ClassName *uint16
	IconSmall windows.Handle
}

type notifyIconDataW struct {
	Size        uint32
	Hwnd        windows.HWND
	ID          uint32
	Flags       uint32
	CallbackMsg uint32
	Icon        windows.Handle
	Tip         [128]uint16
	State       uint32
	StateMask   uint32
	Info        [256]uint16
	Timeout     uint32
	InfoTitle   [64]uint16
	InfoFlags   uint32
	GuidItem    windows.GUID
	BalloonIcon windows.Handle
}

type msgW struct {
	Hwnd    windows.HWND
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type point struct{ X, Y int32 }

type browseInfoW struct {
	Owner       windows.HWND
	Root        uintptr
	DisplayName uintptr
	Title       *uint16
	Flags       uint32
	Param       uintptr
	Callback    uintptr
	LParam      uintptr
	Image       int32
}

// ----------------------------------------------------------------------------
// Launcher state. Everything below runs on the single message-loop thread;
// only the child-wait goroutine crosses threads, via PostMessageW.
// ----------------------------------------------------------------------------

var (
	dfcliPath string
	recents   []string
	// uiMode is the stored preference: "" (availability default), browser, or
	// edge-app.
	uiMode string

	showMenuMsg       uint32
	taskbarCreatedMsg uint32
	mainHwnd          windows.HWND
	trayIcon          windows.Handle
	trayAdded         bool
)

func main() {
	// The window, its tray icon, and the message loop all belong to one OS
	// thread: Windows delivers tray notifications and all other window
	// messages to the thread that created the window, and only that thread
	// can dispatch them. Without this lock the Go scheduler may resume the
	// message-loop goroutine on a different thread while GetMessageW keeps
	// waiting on another thread's (empty) queue. The window then never
	// dispatches another message, so Explorer keeps showing the icon while
	// every click is silently dropped — the launcher looks hung but is not.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// COM (apartment-threaded) is required for the folder picker. It must run
	// on the same thread as the message loop, so it comes after the lock.
	procCoInitializeEx.Call(0, coinitApartmentThreaded)

	if err := run(); err != nil {
		messageBox("DecisionForge", err.Error(), mbIconError)
		os.Exit(1)
	}
}

func run() error {
	// Register the window messages before the mutex check: both instances must
	// resolve the same system-wide message IDs so the second instance can
	// signal the first.
	if err := registerWindowMessages(); err != nil {
		return err
	}

	// A second launch normally just opens the running tray menu and exits. If
	// the running launcher no longer answers, the user is asked to restart it;
	// this process then becomes the launcher instead of leaving a dead icon.
	for {
		alreadyRunning, err := acquireSingleInstance()
		if err != nil {
			return err
		}
		if !alreadyRunning {
			break
		}
		if !signalRunningInstance() {
			return nil
		}
	}
	defer releaseMutex()

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve launcher executable: %w", err)
	}
	dfcliPath = filepath.Join(filepath.Dir(exe), "dfcli.exe")
	if _, err := os.Stat(dfcliPath); err != nil {
		return fmt.Errorf("dfcli.exe not found next to %s (%w): install the launcher and the CLI in the same directory", exe, err)
	}

	if err := loadLauncherState(); err != nil {
		return fmt.Errorf("load launcher state: %w", err)
	}

	// The Job Object is the crash backstop: Windows terminates every child
	// still assigned to it when the launcher process disappears. On the normal
	// path the children are stopped gracefully first and the handle is closed
	// afterwards, so the backstop never gets a chance to act.
	if err := initLauncherJob(); err != nil {
		return fmt.Errorf("create launcher job object: %w", err)
	}
	defer closeLauncherJob()

	if err := initTray(); err != nil {
		return fmt.Errorf("initialize tray: %w", err)
	}
	trimLauncherLog()
	logLauncherEvent("launcher started (pid %d, %s)", os.Getpid(), dfcliPath)
	if err := showStartupNotification(); err != nil {
		logLauncherEvent("startup notification failed: %v", err)
	} else {
		logLauncherEvent("startup notification shown")
	}
	if len(recents) == 0 {
		// With no recent projects the tray menu is the only immediate entry
		// point. Open it on launch so the first run has visible feedback even
		// when Windows suppresses notifications.
		logLauncherEvent("no recent projects; opening tray menu on startup")
		procPostMessageW.Call(uintptr(mainHwnd), uintptr(showMenuMsg), 0, 0)
	}
	startUIWatchdog(mainHwnd)
	runMessageLoop()
	logLauncherEvent("launcher stopped")
	stopAllChildren()
	return nil
}

// ----------------------------------------------------------------------------
// Single instance.
// ----------------------------------------------------------------------------

var mutexHandle windows.Handle

// createNamedMutex creates or opens the named mutex and reports whether another
// process already owns it. The caller owns the returned handle in both cases;
// on "already owns" it refers to the existing mutex object.
func createNamedMutex(name string) (windows.Handle, bool, error) {
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, false, err
	}
	handle, err := windows.CreateMutex(nil, false, ptr)
	if err != nil {
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return handle, true, nil
		}
		return handle, false, fmt.Errorf("create mutex %s: %w", name, err)
	}
	return handle, false, nil
}

// acquireSingleInstance creates the named launcher mutex. The boolean result
// reports that another launcher instance already holds it.
func acquireSingleInstance() (bool, error) {
	handle, alreadyRunning, err := createNamedMutex(mutexName)
	if err != nil {
		if handle != 0 {
			_ = windows.CloseHandle(handle)
		}
		return false, err
	}
	if alreadyRunning {
		// Our handle refers to the running instance's mutex; closing it leaves
		// nothing behind in this short-lived process.
		_ = windows.CloseHandle(handle)
		return true, nil
	}
	mutexHandle = handle
	return false, nil
}

func releaseMutex() {
	if mutexHandle != 0 {
		_ = windows.CloseHandle(mutexHandle)
		mutexHandle = 0
	}
}

// signalRunningInstance hands the launch over to the running launcher and
// reports whether this process should become the launcher instead.
//
// Normally it just posts the registered "show menu" message and returns false.
// If the running instance holds the mutex but its UI thread no longer answers,
// its tray icon is visible but every click is dropped and the user cannot even
// reach Quit; after confirmation the stuck process is terminated and true is
// returned so this instance takes over.
func signalRunningInstance() bool {
	class, _ := windows.UTF16PtrFromString(windowClassName)
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(class)), 0)
	if hwnd == 0 {
		messageBox("DecisionForge", "DecisionForge is already running in the tray, but its window was not found. End DecisionForge.exe in Task Manager and start it again.", mbIconInfo)
		return false
	}

	// WM_NULL is the canonical liveness probe: it carries no parameters and the
	// window procedure answers it through DefWindowProc, so success means the
	// message loop is dispatching. A plain PostMessage would be silently queued
	// by a wedged loop, which is exactly the failure we must detect.
	// A launcher in the middle of its synchronous `dfcli init` can be busy for
	// up to initTimeout before its message loop dispatches again. Give the
	// probe enough headroom to include that startup window so a healthy
	// launcher is not misclassified as hung and offered for termination.
	if windowResponds(windows.HWND(hwnd), initTimeout+uiProbeTimeout) {
		procPostMessageW.Call(hwnd, uintptr(showMenuMsg), 0, 0)
		return false
	}
	return restartHungLauncher(windows.HWND(hwnd))
}

// windowResponds reports whether the window's message loop dispatched a
// synchronous probe within timeout.
func windowResponds(hwnd windows.HWND, timeout time.Duration) bool {
	if hwnd == 0 {
		return false
	}
	var result uintptr
	r, _, _ := procSendMessageTimeoutW.Call(
		uintptr(hwnd),
		wmNull,
		0,
		0,
		smtAbortIfHung|smtBlock,
		uintptr(timeout/time.Millisecond),
		uintptr(unsafe.Pointer(&result)),
	)
	return r != 0
}

// restartHungLauncher asks whether the stuck instance should be ended and, if
// so, terminates it. Ending the launcher also ends its sessions through the
// launcher Job Object; the prompt states that explicitly.
func restartHungLauncher(hwnd windows.HWND) bool {
	answer := messageBoxYesNo(
		"DecisionForge",
		"The running DecisionForge launcher is not responding, so its tray icon no longer opens the menu.\n\nRestart it now?\n\nAll sessions started by that launcher will be closed.",
	)
	if !answer {
		return false
	}

	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil || pid == 0 {
		messageBox("DecisionForge", "The stuck launcher could not be identified. End DecisionForge.exe in Task Manager and start it again.", mbIconError)
		return false
	}
	if err := terminateLauncherProcess(pid, 5*time.Second); err != nil {
		messageBox("DecisionForge", "The stuck launcher could not be stopped:\n"+err.Error()+"\n\nEnd DecisionForge.exe in Task Manager and start it again.", mbIconError)
		return false
	}
	logLauncherEvent("terminated unresponsive launcher pid %d on user request", pid)

	// Wait for the old window to disappear so the replacement tray icon does
	// not race the ghost of the previous one.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if r, _, _ := procIsWindow.Call(uintptr(hwnd)); r == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return true
}

// terminateLauncherProcess ends the process and waits for it to exit.
func terminateLauncherProcess(pid uint32, timeout time.Duration) error {
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return fmt.Errorf("open launcher process %d: %w", pid, err)
	}
	defer windows.CloseHandle(handle)

	if err := windows.TerminateProcess(handle, 1); err != nil {
		return fmt.Errorf("terminate launcher process %d: %w", pid, err)
	}
	event, err := windows.WaitForSingleObject(handle, uint32(timeout/time.Millisecond))
	if err != nil {
		return fmt.Errorf("wait for launcher process %d: %w", pid, err)
	}
	if event == uint32(windows.WAIT_TIMEOUT) {
		return fmt.Errorf("launcher process %d did not exit within %s", pid, timeout)
	}
	return nil
}

// ----------------------------------------------------------------------------
// Tray setup and message loop.
// ----------------------------------------------------------------------------

func registerWindowMessages() error {
	showMenu, err := registerMessage(showMenuMsgName)
	if err != nil {
		return err
	}
	showMenuMsg = showMenu
	taskbar, err := registerMessage("TaskbarCreated")
	if err != nil {
		return err
	}
	taskbarCreatedMsg = taskbar
	return nil
}

func registerMessage(name string) (uint32, error) {
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	id, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(ptr)))
	if id == 0 {
		return 0, fmt.Errorf("RegisterWindowMessageW(%s) failed", name)
	}
	return uint32(id), nil
}

func initTray() error {
	instance, _, _ := procGetModuleHandleW.Call(0)
	if instance == 0 {
		return fmt.Errorf("GetModuleHandleW failed")
	}

	className, err := windows.UTF16PtrFromString(windowClassName)
	if err != nil {
		return err
	}
	class := wndClassExW{
		Size:      uint32(unsafe.Sizeof(wndClassExW{})),
		WndProc:   windows.NewCallback(wndProcImpl),
		Instance:  windows.Handle(instance),
		ClassName: className,
	}
	if r, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); r == 0 {
		return fmt.Errorf("RegisterClassExW failed")
	}

	// A hidden top-level window (never shown), not a message-only window:
	// Explorer delivers tray click notifications, SetForegroundWindow and
	// TrackPopupMenu expect a real window, and FindWindowW must find it for
	// the second-instance signal.
	hwnd, _, _ := procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(className)), 0, 0,
		0, 0, 0, 0,
		0, 0, instance, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW failed")
	}
	mainHwnd = windows.HWND(hwnd)

	// Load the icon at the tray's small-icon size so it appears crisp instead
	// of a downscaled 32px version.
	cxSmall, _, _ := procGetSystemMetrics.Call(smCxSmallIcon)
	cySmall, _, _ := procGetSystemMetrics.Call(smCySmallIcon)
	icon, _, _ := procLoadImageW.Call(instance, imageIcon, imageIcon, cxSmall, cySmall, 0)
	if icon == 0 {
		return fmt.Errorf("icon resource not found; build the launcher with the embedded .syso resource")
	}
	trayIcon = windows.Handle(icon)

	return addTrayIcon()
}

func addTrayIcon() error {
	tip, _ := windows.UTF16FromString("DecisionForge")
	nid := notifyIconDataW{
		Size:        uint32(unsafe.Sizeof(notifyIconDataW{})),
		Hwnd:        mainHwnd,
		ID:          1,
		Flags:       nifMessage | nifIcon | nifTip,
		CallbackMsg: wmAppTray,
		Icon:        trayIcon,
	}
	copy(nid.Tip[:], tip)
	r, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	if r == 0 {
		return fmt.Errorf("Shell_NotifyIconW(NIM_ADD) failed")
	}
	trayAdded = true
	return nil
}

func removeTrayIcon() {
	if !trayAdded {
		return
	}
	nid := notifyIconDataW{Size: uint32(unsafe.Sizeof(notifyIconDataW{})), Hwnd: mainHwnd, ID: 1}
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	trayAdded = false
}

// startupNotificationData builds the NIM_MODIFY payload for the startup
// balloon. It is separate from showStartupNotification so the wire struct can
// be asserted in tests without displaying a real notification.
func startupNotificationData(hwnd windows.HWND) notifyIconDataW {
	nid := notifyIconDataW{
		Size:      uint32(unsafe.Sizeof(notifyIconDataW{})),
		Hwnd:      hwnd,
		ID:        1,
		Flags:     nifInfo,
		InfoFlags: niifInfo | niifRespectQuietTime,
	}
	title, _ := windows.UTF16FromString(startupNotificationTitle)
	copy(nid.InfoTitle[:], title)
	info, _ := windows.UTF16FromString(startupNotificationText)
	copy(nid.Info[:], info)
	return nid
}

// showStartupNotification displays the first-instance launch balloon. Failure
// is returned for the launcher log only: the tray icon and menu still work if
// Windows or the shell refuses the notification.
func showStartupNotification() error {
	if !trayAdded || mainHwnd == 0 {
		return fmt.Errorf("tray icon is not available")
	}
	nid := startupNotificationData(mainHwnd)
	r, _, _ := procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	if r == 0 {
		return fmt.Errorf("Shell_NotifyIconW(NIM_MODIFY) failed")
	}
	return nil
}

func runMessageLoop() {
	var msg msgW
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		switch int32(r) {
		case -1:
			return // message error: treat as fatal loop end
		case 0:
			return // WM_QUIT
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

// wndProcImpl is the message-only window's procedure.
func wndProcImpl(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmAppTray:
		// Only the low word of lParam is the notification here; masking keeps
		// the check correct whether Explorer uses the legacy callback format
		// (message only) or NOTIFYICON_VERSION_4 (message plus icon id).
		switch uint32(lParam) & 0xffff {
		case wmLButtonUp, wmRButtonUp:
			showTrayMenu()
		case ninBalloonUserClick:
			logLauncherEvent("startup notification clicked; opening tray menu")
			showTrayMenu()
		}
		return 0
	case uintptr(showMenuMsg):
		showTrayMenu()
		return 0
	case uintptr(taskbarCreatedMsg):
		// Explorer restarted: the tray icon disappeared, re-add it.
		removeTrayIcon()
		if err := addTrayIcon(); err != nil {
			messageBox("DecisionForge", "The tray icon could not be restored: "+err.Error(), mbIconError)
		}
		return 0
	case wmAppChildEnd:
		handleChildExit(uint32(wParam), int32(lParam))
		return 0
	case wmAppOpenSession:
		// The protocol scanner observed ready for a pending click, or a minted
		// link arrived after a click. Open it on the UI thread.
		if child := findSessionByID(uint32(wParam)); child != nil {
			if url := child.pendingOpenURL(); url != "" {
				openURLInConfiguredUI(url)
			}
		}
		return 0
	case wmDestroy:
		removeTrayIcon()
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

// ----------------------------------------------------------------------------
// Tray menu.
// ----------------------------------------------------------------------------

func showTrayMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		messageBox("DecisionForge", "The tray menu could not be created.", mbIconError)
		return
	}
	defer procDestroyMenu.Call(menu)

	// Snapshot the running sessions: TrackPopupMenu pumps messages, so a child
	// may exit while the menu is open. The snapshot keeps the ids and labels
	// consistent with what the user saw.
	snapshot := append([]*childSession(nil), children...)

	for i, child := range snapshot {
		appendMenu(menu, mfString, uintptr(idFirstSession+i), filepath.Base(child.dir))
	}
	if len(snapshot) > 0 {
		appendMenu(menu, mfString, idCloseAllSessions, "Close all sessions")
		appendMenu(menu, mfSeparator, 0, "")
	}

	id := uintptr(idFirstRecent)
	for _, dir := range recents {
		appendMenu(menu, mfString, id, dir)
		id++
	}
	if len(recents) > 0 {
		appendMenu(menu, mfSeparator, 0, "")
	}
	appendMenu(menu, mfString, idOpenProject, "Open project…")
	appendMenu(menu, mfString, idInitProject, "Init new project…")
	edgePath := findEdgeExecutable()
	if edgePath != "" {
		flags := uintptr(mfString)
		if effectiveUIMode(uiMode, edgePath) == uiModeEdgeApp {
			flags |= mfChecked
		}
		appendMenu(menu, mfSeparator, 0, "")
		appendMenu(menu, flags, idToggleEdgeApp, "Open UI in Edge app window")
	}
	appendMenu(menu, mfSeparator, 0, "")
	appendMenu(menu, mfString, idQuit, "Quit")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// TrackPopupMenu requires the window to be in the foreground to dismiss on
	// outside clicks.
	procSetForegroundWindow.Call(uintptr(mainHwnd))
	selected, _, _ := procTrackPopupMenu.Call(
		menu, tpmReturnCmd|tpmRightButton|tpmNoNotify,
		uintptr(pt.X), uintptr(pt.Y), 0, uintptr(mainHwnd), 0,
	)
	procPostMessageW.Call(uintptr(mainHwnd), 0 /* WM_NULL */, 0, 0)
	if selected != 0 {
		handleCommand(uint32(selected), snapshot)
	}
}

func appendMenu(menu uintptr, flags uintptr, id uintptr, text string) {
	var textPtr uintptr
	if text != "" {
		ptr, _ := windows.UTF16PtrFromString(text)
		textPtr = uintptr(unsafe.Pointer(ptr))
	}
	procAppendMenuW.Call(menu, flags, id, textPtr)
}

// handleCommand dispatches a menu selection. sessionSnapshot is the running-
// session list the menu was built from, so the session range stays consistent
// even when a child exits while the popup is open.
func handleCommand(id uint32, sessionSnapshot []*childSession) {
	if id >= idFirstSession && id < idFirstSession+uint32(len(sessionSnapshot)) {
		openSessionUI(sessionSnapshot[id-idFirstSession])
		return
	}
	if id >= idFirstRecent && id < idFirstRecent+uint32(len(recents)) {
		startSession(recents[id-idFirstRecent])
		return
	}
	switch id {
	case idOpenProject:
		if dir, ok := pickFolder("Choose a DecisionForge project folder"); ok {
			startSession(dir)
		}
	case idInitProject:
		dir, ok := pickFolder("Choose a folder for the new DecisionForge project")
		if !ok {
			return
		}
		if err := runInit(dir); err != nil {
			messageBox("DecisionForge", "Initializing the project failed:\n"+err.Error(), mbIconError)
			return
		}
		startSession(dir)
	case idCloseAllSessions:
		stopAllChildren()
	case idToggleEdgeApp:
		edgePath := findEdgeExecutable()
		uiMode = toggledUIMode(uiMode, edgePath)
		if err := writeLauncherState(); err != nil {
			logLauncherEvent("saving launcher state failed: %v", err)
		}
		logLauncherEvent("ui mode set to %s", effectiveUIMode(uiMode, edgePath))
	case idQuit:
		// Stop gracefully first; the message loop keeps pumping until WM_QUIT
		// is retrieved so the child-end cleanups still run.
		stopAllChildren()
		procPostQuitMessage.Call(0)
	}
}

// ----------------------------------------------------------------------------
// Project selection and session start.
// ----------------------------------------------------------------------------

func pickFolder(title string) (string, bool) {
	titlePtr, _ := windows.UTF16PtrFromString(title)
	bi := browseInfoW{
		Owner: mainHwnd,
		Title: titlePtr,
		Flags: bifReturnOnlyFSDirs | bifNewDialogStyle,
	}
	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", false // user cancelled
	}
	defer procCoTaskMemFree.Call(pidl)
	buf := make([]uint16, windows.MAX_PATH)
	r, _, _ := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&buf[0])))
	if r == 0 {
		return "", false
	}
	return windows.UTF16ToString(buf), true
}

func runInit(dir string) error {
	// A bounded init keeps a stuck child from freezing the tray: this runs on
	// the message-loop thread.
	ctx, cancel := context.WithTimeout(context.Background(), initTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, dfcliPath, "init", "--project-root", dir)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.CombinedOutput()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("dfcli init did not finish within %s", initTimeout)
		}
		return fmt.Errorf("%v\n%s", err, string(out))
	}
	return nil
}

// startSession launches `dfcli.exe web --stdio=jsonl --no-browser` hidden with
// the chosen project as the working directory (port 0/ephemeral is the
// default), logging its output to a per-session log file.
//
// The launcher owns the session lifetime: the child serves until the launcher
// sends a shutdown command (or the Job Object terminates it), because `web` no
// longer shuts itself down when the last browser tab disappears. Exactly one
// child runs per canonical project path; clicking the same project again reuses
// it and opens the UI through openSessionUI. Because the child runs with
// --no-browser, the launcher opens the first UI window from the ready event and
// every later click asks for a fresh single-use link.
func startSession(dir string) {
	canonical, err := canonicalDir(dir)
	if err != nil {
		messageBox("DecisionForge", "Resolving the project path failed:\n"+err.Error(), mbIconError)
		return
	}
	if existing := findSessionByDir(canonical); existing != nil {
		openSessionUI(existing)
		return
	}

	nextChildID++
	child := newChildSession(nextChildID, canonical)
	logFile, err := openSessionLog(child.id)
	if err != nil {
		messageBox("DecisionForge", "Could not open the log file:\n"+err.Error(), mbIconError)
		return
	}
	stdinRead, stdinWrite, err := os.Pipe()
	if err != nil {
		_ = logFile.Close()
		messageBox("DecisionForge", "Could not create the session control pipe:\n"+err.Error(), mbIconError)
		return
	}

	scanner := newProtocolScanner(logFile, protocolHandlers{
		onReady: func(event webprotocol.Ready) {
			if child.setReady(event) && mainHwnd != 0 {
				procPostMessageW.Call(uintptr(mainHwnd), wmAppOpenSession, uintptr(child.id), 0)
			}
		},
		onTokenMinted: func(event webprotocol.TokenMinted) {
			child.setLink(event.Link, true)
		},
		onTokenConsumed: func(event webprotocol.TokenConsumed) {
			child.setLink(event.Link, false)
		},
		onShutdown: func(webprotocol.Shutdown) {
			// The raw event is already in the session log. No launcher state
			// changes: the child exits on its own and the wait goroutine posts
			// wmAppChildEnd.
		},
		onLog: func(webprotocol.Log) {
			// Diagnostics are already in the session log.
		},
		onUnsupportedVersion: func(int) {
			// The scanner wrote the mismatch to the log. Killing the child makes
			// handleChildExit surface that log tail through the existing
			// early-exit path instead of leaving a silently dead session.
			if child.cmd != nil && child.cmd.Process != nil {
				_ = child.cmd.Process.Kill()
			}
		},
	})

	// --no-browser makes the launcher the sole UI opener: the startup window
	// opens when ready arrives, so the startup token is still live.
	cmd := exec.Command(dfcliPath, "web", "--stdio=jsonl", "--no-browser")
	cmd.Dir = canonical
	cmd.Stdin = stdinRead
	cmd.Stdout = scanner
	cmd.Stderr = logFile
	// HideWindow plus CREATE_NO_WINDOW keeps the child completely console-free.
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	// The protocol handler may see ready immediately after Start, so the cmd
	// must already be assigned for the version-gate kill path.
	child.cmd = cmd
	child.openOnReady = true
	if err := cmd.Start(); err != nil {
		child.cmd = nil
		_ = stdinRead.Close()
		_ = stdinWrite.Close()
		_ = logFile.Close()
		messageBox("DecisionForge", "Starting dfcli web failed:\n"+err.Error(), mbIconError)
		return
	}
	// The child owns its duplicate of the read end now.
	_ = stdinRead.Close()
	if err := assignToLauncherJob(cmd.Process); err != nil {
		// Keep the session: graceful shutdown still works. The log records that
		// the crash backstop is missing for this child.
		fmt.Fprintf(logFile, "launcher: job object assignment failed: %v\n", err)
	}
	child.logFile = logFile
	child.cmdStdin = stdinWrite
	children = append(children, child)
	saveRecents(canonical)

	go func() {
		_ = cmd.Wait()
		close(child.done)
		_ = stdinWrite.Close()
		_ = logFile.Close()
		code := int32(0)
		if cmd.ProcessState != nil {
			code = int32(cmd.ProcessState.ExitCode())
		}
		if mainHwnd != 0 {
			procPostMessageW.Call(uintptr(mainHwnd), wmAppChildEnd, uintptr(child.id), uintptr(uint32(code)))
		}
	}()
}

// openSessionUI opens the UI window on a running session. When the session is
// already serving it sends an open command and waits up to two seconds for the
// token.minted event, falling back to the plain UI URL. While the child is
// still booting it sends no command: the ready event fulfils the pending open
// with the startup link, which is still live because the child runs with
// --no-browser.
func openSessionUI(child *childSession) {
	if child == nil {
		return
	}
	// Snapshot the preference on the message-loop thread; Edge detection and
	// process start run in a goroutine so they never block the tray.
	launcher := uiLauncher{preference: uiMode}
	if !child.beginOpen() {
		// The stdout scanner posts wmAppOpenSession when ready arrives.
		return
	}
	if err := child.sendCommand(webprotocol.Command{Type: webprotocol.CommandOpen}); err != nil {
		if url := child.uiURLValue(); url != "" {
			launcher.open(url)
		}
		return
	}
	go func() {
		select {
		case link := <-child.links:
			launcher.open(link)
		case <-time.After(2 * time.Second):
			if url := child.uiURLValue(); url != "" {
				launcher.open(url)
			}
		}
	}()
}

// openURLInConfiguredUI snapshots the preference on the caller's (UI) thread
// and opens the URL off-thread.
func openURLInConfiguredUI(url string) {
	uiLauncher{preference: uiMode}.open(url)
}

// uiLauncher captures the stored UI preference before it leaves the message
// loop. Edge detection and process start are deliberately lazy and run off the
// message-loop thread, because a stuck shell or browser must never freeze the
// tray.
type uiLauncher struct {
	preference string
}

func (l uiLauncher) open(url string) {
	if url == "" {
		return
	}
	go l.openSync(url)
}

func (l uiLauncher) openSync(url string) {
	edgePath := findEdgeExecutable()
	if effectiveUIMode(l.preference, edgePath) == uiModeEdgeApp {
		err := launchEdgeApp(edgePath, url)
		if err == nil {
			return
		}
		logLauncherEvent("edge app window failed; opening browser: %v", err)
	}
	shellOpen(url)
}

// launchEdgeApp opens the URL in a standalone Edge app window using the user's
// normal Edge profile. Edge may hand the URL to an existing browser process and
// exit; Wait reaps the launcher process in the background.
func launchEdgeApp(edgePath, url string) error {
	cmd := exec.Command(edgePath, "--app="+url, "--no-first-run", "--no-default-browser-check")
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

const edgeAppPathsKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe`

// findEdgeExecutable returns the Chromium Edge executable or "" when Edge is
// not installed. It checks the per-user and machine App Paths entries first,
// then the standard installation locations. The WebView2 runtime and the old
// EdgeHTML executable are deliberately not treated as Edge.
func findEdgeExecutable() string {
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, access := range []uint32{
			registry.QUERY_VALUE,
			registry.QUERY_VALUE | registry.WOW64_32KEY,
			registry.QUERY_VALUE | registry.WOW64_64KEY,
		} {
			key, err := registry.OpenKey(root, edgeAppPathsKey, access)
			if err != nil {
				continue
			}
			value, _, err := key.GetStringValue("")
			_ = key.Close()
			value = strings.Trim(strings.TrimSpace(value), `"`)
			if err == nil && isRegularFile(value) {
				return value
			}
		}
	}
	for _, candidate := range edgeExecutableCandidates() {
		if isRegularFile(candidate) {
			return candidate
		}
	}
	return ""
}

// edgeExecutableCandidates lists the standard per-machine and per-user Edge
// install locations in preference order.
func edgeExecutableCandidates() []string {
	var candidates []string
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if base := os.Getenv(env); base != "" {
			candidates = append(candidates, filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"))
		}
	}
	return candidates
}

func isRegularFile(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func shellOpen(url string) {
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return
	}
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, swShownormal)
	if r <= 32 {
		messageBox("DecisionForge", "The browser could not be opened:\n"+url, mbIconError)
	}
}

// handleChildExit removes the ended session from the tracked children. An
// early non-zero exit is a startup failure: surface that session's log tail so
// the user sees what went wrong despite the hidden console. The launcher stays
// resident in the tray even when the last session ends; the user closes
// sessions explicitly or quits from the menu.
func handleChildExit(id uint32, code int32) {
	child := removeChild(id)
	if child == nil {
		return
	}
	if code != 0 && !child.stopping() && time.Since(child.start) < 2*time.Second {
		messageBox("DecisionForge", "DecisionForge failed to start:\n"+logTail(child.logFile), mbIconError)
	}
}

// stopAllChildren closes every session gracefully: a shutdown command on stdin
// makes dfcli broadcast the SSE shutdown event and drain the HTTP server, so
// open browser tabs see a clean "server closed" state. Any child that has not
// exited after three seconds is killed. The function blocks on the
// message-loop thread for at most that timeout; queued child-end messages are
// handled afterwards.
func stopAllChildren() {
	snapshot := append([]*childSession(nil), children...)
	if len(snapshot) == 0 {
		return
	}
	for _, child := range snapshot {
		child.markStopping()
		_ = child.sendCommand(webprotocol.Command{Type: webprotocol.CommandShutdown, Reason: "launcher"})
	}

	deadline := time.Now().Add(3 * time.Second)
	for _, child := range snapshot {
		wait := time.Until(deadline)
		if wait < 0 {
			wait = 0
		}
		timer := time.NewTimer(wait)
		select {
		case <-child.done:
		case <-timer.C:
		}
		timer.Stop()
	}

	for _, child := range snapshot {
		select {
		case <-child.done:
		default:
			_ = child.cmd.Process.Kill()
		}
	}
}

func logTail(logFile *os.File) string {
	if logFile == nil {
		return "no log output"
	}
	path := logFile.Name()
	data, err := os.ReadFile(path)
	if err != nil {
		return "could not read " + path
	}
	const maxTail = 2000
	if len(data) > maxTail {
		data = data[len(data)-maxTail:]
	}
	return string(data)
}

// ----------------------------------------------------------------------------
// Persistence and helpers.
// ----------------------------------------------------------------------------

func configDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "DecisionForge"), nil
}

func localAppData() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return "", fmt.Errorf("LOCALAPPDATA is not set")
	}
	return base, nil
}

// logDir returns the directory that holds the launcher log and the per-session
// logs, creating it on demand.
func logDir() (string, error) {
	base, err := localAppData()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "DecisionForge", "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func launcherLogPath() (string, error) {
	dir, err := logDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "launcher.log"), nil
}

// logLauncherEvent appends one timestamped line to the launcher log next to the
// per-session logs. Logging never fails loudly: it must not be able to break the
// tray it is diagnosing.
func logLauncherEvent(format string, args ...any) {
	path, err := launcherLogPath()
	if err != nil {
		return
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = fmt.Fprintf(file, "%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
}

// trimLauncherLog drops a previous oversized log (stall dumps are large) so the
// launcher log cannot grow without bound.
func trimLauncherLog() {
	path, err := launcherLogPath()
	if err != nil {
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() <= launcherLogMaxBytes {
		return
	}
	_ = os.Remove(path)
}

// startUIWatchdog guards the one failure the user cannot recover from inside
// the tray: a handler that blocks the message loop. Tray clicks then queue
// forever while the icon stays visible. The watchdog probes the window from a
// goroutine, records a goroutine dump for the next diagnosis, and, after a long
// stall, tells the user that starting the launcher again offers a restart.
func startUIWatchdog(hwnd windows.HWND) {
	go func() {
		var stallStart time.Time
		warned := false
		for {
			time.Sleep(uiProbeInterval)
			if windowResponds(hwnd, uiProbeTimeout) {
				if !stallStart.IsZero() {
					logLauncherEvent("message loop answered again after %s", time.Since(stallStart).Round(time.Second))
				}
				stallStart, warned = time.Time{}, false
				continue
			}
			if stallStart.IsZero() {
				stallStart = time.Now()
				logLauncherEvent("message loop stopped responding; goroutine dump:\n%s", allGoroutineStacks())
			}
			if !warned && time.Since(stallStart) >= uiStallWarnAfter {
				warned = true
				logLauncherEvent("message loop still blocked after %s; showing the recovery hint", time.Since(stallStart).Round(time.Second))
				messageBox("DecisionForge", "The DecisionForge launcher stopped responding, so its tray icon cannot open the menu.\n\nStart DecisionForge again: it will offer to restart the stuck launcher.\n\nDiagnostics were written to %LOCALAPPDATA%\\DecisionForge\\logs\\launcher.log.", mbIconWarning)
			}
		}
	}()
}

// allGoroutineStacks returns a full goroutine dump for the launcher log.
func allGoroutineStacks() string {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) || len(buf) >= 16<<20 {
			return string(buf[:n])
		}
		buf = make([]byte, 2*len(buf))
	}
}

func openSessionLog(id uint32) (*os.File, error) {
	dir, err := logDir()
	if err != nil {
		return nil, err
	}
	// One file per session (timestamp plus the launcher-local session id) so
	// concurrent sessions never overwrite each other's output; mode is a no-op
	// on Windows but mirrors the plan.
	name := fmt.Sprintf("desktop-%s-%d.log", time.Now().Format("20060102-150405"), id)
	return os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
}

const launcherStateHeader = `# DecisionForge launcher state. ui_mode is "browser" or "edge-app";
# leave it out for the default (Edge app window when available, otherwise browser).
`

// launcherState is the launcher's per-user state. Only launcher.yml is written
// now; older launchers stored recents alone in launcher.json.
type launcherState struct {
	Recents []string `yaml:"recents,omitempty"`
	UIMode  string   `yaml:"ui_mode,omitempty"`
}

func launcherStatePath() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "launcher.yml"), nil
}

func legacyLauncherStatePath() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "launcher.json"), nil
}

func normalizeUIMode(raw string) string {
	switch strings.TrimSpace(raw) {
	case uiModeBrowser:
		return uiModeBrowser
	case uiModeEdgeApp:
		return uiModeEdgeApp
	default:
		return ""
	}
}

// effectiveUIMode resolves the stored preference against the detected Edge
// executable. A missing or invalid preference and a missing Edge fall back to
// what is available: the Edge app window when Edge is present, else the browser.
func effectiveUIMode(preference, edgePath string) string {
	if normalizeUIMode(preference) == uiModeBrowser {
		return uiModeBrowser
	}
	if edgePath != "" {
		return uiModeEdgeApp
	}
	return uiModeBrowser
}

// toggledUIMode returns the opposite of the effective mode. Without Edge there
// is nothing to enable, so the browser is the only outcome.
func toggledUIMode(preference, edgePath string) string {
	if edgePath == "" {
		return uiModeBrowser
	}
	if effectiveUIMode(preference, edgePath) == uiModeEdgeApp {
		return uiModeBrowser
	}
	return uiModeEdgeApp
}

func loadLauncherState() error {
	recents = nil
	uiMode = ""
	path, err := launcherStatePath()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err == nil {
		var parsed launcherState
		if yaml.Unmarshal(data, &parsed) != nil {
			// A corrupt state file must not break the launcher.
			return nil
		}
		recents = parsed.Recents
		uiMode = normalizeUIMode(parsed.UIMode)
		return nil
	}
	if !os.IsNotExist(err) {
		return err
	}
	legacyPath, err := legacyLauncherStatePath()
	if err != nil {
		return err
	}
	legacy, err := os.ReadFile(legacyPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var parsed struct {
		Recents []string `json:"recents"`
	}
	if json.Unmarshal(legacy, &parsed) == nil {
		recents = parsed.Recents
	}
	// Migrate once; a write failure must not block the tray.
	_ = writeLauncherState()
	return nil
}

func writeLauncherState() error {
	path, err := launcherStatePath()
	if err != nil {
		return err
	}
	data, err := yaml.Marshal(launcherState{Recents: recents, UIMode: uiMode})
	if err != nil {
		return err
	}
	data = append([]byte(launcherStateHeader), data...)
	return fsutil.WriteFileAtomic(path, data, 0o600)
}

// saveRecents remembers the chosen directory as the most recent project.
func saveRecents(dir string) {
	next := []string{dir}
	for _, existing := range recents {
		if existing != dir {
			next = append(next, existing)
		}
	}
	if len(next) > maxRecents {
		next = next[:maxRecents]
	}
	recents = next
	_ = writeLauncherState()
}

func messageBox(title, text string, flags uintptr) uintptr {
	titlePtr, _ := windows.UTF16PtrFromString(title)
	textPtr, _ := windows.UTF16PtrFromString(text)
	r, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(titlePtr)), flags)
	return r
}

// messageBoxYesNo asks a yes/no question, defaulting to "No" so an accidental
// Enter never takes the destructive branch.
func messageBoxYesNo(title, text string) bool {
	return messageBox(title, text, mbYesNo|mbIconWarning|mbDefButton2) == idYes
}
