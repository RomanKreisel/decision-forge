//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// TestCreateNamedMutexDetectsSecondOwner covers the single-instance gate. It
// uses a test-local mutex name so a launcher that is really running in the tray
// does not interfere.
func TestCreateNamedMutexDetectsSecondOwner(t *testing.T) {
	name := fmt.Sprintf(`Local\DecisionForge.Launcher.Test.%d`, os.Getpid())

	first, alreadyRunning, err := createNamedMutex(name)
	if err != nil {
		t.Fatalf("first createNamedMutex: %v", err)
	}
	if first == 0 {
		t.Fatal("first createNamedMutex returned a zero handle")
	}
	if alreadyRunning {
		t.Fatal("first createNamedMutex reported an existing mutex")
	}
	t.Cleanup(func() {
		if first != 0 {
			_ = windows.CloseHandle(first)
		}
	})

	second, alreadyRunning, err := createNamedMutex(name)
	if err != nil {
		t.Fatalf("second createNamedMutex: %v", err)
	}
	if second == 0 {
		t.Fatal("second createNamedMutex returned a zero handle; it must open the existing mutex")
	}
	if !alreadyRunning {
		t.Fatal("second createNamedMutex did not report the running instance")
	}
	_ = windows.CloseHandle(second)

	// Once the owning handle is gone the name is free again, which is what
	// lets a restarted launcher take over from a terminated stuck instance.
	_ = windows.CloseHandle(first)
	first = 0

	third, alreadyRunning, err := createNamedMutex(name)
	if err != nil {
		t.Fatalf("third createNamedMutex: %v", err)
	}
	if third == 0 {
		t.Fatal("third createNamedMutex returned a zero handle")
	}
	defer windows.CloseHandle(third)
	if alreadyRunning {
		t.Fatal("mutex still reported as owned after its only handle was closed")
	}
}

// probeWndProc is the test window's procedure. It must defer to DefWindowProc:
// returning 0 from WM_NCCREATE aborts window creation.
func probeWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

// probeWindow is a message-loop window used to exercise the liveness probe. It
// lives on its own locked OS thread, mirroring the launcher's message loop.
type probeWindow struct {
	hwnd    windows.HWND
	stalled atomic.Bool
	done    chan struct{}
}

// newProbeWindow creates the window and starts its message loop.
func newProbeWindow(t *testing.T) *probeWindow {
	t.Helper()

	className := fmt.Sprintf("DecisionForgeProbeWindowTest%d", os.Getpid())
	classPtr, err := windows.UTF16PtrFromString(className)
	if err != nil {
		t.Fatalf("UTF16PtrFromString(%s): %v", className, err)
	}
	instance, _, _ := procGetModuleHandleW.Call(0)
	if instance == 0 {
		t.Fatal("GetModuleHandleW failed")
	}

	class := wndClassExW{
		Size:      uint32(unsafe.Sizeof(wndClassExW{})),
		WndProc:   windows.NewCallback(probeWndProc),
		Instance:  windows.Handle(instance),
		ClassName: classPtr,
	}
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); r == 0 {
		t.Fatalf("RegisterClassExW: %v", err)
	}

	w := &probeWindow{done: make(chan struct{})}
	created := make(chan windows.HWND, 1)
	started := make(chan struct{})

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(w.done)

		hwnd, _, _ := procCreateWindowExW.Call(
			0, uintptr(unsafe.Pointer(classPtr)), 0, 0,
			0, 0, 0, 0,
			0, 0, instance, 0,
		)
		created <- windows.HWND(hwnd)
		if hwnd == 0 {
			return
		}
		close(started)
		var msg msgW
		for {
			if w.stalled.Load() {
				// A wedged UI thread: alive, but not retrieving messages.
				time.Sleep(20 * time.Millisecond)
				continue
			}
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()

	w.hwnd = <-created
	if w.hwnd == 0 {
		<-w.done
		t.Fatal("CreateWindowExW failed")
	}
	<-started
	t.Cleanup(func() {
		w.stalled.Store(false)
		procPostMessageW.Call(uintptr(w.hwnd), 0x0012 /* WM_QUIT */, 0, 0)
		select {
		case <-w.done:
		case <-time.After(5 * time.Second):
			t.Error("probe window message loop did not stop")
		}
	})
	return w
}

// wake posts a no-op message so a loop parked in GetMessageW re-evaluates the
// stall flag.
func (w *probeWindow) wake() {
	procPostMessageW.Call(uintptr(w.hwnd), wmNull, 0, 0)
}

// TestWindowRespondsDetectsStalledMessageLoop is the regression guard for the
// launcher's liveness detection: a window whose loop pumps answers the probe, a
// window whose loop is blocked must not.
func TestWindowRespondsDetectsStalledMessageLoop(t *testing.T) {
	w := newProbeWindow(t)

	if !windowResponds(w.hwnd, 2*time.Second) {
		t.Fatal("probe did not reach a normally pumping message loop")
	}
	if windowResponds(0, time.Second) {
		t.Fatal("probe reported a zero window handle as responsive")
	}

	w.stalled.Store(true)
	w.wake()
	time.Sleep(100 * time.Millisecond)

	if windowResponds(w.hwnd, 500*time.Millisecond) {
		t.Fatal("probe reported a wedged message loop as responsive; a stuck launcher would keep its dead tray icon")
	}

	w.stalled.Store(false)
	time.Sleep(100 * time.Millisecond)
	if !windowResponds(w.hwnd, 2*time.Second) {
		t.Fatal("probe did not recover after the message loop resumed")
	}
}

// TestTerminateLauncherProcessEndsProcess covers the restart path used when the
// user agrees to replace an unresponsive launcher.
func TestTerminateLauncherProcessEndsProcess(t *testing.T) {
	helper := exec.Command("ping", "-n", "60", "127.0.0.1")
	helper.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if err := helper.Start(); err != nil {
		t.Fatalf("start helper process: %v", err)
	}
	exited := make(chan struct{})
	go func() {
		_ = helper.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		select {
		case <-exited:
		default:
			_ = helper.Process.Kill()
			<-exited
		}
	})

	if err := terminateLauncherProcess(uint32(helper.Process.Pid), 5*time.Second); err != nil {
		t.Fatalf("terminateLauncherProcess: %v", err)
	}
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("helper process was still running after terminateLauncherProcess")
	}
}

// TestStartupNotificationData covers the startup balloon payload. The fields
// must target the existing tray icon and carry the full title/info text; a
// truncated NIF_INFO payload would make the notification unreadable or make
// Shell_NotifyIcon silently ignore it.
func TestStartupNotificationData(t *testing.T) {
	hwnd := windows.HWND(0x1234)
	nid := startupNotificationData(hwnd)

	if got, want := nid.Size, uint32(unsafe.Sizeof(notifyIconDataW{})); got != want {
		t.Errorf("Size = %d, want %d", got, want)
	}
	if nid.Hwnd != hwnd {
		t.Errorf("Hwnd = %v, want %v", nid.Hwnd, hwnd)
	}
	if nid.ID != 1 {
		t.Errorf("ID = %d, want 1", nid.ID)
	}
	if nid.Flags != nifInfo {
		t.Errorf("Flags = %#x, want nifInfo %#x", nid.Flags, nifInfo)
	}
	if want := uint32(niifInfo | niifRespectQuietTime); nid.InfoFlags != want {
		t.Errorf("InfoFlags = %#x, want %#x", nid.InfoFlags, want)
	}
	if got := windows.UTF16ToString(nid.InfoTitle[:]); got != startupNotificationTitle {
		t.Errorf("InfoTitle = %q, want %q", got, startupNotificationTitle)
	}
	if got := windows.UTF16ToString(nid.Info[:]); got != startupNotificationText {
		t.Errorf("Info = %q, want %q", got, startupNotificationText)
	}
}
